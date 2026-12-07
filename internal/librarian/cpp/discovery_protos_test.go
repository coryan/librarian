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
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/googleapis/librarian/internal/config"
	"github.com/googleapis/librarian/internal/sidekick/discoveryproto"
)

const testDiscoveryJSON = `{
	"name": "sample",
	"version": "v1",
	"revision": "20261106",
	"basePath": "/sample/v1/",
	"rootUrl": "https://sample.googleapis.com/",
	"schemas": {
		"Item": {
			"id": "Item",
			"type": "object",
			"properties": {
				"id": {"type": "string"},
				"name": {"type": "string"}
			}
		},
		"Operation": {
			"id": "Operation",
			"type": "object",
			"properties": {
				"id": {"type": "string"}
			}
		}
	},
	"resources": {
		"globalOperations": {
			"methods": {
				"get": {
					"httpMethod": "GET",
					"path": "projects/{project}/global/operations/{operation}",
					"parameters": {
						"project": {"type": "string", "required": true},
						"operation": {"type": "string", "required": true}
					},
					"parameterOrder": ["project", "operation"],
					"response": {"$ref": "Operation"},
					"scopes": ["https://www.googleapis.com/auth/cloud-platform"]
				}
			}
		},
		"items": {
			"methods": {
				"get": {
					"httpMethod": "GET",
					"path": "projects/{project}/items/{item}",
					"parameters": {
						"project": {"type": "string", "required": true},
						"item": {"type": "string", "required": true}
					},
					"parameterOrder": ["project", "item"],
					"response": {"$ref": "Item"},
					"scopes": ["https://www.googleapis.com/auth/cloud-platform"]
				},
				"delete": {
					"httpMethod": "DELETE",
					"path": "projects/{project}/items/{item}",
					"parameters": {
						"project": {"type": "string", "required": true},
						"item": {"type": "string", "required": true}
					},
					"parameterOrder": ["project", "item"],
					"response": {"$ref": "Operation"},
					"scopes": ["https://www.googleapis.com/auth/cloud-platform"]
				}
			}
		}
	}
}`

