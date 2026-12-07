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

package librarian_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/googleapis/librarian/internal/config"
	"github.com/googleapis/librarian/internal/librarian"
	"github.com/googleapis/librarian/internal/librarian/cpp"
	"github.com/googleapis/librarian/internal/sources"
	"github.com/googleapis/librarian/internal/yaml"
)

func TestAcceptance_GenerateDiscoveryProtosNamedLibraryOffline(t *testing.T) {
	t.Run("offline generation, field preservation, stale cleanup, non-proto preservation, no phase 2", func(t *testing.T) {
		ws := t.TempDir()
		t.Chdir(ws)
		// Prove zero external binaries/tools (clang-format, protoc, git) are invoked.
		t.Setenv("PATH", "")

		writeFile(t, filepath.Join(ws, "generator/discovery/compute.json"), minimalDiscoveryDoc("compute", "widgets", "Widget"))

		// Pre-existing proto with custom field number 7 to prove ExistingProtoDir snapshotting.
		writeFile(t, filepath.Join(ws, "protos/google/cloud/compute/v1/internal/common_000.proto"), `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message Widget {
  optional string name = 7 [json_name = "name"];
}
`)
		// Obsolete common proto that must be deleted.
		stalePath := filepath.Join(ws, "protos/google/cloud/compute/v1/internal/common_999.proto")
		writeFile(t, stalePath, "// stale proto\n")

		// Hand-maintained non-proto files that must be preserved untouched.
		bazelPath := filepath.Join(ws, "protos/google/cloud/compute/BUILD.bazel")
		cmakePath := filepath.Join(ws, "protos/google/cloud/compute/CMakeLists.txt")
		notesPath := filepath.Join(ws, "protos/google/cloud/compute/v1/internal/notes.txt")
		existingCppPath := filepath.Join(ws, "google/cloud/compute/widgets/v1/existing_phase2.cc")
		writeFile(t, bazelPath, "# hand-maintained BUILD.bazel\n")
		writeFile(t, cmakePath, "# hand-maintained CMakeLists.txt\n")
		writeFile(t, notesPath, "keep me\n")
		writeFile(t, existingCppPath, "// must not be deleted or modified by Phase 1\n")

		// Bogus unreachable sources.googleapis proves LoadSources is never called.
		librarianYAML := `language: cpp
sources:
  googleapis:
    commit: 0000000000000000000000000000000000000000
    sha256: 0000000000000000000000000000000000000000000000000000000000000000
default:
  cpp:
    discovery_proto_path: protos
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: generator/discovery/compute.json
        document_url: file:///workspace/generator/discovery/compute.json
        export_output_path: .
        copyright_year: "2026"
        operation_services:
          - GlobalOperations
      services:
        - service_proto_path: google/cloud/compute/widgets/v1/widgets.proto
          product_path: google/cloud/compute/widgets/v1
          proto_file_source: discovery_document
`
		writeFile(t, filepath.Join(ws, config.LibrarianYAML), librarianYAML)

		if err := librarian.Run(t.Context(), "librarian", "generate", "--discovery-protos", "compute"); err != nil {
			t.Fatalf("librarian generate --discovery-protos compute failed: %v", err)
		}

		// Verify service proto, common proto (with preserved field number 7), and export header exist.
		serviceProto := readFile(t, filepath.Join(ws, "protos/google/cloud/compute/widgets/v1/widgets.proto"))
		for _, want := range []string{
			"// Copyright 2026 Google LLC\n",
			"// file:///workspace/generator/discovery/compute.json\n",
			"service Widgets {",
		} {
			if !strings.Contains(serviceProto, want) {
				t.Errorf("widgets.proto missing %q:\n%s", want, serviceProto)
			}
		}

		commonProto := readFile(t, filepath.Join(ws, "protos/google/cloud/compute/v1/internal/common_000.proto"))
		if !strings.Contains(commonProto, `optional string name = 7 [json_name = "name"];`) {
			t.Errorf("common_000.proto did not preserve existing field number 7:\n%s", commonProto)
		}

		exportHeader := readFile(t, filepath.Join(ws, "google/cloud/compute/widgets/v1/widgets_proto_export.h"))
		for _, want := range []string{
			"// Copyright 2026 Google LLC\n",
			`#include "google/cloud/compute/v1/internal/common_000.pb.h"`,
		} {
			if !strings.Contains(exportHeader, want) {
				t.Errorf("widgets_proto_export.h missing %q:\n%s", want, exportHeader)
			}
		}

		// Verify obsolete common_999.proto was removed.
		if _, err := os.Stat(stalePath); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected stale %s to be deleted, stat err = %v", stalePath, err)
		}

		// Verify non-proto build files and Phase 2 C++ files were preserved untouched.
		if got := readFile(t, bazelPath); got != "# hand-maintained BUILD.bazel\n" {
			t.Errorf("BUILD.bazel modified: %q", got)
		}
		if got := readFile(t, cmakePath); got != "# hand-maintained CMakeLists.txt\n" {
			t.Errorf("CMakeLists.txt modified: %q", got)
		}
		if got := readFile(t, notesPath); got != "keep me\n" {
			t.Errorf("notes.txt modified: %q", got)
		}
		if got := readFile(t, existingCppPath); got != "// must not be deleted or modified by Phase 1\n" {
			t.Errorf("existing Phase 2 C++ file modified: %q", got)
		}
	})

	t.Run("default output_path falls back to protos when both library and default are omitted", func(t *testing.T) {
		ws := t.TempDir()
		t.Chdir(ws)
		t.Setenv("PATH", "")

		writeFile(t, filepath.Join(ws, "docs/compute.json"), minimalDiscoveryDoc("compute", "widgets", "Widget"))
		writeFile(t, filepath.Join(ws, config.LibrarianYAML), `language: cpp
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        copyright_year: "2026"
`)

		if err := librarian.Run(t.Context(), "librarian", "generate", "--discovery-protos", "compute"); err != nil {
			t.Fatalf("generate --discovery-protos failed: %v", err)
		}

		proto := readFile(t, filepath.Join(ws, "protos/google/cloud/compute/widgets/v1/widgets.proto"))
		if !strings.Contains(proto, "// docs/compute.json\n") {
			t.Errorf("expected document_url to default to document_path, got:\n%s", proto)
		}
	})
}

