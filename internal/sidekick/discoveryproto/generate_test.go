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

package discoveryproto

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestTemplatesValidate(t *testing.T) {
	if err := parsedTemplates.Validate(); err != nil {
		t.Fatalf("parsedTemplates.Validate() failed: %v", err)
	}
}

func TestGenerate_EndToEndGoldenAndInPlacePreservation(t *testing.T) {
	docV1 := `{
		"name": "compute",
		"version": "v1",
		"revision": "20261106",
		"basePath": "/compute/v1/",
		"rootUrl": "https://compute.googleapis.com/",
		"schemas": {
			"Operation": {
				"id": "Operation",
				"type": "object",
				"description": "Represents an Operation resource.",
				"properties": {
					"name": {"type": "string", "description": "Name of the operation."}
				}
			},
			"Widget": {
				"id": "Widget",
				"type": "object",
				"description": "A sample widget. See [docs](/compute/docs/widgets).",
				"properties": {
					"accessKey": {
						"type": "string",
						"description": "Secret key costing $-1.75."
					},
					"deprecatedField": {
						"type": "string",
						"description": "Will be deleted in v2."
					},
					"emptyPolicy": {
						"type": "object",
						"properties": {}
					},
					"kind": {
						"type": "string",
						"description": "Resource kind.",
						"enum": ["STANDARD", "EMPTY_DESC"],
						"enumDescriptions": ["Standard widget.", ""]
					},
					"metadata": {
						"type": "object",
						"properties": {
							"key": {"type": "string", "description": "Map key."},
							"value": {"type": "string", "description": "Map value."}
						},
						"description": "Metadata entry."
					}
				}
			}
		},
		"resources": {
			"widgets": {
				"methods": {
					"get": {
						"apiVersion": "2026-11-01",
						"description": "Returns the specified widget.",
						"httpMethod": "GET",
						"path": "projects/{project}/zones/{zone}/{+parentName}/widgets/{widgetName}",
						"parameters": {
							"parentName": {"type": "string", "required": true, "description": "Parent path."},
							"project": {"type": "string", "required": true, "description": "Project ID."},
							"widgetName": {"type": "string", "required": true, "description": "Widget name."},
							"zone": {"type": "string", "required": true, "description": "Zone name."}
						},
						"parameterOrder": ["project", "zone", "parentName", "widgetName"],
						"response": {"$ref": "Widget"},
						"scopes": [
							"https://www.googleapis.com/auth/compute",
							"https://www.googleapis.com/auth/cloud-platform"
						]
					},
					"patch": {
						"apiVersion": "2026-11-01",
						"description": "Updates a widget.",
						"httpMethod": "PATCH",
						"path": "projects/{project}/zones/{zone}/widgets/{widgetName}",
						"parameters": {
							"project": {"type": "string", "required": true, "description": "Project ID."},
							"updateMask": {"type": "string", "description": "Update mask."},
							"widgetName": {"type": "string", "required": true, "description": "Widget name."},
							"zone": {"type": "string", "required": true, "description": "Zone name."}
						},
						"parameterOrder": ["project", "zone", "widgetName"],
						"request": {"$ref": "Widget"},
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					}
				}
			}
		}
	}`

	protoDir := t.TempDir()
	exportDir := t.TempDir()
	docFile := filepath.Join(t.TempDir(), "discovery.json")
	if err := os.WriteFile(docFile, []byte(docV1), 0o644); err != nil {
		t.Fatal(err)
	}

	res1, err := Generate(t.Context(), &Options{
		DocumentPath:      docFile,
		DocumentURL:       "file:///workspace/discovery.json",
		OutputDir:         protoDir,
		ExportOutputDir:   exportDir,
		OperationServices: []string{"ZoneOperations"},
		CopyrightYear:     "2026",
	})
	if err != nil {
		t.Fatalf("Generate(v1) failed: %v", err)
	}
	if len(res1.ProtoFiles) != 2 {
		t.Fatalf("len(ProtoFiles) = %d, want 2: %v", len(res1.ProtoFiles), res1.ProtoFiles)
	}
	if len(res1.ExportFiles) != 1 {
		t.Fatalf("len(ExportFiles) = %d, want 1: %v", len(res1.ExportFiles), res1.ExportFiles)
	}

	// Verify generated export header verbatim.
	gotExport, err := os.ReadFile(res1.ExportFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	wantExport := `// Copyright 2026 Google LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      https://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Generated by the Codegen C++ plugin.
// If you make any local changes, they will be lost.

// The contents of internal/common_xxx.proto files are subject to change, and it
// is not recommended to include their respective headers directly. Including
// the <service>.pb.h file transitively provides all the necessary proto
// definitions. However, it is not IWYU friendly. Including this header file
// uses IWYU pragmas to export the internal/common_xxx.pb.h files as an
// IWYU-friendly alternative.

#ifndef GOOGLE_CLOUD_CPP_GOOGLE_CLOUD_COMPUTE_WIDGETS_V1_WIDGETS_PROTO_EXPORT_H
#define GOOGLE_CLOUD_CPP_GOOGLE_CLOUD_COMPUTE_WIDGETS_V1_WIDGETS_PROTO_EXPORT_H

// IWYU pragma: begin_exports
#include "google/cloud/compute/v1/internal/common_000.pb.h"
// IWYU pragma: end_exports

#endif  // GOOGLE_CLOUD_CPP_GOOGLE_CLOUD_COMPUTE_WIDGETS_V1_WIDGETS_PROTO_EXPORT_H
`
	if diff := cmp.Diff(wantExport, string(gotExport)); diff != "" {
		t.Errorf("export header mismatch (-want +got):\n%s", diff)
	}

	// Verify service proto contents (multi-segment URI, PATCH update_mask, LRO, operation_request_field).
	svcPath := filepath.Join(protoDir, "google/cloud/compute/widgets/v1/widgets.proto")
	gotSvc, err := os.ReadFile(svcPath)
	if err != nil {
		t.Fatal(err)
	}
	svcText := string(gotSvc)
	for _, wantSubstr := range []string{
		`get: "/compute/v1/projects/{project}/zones/{zone}/{parent_name=**}/widgets/{widget_name}"`,
		`body: "widget_resource"`,
		`option (google.api.method_signature) =` + "\n" + `        "project,zone,widget_name,update_mask,widget_resource";`,
		`option (google.cloud.operation_service) = "ZoneOperations";`,
		`(google.cloud.operation_request_field) = "project"`,
		`(google.cloud.operation_request_field) = "zone"`,
		`json_name = "__json_request_body"`,
	} {
		if !strings.Contains(svcText, wantSubstr) {
			t.Errorf("service proto missing expected substring %q\nFull proto:\n%s", wantSubstr, svcText)
		}
	}

	// Now evolve schema in-place (ExistingProtoDir == OutputDir): remove deprecatedField (#2)
	// and add a new field `addedField`. Existing field numbers MUST be preserved, #2 MUST become reserved,
	// and `addedField` MUST receive #6!
	docV2 := strings.Replace(docV1,
		`"deprecatedField": {
						"type": "string",
						"description": "Will be deleted in v2."
					},`,
		`"addedField": {
						"type": "string",
						"description": "Added in v2."
					},`,
		1)

	res2, err := Generate(t.Context(), &Options{
		DocumentBytes:    []byte(docV2),
		DocumentURL:      "file:///workspace/discovery.json",
		OutputDir:        protoDir,
		ExistingProtoDir: protoDir,
		CopyrightYear:    "2026",
	})
	if err != nil {
		t.Fatalf("Generate(v2 in-place) failed: %v", err)
	}
	if len(res2.ProtoFiles) != 2 {
		t.Fatalf("len(res2.ProtoFiles) = %d, want 2", len(res2.ProtoFiles))
	}

	commonPath := filepath.Join(protoDir, "google/cloud/compute/v1/internal/common_000.proto")
	gotCommon, err := os.ReadFile(commonPath)
	if err != nil {
		t.Fatal(err)
	}
	commonText := string(gotCommon)
	for _, wantSubstr := range []string{
		"  reserved 2;\n  // Secret key costing $-1.75.",
		`optional string access_key = 1 [debug_redact = true, json_name = "accessKey"];`,
		`optional string added_field = 6 [json_name = "addedField"];`,
		`message EmptyPolicy {}`,
		`optional EmptyPolicy empty_policy = 3 [json_name = "emptyPolicy"];`,
		`// EMPTY_DESC:`,
		`optional string kind = 4 [json_name = "kind"];`,
		`optional string key = 1 [json_name = "key"];`,
		`optional Metadata metadata = 5 [json_name = "metadata"];`,
	} {
		if !strings.Contains(commonText, wantSubstr) {
			t.Errorf("common proto missing expected substring %q\nFull proto:\n%s", wantSubstr, commonText)
		}
	}
	if strings.Contains(commonText, "optional string key = 1 [debug_redact") {
		t.Errorf("Metadata.key with sibling value must NOT get debug_redact")
	}
}

func TestGenerate_DefaultCopyrightYearAndDocPathFallback(t *testing.T) {
	docFile := filepath.Join(t.TempDir(), "sample.json")
	if err := os.WriteFile(docFile, []byte(minimalValidDiscoveryJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := t.TempDir()
	res, err := Generate(t.Context(), &Options{
		DocumentPath: docFile,
		OutputDir:    outDir,
	})
	if err != nil {
		t.Fatalf("Generate() failed: %v", err)
	}
	if res.ProductName != "sample" || res.Version != "v1" || res.Revision != "20261106" {
		t.Errorf("unexpected Result metadata: %+v", res)
	}
	data, err := os.ReadFile(res.ProtoFiles[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "// "+docFile+"\n") {
		t.Errorf("expected DocumentURL fallback to DocumentPath %q", docFile)
	}
}

func TestGenerate_OptionalExternalEquivalence(t *testing.T) {
	docPath := os.Getenv("DISCOVERYPROTO_TEST_DOC")
	refProtos := os.Getenv("DISCOVERYPROTO_TEST_REF_PROTOS")
	refExports := os.Getenv("DISCOVERYPROTO_TEST_REF_EXPORTS")
	if docPath == "" || refProtos == "" {
		t.Skip("DISCOVERYPROTO_TEST_DOC and DISCOVERYPROTO_TEST_REF_PROTOS not set")
	}
	docURL := os.Getenv("DISCOVERYPROTO_TEST_DOC_URL")
	if docURL == "" {
		docURL = docPath
	}

	protoOut := t.TempDir()
	exportOut := ""
	if refExports != "" {
		exportOut = t.TempDir()
	}

	res, err := Generate(t.Context(), &Options{
		DocumentPath:     docPath,
		DocumentURL:      docURL,
		OutputDir:        protoOut,
		ExistingProtoDir: refProtos,
		ExportOutputDir:  exportOut,
		OperationServices: []string{
			"GlobalOperations",
			"GlobalOrganizationOperations",
			"RegionOperations",
			"ZoneOperations",
		},
		CopyrightYear: "2026",
	})
	if err != nil {
		t.Fatalf("Generate() failed: %v", err)
	}

	// Collect both generated and reference .proto sets to verify zero missing and zero extra files.
	gotProtoRels := collectRelativeFiles(t, protoOut, ".proto")
	refProtoRoot := filepath.Join(refProtos, "google/cloud", res.ProductName)
	wantProtoSubRels := collectRelativeFiles(t, refProtoRoot, ".proto")
	wantProtoRels := make([]string, len(wantProtoSubRels))
	for i, r := range wantProtoSubRels {
		wantProtoRels[i] = filepath.ToSlash(filepath.Join("google/cloud", res.ProductName, r))
	}
	if diff := cmp.Diff(wantProtoRels, gotProtoRels); diff != "" {
		t.Fatalf("proto file set mismatch (-want +got):\n%s", diff)
	}

	var protoDiffs int
	for _, rel := range gotProtoRels {
		gotBytes, err := os.ReadFile(filepath.Join(protoOut, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("reading generated %q: %v", rel, err)
		}
		wantBytes, err := os.ReadFile(filepath.Join(refProtos, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("reading reference %q: %v", rel, err)
		}
		if diff := cmp.Diff(string(wantBytes), string(gotBytes)); diff != "" {
			protoDiffs++
			if protoDiffs <= 5 {
				t.Errorf("proto diff in %s (-want +got):\n%s", rel, truncateForLog(diff, 4000))
			}
		}
	}
	if protoDiffs > 0 {
		t.Errorf("total proto files with diffs: %d / %d", protoDiffs, len(gotProtoRels))
	}

	if refExports != "" {
		gotExportRels := collectRelativeFiles(t, exportOut, "_proto_export.h")
		wantExportSubRels := collectRelativeFiles(t, refExports, "_proto_export.h")
		wantExportRels := make([]string, len(wantExportSubRels))
		for i, r := range wantExportSubRels {
			wantExportRels[i] = filepath.ToSlash(filepath.Join("google/cloud", res.ProductName, r))
		}
		if diff := cmp.Diff(wantExportRels, gotExportRels); diff != "" {
			t.Fatalf("export header file set mismatch (-want +got):\n%s", diff)
		}
		var exportDiffs int
		for _, rel := range gotExportRels {
			subRel := strings.TrimPrefix(rel, "google/cloud/"+res.ProductName+"/")
			gotBytes, err := os.ReadFile(filepath.Join(exportOut, filepath.FromSlash(rel)))
			if err != nil {
				t.Fatalf("reading generated export %q: %v", rel, err)
			}
			wantBytes, err := os.ReadFile(filepath.Join(refExports, filepath.FromSlash(subRel)))
			if err != nil {
				t.Fatalf("reading reference export %q: %v", subRel, err)
			}
			if diff := cmp.Diff(string(wantBytes), string(gotBytes)); diff != "" {
				exportDiffs++
				if exportDiffs <= 5 {
					t.Errorf("export header diff in %s (-want +got):\n%s", rel, truncateForLog(diff, 2000))
				}
			}
		}
		if exportDiffs > 0 {
			t.Errorf("total export headers with diffs: %d / %d", exportDiffs, len(gotExportRels))
		}
	}
	t.Logf("Verified %d protos and %d export headers byte-for-byte identical", len(gotProtoRels), len(res.ExportFiles))
}

func collectRelativeFiles(t *testing.T, root, suffix string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), suffix) {
			return nil
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("walking %q: %v", root, err)
	}
	slices.Sort(files)
	return files
}

func truncateForLog(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "\n... (truncated)"
}