func TestGenerateDiscoveryProtos(t *testing.T) {
	t.Run("generates protos and export headers with empty PATH", func(t *testing.T) {
		workspace := t.TempDir()
		t.Chdir(workspace)
		t.Setenv("PATH", "")

		docRel := "generator/discovery/sample_v1.json"
		writeTestFile(t, docRel, testDiscoveryJSON)

		lib := &config.Library{
			Name: "sample",
			Cpp: &config.CppLibrary{
				DiscoveryProtos: &config.CppDiscoveryProtos{
					DocumentPath:      docRel,
					DocumentURL:       "file:///workspace/" + docRel,
					OutputPath:        "protos",
					ExportOutputPath:  ".",
					CopyrightYear:     "2026",
					OperationServices: []string{"GlobalOperations"},
				},
			},
		}

		res, err := GenerateDiscoveryProtos(t.Context(), &config.Config{}, lib)
		if err != nil {
			t.Fatalf("GenerateDiscoveryProtos() error = %v", err)
		}
		if res.ProductName != "sample" || res.Version != "v1" || res.Revision != "20261106" {
			t.Errorf("unexpected result metadata: %+v", res)
		}
		wantProtos := []string{
			filepath.FromSlash("protos/google/cloud/sample/global_operations/v1/global_operations.proto"),
			filepath.FromSlash("protos/google/cloud/sample/items/v1/items.proto"),
			filepath.FromSlash("protos/google/cloud/sample/v1/internal/common_000.proto"),
			filepath.FromSlash("protos/google/cloud/sample/v1/internal/common_001.proto"),
		}
		if diff := cmp.Diff(wantProtos, res.ProtoFiles); diff != "" {
			t.Errorf("ProtoFiles mismatch (-want +got):\n%s", diff)
		}
		wantExports := []string{
			filepath.FromSlash("google/cloud/sample/global_operations/v1/global_operations_proto_export.h"),
			filepath.FromSlash("google/cloud/sample/items/v1/items_proto_export.h"),
		}
		if diff := cmp.Diff(wantExports, res.ExportFiles); diff != "" {
			t.Errorf("ExportFiles mismatch (-want +got):\n%s", diff)
		}

		itemsProto, err := os.ReadFile(filepath.FromSlash("protos/google/cloud/sample/items/v1/items.proto"))
		if err != nil {
			t.Fatal(err)
		}
		for _, wantSub := range []string{
			"// Copyright 2026 Google LLC",
			"// file:///workspace/" + docRel,
			`option (google.cloud.operation_service) = "GlobalOperations";`,
		} {
			if !strings.Contains(string(itemsProto), wantSub) {
				t.Errorf("items.proto missing %q:\n%s", wantSub, string(itemsProto))
			}
		}

		opsProto, err := os.ReadFile(filepath.FromSlash("protos/google/cloud/sample/global_operations/v1/global_operations.proto"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(opsProto), "google.cloud.operation_service") {
			t.Errorf("global_operations.proto unexpectedly contains operation_service annotation:\n%s", string(opsProto))
		}
	})

	t.Run("output_path and document_url fallbacks", func(t *testing.T) {
		for _, test := range []struct {
			name             string
			defaultProtoPath string
			wantDir          string
		}{
			{
				name:             "falls back to Default.Cpp.DiscoveryProtoPath",
				defaultProtoPath: "custom_protos",
				wantDir:          "custom_protos",
			},
			{
				name:             "falls back to protos when default unset",
				defaultProtoPath: "",
				wantDir:          "protos",
			},
		} {
			t.Run(test.name, func(t *testing.T) {
				workspace := t.TempDir()
				t.Chdir(workspace)
				t.Setenv("PATH", "")

				docRel := "discovery/sample.json"
				writeTestFile(t, docRel, testDiscoveryJSON)

				var cfg *config.Config
				if test.defaultProtoPath != "" {
					cfg = &config.Config{
						Default: &config.Default{
							Cpp: &config.CppDefault{
								DiscoveryProtoPath: test.defaultProtoPath,
							},
						},
					}
				}
				lib := &config.Library{
					Name: "sample",
					Cpp: &config.CppLibrary{
						DiscoveryProtos: &config.CppDiscoveryProtos{
							DocumentPath:  docRel,
							CopyrightYear: "2026",
						},
					},
				}

				res, err := GenerateDiscoveryProtos(t.Context(), cfg, lib)
				if err != nil {
					t.Fatalf("GenerateDiscoveryProtos() error = %v", err)
				}
				if len(res.ExportFiles) != 0 {
					t.Errorf("got %d export files, want 0 when export_output_path omitted", len(res.ExportFiles))
				}
				itemsPath := filepath.Join(test.wantDir, "google/cloud/sample/items/v1/items.proto")
				data, err := os.ReadFile(itemsPath)
				if err != nil {
					t.Fatalf("expected %q to exist: %v", itemsPath, err)
				}
				if !strings.Contains(string(data), "// "+docRel) {
					t.Errorf("expected document_url fallback %q in:\n%s", "// "+docRel, string(data))
				}
			})
		}
	})

	t.Run("preserves existing field numbers and cleans only obsolete regular common_*.proto", func(t *testing.T) {
		workspace := t.TempDir()
		outside := t.TempDir()
		t.Chdir(workspace)
		t.Setenv("PATH", "")

		docRel := "generator/discovery/sample_v1.json"
		writeTestFile(t, docRel, testDiscoveryJSON)

		// Seed existing common_000.proto with non-sequential field numbers to
		// verify ExistingProtoDir == OutputDir snapshots before overwriting.
		internalDir := filepath.FromSlash("protos/google/cloud/sample/v1/internal")
		writeTestFile(t, filepath.Join(internalDir, "common_000.proto"), `syntax = "proto3";
package google.cloud.cpp.sample.v1;

message Item {
  optional string id = 10;
  optional string name = 20;
  optional string removed_field = 30;
}
`)
		// Seed obsolete common proto, preserved non-common files, a symlink, and a directory.
		obsoleteFile := filepath.Join(internalDir, "common_999.proto")
		writeTestFile(t, obsoleteFile, "// obsolete\n")

		preservedFiles := []string{
			filepath.FromSlash("protos/google/cloud/sample/BUILD.bazel"),
			filepath.FromSlash("protos/google/cloud/sample/CMakeLists.txt"),
			filepath.FromSlash("protos/google/cloud/sample/config.cmake.in"),
			filepath.Join(internalDir, "handwritten.proto"),
			filepath.Join(internalDir, "BUILD.bazel"),
		}
		for _, f := range preservedFiles {
			writeTestFile(t, f, "# keep\n")
		}
		outsideTarget := filepath.Join(outside, "victim.proto")
		writeTestFile(t, outsideTarget, "// outside\n")
		symlinkCommon := filepath.Join(internalDir, "common_888.proto")
		if err := os.Symlink(outsideTarget, symlinkCommon); err != nil {
			t.Fatal(err)
		}
		dirCommon := filepath.Join(internalDir, "common_777.proto")
		if err := os.MkdirAll(dirCommon, 0o755); err != nil {
			t.Fatal(err)
		}

		lib := &config.Library{
			Name: "sample",
			Cpp: &config.CppLibrary{
				DiscoveryProtos: &config.CppDiscoveryProtos{
					DocumentPath:  docRel,
					OutputPath:    "protos",
					CopyrightYear: "2026",
				},
			},
		}

		if _, err := GenerateDiscoveryProtos(t.Context(), &config.Config{}, lib); err != nil {
			t.Fatalf("GenerateDiscoveryProtos() error = %v", err)
		}

		if _, err := os.Stat(obsoleteFile); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("expected obsolete %q to be removed, stat err = %v", obsoleteFile, err)
		}
		for _, f := range preservedFiles {
			if _, err := os.Stat(f); err != nil {
				t.Errorf("expected preserved file %q to remain: %v", f, err)
			}
		}
		if _, err := os.Lstat(symlinkCommon); err != nil {
			t.Errorf("expected symlink %q not to be removed: %v", symlinkCommon, err)
		}
		if _, err := os.Stat(outsideTarget); err != nil {
			t.Errorf("expected symlink target %q to remain untouched: %v", outsideTarget, err)
		}
		if info, err := os.Stat(dirCommon); err != nil || !info.IsDir() {
			t.Errorf("expected directory %q to remain untouched (err=%v)", dirCommon, err)
		}

		common0, err := os.ReadFile(filepath.Join(internalDir, "common_000.proto"))
		if err != nil {
			t.Fatal(err)
		}
		for _, wantSub := range []string{
			"reserved 30;",
			`optional string id = 10 [json_name = "id"];`,
			`optional string name = 20 [json_name = "name"];`,
		} {
			if !strings.Contains(string(common0), wantSub) {
				t.Errorf("common_000.proto did not preserve field numbering/reserved (%q):\n%s", wantSub, string(common0))
			}
		}
	})
}