func TestAcceptance_GenerateDiscoveryProtosAllSequentialPreviewDedupAndConflicts(t *testing.T) {
	t.Run("all runs sequentially, respects skip_generate, filters non-discovery libs, deduplicates identical preview", func(t *testing.T) {
		ws := t.TempDir()
		t.Chdir(ws)
		t.Setenv("PATH", "")

		writeFile(t, filepath.Join(ws, "docs/alpha.json"), minimalDiscoveryDoc("alpha", "items", "Item"))
		writeFile(t, filepath.Join(ws, "docs/beta.json"), minimalDiscoveryDoc("beta", "things", "Thing"))

		// alpha has an identical preview override (with "./protos" normalizing to "protos").
		// skipped points to a nonexistent document to prove skip_generate is honored.
		// plain has no discovery_protos and must be ignored by --all.
		writeFile(t, filepath.Join(ws, config.LibrarianYAML), `language: cpp
default:
  cpp:
    discovery_proto_path: protos
libraries:
  - name: alpha
    output: google/cloud/alpha
    cpp:
      discovery_protos:
        document_path: docs/alpha.json
        document_url: file:///workspace/docs/alpha.json
        output_path: protos
        export_output_path: .
        copyright_year: "2026"
        operation_services:
          - GlobalOperations
    preview:
      cpp:
        discovery_protos:
          output_path: ./protos
  - name: beta
    output: google/cloud/beta
    cpp:
      discovery_protos:
        document_path: docs/beta.json
        copyright_year: "2026"
  - name: skipped
    output: google/cloud/skipped
    skip_generate: true
    cpp:
      discovery_protos:
        document_path: docs/does_not_exist.json
        copyright_year: "2026"
  - name: plain
    output: google/cloud/plain
    cpp:
      services:
        - service_proto_path: google/cloud/plain/v1/plain.proto
          product_path: google/cloud/plain/v1
`)

		if err := librarian.Run(t.Context(), "librarian", "generate", "--discovery-protos", "--all"); err != nil {
			t.Fatalf("generate --discovery-protos --all failed: %v", err)
		}

		for _, expected := range []string{
			"protos/google/cloud/alpha/items/v1/items.proto",
			"protos/google/cloud/alpha/v1/internal/common_000.proto",
			"google/cloud/alpha/items/v1/items_proto_export.h",
			"protos/google/cloud/beta/things/v1/things.proto",
			"protos/google/cloud/beta/v1/internal/common_000.proto",
		} {
			if _, err := os.Stat(filepath.Join(ws, expected)); err != nil {
				t.Errorf("expected generated file %s: %v", expected, err)
			}
		}
		if _, err := os.Stat(filepath.Join(ws, "protos/google/cloud/skipped")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("expected skipped library not to write output, stat err = %v", err)
		}
	})

	t.Run("conflicting preview discovery_protos options fail fast", func(t *testing.T) {
		ws := t.TempDir()
		t.Chdir(ws)
		t.Setenv("PATH", "")

		writeFile(t, filepath.Join(ws, "docs/alpha.json"), minimalDiscoveryDoc("alpha", "items", "Item"))
		writeFile(t, filepath.Join(ws, config.LibrarianYAML), `language: cpp
libraries:
  - name: alpha
    output: google/cloud/alpha
    cpp:
      discovery_protos:
        document_path: docs/alpha.json
        document_url: file:///workspace/docs/alpha.json
        output_path: protos
        copyright_year: "2026"
    preview:
      cpp:
        discovery_protos:
          document_url: file:///workspace/docs/alpha-preview.json
`)

		err := librarian.Run(t.Context(), "librarian", "generate", "--discovery-protos", "--all")
		if err == nil {
			t.Fatalf("expected conflict error when preview overrides discovery_protos options for same target, got nil")
		}
		if !strings.Contains(err.Error(), "conflict") {
			t.Errorf("expected conflict error mentioning \"conflict\", got: %v", err)
		}
	})

	t.Run("distinct document_paths emitting same (output_path, productName, version) fail fast", func(t *testing.T) {
		ws := t.TempDir()
		t.Chdir(ws)
		t.Setenv("PATH", "")

		writeFile(t, filepath.Join(ws, "docs/doc_one.json"), minimalDiscoveryDoc("sharedprod", "items", "Item"))
		writeFile(t, filepath.Join(ws, "docs/doc_two.json"), minimalDiscoveryDoc("sharedprod", "things", "Thing"))
		writeFile(t, filepath.Join(ws, config.LibrarianYAML), `language: cpp
libraries:
  - name: first
    output: google/cloud/first
    cpp:
      discovery_protos:
        document_path: docs/doc_one.json
        output_path: protos
        copyright_year: "2026"
  - name: second
    output: google/cloud/second
    cpp:
      discovery_protos:
        document_path: docs/doc_two.json
        output_path: protos
        copyright_year: "2026"
`)

		err := librarian.Run(t.Context(), "librarian", "generate", "--discovery-protos", "--all")
		if err == nil {
			t.Fatalf("expected collision error for distinct documents targeting same (output_path, productName, version), got nil")
		}
		if !strings.Contains(err.Error(), "sharedprod") && !strings.Contains(err.Error(), "conflict") && !strings.Contains(err.Error(), "collid") {
			t.Errorf("expected collision error mentioning shared target/conflict, got: %v", err)
		}
	})

	t.Run("preview override with traversing output_path foo/../protos rejected", func(t *testing.T) {
		ws := t.TempDir()
		t.Chdir(ws)
		t.Setenv("PATH", "")

		writeFile(t, filepath.Join(ws, "docs/alpha.json"), minimalDiscoveryDoc("alpha", "items", "Item"))
		writeFile(t, filepath.Join(ws, config.LibrarianYAML), `language: cpp
libraries:
  - name: alpha
    output: google/cloud/alpha
    cpp:
      discovery_protos:
        document_path: docs/alpha.json
        output_path: protos
        copyright_year: "2026"
    preview:
      cpp:
        discovery_protos:
          output_path: foo/../protos
`)

		err := librarian.Run(t.Context(), "librarian", "generate", "--discovery-protos", "--all")
		if err == nil {
			t.Fatalf("expected error rejecting preview output_path with '..' traversal even when cleaning to base path, got nil")
		}
		if !strings.Contains(err.Error(), "output_path") {
			t.Errorf("expected error mentioning \"output_path\", got: %v", err)
		}
	})
}

