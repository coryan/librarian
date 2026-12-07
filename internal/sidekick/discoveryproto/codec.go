// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package discoveryproto synthesizes Protobuf (.proto) definitions and optional
// C++ IWYU *_proto_export.h headers from Google API Discovery documents.
package discoveryproto

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/googleapis/librarian/internal/sidekick/language"
)

var (
	//go:embed all:templates
	templates       embed.FS
	parsedTemplates = language.MustParseTemplates(templates)

	errOutputPathEscape    = errors.New("output path escapes output directory")
	errDuplicateOutputPath = errors.New("duplicate output path")
)

// Options configures Discovery document to Protobuf generation.
type Options struct {
	// DocumentPath is the filesystem path to the Discovery Document JSON file.
	// Mutually exclusive with DocumentBytes (if DocumentBytes is non-empty, it
	// is used directly; otherwise DocumentPath is read from disk).
	DocumentPath  string
	DocumentBytes []byte

	// DocumentURL is the source URL string emitted in the .proto preamble
	// comment (line 17: "// <DocumentURL>"). Required (or falls back to
	// DocumentPath if DocumentPath is non-empty).
	DocumentURL string

	// OutputDir is the root directory where generated .proto files are written
	// (e.g., "protos"). Required.
	OutputDir string

	// ExistingProtoDir is an optional root directory containing previously
	// generated .proto files whose message field numbers and reserved ranges
	// must be preserved. When empty, no prior descriptors are loaded (all
	// field numbers start sequentially at 1). When equal to OutputDir, all
	// referenced prior files are snapshotted into memory before writing.
	ExistingProtoDir string

	// ExportOutputDir is an optional root directory where C++ IWYU
	// *_proto_export.h headers are written (e.g., "."). When empty, no export
	// headers are emitted.
	ExportOutputDir string

	// OperationServices lists service names (e.g., "GlobalOperations",
	// "GlobalOrganizationOperations", "RegionOperations", "ZoneOperations")
	// that represent LRO polling services and therefore must NOT receive
	// google.cloud.operation_service annotations on their own RPCs.
	OperationServices []string

	// CopyrightYear overrides the 4-digit year in license headers. Defaults
	// to strconv.Itoa(time.Now().UTC().Year()) when empty.
	CopyrightYear string
}

// Result describes the files synthesized by Generate.
type Result struct {
	ProductName string
	Version     string
	Revision    string
	ProtoFiles  []string
	ExportFiles []string
}

type plannedWrite struct {
	destPath string
	content  string
}

