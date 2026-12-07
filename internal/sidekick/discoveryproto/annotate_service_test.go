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

func TestAnnotateService_OptionsPatchUpdateMaskAndLRO(t *testing.T) {
	raw := `{
		"name": "compute",
		"version": "v1",
		"revision": "20261106",
		"basePath": "/compute/v1/",
		"rootUrl": "https://compute.googleapis.com/",
		"schemas": {
			"Operation": {"id": "Operation", "type": "object", "properties": {}},
			"Widget": {"id": "Widget", "type": "object", "properties": {}}
		},
		"resources": {
			"widgets": {
				"methods": {
					"deleteOrg": {
						"apiVersion": "2026-11-01",
						"httpMethod": "DELETE",
						"path": "widgets/{widget}",
						"parameters": {"widget": {"type": "string", "required": true}},
						"parameterOrder": ["widget"],
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					},
					"get": {
						"apiVersion": "2026-11-01",
						"description": "See [guide](/docs/widgets).",
						"httpMethod": "GET",
						"path": "projects/{project}/zones/{zone}/widgets/{widget}",
						"parameters": {
							"project": {"type": "string", "required": true},
							"zone": {"type": "string", "required": true},
							"widget": {"type": "string", "required": true}
						},
						"parameterOrder": ["project", "zone", "widget"],
						"response": {"$ref": "Widget"},
						"scopes": ["https://www.googleapis.com/auth/compute", "https://www.googleapis.com/auth/cloud-platform"]
					},
					"patch": {
						"apiVersion": "2026-11-01",
						"httpMethod": "PATCH",
						"path": "projects/{project}/regions/{region}/widgets/{widget}",
						"parameters": {
							"project": {"type": "string", "required": true},
							"region": {"type": "string", "required": true},
							"widget": {"type": "string", "required": true},
							"updateMask": {"type": "string"}
						},
						"parameterOrder": ["project", "region", "widget"],
						"request": {"$ref": "Widget"},
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					},
					"postNoBody": {
						"apiVersion": "2026-11-01",
						"httpMethod": "POST",
						"path": "projects/{project}/widgets/action",
						"parameters": {"project": {"type": "string", "required": true}},
						"parameterOrder": ["project"],
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					},
					"zoneLro": {
						"apiVersion": "2026-11-01",
						"httpMethod": "POST",
						"path": "projects/{project}/zones/{zone}/widgets/run",
						"parameters": {
							"project": {"type": "string", "required": true},
							"zone": {"type": "string", "required": true}
						},
						"parameterOrder": ["project", "zone"],
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					}
				}
			},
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

	opServices := map[string]bool{"GlobalOperations": true}
	svc, err := annotateService(doc.Properties, g.Resources["widgets"], g.Types, opServices)
	if err != nil {
		t.Fatalf("annotateService(widgets) unexpected error: %v", err)
	}
	if svc.Name != "Widgets" || svc.DefaultHost != "compute.googleapis.com" || svc.APIVersion != "2026-11-01" {
		t.Errorf("unexpected service header: %+v", svc)
	}
	if len(svc.OAuthScopes) != 2 || svc.OAuthScopes[0].Value != "https://www.googleapis.com/auth/cloud-platform" {
		t.Errorf("unexpected OAuthScopes: %+v", svc.OAuthScopes)
	}

	byName := make(map[string]*rpcAnnotation)
	for _, r := range svc.RPCs {
		byName[r.Name] = r
	}
	if got := byName["PatchWidget"].MethodSignature; got != "project,region,widget,update_mask,widget_resource" {
		t.Errorf("PatchWidget MethodSignature = %q", got)
	}
	if got := byName["PatchWidget"].HTTPBody; got != "widget_resource" {
		t.Errorf("PatchWidget HTTPBody = %q", got)
	}
	if got := byName["PatchWidget"].OperationService; got != "RegionOperations" {
		t.Errorf("PatchWidget OperationService = %q, want RegionOperations", got)
	}
	if got := byName["PostNoBody"].HTTPBody; got != "*" {
		t.Errorf("PostNoBody HTTPBody = %q, want *", got)
	}
	if got := byName["PostNoBody"].OperationService; got != "GlobalOperations" {
		t.Errorf("PostNoBody OperationService = %q, want GlobalOperations", got)
	}
	if got := byName["ZoneLro"].OperationService; got != "ZoneOperations" {
		t.Errorf("ZoneLro OperationService = %q, want ZoneOperations", got)
	}
	if got := byName["DeleteOrg"].OperationService; got != "GlobalOrganizationOperations" {
		t.Errorf("DeleteOrg OperationService = %q, want GlobalOrganizationOperations", got)
	}
	wantGetComments := []string{
		"See [guide](https://cloud.google.com/docs/widgets).",
		"https://cloud.google.com/compute/docs/reference/rest/v1/widgets/get",
	}
	if diff := cmp.Diff(wantGetComments, byName["GetWidget"].CommentLines); diff != "" {
		t.Errorf("GetWidget comments mismatch (-want +got):\n%s", diff)
	}

	// OperationService itself must NOT get operation_service annotation and uses SingleScope.
	opSvc, err := annotateService(doc.Properties, g.Resources["globalOperations"], g.Types, opServices)
	if err != nil {
		t.Fatalf("annotateService(globalOperations) unexpected error: %v", err)
	}
	if opSvc.SingleScope != "https://www.googleapis.com/auth/compute" {
		t.Errorf("SingleScope = %q", opSvc.SingleScope)
	}
	if opSvc.RPCs[0].OperationService != "" {
		t.Errorf("GlobalOperations RPC should not have OperationService, got %q", opSvc.RPCs[0].OperationService)
	}
}

func TestAnnotateService_Error(t *testing.T) {
	props := documentProperties{BasePath: "/c/v1/", DefaultHost: "c.googleapis.com", ProductName: "c", Version: "v1"}

	t.Run("missing scopes", func(t *testing.T) {
		rp := &resourcePlan{
			Name:     "r",
			Resource: &resource{Methods: map[string]*method{"get": {HTTPMethod: "GET", Path: "p"}}},
		}
		if _, err := annotateService(props, rp, nil, nil); err == nil {
			t.Fatal("expected error when no scopes present")
		}
	})

	t.Run("missing httpMethod", func(t *testing.T) {
		rp := &resourcePlan{
			Name:     "r",
			Resource: &resource{Methods: map[string]*method{"get": {Path: "p", Scopes: []string{"s"}}}},
		}
		if _, err := annotateService(props, rp, nil, nil); err == nil {
			t.Fatal("expected error when httpMethod is empty")
		}
	})

	t.Run("missing path", func(t *testing.T) {
		rp := &resourcePlan{
			Name:     "r",
			Resource: &resource{Methods: map[string]*method{"get": {HTTPMethod: "GET", Scopes: []string{"s"}}}},
		}
		if _, err := annotateService(props, rp, nil, nil); err == nil {
			t.Fatal("expected error when path is empty")
		}
	})
}