func TestAcceptance_DiscoveryProtoOnlyLibraryTidyAndPhase2NoOp(t *testing.T) {
	ws := t.TempDir()
	t.Chdir(ws)
	t.Setenv("PATH", "")

	writeFile(t, filepath.Join(ws, "docs/compute.json"), minimalDiscoveryDoc("compute", "widgets", "Widget"))
	writeFile(t, filepath.Join(ws, config.LibrarianYAML), `language: cpp
sources:
  googleapis:
    dir: .
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        output_path: protos
        copyright_year: "2026"
`)

	// Discovery-proto-only library (zero services) MUST pass librarian tidy cleanly.
	if err := librarian.Run(t.Context(), "librarian", "tidy"); err != nil {
		t.Fatalf("librarian tidy failed on discovery-proto-only library: %v", err)
	}

	// Phase 1 generation succeeds cleanly.
	if err := librarian.Run(t.Context(), "librarian", "generate", "--discovery-protos", "compute"); err != nil {
		t.Fatalf("librarian generate --discovery-protos compute failed: %v", err)
	}

	// Phase 2 Preflight and Generate treat discovery-proto-only library as a clean no-op.
	cfg, err := yaml.Read[config.Config](filepath.Join(ws, config.LibrarianYAML))
	if err != nil {
		t.Fatalf("yaml.Read failed: %v", err)
	}
	if len(cfg.Libraries) != 1 {
		t.Fatalf("expected 1 library after tidy, got %d", len(cfg.Libraries))
	}
	lib := cfg.Libraries[0]
	if err := cpp.Preflight(cfg, lib, &sources.Sources{}); err != nil {
		t.Fatalf("cpp.Preflight returned unexpected error for discovery-proto-only library: %v", err)
	}
	if err := cpp.Generate(t.Context(), cfg, lib, &sources.Sources{}); err != nil {
		t.Fatalf("cpp.Generate returned unexpected error for discovery-proto-only library: %v", err)
	}

	// Control check: a C++ library with neither DiscoveryProtos nor Services still returns ErrNoServices.
	emptyLib := &config.Library{
		Name:   "empty",
		Output: "google/cloud/empty",
		Cpp:    &config.CppLibrary{},
	}
	if err := cpp.Preflight(cfg, emptyLib, &sources.Sources{}); !errors.Is(err, cpp.ErrNoServices) {
		t.Errorf("cpp.Preflight(emptyLib) = %v, want %v", err, cpp.ErrNoServices)
	}
	if err := cpp.Generate(t.Context(), cfg, emptyLib, &sources.Sources{}); !errors.Is(err, cpp.ErrNoServices) {
		t.Errorf("cpp.Generate(emptyLib) = %v, want %v", err, cpp.ErrNoServices)
	}
}

