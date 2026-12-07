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

package cpp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/googleapis/librarian/internal/config"
	"github.com/googleapis/librarian/internal/sidekick/discoveryproto"
)

const defaultDiscoveryProtoOutputPath = "protos"

var (
	// ErrMissingDiscoveryProtos indicates that library.Cpp.DiscoveryProtos is nil.
	ErrMissingDiscoveryProtos = errors.New("cpp library is missing discovery_protos configuration")
	// ErrMissingDiscoveryDocumentPath indicates that discovery_protos.document_path is empty.
	ErrMissingDiscoveryDocumentPath = errors.New("cpp discovery_protos requires a non-empty document_path")
	// ErrDiscoveryProtoConflict indicates that multiple discovery_protos targets collide.
	ErrDiscoveryProtoConflict = errors.New("conflicting cpp discovery_protos targets")
)

type resolvedDiscoveryProto struct {
	libraryName       string
	documentPath      string
	documentURL       string
	outputPath        string
	exportOutputPath  string
	copyrightYear     string
	operationServices []string
}

func (r resolvedDiscoveryProto) sameOptions(other resolvedDiscoveryProto) bool {
	return r.documentURL == other.documentURL &&
		r.copyrightYear == other.copyrightYear &&
		slices.Equal(r.operationServices, other.operationServices)
}

type discoveryProductKey struct {
	root        string
	productName string
	version     string
}