// Generate converts a Google API Discovery document into formatted .proto files
// and optional C++ IWYU *_proto_export.h headers.
func Generate(ctx context.Context, opts *Options) (*Result, error) {
	if opts == nil {
		return nil, errors.New("options must not be nil")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(opts.OutputDir) == "" {
		return nil, errors.New("output directory is required")
	}

	docBytes, err := loadDocumentBytes(opts)
	if err != nil {
		return nil, err
	}
	documentURL := opts.DocumentURL
	if documentURL == "" {
		documentURL = opts.DocumentPath
	}
	if documentURL == "" {
		return nil, errors.New("document URL or document path is required")
	}
	copyrightYear := opts.CopyrightYear
	if copyrightYear == "" {
		copyrightYear = strconv.Itoa(time.Now().UTC().Year())
	}

	doc, err := parseDiscoveryDocument(docBytes)
	if err != nil {
		return nil, err
	}
	graph, err := buildDiscoveryGraph(doc)
	if err != nil {
		return nil, err
	}

	protoPlans := graph.allProtoFilePlans()
	plannedProtoRelPaths := make([]string, len(protoPlans))
	seenProtoPaths := make(map[string]bool, len(protoPlans))
	for i, plan := range protoPlans {
		if err := validateOutputPath(opts.OutputDir, plan.RelativeProtoPath); err != nil {
			return nil, err
		}
		cleanRel := filepath.Clean(filepath.FromSlash(plan.RelativeProtoPath))
		if seenProtoPaths[cleanRel] {
			return nil, fmt.Errorf("%w: %q", errDuplicateOutputPath, plan.RelativeProtoPath)
		}
		seenProtoPaths[cleanRel] = true
		plannedProtoRelPaths[i] = plan.RelativeProtoPath
	}
	if opts.ExportOutputDir != "" {
		seenExportPaths := make(map[string]bool, len(graph.ExportHeaders))
		for _, plan := range graph.ExportHeaders {
			if err := validateOutputPath(opts.ExportOutputDir, plan.RelativeHeaderPath); err != nil {
				return nil, err
			}
			cleanRel := filepath.Clean(filepath.FromSlash(plan.RelativeHeaderPath))
			if seenExportPaths[cleanRel] {
				return nil, fmt.Errorf("%w: %q", errDuplicateOutputPath, plan.RelativeHeaderPath)
			}
			seenExportPaths[cleanRel] = true
		}
	}

	// Snapshot existing protos into memory BEFORE overwriting any files.
	existingIdx, err := loadExistingProtos(opts.ExistingProtoDir, plannedProtoRelPaths)
	if err != nil {
		return nil, err
	}

	opServices := make(map[string]bool, len(opts.OperationServices))
	for _, svc := range opts.OperationServices {
		opServices[svc] = true
	}

	protoWrites := make([]plannedWrite, 0, len(protoPlans))
	protoFiles := make([]string, 0, len(protoPlans))
	for _, plan := range protoPlans {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		fileAnn, err := annotateProtoFile(graph, plan, existingIdx, opServices, documentURL, copyrightYear)
		if err != nil {
			return nil, err
		}
		rendered, err := parsedTemplates.Execute("templates/proto_file.proto", fileAnn)
		if err != nil {
			return nil, fmt.Errorf("rendering %s: %w", plan.RelativeProtoPath, err)
		}
		formatted := formatProto(rendered)
		dest := filepath.Join(opts.OutputDir, filepath.FromSlash(plan.RelativeProtoPath))
		protoWrites = append(protoWrites, plannedWrite{destPath: dest, content: formatted})
		protoFiles = append(protoFiles, dest)
	}

	var exportWrites []plannedWrite
	var exportFiles []string
	if opts.ExportOutputDir != "" {
		exportWrites = make([]plannedWrite, 0, len(graph.ExportHeaders))
		exportFiles = make([]string, 0, len(graph.ExportHeaders))
		for _, plan := range graph.ExportHeaders {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			hdrAnn := annotateExportHeader(plan, copyrightYear)
			rendered, err := parsedTemplates.Execute("templates/proto_export.h", hdrAnn)
			if err != nil {
				return nil, fmt.Errorf("rendering %s: %w", plan.RelativeHeaderPath, err)
			}
			normalized := normalizeHeaderText(rendered)
			dest := filepath.Join(opts.ExportOutputDir, filepath.FromSlash(plan.RelativeHeaderPath))
			exportWrites = append(exportWrites, plannedWrite{destPath: dest, content: normalized})
			exportFiles = append(exportFiles, dest)
		}
	}

	for _, w := range protoWrites {
		if err := writePlannedFile(ctx, w); err != nil {
			return nil, err
		}
	}
	for _, w := range exportWrites {
		if err := writePlannedFile(ctx, w); err != nil {
			return nil, err
		}
	}

	slices.Sort(protoFiles)
	slices.Sort(exportFiles)
	return &Result{
		ProductName: doc.Properties.ProductName,
		Version:     doc.Properties.Version,
		Revision:    doc.Properties.Revision,
		ProtoFiles:  protoFiles,
		ExportFiles: exportFiles,
	}, nil
}

func loadDocumentBytes(opts *Options) ([]byte, error) {
	if len(opts.DocumentBytes) > 0 {
		return opts.DocumentBytes, nil
	}
	if opts.DocumentPath == "" {
		return nil, errors.New("either DocumentBytes or DocumentPath is required")
	}
	data, err := os.ReadFile(opts.DocumentPath)
	if err != nil {
		return nil, fmt.Errorf("reading discovery document %q: %w", opts.DocumentPath, err)
	}
	return data, nil
}

func normalizeHeaderText(src string) string {
	lines := strings.Split(src, "\n")
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " \t")
	}
	return strings.Join(lines, "\n") + "\n"
}

