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

func TestParseDiscoveryDocument(t *testing.T) {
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
				"properties": {
					"name": {"type": "string"}
				}
			},
			"EmptyObj": {
				"id": "EmptyObj",
				"type": "object",
				"properties": {}
			},
			"AnyVal": {
				"id": "AnyVal",
				"type": "any"
			}
		},
		"resources": {
			"widgets": {
				"methods": {
					"get": {
						"apiVersion": "2026-11-01",
						"httpMethod": "GET",
						"path": "projects/{project}/widgets/{widget}",
						"parameters": {"project": {"type": "string"}},
						"response": {"$ref": "Widget"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					},
					"list": {
						"apiVersion": "2026-11-01",
						"httpMethod": "GET",
						"path": "projects/{project}/widgets",
						"parameters": {"project": {"type": "string"}},
						"response": {"$ref": "Widget"},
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
	wantProps := documentProperties{
		BasePath:    "/compute/v1/",
		DefaultHost: "compute.googleapis.com",
		ProductName: "compute",
		Version:     "v1",
		Revision:    "20261106",
	}
	if diff := cmp.Diff(wantProps, doc.Properties); diff != "" {
		t.Errorf("Properties mismatch (-want +got):\n%s", diff)
	}
	if doc.Schemas["EmptyObj"].Properties == nil {
		t.Errorf("EmptyObj.Properties should be non-nil empty map")
	}
	if doc.Resources["widgets"].APIVersion != "2026-11-01" {
		t.Errorf("APIVersion = %q, want %q", doc.Resources["widgets"].APIVersion, "2026-11-01")
	}
	if got := commonPackageName(doc.Properties); got != "google.cloud.cpp.compute.v1" {
		t.Errorf("commonPackageName() = %q", got)
	}
	if got := resourcePackageName(doc.Properties, "acceleratorTypes"); got != "google.cloud.cpp.compute.accelerator_types.v1" {
		t.Errorf("resourcePackageName() = %q", got)
	}
}

func TestParseDiscoveryDocument_Error(t *testing.T) {
	for _, test := range []struct {
		name string
		json string
	}{
		{name: "empty", json: ""},
		{name: "non-object array", json: `[]`},
		{name: "invalid json", json: `{broken`},
		{name: "missing basePath", json: `{"name":"c","version":"v1","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{}}}}`},
		{name: "missing rootUrl", json: `{"name":"c","version":"v1","basePath":"/c/v1/","schemas":{},"resources":{"r":{"methods":{}}}}`},
		{name: "non-https rootUrl", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"http://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{}}}}`},
		{name: "missing name", json: `{"version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{}}}}`},
		{name: "missing version", json: `{"name":"c","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{}}}}`},
		{name: "missing schemas", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","resources":{"r":{"methods":{}}}}`},
		{name: "null schema", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{"A":null},"resources":{"r":{"methods":{}}}}`},
		{name: "schema missing id", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{"A":{"type":"object"}},"resources":{"r":{"methods":{}}}}`},
		{name: "schema bad type", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{"A":{"id":"A","type":"string"}},"resources":{"r":{"methods":{}}}}`},
		{name: "missing resources", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{}}`},
		{name: "empty resources", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{}}`},
		{name: "resource missing methods", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{}}}`},
		{name: "null method", json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"get":null}}}}`},
		{
			name: "inconsistent apiVersion",
			json: `{"name":"c","version":"v1","basePath":"/c/v1/","rootUrl":"https://c.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"a":{"apiVersion":"1"},"b":{"apiVersion":"2"}}}}}`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := parseDiscoveryDocument([]byte(test.json)); err == nil {
				t.Errorf("parseDiscoveryDocument() expected error for %s, got nil", test.name)
			}
		})
	}
}