func TestGenerateDiscoveryProtos_Error(t *testing.T) {
	workspace := t.TempDir()
	outside := t.TempDir()
	t.Chdir(workspace)

	writeTestFile(t, "generator/discovery/sample.json", testDiscoveryJSON)
	outsideDoc := filepath.Join(outside, "evil.json")
	writeTestFile(t, outsideDoc, testDiscoveryJSON)
	if err := os.Symlink(outsideDoc, filepath.Join(workspace, "linked_doc.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "linked_protos")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(workspace, "linked_exports")); err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		name    string
		lib     *config.Library
		wantErr error
		wantSub string
	}{
		{
			name:    "nil library",
			lib:     nil,
			wantErr: ErrMissingLibrary,
		},
		{
			name:    "nil cpp config",
			lib:     &config.Library{Name: "compute"},
			wantErr: ErrMissingCppConfig,
		},
		{
			name:    "nil discovery_protos",
			lib:     &config.Library{Name: "compute", Cpp: &config.CppLibrary{}},
			wantErr: ErrMissingDiscoveryProtos,
		},
		{
			name: "empty document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{},
				},
			},
			wantErr: ErrMissingDiscoveryDocumentPath,
		},
		{
			name: "traversal document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "../outside.json",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
		},
		{
			name: "symlink document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "linked_doc.json",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
		},
		{
			name: "traversal output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "generator/discovery/sample.json",
						OutputPath:   "../protos",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
		},
		{
			name: "symlink output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "generator/discovery/sample.json",
						OutputPath:   "linked_protos",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
		},
		{
			name: "traversal export_output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath:     "generator/discovery/sample.json",
						ExportOutputPath: "../exports",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
		},
		{
			name: "symlink export_output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath:     "generator/discovery/sample.json",
						ExportOutputPath: "linked_exports",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
		},
		{
			name: "empty operation_services entry",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath:      "generator/discovery/sample.json",
						OperationServices: []string{"GlobalOperations", ""},
					},
				},
			},
			wantSub: "operation_services[1]",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, gotErr := GenerateDiscoveryProtos(t.Context(), &config.Config{}, test.lib)
			if gotErr == nil {
				t.Fatal("GenerateDiscoveryProtos() = nil, want error")
			}
			if test.wantErr != nil && !errors.Is(gotErr, test.wantErr) {
				t.Errorf("GenerateDiscoveryProtos() error = %v, wantErr %v", gotErr, test.wantErr)
			}
			if test.wantSub != "" && !strings.Contains(gotErr.Error(), test.wantSub) {
				t.Errorf("GenerateDiscoveryProtos() error = %q, want substring %q", gotErr.Error(), test.wantSub)
			}
		})
	}

	t.Run("canceled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		lib := &config.Library{
			Name: "sample",
			Cpp: &config.CppLibrary{
				DiscoveryProtos: &config.CppDiscoveryProtos{
					DocumentPath:  "generator/discovery/sample.json",
					CopyrightYear: "2026",
				},
			},
		}
		_, err := GenerateDiscoveryProtos(ctx, &config.Config{}, lib)
		if !errors.Is(err, context.Canceled) {
			t.Errorf("GenerateDiscoveryProtos() error = %v, want %v", err, context.Canceled)
		}
	})
}