func writePlannedFile(ctx context.Context, w plannedWrite) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(w.destPath), 0o755); err != nil {
		return fmt.Errorf("creating directory for %q: %w", w.destPath, err)
	}
	if err := os.WriteFile(w.destPath, []byte(w.content), 0o644); err != nil {
		return fmt.Errorf("writing %q: %w", w.destPath, err)
	}
	return nil
}

func validateOutputPath(outdir, relPath string) error {
	if strings.TrimSpace(outdir) == "" || strings.TrimSpace(relPath) == "" {
		return fmt.Errorf("%w: empty path", errOutputPathEscape)
	}
	if strings.Contains(relPath, "\\") {
		return fmt.Errorf("%w: %q contains backslash", errOutputPathEscape, relPath)
	}
	if filepath.IsAbs(relPath) || strings.HasPrefix(relPath, "/") {
		return fmt.Errorf("%w: %q is absolute", errOutputPathEscape, relPath)
	}
	for seg := range strings.SplitSeq(relPath, "/") {
		if seg == ".." {
			return fmt.Errorf("%w: %q contains parent traversal", errOutputPathEscape, relPath)
		}
	}
	absOut, err := filepath.Abs(outdir)
	if err != nil {
		return fmt.Errorf("resolving output directory %q: %w", outdir, err)
	}
	absDest, err := filepath.Abs(filepath.Join(absOut, filepath.FromSlash(relPath)))
	if err != nil {
		return fmt.Errorf("resolving destination %q: %w", relPath, err)
	}
	rel, err := filepath.Rel(absOut, absDest)
	if err != nil {
		return fmt.Errorf("%w: %q escapes %q: %w", errOutputPathEscape, relPath, outdir, err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return fmt.Errorf("%w: %q escapes %q", errOutputPathEscape, relPath, outdir)
	}
	return validateOutputSymlinks(outdir, absOut, relPath, rel)
}

func validateOutputSymlinks(outdir, absOut, relPath, rel string) error {
	outInfo, err := os.Lstat(absOut)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspecting output directory %q: %w", outdir, err)
	}
	if outInfo.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: output directory %q is a symlink", errOutputPathEscape, outdir)
	}
	if !outInfo.IsDir() {
		return fmt.Errorf("%w: output directory %q is not a directory", errOutputPathEscape, outdir)
	}
	realOut, err := filepath.EvalSymlinks(absOut)
	if err != nil {
		return fmt.Errorf("resolving output directory %q: %w", outdir, err)
	}
	cur := absOut
	for comp := range strings.SplitSeq(filepath.ToSlash(rel), "/") {
		cur = filepath.Join(cur, comp)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspecting output path %q: %w", relPath, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: %q traverses symlink %q", errOutputPathEscape, relPath, cur)
		}
		resolved, err := filepath.EvalSymlinks(cur)
		if err != nil {
			return fmt.Errorf("%w: resolving %q: %w", errOutputPathEscape, relPath, err)
		}
		resolvedRel, err := filepath.Rel(realOut, resolved)
		if err != nil || resolvedRel == ".." || strings.HasPrefix(resolvedRel, ".."+string(filepath.Separator)) || filepath.IsAbs(resolvedRel) {
			return fmt.Errorf("%w: %q resolves outside %q", errOutputPathEscape, relPath, outdir)
		}
	}
	return nil
}