type discoveryDocIdentity struct {
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ValidateDiscoveryProtoConfigs validates discovery_protos configuration,
// relative path syntax, and workspace/symlink containment for every library in
// libraries without reading Discovery documents or mutating files.
func ValidateDiscoveryProtoConfigs(ctx context.Context, cfg *config.Config, libraries []*config.Library) error {
	for _, library := range libraries {
		if err := ctx.Err(); err != nil {
			return err
		}
		if _, err := resolveDiscoveryProtoConfig(cfg, library); err != nil {
			return err
		}
	}
	return nil
}

// PreflightDiscoveryProtos validates discovery_protos configuration across
// libraries and checks that distinct Discovery documents do not collide on the
// same (output_path, product, version) or (export_output_path, product, version)
// target before any files are written or deleted.
func PreflightDiscoveryProtos(ctx context.Context, cfg *config.Config, libraries []*config.Library) error {
	resolved := make([]resolvedDiscoveryProto, 0, len(libraries))
	for _, library := range libraries {
		if err := ctx.Err(); err != nil {
			return err
		}
		item, err := resolveDiscoveryProtoConfig(cfg, library)
		if err != nil {
			return err
		}
		resolved = append(resolved, item)
	}
	if len(resolved) <= 1 {
		return nil
	}

	seenOutput := make(map[discoveryProductKey]resolvedDiscoveryProto, len(resolved))
	seenExport := make(map[discoveryProductKey]resolvedDiscoveryProto, len(resolved))
	for _, item := range resolved {
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := os.ReadFile(filepath.FromSlash(item.documentPath))
		if err != nil {
			return fmt.Errorf("library %q: reading discovery document %q: %w", item.libraryName, item.documentPath, err)
		}
		var id discoveryDocIdentity
		if err := json.Unmarshal(data, &id); err != nil {
			return fmt.Errorf("library %q: parsing discovery document %q: %w", item.libraryName, item.documentPath, err)
		}
		if id.Name == "" || id.Version == "" {
			continue
		}
		outKey := discoveryProductKey{
			root:        item.outputPath,
			productName: id.Name,
			version:     id.Version,
		}
		if prev, exists := seenOutput[outKey]; exists && (prev.documentPath != item.documentPath || !prev.sameOptions(item)) {
			return fmt.Errorf("%w: libraries %q (%q) and %q (%q) both write %s/%s into output_path %q",
				ErrDiscoveryProtoConflict, prev.libraryName, prev.documentPath, item.libraryName, item.documentPath,
				id.Name, id.Version, item.outputPath)
		}
		seenOutput[outKey] = item

		if item.exportOutputPath != "" {
			expKey := discoveryProductKey{
				root:        item.exportOutputPath,
				productName: id.Name,
				version:     id.Version,
			}
			if prev, exists := seenExport[expKey]; exists && (prev.documentPath != item.documentPath || !prev.sameOptions(item)) {
				return fmt.Errorf("%w: libraries %q (%q) and %q (%q) both write %s/%s export headers into export_output_path %q",
					ErrDiscoveryProtoConflict, prev.libraryName, prev.documentPath, item.libraryName, item.documentPath,
					id.Name, id.Version, item.exportOutputPath)
			}
			seenExport[expKey] = item
		}
	}
	return nil
}

// GenerateDiscoveryProtos synthesizes .proto files (and optional C++ IWYU
// *_proto_export.h headers) in pure Go from the Discovery document configured
// on library and removes obsolete common_*.proto files from the product's
// internal proto directory.
func GenerateDiscoveryProtos(ctx context.Context, cfg *config.Config, library *config.Library) (*discoveryproto.Result, error) {
	resolved, err := resolveDiscoveryProtoConfig(cfg, library)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	outputDir := filepath.FromSlash(resolved.outputPath)
	exportDir := ""
	if resolved.exportOutputPath != "" {
		exportDir = filepath.FromSlash(resolved.exportOutputPath)
	}

	res, err := discoveryproto.Generate(ctx, &discoveryproto.Options{
		DocumentPath:      filepath.FromSlash(resolved.documentPath),
		DocumentURL:       resolved.documentURL,
		OutputDir:         outputDir,
		ExistingProtoDir:  outputDir,
		ExportOutputDir:   exportDir,
		OperationServices: slices.Clone(resolved.operationServices),
		CopyrightYear:     resolved.copyrightYear,
	})
	if err != nil {
		return nil, err
	}
	if err := cleanupObsoleteCommonProtos(ctx, resolved.outputPath, res); err != nil {
		return nil, err
	}
	return res, nil
}

func resolveDiscoveryProtoConfig(cfg *config.Config, library *config.Library) (resolvedDiscoveryProto, error) {
	if library == nil {
		return resolvedDiscoveryProto{}, ErrMissingLibrary
	}
	if library.Cpp == nil {
		return resolvedDiscoveryProto{}, fmt.Errorf("%w: library %q", ErrMissingCppConfig, library.Name)
	}
	dp := library.Cpp.DiscoveryProtos
	if dp == nil {
		return resolvedDiscoveryProto{}, fmt.Errorf("%w: library %q", ErrMissingDiscoveryProtos, library.Name)
	}
	if strings.TrimSpace(dp.DocumentPath) == "" {
		return resolvedDiscoveryProto{}, fmt.Errorf("%w: library %q", ErrMissingDiscoveryDocumentPath, library.Name)
	}
	cleanDocPath, err := validateRelativePath(dp.DocumentPath)
	if err != nil {
		return resolvedDiscoveryProto{}, fmt.Errorf("library %q discovery_protos document_path: %w", library.Name, err)
	}
	if err := validatePathWithinRoot(".", cleanDocPath); err != nil {
		return resolvedDiscoveryProto{}, fmt.Errorf("library %q discovery_protos document_path: %w", library.Name, err)
	}

	outputPath := dp.OutputPath
	if outputPath == "" && cfg != nil && cfg.Default != nil && cfg.Default.Cpp != nil {
		outputPath = cfg.Default.Cpp.DiscoveryProtoPath
	}
	if outputPath == "" {
		outputPath = defaultDiscoveryProtoOutputPath
	}
	cleanOutputPath, err := validateRelativePath(outputPath)
	if err != nil {
		return resolvedDiscoveryProto{}, fmt.Errorf("library %q discovery_protos output_path: %w", library.Name, err)
	}
	if err := validatePathWithinRoot(".", cleanOutputPath); err != nil {
		return resolvedDiscoveryProto{}, fmt.Errorf("library %q discovery_protos output_path: %w", library.Name, err)
	}

	cleanExportPath := ""
	if dp.ExportOutputPath != "" {
		cleanExportPath, err = validateRelativeDirOrDot(dp.ExportOutputPath)
		if err != nil {
			return resolvedDiscoveryProto{}, fmt.Errorf("library %q discovery_protos export_output_path: %w", library.Name, err)
		}
		if cleanExportPath != "." {
			if err := validatePathWithinRoot(".", cleanExportPath); err != nil {
				return resolvedDiscoveryProto{}, fmt.Errorf("library %q discovery_protos export_output_path: %w", library.Name, err)
			}
		}
	}

	for i, svc := range dp.OperationServices {
		if strings.TrimSpace(svc) == "" {
			return resolvedDiscoveryProto{}, fmt.Errorf("library %q discovery_protos: operation_services[%d] must not be empty", library.Name, i)
		}
	}

	documentURL := dp.DocumentURL
	if documentURL == "" {
		documentURL = cleanDocPath
	}

	return resolvedDiscoveryProto{
		libraryName:       library.Name,
		documentPath:      cleanDocPath,
		documentURL:       documentURL,
		outputPath:        cleanOutputPath,
		exportOutputPath:  cleanExportPath,
		copyrightYear:     dp.CopyrightYear,
		operationServices: dp.OperationServices,
	}, nil
}

func cleanupObsoleteCommonProtos(ctx context.Context, outputPath string, res *discoveryproto.Result) error {
	if res == nil || res.ProductName == "" || res.Version == "" {
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateSinglePathSegment(res.ProductName); err != nil {
		return fmt.Errorf("validating product name for internal common proto directory: %w", err)
	}
	if err := validateSinglePathSegment(res.Version); err != nil {
		return fmt.Errorf("validating version for internal common proto directory: %w", err)
	}

	internalRelDir, err := validateRelativePath(path.Join("google/cloud", res.ProductName, res.Version, "internal"))
	if err != nil {
		return fmt.Errorf("validating internal common proto directory: %w", err)
	}
	outputRoot := filepath.FromSlash(outputPath)
	if err := validatePathWithinRoot(outputRoot, internalRelDir); err != nil {
		return fmt.Errorf("validating internal common proto directory: %w", err)
	}

	internalDir := filepath.Join(outputRoot, filepath.FromSlash(internalRelDir))
	entries, err := os.ReadDir(internalDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading internal common proto directory %q: %w", internalDir, err)
	}

	emitted := make(map[string]bool, len(res.ProtoFiles))
	for _, p := range res.ProtoFiles {
		emitted[filepath.Clean(p)] = true
	}

	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		if !isCommonProtoFileName(name) {
			continue
		}
		if !entry.Type().IsRegular() {
			continue
		}
		fullPath := filepath.Clean(filepath.Join(internalDir, name))
		if emitted[fullPath] {
			continue
		}
		info, err := os.Lstat(fullPath)
		if err != nil {
			return fmt.Errorf("inspecting obsolete common proto %q: %w", fullPath, err)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			continue
		}
		relEntry := path.Join(internalRelDir, name)
		if err := validatePathWithinRoot(outputRoot, relEntry); err != nil {
			return err
		}
		if err := os.Remove(fullPath); err != nil {
			return fmt.Errorf("removing obsolete common proto %q: %w", fullPath, err)
		}
	}
	return nil
}

func validateSinglePathSegment(seg string) error {
	trimmed := strings.TrimSpace(seg)
	if trimmed == "" || trimmed != seg || trimmed == "." || trimmed == ".." || strings.ContainsAny(trimmed, "/\\") {
		return fmt.Errorf("%w: invalid path segment %q", ErrInvalidProductPath, seg)
	}
	return nil
}

func isCommonProtoFileName(name string) bool {
	return strings.HasPrefix(name, "common_") && strings.HasSuffix(name, ".proto")
}

func isEmptyDiscoveryProtos(dp *config.CppDiscoveryProtos) bool {
	return dp == nil || (dp.DocumentPath == "" &&
		dp.DocumentURL == "" &&
		dp.OutputPath == "" &&
		dp.ExportOutputPath == "" &&
		dp.CopyrightYear == "" &&
		len(dp.OperationServices) == 0)
}