func TestAcceptance_DiscoveryProtosErrorPaths(t *testing.T) {
	tests := []struct {
		name          string
		librarianYAML string
		args          []string
		wantErrSub    string
		setup         func(t *testing.T, ws string)
	}{
		{
			name: "unsupported language rust with named library",
			librarianYAML: `language: rust
libraries:
  - name: compute
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "compute"},
			wantErrSub: "--discovery-protos",
		},
		{
			name: "unsupported language rust with --all",
			librarianYAML: `language: rust
libraries:
  - name: compute
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "--all"},
			wantErrSub: "--discovery-protos",
		},
		{
			name: "named library without discovery_protos",
			librarianYAML: `language: cpp
libraries:
  - name: plain
    output: google/cloud/plain
    cpp:
      services:
        - service_proto_path: google/cloud/plain/v1/plain.proto
          product_path: google/cloud/plain/v1
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "plain"},
			wantErrSub: "discovery_protos",
		},
		{
			name: "named library not found",
			librarianYAML: `language: cpp
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        copyright_year: "2026"
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "nonexistent"},
			wantErrSub: "not found",
		},
		{
			name: "all with zero configured discovery_protos libraries",
			librarianYAML: `language: cpp
libraries:
  - name: plain
    output: google/cloud/plain
    cpp:
      services:
        - service_proto_path: google/cloud/plain/v1/plain.proto
          product_path: google/cloud/plain/v1
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "--all"},
			wantErrSub: "discovery_protos",
		},
		{
			name: "both --all and named library",
			librarianYAML: `language: cpp
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        copyright_year: "2026"
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "--all", "compute"},
			wantErrSub: "--all",
		},
		{
			name: "neither --all nor named library",
			librarianYAML: `language: cpp
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        copyright_year: "2026"
`,
			args:       []string{"librarian", "generate", "--discovery-protos"},
			wantErrSub: "--all",
		},
		{
			name: "escaping document_path in generate",
			librarianYAML: `language: cpp
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: ../outside.json
        copyright_year: "2026"
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "compute"},
			wantErrSub: "document_path",
		},
		{
			name: "escaping document_path rejected by tidy",
			librarianYAML: `language: cpp
sources:
  googleapis:
    dir: .
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: ../outside.json
        copyright_year: "2026"
`,
			args:       []string{"librarian", "tidy"},
			wantErrSub: "document_path",
		},
		{
			name: "absolute document_path rejected by tidy",
			librarianYAML: `language: cpp
sources:
  googleapis:
    dir: .
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: /etc/passwd
        copyright_year: "2026"
`,
			args:       []string{"librarian", "tidy"},
			wantErrSub: "document_path",
		},
		{
			name: "escaping output_path rejected by generate",
			librarianYAML: `language: cpp
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        output_path: ../escape
        copyright_year: "2026"
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "compute"},
			wantErrSub: "output_path",
			setup: func(t *testing.T, ws string) {
				writeFile(t, filepath.Join(ws, "docs/compute.json"), minimalDiscoveryDoc("compute", "widgets", "Widget"))
			},
		},
		{
			name: "escaping export_output_path rejected by tidy",
			librarianYAML: `language: cpp
sources:
  googleapis:
    dir: .
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        export_output_path: ../escape
        copyright_year: "2026"
`,
			args:       []string{"librarian", "tidy"},
			wantErrSub: "export_output_path",
		},
		{
			name: "whitespace operation_services entry rejected by tidy",
			librarianYAML: `language: cpp
sources:
  googleapis:
    dir: .
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        copyright_year: "2026"
        operation_services:
          - GlobalOperations
          - "   "
`,
			args:       []string{"librarian", "tidy"},
			wantErrSub: "operation_services",
		},
		{
			name: "missing document_path on non-empty discovery_protos rejected by tidy",
			librarianYAML: `language: cpp
sources:
  googleapis:
    dir: .
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        output_path: protos
`,
			args:       []string{"librarian", "tidy"},
			wantErrSub: "document_path",
		},
		{
			name: "symlink output_path escaping workspace rejected by generate",
			librarianYAML: `language: cpp
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      discovery_protos:
        document_path: docs/compute.json
        output_path: linked_protos
        copyright_year: "2026"
`,
			args:       []string{"librarian", "generate", "--discovery-protos", "compute"},
			wantErrSub: "output_path",
			setup: func(t *testing.T, ws string) {
				outside := t.TempDir()
				writeFile(t, filepath.Join(ws, "docs/compute.json"), minimalDiscoveryDoc("compute", "widgets", "Widget"))
				if err := os.Symlink(outside, filepath.Join(ws, "linked_protos")); err != nil {
					t.Fatalf("Symlink() failed: %v", err)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			t.Chdir(ws)
			t.Setenv("PATH", "")

			if tc.setup != nil {
				tc.setup(t, ws)
			}
			writeFile(t, filepath.Join(ws, config.LibrarianYAML), tc.librarianYAML)

			err := librarian.Run(t.Context(), tc.args...)
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			if tc.wantErrSub == "" {
				t.Fatalf("test case %q must specify non-empty wantErrSub (got error: %v)", tc.name, err)
			}
			if !strings.Contains(err.Error(), tc.wantErrSub) {
				t.Errorf("error %q does not contain %q", err.Error(), tc.wantErrSub)
			}
		})
	}
}

