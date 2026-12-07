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
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestAnnotateProtoFileAndExportHeader(t *testing.T) {
	raw := `{
		"name": "compute",
		"version": "v1",
		"revision": "20261106",
		"basePath": "/compute/v1/",
		"rootUrl": "https://compute.googleapis.com/",
		"schemas": {
			"Widget": {
				"id": "Widget",
				"type": "object",
				"properties": {"id": {"type": "string"}}
			}
		},
		"resources": {
			"widgets": {
				"methods": {
					"get": {
						"httpMethod": "GET",
						"path": "projects/{project}/widgets/{widget}",
						"parameters": {"project": {"type": "string", "required": true}},
						"parameterOrder": ["project"],
						"response": {"$ref": "Widget"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					}
				}
			}
		}
	}`
	doc, err := parseDiscoveryDocument([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	g, err := buildDiscoveryGraph(doc)
	if err != nil {
		t.Fatal(err)
	}

	commonAnn, err := annotateProtoFile(g, g.CommonFiles[0], nil, nil, "file:///doc.json", "2026")
	if err != nil {
		t.Fatalf("annotateProtoFile(common) unexpected error: %v", err)
	}
	if commonAnn.Service != nil || commonAnn.HasImports || len(commonAnn.Messages) != 1 {
		t.Errorf("unexpected common file annotation: %+v", commonAnn)
	}
	if commonAnn.License.CopyrightYear != "2026" || commonAnn.DocumentURL != "file:///doc.json" || commonAnn.Revision != "20261106" {
		t.Errorf("unexpected common header metadata: %+v", commonAnn)
	}

	resAnn, err := annotateProtoFile(g, g.ResourceFiles[0], nil, nil, "file:///doc.json", "2026")
	if err != nil {
		t.Fatalf("annotateProtoFile(resource) unexpected error: %v", err)
	}
	if resAnn.Service == nil || !resAnn.HasImports || len(resAnn.Messages) != 1 {
		t.Errorf("unexpected resource file annotation: %+v", resAnn)
	}

	hdrAnn := annotateExportHeader(g.ExportHeaders[0], "2026")
	wantHdr := &exportHeaderAnnotation{
		License:      licenseAnnotation{CopyrightYear: "2026"},
		IncludeGuard: "GOOGLE_CLOUD_CPP_GOOGLE_CLOUD_COMPUTE_WIDGETS_V1_WIDGETS_PROTO_EXPORT_H",
		Headers:      []string{"google/cloud/compute/v1/internal/common_000.pb.h"},
	}
	if diff := cmp.Diff(wantHdr, hdrAnn); diff != "" {
		t.Errorf("annotateExportHeader() mismatch (-want +got):\n%s", diff)
	}
}
