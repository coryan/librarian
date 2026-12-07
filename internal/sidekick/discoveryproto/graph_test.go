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

func TestFindAllTypesToImport(t *testing.T) {
	for _, test := range []struct {
		name string
		root *schema
		want []string
	}{
		{
			name: "Status details with google.protobuf.Any short-circuits additionalProperties",
			root: &schema{
				Type: "object",
				Properties: map[string]*schema{
					"details": {
						Type: "array",
						Items: &schema{
							Type:   "object",
							Format: "google.protobuf.Any",
							AdditionalProperties: &schema{
								Type: "any",
							},
						},
					},
				},
			},
			want: []string{"google.protobuf.Any"},
		},
		{
			name: "array of struct map and bare any",
			root: &schema{
				Type: "object",
				Properties: map[string]*schema{
					"structs": {
						Type: "array",
						Items: &schema{
							Type:                 "object",
							AdditionalProperties: &schema{Type: "any"},
						},
					},
					"val": {Type: "any"},
					"ref": {Ref: "Other"},
					"mapOfRef": {
						Type:                 "object",
						AdditionalProperties: &schema{Ref: "MapVal"},
					},
					"mapOfAny": {
						Type:                 "object",
						AdditionalProperties: &schema{Type: "any"},
					},
				},
			},
			want: []string{"MapVal", "Other", "google.protobuf.Struct", "google.protobuf.Value"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := findAllTypesToImport(test.root)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("findAllTypesToImport() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestBuildDiscoveryGraph_PartitioningCyclesAndExportHeaders(t *testing.T) {
	raw := `{
		"name": "compute",
		"version": "v1",
		"revision": "20261106",
		"basePath": "/compute/v1/",
		"rootUrl": "https://compute.googleapis.com/",
		"schemas": {
			"CycleA": {
				"id": "CycleA",
				"type": "object",
				"properties": {
					"b": {"$ref": "CycleB"}
				}
			},
			"CycleB": {
				"id": "CycleB",
				"type": "object",
				"properties": {
					"a": {"$ref": "CycleA"}
				}
			},
			"NetworkResource": {
				"id": "NetworkResource",
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				}
			},
			"Operation": {
				"id": "Operation",
				"type": "object",
				"properties": {
					"name": {"type": "string"}
				}
			},
			"Subnetwork": {
				"id": "Subnetwork",
				"type": "object",
				"properties": {
					"cycle": {"$ref": "CycleA"}
				}
			},
			"Unused": {
				"id": "Unused",
				"type": "object",
				"properties": {}
			}
		},
		"resources": {
			"networks": {
				"methods": {
					"insert": {
						"httpMethod": "POST",
						"path": "projects/{project}/global/networks",
						"parameters": {"project": {"type": "string", "required": true}},
						"request": {"$ref": "NetworkResource"},
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					},
					"noop": {
						"httpMethod": "POST",
						"path": "projects/noop",
						"scopes": ["https://www.googleapis.com/auth/compute"]
					}
				}
			},
			"subnetworks": {
				"methods": {
					"get": {
						"httpMethod": "GET",
						"path": "projects/{project}/regions/{region}/subnetworks/{subnetwork}",
						"parameters": {"project": {"type": "string", "required": true}},
						"response": {"$ref": "Subnetwork"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					}
				}
			}
		}
	}`
	doc, err := parseDiscoveryDocument([]byte(raw))
	if err != nil {
		t.Fatalf("parseDiscoveryDocument() unexpected error: %v", err)
	}
	g, err := buildDiscoveryGraph(doc)
	if err != nil {
		t.Fatalf("buildDiscoveryGraph() unexpected error: %v", err)
	}

	// Verify cycle types are in same common file (neededByResources = {"subnetworks"}).
	// Order of sorted schema IDs: CycleA (subnetworks), CycleB (subnetworks), NetworkResource (networks),
	// Operation (networks), Subnetwork (subnetworks), Unused (empty).
	// -> common_000 (subnetworks): CycleA, CycleB, Subnetwork
	// -> common_001 (networks): NetworkResource, Operation
	// -> common_002 (""): Unused
	if len(g.CommonFiles) != 3 {
		t.Fatalf("len(CommonFiles) = %d, want 3", len(g.CommonFiles))
	}
	if diff := cmp.Diff("google/cloud/compute/v1/internal/common_000.proto", g.CommonFiles[0].RelativeProtoPath); diff != "" {
		t.Errorf("CommonFiles[0].RelativeProtoPath mismatch: %s", diff)
	}
	// Verify request field name does NOT double-append "_resource" when schema already ends with Resource.
	netInsert := g.Resources["networks"].MethodRequestVertex["insert"]
	if netInsert.RequestResourceFieldName != "network_resource" {
		t.Errorf("RequestResourceFieldName = %q, want network_resource", netInsert.RequestResourceFieldName)
	}
	// Verify Operation sets RequiresLROImport and parameterless/empty-response method sets RequiresEmptyImport.
	if !g.Resources["networks"].RequiresLROImport || !g.Resources["networks"].RequiresEmptyImport {
		t.Errorf("networks LRO=%v Empty=%v, want both true", g.Resources["networks"].RequiresLROImport, g.Resources["networks"].RequiresEmptyImport)
	}
	// Verify export header substring match: "networks" matches both "subnetworks" (common_000) and "networks" (common_001)!
	wantNetHeaders := []string{
		"google/cloud/compute/v1/internal/common_000.pb.h",
		"google/cloud/compute/v1/internal/common_001.pb.h",
	}
	if diff := cmp.Diff(wantNetHeaders, g.ExportHeaders[0].Headers); diff != "" {
		t.Errorf("networks export headers mismatch (-want +got):\n%s", diff)
	}
	wantSubnetHeaders := []string{
		"google/cloud/compute/v1/internal/common_000.pb.h",
	}
	if diff := cmp.Diff(wantSubnetHeaders, g.ExportHeaders[1].Headers); diff != "" {
		t.Errorf("subnetworks export headers mismatch (-want +got):\n%s", diff)
	}
}

func TestBuildDiscoveryGraph_Error(t *testing.T) {
	for _, test := range []struct {
		name string
		json string
	}{
		{
			name: "response missing ref",
			json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"get":{"response":{}}}}}}`,
		},
		{
			name: "response unknown ref",
			json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"get":{"response":{"$ref":"Nope"}}}}}}`,
		},
		{
			name: "request missing ref",
			json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"insert":{"parameters":{},"request":{}}}}}}`,
		},
		{
			name: "null parameter",
			json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"get":{"parameters":{"p":null}}}}}}`,
		},
		{
			name: "unknown schema dependency",
			json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{"A":{"id":"A","type":"object","properties":{"x":{"$ref":"Missing"}}}},"resources":{"r":{"methods":{"get":{"parameters":{}}}}}}`,
		},
		{
			name: "unsupported well-known protobuf type",
			json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{"A":{"id":"A","type":"object","properties":{"x":{"type":"any","format":"google.protobuf.Timestamp"}}}},"resources":{"r":{"methods":{"get":{"parameters":{}}}}}}`,
		},
		{
			name: "duplicate schema id",
			json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{"K1":{"id":"Same","type":"object"},"K2":{"id":"Same","type":"object"}},"resources":{"r":{"methods":{"get":{"parameters":{}}}}}}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			doc, err := parseDiscoveryDocument([]byte(test.json))
			if err != nil {
				t.Fatalf("parseDiscoveryDocument() unexpected error: %v", err)
			}
			if _, err := buildDiscoveryGraph(doc); err == nil {
				t.Errorf("buildDiscoveryGraph() expected error for %s, got nil", test.name)
			}
		})
	}
}