func TestAcceptance_TidyRoundTripDiscoveryProtosOrderAndClearEmpty(t *testing.T) {
	t.Run("preserves discovery_protos YAML field order and is idempotent", func(t *testing.T) {
		ws := t.TempDir()
		t.Chdir(ws)
		t.Setenv("PATH", "")

		// Deliberately place discovery_protos after services in input YAML to verify
		// canonical field serialization order after tidy.
		inputYAML := `language: cpp
sources:
  googleapis:
    dir: .
default:
  cpp:
    discovery_proto_path: protos
libraries:
  - name: compute
    output: google/cloud/compute
    cpp:
      omit_doc_dir: true
      omit_mocks_install_directory: true
      acronyms:
        - BigQuery
      services:
        - service_proto_path: google/cloud/compute/widgets/v1/widgets.proto
          product_path: google/cloud/compute/widgets/v1
          copyright_year: "2026"
          retryable_status_codes:
            - kUnavailable
          proto_file_source: discovery_document
      http_operation_services:
        - service: GlobalOperations
          include_header: google/cloud/compute/global_operations/v1/global_operations.pb.h
          get_operation_request_type: google::cloud::cpp::compute::global_operations::v1::GetOperationRequest
          cancel_operation_request_type: google::cloud::cpp::compute::global_operations::v1::DeleteOperationRequest
          operation_path_template: /compute/v1/projects/{project}/global/operations/{operation}
      discovery_protos:
        document_path: generator/discovery/compute_public_google_rest_v1.json
        document_url: file:///workspace/generator/discovery/compute_public_google_rest_v1.json
        output_path: protos
        export_output_path: .
        copyright_year: "2026"
        operation_services:
          - GlobalOperations
          - RegionOperations
          - ZoneOperations
`
		yamlPath := filepath.Join(ws, config.LibrarianYAML)
		writeFile(t, yamlPath, inputYAML)

		if err := librarian.Run(t.Context(), "librarian", "tidy"); err != nil {
			t.Fatalf("first librarian tidy failed: %v", err)
		}
		firstPass := readFile(t, yamlPath)

		// Re-running tidy MUST be idempotent (zero diff).
		if err := librarian.Run(t.Context(), "librarian", "tidy"); err != nil {
			t.Fatalf("second librarian tidy failed: %v", err)
		}
		secondPass := readFile(t, yamlPath)
		if diff := cmp.Diff(firstPass, secondPass); diff != "" {
			t.Fatalf("librarian tidy is not idempotent (-first +second):\n%s", diff)
		}

		// Verify exact YAML key order inside compute.cpp:
		// omit_mocks_install_directory < acronyms < discovery_protos < http_operation_services < services.
		idxOmitMocks := strings.Index(firstPass, "\n      omit_mocks_install_directory: true")
		idxAcronyms := strings.Index(firstPass, "\n      acronyms:")
		idxDiscovery := strings.Index(firstPass, "\n      discovery_protos:")
		idxHTTPOps := strings.Index(firstPass, "\n      http_operation_services:")
		idxServices := strings.Index(firstPass, "\n      services:")
		if idxOmitMocks < 0 || idxOmitMocks >= idxAcronyms || idxAcronyms >= idxDiscovery || idxDiscovery >= idxHTTPOps || idxHTTPOps >= idxServices {
			t.Fatalf("unexpected YAML key ordering in tidied librarian.yaml (omit=%d acronyms=%d discovery=%d httpOps=%d services=%d):\n%s",
				idxOmitMocks, idxAcronyms, idxDiscovery, idxHTTPOps, idxServices, firstPass)
		}

		cfg, err := yaml.Read[config.Config](yamlPath)
		if err != nil {
			t.Fatalf("yaml.Read failed: %v", err)
		}
		wantDP := &config.CppDiscoveryProtos{
			DocumentPath:      "generator/discovery/compute_public_google_rest_v1.json",
			DocumentURL:       "file:///workspace/generator/discovery/compute_public_google_rest_v1.json",
			OutputPath:        "protos",
			ExportOutputPath:  ".",
			CopyrightYear:     "2026",
			OperationServices: []string{"GlobalOperations", "RegionOperations", "ZoneOperations"},
		}
		if diff := cmp.Diff(wantDP, cfg.Libraries[0].Cpp.DiscoveryProtos); diff != "" {
			t.Errorf("compute.cpp.discovery_protos mismatch after tidy (-want +got):\n%s", diff)
		}
	})

	t.Run("librarian tidy clears empty discovery_protos: {}", func(t *testing.T) {
		ws := t.TempDir()
		t.Chdir(ws)
		t.Setenv("PATH", "")

		yamlPath := filepath.Join(ws, config.LibrarianYAML)
		writeFile(t, yamlPath, `language: cpp
sources:
  googleapis:
    dir: .
libraries:
  - name: empty_dp
    output: google/cloud/empty_dp
    cpp:
      discovery_protos: {}
      services:
        - service_proto_path: google/cloud/empty_dp/v1/empty_dp.proto
          product_path: google/cloud/empty_dp/v1
          copyright_year: "2026"
          retryable_status_codes:
            - kUnavailable
`)

		if err := librarian.Run(t.Context(), "librarian", "tidy"); err != nil {
			t.Fatalf("librarian tidy failed on empty discovery_protos: {}: %v", err)
		}

		tidied := readFile(t, yamlPath)
		if strings.Contains(tidied, "discovery_protos") {
			t.Errorf("expected empty discovery_protos: {} to be cleared from librarian.yaml:\n%s", tidied)
		}
		cfg, err := yaml.Read[config.Config](yamlPath)
		if err != nil {
			t.Fatalf("yaml.Read failed: %v", err)
		}
		if cfg.Libraries[0].Cpp.DiscoveryProtos != nil {
			t.Errorf("expected empty_dp.cpp.discovery_protos to be nil, got %+v", cfg.Libraries[0].Cpp.DiscoveryProtos)
		}
	})
}

func minimalDiscoveryDoc(productName, resourceName, schemaName string) string {
	return fmt.Sprintf(`{
		"name": %q,
		"version": "v1",
		"revision": "20261106",
		"basePath": "/%s/v1/",
		"rootUrl": "https://%s.googleapis.com/",
		"schemas": {
			%q: {
				"id": %q,
				"type": "object",
				"description": "A sample resource.",
				"properties": {
					"name": {"type": "string", "description": "Resource name."}
				}
			}
		},
		"resources": {
			%q: {
				"methods": {
					"get": {
						"apiVersion": "2026-11-01",
						"description": "Gets a resource.",
						"httpMethod": "GET",
						"path": "projects/{project}/%s/{id}",
						"parameterOrder": ["project", "id"],
						"parameters": {
							"id": {"type": "string", "required": true},
							"project": {"type": "string", "required": true}
						},
						"response": {"$ref": %q},
						"scopes": ["https://www.googleapis.com/auth/cloud-platform"]
					}
				}
			}
		}
	}`, productName, productName, productName, schemaName, schemaName, resourceName, resourceName, schemaName)
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) failed: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) failed: %v", path, err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile(%q) failed: %v", path, err)
	}
	return string(b)
}