func TestPreflightDiscoveryProtos(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)

	writeTestFile(t, "doc_a.json", testDiscoveryJSON)
	writeTestFile(t, "doc_a_copy.json", testDiscoveryJSON)
	writeTestFile(t, "doc_b.json", strings.ReplaceAll(testDiscoveryJSON, `"sample"`, `"other"`))
	writeTestFile(t, "bad.json", "{not valid json")

	makeLib := func(name, doc, out, exp string) *config.Library {
		return &config.Library{
			Name: name,
			Cpp: &config.CppLibrary{
				DiscoveryProtos: &config.CppDiscoveryProtos{
					DocumentPath:     doc,
					OutputPath:       out,
					ExportOutputPath: exp,
					CopyrightYear:    "2026",
				},
			},
		}
	}

	t.Run("single library passes", func(t *testing.T) {
		if err := PreflightDiscoveryProtos(t.Context(), &config.Config{}, []*config.Library{
			makeLib("a", "doc_a.json", "protos", "."),
		}); err != nil {
			t.Fatalf("PreflightDiscoveryProtos() error = %v", err)
		}
	})

	t.Run("distinct products sharing output_path and export_output_path pass", func(t *testing.T) {
		if err := PreflightDiscoveryProtos(t.Context(), &config.Config{}, []*config.Library{
			makeLib("a", "doc_a.json", "protos", "."),
			makeLib("b", "doc_b.json", "protos", "."),
		}); err != nil {
			t.Fatalf("PreflightDiscoveryProtos() error = %v", err)
		}
	})

	t.Run("distinct documents targeting same output_path product and version conflict", func(t *testing.T) {
		err := PreflightDiscoveryProtos(t.Context(), &config.Config{}, []*config.Library{
			makeLib("a", "doc_a.json", "protos", ""),
			makeLib("a2", "doc_a_copy.json", "protos", ""),
		})
		if !errors.Is(err, ErrDiscoveryProtoConflict) {
			t.Errorf("PreflightDiscoveryProtos() error = %v, want %v", err, ErrDiscoveryProtoConflict)
		}
	})

	t.Run("distinct documents targeting same export_output_path product and version conflict", func(t *testing.T) {
		err := PreflightDiscoveryProtos(t.Context(), &config.Config{}, []*config.Library{
			makeLib("a", "doc_a.json", "protos_a", "."),
			makeLib("a2", "doc_a_copy.json", "protos_b", "."),
		})
		if !errors.Is(err, ErrDiscoveryProtoConflict) {
			t.Errorf("PreflightDiscoveryProtos() error = %v, want %v", err, ErrDiscoveryProtoConflict)
		}
	})

	t.Run("malformed JSON fails preflight", func(t *testing.T) {
		err := PreflightDiscoveryProtos(t.Context(), &config.Config{}, []*config.Library{
			makeLib("a", "doc_a.json", "protos", ""),
			makeLib("bad", "bad.json", "protos", ""),
		})
		if err == nil {
			t.Fatal("PreflightDiscoveryProtos() = nil, want JSON parse error")
		}
	})
}

func TestCleanupObsoleteCommonProtos_InvalidResultSegments(t *testing.T) {
	workspace := t.TempDir()
	t.Chdir(workspace)

	for _, test := range []struct {
		name        string
		productName string
		version     string
	}{
		{name: "traversal product name", productName: "../evil", version: "v1"},
		{name: "nested slash product name", productName: "a/b", version: "v1"},
		{name: "backslash product name", productName: `a\b`, version: "v1"},
		{name: "dotdot version", productName: "compute", version: ".."},
		{name: "embedded traversal version", productName: "compute", version: "a/../v1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := cleanupObsoleteCommonProtos(t.Context(), "protos", &discoveryproto.Result{
				ProductName: test.productName,
				Version:     test.version,
			})
			if !errors.Is(err, ErrInvalidProductPath) {
				t.Errorf("cleanupObsoleteCommonProtos() error = %v, want %v", err, ErrInvalidProductPath)
			}
		})
	}
}
