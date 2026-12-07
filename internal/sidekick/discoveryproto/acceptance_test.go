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

package discoveryproto_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/googleapis/librarian/internal/sidekick/discoveryproto"
)

const testCopyrightYear = "2026"

func TestAcceptance_EndToEndMultiResourceContract(t *testing.T) {
	// 7 bytes ("Prefix ") + 22*3 bytes ("€") = 73 bytes (29 runes); adding
	// " tail" reaches 78 bytes (> 75 byte comment width at indent 1) while
	// remaining only 34 runes. Byte-based wrapping MUST break before "tail".
	euroRun := strings.Repeat("€", 22)
	utf8Description := "Prefix " + euroRun + " tail"

	docJSON := fmt.Sprintf(`{
		"name": "compute",
		"version": "v1",
		"revision": "20261106",
		"basePath": "/compute/v1/",
		"rootUrl": "https://compute.googleapis.com/",
		"schemas": {
			"DynamicPayload": {
				"id": "DynamicPayload",
				"type": "object",
				"description": "Arbitrary structured payloads.",
				"properties": {
					"anyVal": {
						"type": "any",
						"description": "Arbitrary JSON value."
					},
					"structList": {
						"type": "array",
						"description": "List of arbitrary objects.",
						"items": {
							"type": "object",
							"additionalProperties": {"type": "any"}
						}
					},
					"structMap": {
						"type": "object",
						"description": "Arbitrary JSON object.",
						"additionalProperties": {"type": "any"}
					}
				}
			},
			"EmptyPolicy": {
				"id": "EmptyPolicy",
				"type": "object",
				"description": "An intentionally empty policy.",
				"properties": {}
			},
			"Network": {
				"id": "Network",
				"type": "object",
				"description": "Network resource. See [overview](/compute/docs/vpc#overview).",
				"properties": {
					"apiKey": {
						"type": "string",
						"description": "Secret API key."
					},
					"bigQueryTable": {
						"type": "string",
						"description": "Destination BigQuery table."
					},
					"createdAt": {
						"type": "string",
						"format": "date-time",
						"description": "Creation timestamp."
					},
					"dynamicPayload": {
						"$ref": "DynamicPayload",
						"description": "Dynamic payload."
					},
					"emptyNested": {
						"type": "object",
						"description": "Nested empty object.",
						"properties": {}
					},
					"emptyPolicy": {
						"$ref": "EmptyPolicy",
						"description": "Referenced empty policy."
					},
					"group": {
						"type": "string",
						"description": "Keyword field group."
					},
					"keyCount": {
						"type": "integer",
						"format": "int32",
						"description": "Integer key count must not be redacted."
					},
					"keyPair": {
						"type": "object",
						"description": "Key-value pair where key has sibling value.",
						"properties": {
							"key": {"type": "string", "description": "Entry key."},
							"value": {"type": "string", "description": "Entry value."}
						}
					},
					"levelOne": {
						"type": "object",
						"description": "Depth 1 description on field only.",
						"properties": {
							"levelTwo": {
								"type": "object",
								"description": "Depth 2 description on field only.",
								"properties": {
									"levelThree": {
										"type": "object",
										"description": "Depth 3 description on field only.",
										"properties": {
											"leaf": {
												"type": "string",
												"description": "Depth 4 leaf field."
											}
										}
									}
								}
							}
						}
					},
					"max": {
						"type": "integer",
						"format": "uint32",
						"description": "Keyword field max."
					},
					"message": {
						"type": "string",
						"description": "Keyword field message."
					},
					"mode": {
						"type": "string",
						"description": "Routing mode.",
						"enum": ["AUTO", "MANUAL"],
						"enumDescriptions": [
							"Automatic mode. See [guide](/compute/docs/net#auto).",
							""
						]
					},
					"monkey": {
						"type": "string",
						"description": "Contains key as substring, not token."
					},
					"numericId": {
						"type": "string",
						"format": "uint64",
						"description": "Numeric string identifier."
					},
					"priceNote": {
						"type": "string",
						"description": "Costs $-1.75 per unit. See [pricing](/compute/pricing)."
					},
					"rawBlob": {
						"type": "string",
						"format": "byte",
						"description": "Base64 string payload."
					},
					"service": {
						"type": "string",
						"description": "Keyword field service."
					},
					"sharedMeta": {
						"$ref": "SharedMeta",
						"description": "Shared metadata."
					},
					"soloKeyObj": {
						"type": "object",
						"description": "Object with key and no sibling value.",
						"properties": {
							"key": {"type": "string", "description": "Standalone secret key."}
						}
					},
					"sshKeyList": {
						"type": "array",
						"description": "Repeated secret key list.",
						"items": {"type": "string"}
					},
					"sshKeys": {
						"type": "array",
						"description": "Plural keys token does not match key word.",
						"items": {"type": "string"}
					},
					"status": {
						"$ref": "Status",
						"description": "Embedded status."
					},
					"utf8Note": {
						"type": "string",
						"description": %q
					}
				}
			},
			"NetworkResource": {
				"id": "NetworkResource",
				"type": "object",
				"description": "Network resource payload already ending in _resource.",
				"properties": {
					"id": {"type": "string", "description": "Identifier."}
				}
			},
			"Operation": {
				"id": "Operation",
				"type": "object",
				"description": "Represents an Operation resource.",
				"properties": {
					"name": {"type": "string", "description": "Operation name."},
					"sharedMeta": {"$ref": "SharedMeta", "description": "Shared metadata."},
					"status": {"$ref": "Status", "description": "Operation status."}
				}
			},
			"SharedMeta": {
				"id": "SharedMeta",
				"type": "object",
				"description": "Metadata shared across all resources.",
				"properties": {
					"etag": {"type": "string", "description": "Entity tag."}
				}
			},
			"Status": {
				"id": "Status",
				"type": "object",
				"description": "RPC status using google.protobuf.Any short-circuit.",
				"properties": {
					"code": {"type": "integer", "format": "int32"},
					"details": {
						"type": "array",
						"items": {
							"type": "object",
							"format": "google.protobuf.Any",
							"additionalProperties": {"type": "any"}
						}
					}
				}
			},
			"Subnetwork": {
				"id": "Subnetwork",
				"type": "object",
				"description": "Subnetwork used exclusively by subnetworks resource.",
				"properties": {
					"name": {"type": "string", "description": "Subnetwork name."},
					"sharedMeta": {"$ref": "SharedMeta", "description": "Shared metadata."}
				}
			}
		},
		"resources": {
			"globalOperations": {
				"methods": {
					"get": {
						"apiVersion": "2026-11-01",
						"description": "Gets an operation.",
						"httpMethod": "GET",
						"path": "projects/{project}/global/operations/{operation}",
						"parameterOrder": ["project", "operation"],
						"parameters": {
							"operation": {"type": "string", "required": true},
							"project": {"type": "string", "required": true}
						},
						"response": {"$ref": "Operation"},
						"scopes": [
							"https://www.googleapis.com/auth/compute.readonly",
							"https://www.googleapis.com/auth/cloud-platform"
						]
					},
					"wait": {
						"apiVersion": "2026-11-01",
						"description": "Waits for an operation.",
						"httpMethod": "POST",
						"path": "projects/{project}/global/operations/{operation}/wait",
						"parameterOrder": ["project", "operation"],
						"parameters": {
							"operation": {"type": "string", "required": true},
							"project": {"type": "string", "required": true}
						},
						"response": {"$ref": "Operation"},
						"scopes": [
							"https://www.googleapis.com/auth/compute"
						]
					}
				}
			},
			"networks": {
				"methods": {
					"delete": {
						"apiVersion": "2026-11-01",
						"description": "Deletes a zonal network resource.",
						"httpMethod": "DELETE",
						"path": "projects/{project}/zones/{zone}/networks/{network}",
						"parameterOrder": ["project", "zone", "network"],
						"parameters": {
							"network": {"type": "string", "required": true},
							"project": {"type": "string", "required": true},
							"zone": {"type": "string", "required": true}
						},
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					},
					"get": {
						"apiVersion": "2026-11-01",
						"description": "Gets a network. See [docs](/compute/docs/vpc).",
						"httpMethod": "GET",
						"path": "projects/{project}/global/networks/{network}",
						"parameterOrder": ["project", "network"],
						"parameters": {
							"network": {"type": "string", "required": true},
							"project": {"type": "string", "required": true}
						},
						"response": {"$ref": "Network"},
						"scopes": [
							"https://www.googleapis.com/auth/compute",
							"https://www.googleapis.com/auth/compute.readonly"
						]
					},
					"insert": {
						"apiVersion": "2026-11-01",
						"description": "Inserts a regional network.",
						"httpMethod": "POST",
						"path": "projects/{project}/regions/{region}/networks",
						"parameterOrder": ["project", "region"],
						"parameters": {
							"project": {"type": "string", "required": true},
							"region": {"type": "string", "required": true}
						},
						"request": {"$ref": "NetworkResource"},
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					},
					"patch": {
						"apiVersion": "2026-11-01",
						"description": "Patches a network.",
						"httpMethod": "PATCH",
						"path": "projects/{project}/global/{+parentName}/networks/{network}",
						"parameterOrder": ["project", "parentName", "network"],
						"parameters": {
							"network": {"type": "string", "required": true},
							"parentName": {"type": "string", "required": true},
							"project": {"type": "string", "required": true},
							"updateMask": {"type": "string"}
						},
						"request": {"$ref": "Network"},
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					},
					"ping": {
						"apiVersion": "2026-11-01",
						"description": "No-parameter, empty-response health check.",
						"httpMethod": "GET",
						"path": "ping",
						"scopes": ["https://www.googleapis.com/auth/compute.readonly"]
					},
					"resetOrg": {
						"apiVersion": "2026-11-01",
						"description": "Organization-scoped LRO.",
						"httpMethod": "POST",
						"path": "locations/global/networks/{network}/reset",
						"parameterOrder": ["network"],
						"parameters": {
							"network": {"type": "string", "required": true}
						},
						"response": {"$ref": "Operation"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					}
				}
			},
			"subnetworks": {
				"methods": {
					"get": {
						"apiVersion": "2026-11-01",
						"description": "Gets a subnetwork.",
						"httpMethod": "GET",
						"path": "projects/{project}/regions/{region}/subnetworks/{subnetwork}",
						"parameterOrder": ["project", "region", "subnetwork"],
						"parameters": {
							"project": {"type": "string", "required": true},
							"region": {"type": "string", "required": true},
							"subnetwork": {"type": "string", "required": true}
						},
						"response": {"$ref": "Subnetwork"},
						"scopes": ["https://www.googleapis.com/auth/compute.readonly"]
					}
				}
			}
		}
	}`, utf8Description)

	protoOut := t.TempDir()
	exportOut := t.TempDir()

	res, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
		DocumentBytes:   []byte(docJSON),
		DocumentURL:     "file:///workspace/generator/discovery/compute_public_google_rest_v1.json",
		OutputDir:       protoOut,
		ExportOutputDir: exportOut,
		CopyrightYear:   testCopyrightYear,
		OperationServices: []string{
			"GlobalOperations",
			"GlobalOrganizationOperations",
			"RegionOperations",
			"ZoneOperations",
		},
	})
	if err != nil {
		t.Fatalf("Generate() failed: %v", err)
	}

	if res.ProductName != "compute" || res.Version != "v1" || res.Revision != "20261106" {
		t.Fatalf("unexpected Result metadata: %+v", res)
	}

	// Expected common file partitioning in exact ASCII schema-key discovery order:
	// 1. DynamicPayload (networks)        -> common_000.proto
	// 2. EmptyPolicy (networks)           -> common_000.proto
	// 3. Network (networks)               -> common_000.proto
	// 4. NetworkResource (networks)       -> common_000.proto
	// 5. Operation (globalOperations:networks) -> common_001.proto
	// 6. SharedMeta (globalOperations:networks:subnetworks) -> common_002.proto
	// 7. Status (globalOperations:networks) -> common_001.proto
	// 8. Subnetwork (subnetworks)         -> common_003.proto
	wantProtoFiles := []string{
		filepath.Join(protoOut, "google/cloud/compute/global_operations/v1/global_operations.proto"),
		filepath.Join(protoOut, "google/cloud/compute/networks/v1/networks.proto"),
		filepath.Join(protoOut, "google/cloud/compute/subnetworks/v1/subnetworks.proto"),
		filepath.Join(protoOut, "google/cloud/compute/v1/internal/common_000.proto"),
		filepath.Join(protoOut, "google/cloud/compute/v1/internal/common_001.proto"),
		filepath.Join(protoOut, "google/cloud/compute/v1/internal/common_002.proto"),
		filepath.Join(protoOut, "google/cloud/compute/v1/internal/common_003.proto"),
	}
	if diff := cmp.Diff(wantProtoFiles, res.ProtoFiles); diff != "" {
		t.Fatalf("ProtoFiles mismatch (-want +got):\n%s", diff)
	}

	wantExportFiles := []string{
		filepath.Join(exportOut, "google/cloud/compute/global_operations/v1/global_operations_proto_export.h"),
		filepath.Join(exportOut, "google/cloud/compute/networks/v1/networks_proto_export.h"),
		filepath.Join(exportOut, "google/cloud/compute/subnetworks/v1/subnetworks_proto_export.h"),
	}
	if diff := cmp.Diff(wantExportFiles, res.ExportFiles); diff != "" {
		t.Fatalf("ExportFiles mismatch (-want +got):\n%s", diff)
	}

	// Verify whitespace hygiene across every generated file.
	for _, p := range append(slices.Clone(res.ProtoFiles), res.ExportFiles...) {
		assertWhitespaceHygiene(t, p)
	}

	// 1. Check common_000.proto (networks-only schemas: DynamicPayload, EmptyPolicy, Network, NetworkResource).
	common000 := mustReadFile(t, filepath.Join(protoOut, "google/cloud/compute/v1/internal/common_000.proto"))
	assertContainsAll(t, "common_000.proto", common000, []string{
		"// Copyright 2026 Google LLC\n",
		"//      https://www.apache.org/licenses/LICENSE-2.0\n",
		"// file:///workspace/generator/discovery/compute_public_google_rest_v1.json\n",
		"// revision: 20261106\n",
		`package google.cloud.cpp.compute.v1;`,
		`import "google/cloud/compute/v1/internal/common_001.proto";`,
		`import "google/cloud/compute/v1/internal/common_002.proto";`,
		`import "google/protobuf/struct.proto";`,
		// DynamicPayload mappings.
		`optional google.protobuf.Value any_val = 1 [json_name = "anyVal"];`,
		`repeated google.protobuf.Struct struct_list = 2 [json_name = "structList"];`,
		`map<string, google.protobuf.Struct> struct_map = 3 [json_name = "structMap"];`,
		// Empty top-level and nested messages.
		"message EmptyPolicy {}\n",
		"  message EmptyNested {}\n",
		// Relative Markdown link rewrite + literal $ preservation (80-col wrapped).
		"// Network resource. See\n// [overview](https://cloud.google.com/compute/docs/vpc#overview).\n",
		"  // Costs $-1.75 per unit. See\n  // [pricing](https://cloud.google.com/compute/pricing).\n",
		// debug_redact = true rules (positive and negative).
		`optional string api_key = 1 [debug_redact = true, json_name = "apiKey"];`,
		`optional int32 key_count = 8 [json_name = "keyCount"];`,
		`optional string key = 1 [json_name = "key"];`,
		`optional string value = 2 [json_name = "value"];`,
		`optional string key = 1 [debug_redact = true, json_name = "key"];`,
		`optional string monkey = 14 [json_name = "monkey"];`,
		`repeated string ssh_key_list = 21`,
		`[debug_redact = true, json_name = "sshKeyList"];`,
		`repeated string ssh_keys = 22 [json_name = "sshKeys"];`,
		// BigQuery snake_case exception.
		`optional string bigquery_table = 2 [json_name = "bigQueryTable"];`,
		// String-with-format fields all stay string.
		`optional string created_at = 3 [json_name = "createdAt"];`,
		`optional string numeric_id = 15 [json_name = "numericId"];`,
		`optional string raw_blob = 17 [json_name = "rawBlob"];`,
		// Proto3 keyword field names.
		`optional string group = 7 [json_name = "group"];`,
		`optional uint32 max = 11 [json_name = "max"];`,
		`optional string message = 12 [json_name = "message"];`,
		`optional string service = 18 [json_name = "service"];`,
		// String enum comments + relative link rewrite + empty enum description without trailing space.
		"// AUTO: Automatic mode. See\n",
		"// [guide](https://cloud.google.com/compute/docs/net#auto).\n",
		"// MANUAL:\n",
		// UTF-8 byte-based 80-column wrapping splits before "tail".
		"  // Prefix " + euroRun + "\n  // tail\n",
		// Nested messages up to depth 4 (indent 2, 4, 6) with NO message-level comments above nested messages.
		"  message LevelOne {\n    message LevelTwo {\n      message LevelThree {\n        // Depth 4 leaf field.\n        optional string leaf = 1 [json_name = \"leaf\"];\n      }\n\n      // Depth 3 description on field only.\n",
	})
	if strings.Contains(common000, `import "google/protobuf/any.proto";`) {
		t.Errorf("common_000.proto unexpectedly imports google/protobuf/any.proto")
	}
	if strings.Contains(common000, "$$-1.75") {
		t.Errorf("common_000.proto doubled literal '$'")
	}

	// 2. Check common_001.proto (Operation, Status): Status.details short-circuit
	// MUST import google/protobuf/any.proto and MUST NOT import google/protobuf/struct.proto.
	common001 := mustReadFile(t, filepath.Join(protoOut, "google/cloud/compute/v1/internal/common_001.proto"))
	assertContainsAll(t, "common_001.proto", common001, []string{
		`import "google/cloud/compute/v1/internal/common_002.proto";`,
		`import "google/protobuf/any.proto";`,
		`repeated google.protobuf.Any details = 2 [json_name = "details"];`,
	})
	if strings.Contains(common001, `import "google/protobuf/struct.proto";`) {
		t.Errorf("common_001.proto must not import google/protobuf/struct.proto when Status.details short-circuits to google.protobuf.Any")
	}

	// 3. Check global_operations.proto: OperationServices excludes operation_service
	// annotation on RPCs while retaining operation_request_field and extended_operations import.
	globalOps := mustReadFile(t, filepath.Join(protoOut, "google/cloud/compute/global_operations/v1/global_operations.proto"))
	assertContainsAll(t, "global_operations.proto", globalOps, []string{
		`package google.cloud.cpp.compute.global_operations.v1;`,
		`import "google/cloud/extended_operations.proto";`,
		`option (google.api.default_host) = "compute.googleapis.com";`,
		`option (google.api.api_version) = "2026-11-01";`,
		"  option (google.api.oauth_scopes) =\n" +
			"      \"https://www.googleapis.com/auth/cloud-platform,\"\n" +
			"      \"https://www.googleapis.com/auth/compute,\"\n" +
			"      \"https://www.googleapis.com/auth/compute.readonly\";\n",
		`rpc GetOperation(GetOperationRequest)`,
		`rpc Wait(WaitRequest) returns (google.cloud.cpp.compute.v1.Operation) {`,
		`body: "*"`,
		`(google.cloud.operation_request_field) = "project"`,
	})
	if strings.Contains(globalOps, "google.cloud.operation_service") {
		t.Errorf("global_operations.proto must not emit google.cloud.operation_service because GlobalOperations is in OperationServices")
	}

	// 4. Check networks.proto: all 4 operation_service targets, PATCH updateMask,
	// {+parentName} -> {parent_name=**}, _resource body suffix deduplication, Empty RPC.
	networks := mustReadFile(t, filepath.Join(protoOut, "google/cloud/compute/networks/v1/networks.proto"))
	assertContainsAll(t, "networks.proto", networks, []string{
		`import "google/cloud/extended_operations.proto";`,
		`import "google/protobuf/empty.proto";`,
		// DeleteNetwork -> ZoneOperations + project & zone operation_request_field.
		`rpc DeleteNetwork(DeleteNetworkRequest)`,
		`option (google.cloud.operation_service) = "ZoneOperations";`,
		`(google.cloud.operation_request_field) = "zone"`,
		// InsertNetwork -> RegionOperations + NetworkResource keeps single _resource suffix.
		`rpc InsertNetwork(InsertNetworkRequest)`,
		`body: "network_resource"`,
		`option (google.cloud.operation_service) = "RegionOperations";`,
		`(google.cloud.operation_request_field) = "region"`,
		`optional google.cloud.cpp.compute.v1.NetworkResource network_resource = 1`,
		`[json_name = "__json_request_body"];`,
		// PatchNetwork -> GlobalOperations + updateMask injection + {+parentName} -> {parent_name=**}.
		`rpc PatchNetwork(PatchNetworkRequest)`,
		`patch: "/compute/v1/projects/{project}/global/{parent_name=**}/networks/{network}"`,
		`option (google.api.method_signature) =`,
		`"project,parent_name,network,update_mask,network_resource";`,
		`option (google.cloud.operation_service) = "GlobalOperations";`,
		// ResetOrg -> GlobalOrganizationOperations (81 chars wraps onto returns line).
		"  rpc ResetOrg(ResetOrgRequest)\n      returns (google.cloud.cpp.compute.v1.Operation) {\n",
		`option (google.cloud.operation_service) = "GlobalOrganizationOperations";`,
		// Ping -> Empty request and Empty response.
		`rpc Ping(google.protobuf.Empty) returns (google.protobuf.Empty) {`,
		// Relative Markdown link in RPC comment.
		`// Gets a network. See [docs](https://cloud.google.com/compute/docs/vpc).`,
	})
	if strings.Contains(networks, "network_resource_resource") {
		t.Errorf("networks.proto duplicated _resource suffix on NetworkResource request body")
	}

	// 5. Check *_proto_export.h strings.Contains matching:
	// "networks" is a substring of "subnetworks", so networks_proto_export.h MUST
	// export common_003.pb.h (Subnetwork's file) as well as common_000..002!
	networksExport := mustReadFile(t, filepath.Join(exportOut, "google/cloud/compute/networks/v1/networks_proto_export.h"))
	wantNetworksExport := `// Copyright 2026 Google LLC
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

#ifndef GOOGLE_CLOUD_CPP_GOOGLE_CLOUD_COMPUTE_NETWORKS_V1_NETWORKS_PROTO_EXPORT_H
#define GOOGLE_CLOUD_CPP_GOOGLE_CLOUD_COMPUTE_NETWORKS_V1_NETWORKS_PROTO_EXPORT_H

// IWYU pragma: begin_exports
#include "google/cloud/compute/v1/internal/common_000.pb.h"
#include "google/cloud/compute/v1/internal/common_001.pb.h"
#include "google/cloud/compute/v1/internal/common_002.pb.h"
#include "google/cloud/compute/v1/internal/common_003.pb.h"
// IWYU pragma: end_exports

#endif  // GOOGLE_CLOUD_CPP_GOOGLE_CLOUD_COMPUTE_NETWORKS_V1_NETWORKS_PROTO_EXPORT_H
`
	if diff := cmp.Diff(wantNetworksExport, networksExport); diff != "" {
		t.Errorf("networks_proto_export.h mismatch (-want +got):\n%s", diff)
	}

	subnetworksExport := mustReadFile(t, filepath.Join(exportOut, "google/cloud/compute/subnetworks/v1/subnetworks_proto_export.h"))
	assertContainsAll(t, "subnetworks_proto_export.h", subnetworksExport, []string{
		`#include "google/cloud/compute/v1/internal/common_002.pb.h"`,
		`#include "google/cloud/compute/v1/internal/common_003.pb.h"`,
	})
	if strings.Contains(subnetworksExport, "common_000.pb.h") || strings.Contains(subnetworksExport, "common_001.pb.h") {
		t.Errorf("subnetworks_proto_export.h should not include common_000 or common_001:\n%s", subnetworksExport)
	}

	// 6. Verify omitting ExportOutputDir writes zero export headers.
	noExportOut := t.TempDir()
	resNoExport, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
		DocumentBytes: []byte(docJSON),
		DocumentURL:   "file:///workspace/doc.json",
		OutputDir:     noExportOut,
		CopyrightYear: testCopyrightYear,
	})
	if err != nil {
		t.Fatalf("Generate(no export dir) failed: %v", err)
	}
	if len(resNoExport.ExportFiles) != 0 {
		t.Errorf("expected 0 ExportFiles when ExportOutputDir is empty, got %v", resNoExport.ExportFiles)
	}
}

func TestAcceptance_ExistingProtoPreservationAndEvolution(t *testing.T) {
	const longMsgName = "VeryLongExistingMessageNameThatExceedsEightyColumnsWhenCombinedWithBraceAndSpace"

	// Pre-existing proto fixture with:
	// - multi-line wrapped message header ("message\n<LongName> {")
	// - multi-line wrapped qualified field type
	// - proto3 keyword field names (message, service, group, max)
	// - existing reserved single & range numbers ("reserved 2, 4 to 6;")
	// - deleted field (old_field = 8) to be automatically reserved
	// - Any fields migrating to Struct and Value (allowed migration)
	// - nested message with preserved and deleted fields
	existingCommon000 := fmt.Sprintf(`syntax = "proto3";

package google.cloud.cpp.compute.v1;

import "google/protobuf/any.proto";

message
%s {
  reserved 2, 4 to 6;

  message NestedDetail {
    reserved 1;
    optional string kept_leaf = 3 [json_name = "keptLeaf"];
    optional string removed_leaf = 4 [json_name = "removedLeaf"];
  }

  optional string group = 13 [json_name = "group"];
  optional string max = 15 [json_name = "max"];
  optional string message = 9 [json_name = "message"];
  optional NestedDetail nested_detail = 16 [json_name = "nestedDetail"];
  optional string old_field = 8 [json_name = "oldField"];
  optional
      google.protobuf.Any payload_struct = 17 [json_name = "payloadStruct"];
  optional google.protobuf.Any payload_value = 18 [json_name = "payloadValue"];
  optional string service = 11 [json_name = "service"];
  optional google.cloud.cpp.compute.v1
      .SharedRef shared_ref = 19 [json_name = "sharedRef"];
}

message SharedRef {
  optional string id = 5 [json_name = "id"];
}
`, longMsgName)

	evolvedDoc := fmt.Sprintf(`{
		"name": "compute",
		"version": "v1",
		"revision": "20261107",
		"basePath": "/compute/v1/",
		"rootUrl": "https://compute.googleapis.com/",
		"schemas": {
			%q: {
				"id": %q,
				"type": "object",
				"properties": {
					"brandNewField": {"type": "string"},
					"group": {"type": "string"},
					"max": {"type": "string"},
					"message": {"type": "string"},
					"nestedDetail": {
						"type": "object",
						"properties": {
							"addedLeaf": {"type": "string"},
							"keptLeaf": {"type": "string"}
						}
					},
					"payloadStruct": {
						"type": "object",
						"additionalProperties": {"type": "any"}
					},
					"payloadValue": {"type": "any"},
					"service": {"type": "string"},
					"sharedRef": {"$ref": "SharedRef"}
				}
			},
			"SharedRef": {
				"id": "SharedRef",
				"type": "object",
				"properties": {
					"id": {"type": "string"}
				}
			}
		},
		"resources": {
			"widgets": {
				"methods": {
					"get": {
						"httpMethod": "GET",
						"path": "projects/{project}/widgets/{widget}",
						"parameterOrder": ["project", "widget"],
						"parameters": {
							"project": {"type": "string", "required": true},
							"widget": {"type": "string", "required": true}
						},
						"response": {"$ref": %q},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					}
				}
			}
		}
	}`, longMsgName, longMsgName, longMsgName)

	verifyPreserved := func(t *testing.T, got string) {
		t.Helper()
		assertContainsAll(t, "evolved common_000.proto", got, []string{
			// Existing reserved 2, 4, 5, 6 PLUS automatically reserved deleted field 8.
			"  reserved 2, 4, 5, 6, 8;\n",
			// New top-level field allocated at max(existing=19)+1 = 20.
			`optional string brand_new_field = 20 [json_name = "brandNewField"];`,
			// Proto3 keyword fields preserve their original numbers.
			`optional string group = 13 [json_name = "group"];`,
			`optional string max = 15 [json_name = "max"];`,
			`optional string message = 9 [json_name = "message"];`,
			`optional string service = 11 [json_name = "service"];`,
			// Any -> Struct and Any -> Value allowed migrations preserve numbers 17 and 18.
			"  map<string, google.protobuf.Struct> payload_struct = 17\n      [json_name = \"payloadStruct\"];\n",
			"  optional google.protobuf.Value payload_value = 18\n      [json_name = \"payloadValue\"];\n",
			// Multi-line qualified field type preserved number 19.
			`optional SharedRef shared_ref = 19 [json_name = "sharedRef"];`,
			// Nested message preserves reserved 1 + adds deleted field 4, keeps kept_leaf=3, assigns added_leaf=5.
			"    reserved 1, 4;\n",
			`optional string added_leaf = 5 [json_name = "addedLeaf"];`,
			`optional string kept_leaf = 3 [json_name = "keptLeaf"];`,
			// SharedRef preserves id = 5.
			`optional string id = 5 [json_name = "id"];`,
		})
	}

	t.Run("read-only ExistingProtoDir into separate empty OutputDir", func(t *testing.T) {
		existingDir := t.TempDir()
		existingFile := filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto")
		mustWriteFile(t, existingFile, existingCommon000)

		outDir := t.TempDir()
		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(evolvedDoc),
			DocumentURL:      "file:///workspace/evolved.json",
			OutputDir:        outDir,
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		})
		if err != nil {
			t.Fatalf("Generate() failed: %v", err)
		}

		got := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/v1/internal/common_000.proto"))
		verifyPreserved(t, got)

		// ExistingProtoDir must remain untouched.
		if after := mustReadFile(t, existingFile); after != existingCommon000 {
			t.Errorf("read-only ExistingProtoDir file was modified")
		}
	})

	t.Run("in-place ExistingProtoDir equals OutputDir", func(t *testing.T) {
		inPlaceDir := t.TempDir()
		protoPath := filepath.Join(inPlaceDir, "google/cloud/compute/v1/internal/common_000.proto")
		mustWriteFile(t, protoPath, existingCommon000)

		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(evolvedDoc),
			DocumentURL:      "file:///workspace/evolved.json",
			OutputDir:        inPlaceDir,
			ExistingProtoDir: inPlaceDir,
			CopyrightYear:    testCopyrightYear,
		})
		if err != nil {
			t.Fatalf("in-place Generate() failed: %v", err)
		}

		got := mustReadFile(t, protoPath)
		verifyPreserved(t, got)
	})

	t.Run("breaking type changes rejected including map key type change", func(t *testing.T) {
		tests := []struct {
			name          string
			existingProto string
			doc           string
		}{
			{
				name: "scalar type change string to int32",
				existingProto: `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message Item {
  optional string count = 1 [json_name = "count"];
}
`,
				doc: minimalItemDoc(`"count": {"type": "integer", "format": "int32"}`),
			},
			{
				name: "optional to repeated change",
				existingProto: `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message Item {
  optional string tags = 1 [json_name = "tags"];
}
`,
				doc: minimalItemDoc(`"tags": {"type": "array", "items": {"type": "string"}}`),
			},
			{
				name: "map key type change int32 to string",
				existingProto: `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message Item {
  map<int32, string> labels = 1 [json_name = "labels"];
}
`,
				doc: minimalItemDoc(`"labels": {"type": "object", "additionalProperties": {"type": "string"}}`),
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				existingDir := t.TempDir()
				mustWriteFile(t, filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto"), tc.existingProto)

				_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
					DocumentBytes:    []byte(tc.doc),
					DocumentURL:      "file:///workspace/breaking.json",
					OutputDir:        t.TempDir(),
					ExistingProtoDir: existingDir,
					CopyrightYear:    testCopyrightYear,
				})
				if err == nil {
					t.Fatalf("expected breaking type change error for %s, got nil", tc.name)
				}
			})
		}
	})

	t.Run("malformed existing proto syntax returns explicit error", func(t *testing.T) {
		existingDir := t.TempDir()
		malformed := "syntax = \"proto3\";\npackage google.cloud.cpp.compute.v1;\nmessage Item {\n  optional string broken = \"unterminated\n}\n"
		mustWriteFile(t, filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto"), malformed)

		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(minimalItemDoc(`"name": {"type": "string"}`)),
			DocumentURL:      "file:///workspace/doc.json",
			OutputDir:        t.TempDir(),
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		})
		if err == nil {
			t.Fatalf("expected syntax error for malformed existing proto, got nil")
		}
	})

	t.Run("escaping imports in existing protos do not read outside ExistingProtoDir", func(t *testing.T) {
		parentDir := t.TempDir()
		outsideProto := filepath.Join(parentDir, "outside.proto")
		mustWriteFile(t, outsideProto, `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message Item {
  optional string name = 99 [json_name = "name"];
}
`)

		existingDir := filepath.Join(parentDir, "existing")
		mustWriteFile(t, filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto"), `syntax = "proto3";
package google.cloud.cpp.compute.v1;
import "../../../../../../outside.proto";
import "`+outsideProto+`";
import "escape_link.proto";
message Unrelated {
  optional string other = 1 [json_name = "other"];
}
`)
		if err := os.Symlink(outsideProto, filepath.Join(existingDir, "escape_link.proto")); err != nil {
			t.Fatalf("Symlink() failed: %v", err)
		}

		outDir := t.TempDir()
		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(minimalItemDoc(`"name": {"type": "string"}`)),
			DocumentURL:      "file:///workspace/doc.json",
			OutputDir:        outDir,
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		})
		if err != nil {
			t.Fatalf("Generate() failed on proto with escaping imports: %v", err)
		}
		// Escaping imports MUST be skipped without reading outside.proto
		// (name must be allocated 1, never 99).
		got := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/v1/internal/common_000.proto"))
		if strings.Contains(got, "name = 99") {
			t.Fatalf("existing proto import escaped ExistingProtoDir and loaded field number 99:\n%s", got)
		}
		if !strings.Contains(got, `optional string name = 1 [json_name = "name"];`) {
			t.Fatalf("expected name = 1 when escaping imports are skipped, got:\n%s", got)
		}
	})

	t.Run("reserved to max preserved when unchanged and rejects new field inside max range", func(t *testing.T) {
		existingProto := `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message Item {
  reserved 1, 3 to 5, 10 to max;
  optional string name = 9 [json_name = "name"];
}
`
		existingDir := t.TempDir()
		mustWriteFile(t, filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto"), existingProto)

		// Unchanged fields: reserved 1, 3 to 5, 10 to max; is preserved intact.
		outDir := t.TempDir()
		if _, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(minimalItemDoc(`"name": {"type": "string"}`)),
			DocumentURL:      "file:///workspace/doc.json",
			OutputDir:        outDir,
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		}); err != nil {
			t.Fatalf("Generate() with unchanged fields and reserved to max failed: %v", err)
		}
		got := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/v1/internal/common_000.proto"))
		assertContainsAll(t, "reserved to max common_000.proto", got, []string{
			"  reserved 1, 3, 4, 5, 10 to max;\n",
			`optional string name = 9 [json_name = "name"];`,
		})

		// Adding a new field would allocate 10, which falls inside 10..max -> error.
		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(minimalItemDoc(`"extra": {"type": "string"}, "name": {"type": "string"}`)),
			DocumentURL:      "file:///workspace/doc.json",
			OutputDir:        t.TempDir(),
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		})
		if err == nil {
			t.Fatalf("expected error allocating new field inside reserved 10 to max range, got nil")
		}
		if !strings.Contains(err.Error(), "reserved") && !strings.Contains(err.Error(), "max") && !strings.Contains(err.Error(), "field number") {
			t.Errorf("unexpected error allocating inside reserved to max: %v", err)
		}
	})

	t.Run("invalid reserved 0 rejected with error", func(t *testing.T) {
		existingDir := t.TempDir()
		mustWriteFile(t, filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto"), `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message Item {
  reserved 0;
  optional string name = 1 [json_name = "name"];
}
`)
		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(minimalItemDoc(`"name": {"type": "string"}`)),
			DocumentURL:      "file:///workspace/doc.json",
			OutputDir:        t.TempDir(),
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		})
		if err == nil {
			t.Fatalf("expected error for invalid reserved 0, got nil")
		}
		if !strings.Contains(err.Error(), "0") && !strings.Contains(err.Error(), "reserved") {
			t.Errorf("unexpected error for invalid reserved 0: %v", err)
		}
	})

	t.Run("escaped newline in existing proto string literal rejected with error", func(t *testing.T) {
		existingDir := t.TempDir()
		malformed := "syntax = \"proto3\";\npackage google.cloud.cpp.compute.v1;\nmessage Item {\n  optional string name = 1 [json_name = \"line1\\\nline2\"];\n}\n"
		mustWriteFile(t, filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto"), malformed)

		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(minimalItemDoc(`"name": {"type": "string"}`)),
			DocumentURL:      "file:///workspace/doc.json",
			OutputDir:        t.TempDir(),
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		})
		if err == nil {
			t.Fatalf("expected error for escaped newline in string literal, got nil")
		}
	})

	t.Run("new field number skips protobuf reserved range 19000..19999", func(t *testing.T) {
		existingDir := t.TempDir()
		mustWriteFile(t, filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto"), `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message Item {
  optional string existing = 18999 [json_name = "existing"];
}
`)
		outDir := t.TempDir()
		if _, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(minimalItemDoc(`"added": {"type": "string"}, "existing": {"type": "string"}`)),
			DocumentURL:      "file:///workspace/doc.json",
			OutputDir:        outDir,
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		}); err != nil {
			t.Fatalf("Generate() failed skipping 19000..19999: %v", err)
		}
		got := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/v1/internal/common_000.proto"))
		assertContainsAll(t, "skipped 19000..19999 common_000.proto", got, []string{
			`optional string added = 20000 [json_name = "added"];`,
			`optional string existing = 18999 [json_name = "existing"];`,
		})
	})

	t.Run("field whose message type is named optional parsed cleanly", func(t *testing.T) {
		existingDir := t.TempDir()
		mustWriteFile(t, filepath.Join(existingDir, "google/cloud/compute/v1/internal/common_000.proto"), `syntax = "proto3";
package google.cloud.cpp.compute.v1;
message optional {
  optional string v = 1 [json_name = "v"];
}
message Item {
  optional x = 7 [json_name = "x"];
}
`)
		doc := `{
			"name": "compute",
			"version": "v1",
			"revision": "20261106",
			"basePath": "/compute/v1/",
			"rootUrl": "https://compute.googleapis.com/",
			"schemas": {
				"Item": {
					"id": "Item",
					"type": "object",
					"properties": {
						"x": {"$ref": "optional", "required": true}
					}
				},
				"optional": {
					"id": "optional",
					"type": "object",
					"properties": {
						"v": {"type": "string"}
					}
				}
			},
			"resources": {
				"items": {
					"methods": {
						"get": {
							"httpMethod": "GET",
							"path": "projects/{project}/items/{item}",
							"parameterOrder": ["project", "item"],
							"parameters": {
								"item": {"type": "string", "required": true},
								"project": {"type": "string", "required": true}
							},
							"response": {"$ref": "Item"},
							"scopes": ["https://www.googleapis.com/auth/compute"]
						}
					}
				}
			}
		}`
		outDir := t.TempDir()
		if _, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:    []byte(doc),
			DocumentURL:      "file:///workspace/doc.json",
			OutputDir:        outDir,
			ExistingProtoDir: existingDir,
			CopyrightYear:    testCopyrightYear,
		}); err != nil {
			t.Fatalf("Generate() failed with message type named optional: %v", err)
		}
		got := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/v1/internal/common_000.proto"))
		assertContainsAll(t, "optional-typed field common_000.proto", got, []string{
			`optional x = 7 [(google.api.field_behavior) = REQUIRED, json_name = "x"];`,
		})
	})
}

func TestAcceptance_Formatting80ColumnInvariants(t *testing.T) {
	const (
		longNonEmptyMsg = "VeryLongMessageNameThatExceedsTheEightyColumnLimitForNonEmptyMessageDeclarations"
		longEmptyMsg    = "VeryLongEmptyMessageNameThatExceedsTheEightyColumnLimitForEmptyMessageDeclarations"
		longMapValMsg   = "ExtremelyLongMapValueMessageNameForTestingMultiLineMapFieldWrappingInProtoFormat"
	)

	docJSON := fmt.Sprintf(`{
		"name": "compute",
		"version": "v1",
		"revision": "20261106",
		"basePath": "/compute/v1/",
		"rootUrl": "https://compute.googleapis.com/",
		"schemas": {
			%q: {
				"id": %q,
				"type": "object",
				"properties": {}
			},
			%q: {
				"id": %q,
				"type": "object",
				"properties": {
					"id": {"type": "string"}
				}
			},
			%q: {
				"id": %q,
				"type": "object",
				"properties": {
					"longMapField": {
						"type": "object",
						"additionalProperties": {"$ref": %q}
					},
					"longQualifiedRef": {
						"$ref": %q
					},
					"multiOptionRedactedKey": {
						"type": "string",
						"required": true
					}
				}
			}
		},
		"resources": {
			"singleLongScopeService": {
				"methods": {
					"get": {
						"apiVersion": "2026-11-01",
						"httpMethod": "GET",
						"path": "projects/{project}/regions/{region}/singleLongScopeService/{resourceName}/with/extra/long/path/segment/that/exceeds/eighty/columns",
						"parameterOrder": ["project", "region", "resourceName", "extraLongParameterNameOne", "extraLongParameterNameTwo"],
						"parameters": {
							"extraLongParameterNameOne": {"type": "string", "required": true},
							"extraLongParameterNameTwo": {"type": "string", "required": true},
							"project": {"type": "string", "required": true},
							"region": {"type": "string", "required": true},
							"resourceName": {"type": "string", "required": true}
						},
						"response": {"$ref": %q},
						"scopes": ["https://www.googleapis.com/auth/compute.very.long.single.scope.exceeding.eighty.columns"]
					},
					"performExtremelyLongRpcOperationNameForWrappingVerification": {
						"apiVersion": "2026-11-01",
						"httpMethod": "POST",
						"path": "projects/{project}/perform",
						"parameterOrder": ["project"],
						"parameters": {
							"project": {"type": "string", "required": true}
						},
						"request": {"$ref": %q},
						"response": {"$ref": %q},
						"scopes": ["https://www.googleapis.com/auth/compute.very.long.single.scope.exceeding.eighty.columns"]
					}
				}
			},
			"shortScopeService": {
				"methods": {
					"get": {
						"httpMethod": "GET",
						"path": "short",
						"parameterOrder": ["id"],
						"parameters": {
							"id": {"type": "string", "required": true}
						},
						"response": {"$ref": %q},
						"scopes": ["https://example.com/s"]
					}
				}
			}
		}
	}`,
		longEmptyMsg, longEmptyMsg,
		longMapValMsg, longMapValMsg,
		longNonEmptyMsg, longNonEmptyMsg,
		longMapValMsg, longMapValMsg,
		longNonEmptyMsg,
		longNonEmptyMsg, longNonEmptyMsg,
		longEmptyMsg,
	)

	outDir := t.TempDir()
	res, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
		DocumentBytes: []byte(docJSON),
		DocumentURL:   "file:///workspace/format.json",
		OutputDir:     outDir,
		CopyrightYear: testCopyrightYear,
	})
	if err != nil {
		t.Fatalf("Generate() failed: %v", err)
	}

	for _, p := range res.ProtoFiles {
		assertWhitespaceHygiene(t, p)
	}

	// In ASCII schema-key order:
	// 1. ExtremelyLongMapValue... (singleLongScopeService) -> common_000.proto
	// 2. VeryLongEmptyMessage...  (shortScopeService)      -> common_001.proto
	// 3. VeryLongMessageName...   (singleLongScopeService) -> common_000.proto
	common000 := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/v1/internal/common_000.proto"))
	assertContainsAll(t, "common_000.proto", common000, []string{
		// Long non-empty message header wraps cleanly onto next line.
		"message\n" + longNonEmptyMsg + " {\n",
		// Long map field wraps after map<string,.
		"  map<string,\n      " + longMapValMsg + ">\n      long_map_field = 1 [json_name = \"longMapField\"];\n",
		// Long non-map field with introducer wraps introducer and type.
		"  optional\n      " + longMapValMsg + "\n          long_qualified_ref = 2 [json_name = \"longQualifiedRef\"];\n",
		// Multi-option field exceeding 80 cols expands into multiline bracket block.
		"  string multi_option_redacted_key = 3 [\n" +
			"    (google.api.field_behavior) = REQUIRED,\n" +
			"    debug_redact = true,\n" +
			"    json_name = \"multiOptionRedactedKey\"\n" +
			"  ];\n",
	})

	common001 := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/v1/internal/common_001.proto"))
	assertContainsAll(t, "common_001.proto", common001, []string{
		"message\n" + longEmptyMsg + " {}\n",
	})

	// Verify long single oauth_scope, long method_signature, long rpc headers,
	// long qualified field in request message, and non-wrapping HTTP path line.
	longSvc := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/single_long_scope_service/v1/single_long_scope_service.proto"))
	assertContainsAll(t, "single_long_scope_service.proto", longSvc, []string{
		// Single oauth_scope > 80 cols wraps to 6-space indent.
		"  option (google.api.oauth_scopes) =\n" +
			"      \"https://www.googleapis.com/auth/compute.very.long.single.scope.exceeding.eighty.columns\";\n",
		// HTTP rule line NEVER wraps even when > 80 cols.
		`      get: "/compute/v1/projects/{project}/regions/{region}/singleLongScopeService/{resource_name}/with/extra/long/path/segment/that/exceeds/eighty/columns"`,
		// Long method_signature wraps to 8-space indent without splitting string.
		"    option (google.api.method_signature) =\n" +
			"        \"project,region,resource_name,extra_long_parameter_name_one,extra_long_parameter_name_two\";\n",
		// Long RPC with len(l1) > 80 wraps request and qualified response type.
		"  rpc PerformExtremelyLongRpcOperationNameForWrappingVerification(\n" +
			"      PerformExtremelyLongRpcOperationNameForWrappingVerificationRequest)\n" +
			"      returns (google.cloud.cpp.compute.v1\n" +
			"                   ." + longNonEmptyMsg + ") {\n",
		// Long qualified field type in request message splits at last '.' with 4-space continuation and 8-space field name.
		"  optional google.cloud.cpp.compute.v1\n" +
			"      ." + longNonEmptyMsg + "\n",
	})

	// Verify single short oauth_scope stays on a single line.
	shortSvc := mustReadFile(t, filepath.Join(outDir, "google/cloud/compute/short_scope_service/v1/short_scope_service.proto"))
	assertContainsAll(t, "short_scope_service.proto", shortSvc, []string{
		"  option (google.api.oauth_scopes) = \"https://example.com/s\";\n",
	})
}

func TestAcceptance_ErrorHandlingAndSecurityContainment(t *testing.T) {
	t.Run("validation and malformed document errors", func(t *testing.T) {
		tests := []struct {
			name string
			opts func(t *testing.T) *discoveryproto.Options
		}{
			{
				name: "nil options",
				opts: func(*testing.T) *discoveryproto.Options { return nil },
			},
			{
				name: "missing OutputDir",
				opts: func(*testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(minimalItemDoc(`"id": {"type": "string"}`)),
						DocumentURL:   "file:///workspace/doc.json",
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "missing DocumentPath and DocumentBytes",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "missing DocumentURL with DocumentBytes",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(minimalItemDoc(`"id": {"type": "string"}`)),
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "malformed JSON",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(`{"name":`),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "non-object JSON",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(`["not", "an", "object"]`),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "missing name",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(`{"version":"v1","basePath":"/x/v1/","rootUrl":"https://x.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"get":{"httpMethod":"GET","path":"r","scopes":["s"]}}}}}`),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "missing version",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(`{"name":"compute","basePath":"/x/v1/","rootUrl":"https://x.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"get":{"httpMethod":"GET","path":"r","scopes":["s"]}}}}}`),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "missing basePath",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(`{"name":"compute","version":"v1","rootUrl":"https://x.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"get":{"httpMethod":"GET","path":"r","scopes":["s"]}}}}}`),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "invalid rootUrl without https scheme",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(`{"name":"compute","version":"v1","basePath":"/compute/v1/","rootUrl":"http://compute.googleapis.com/","schemas":{},"resources":{"r":{"methods":{"get":{"httpMethod":"GET","path":"r","scopes":["s"]}}}}}`),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "missing schemas key",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(`{"name":"compute","version":"v1","basePath":"/compute/v1/","rootUrl":"https://compute.googleapis.com/","resources":{"r":{"methods":{"get":{"httpMethod":"GET","path":"r","scopes":["s"]}}}}}`),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "missing resources key",
				opts: func(t *testing.T) *discoveryproto.Options {
					return &discoveryproto.Options{
						DocumentBytes: []byte(`{"name":"compute","version":"v1","basePath":"/compute/v1/","rootUrl":"https://compute.googleapis.com/","schemas":{}}`),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "apiVersion mismatch across methods in resource",
				opts: func(t *testing.T) *discoveryproto.Options {
					doc := `{
						"name": "compute",
						"version": "v1",
						"basePath": "/compute/v1/",
						"rootUrl": "https://compute.googleapis.com/",
						"schemas": {},
						"resources": {
							"widgets": {
								"methods": {
									"get": {"apiVersion": "2026-01-01", "httpMethod": "GET", "path": "a", "scopes": ["s"]},
									"list": {"apiVersion": "2026-02-01", "httpMethod": "GET", "path": "b", "scopes": ["s"]}
								}
							}
						}
					}`
					return &discoveryproto.Options{
						DocumentBytes: []byte(doc),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "unknown schema $ref target",
				opts: func(t *testing.T) *discoveryproto.Options {
					doc := minimalItemDoc(`"missing": {"$ref": "DoesNotExist"}`)
					return &discoveryproto.Options{
						DocumentBytes: []byte(doc),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
			{
				name: "unknown method response $ref",
				opts: func(t *testing.T) *discoveryproto.Options {
					doc := `{
						"name": "compute",
						"version": "v1",
						"basePath": "/compute/v1/",
						"rootUrl": "https://compute.googleapis.com/",
						"schemas": {},
						"resources": {
							"widgets": {
								"methods": {
									"get": {"httpMethod": "GET", "path": "w", "response": {"$ref": "NoSuchSchema"}, "scopes": ["s"]}
								}
							}
						}
					}`
					return &discoveryproto.Options{
						DocumentBytes: []byte(doc),
						DocumentURL:   "file:///workspace/doc.json",
						OutputDir:     t.TempDir(),
						CopyrightYear: testCopyrightYear,
					}
				},
			},
		}

		for _, tc := range tests {
			t.Run(tc.name, func(t *testing.T) {
				if _, err := discoveryproto.Generate(t.Context(), tc.opts(t)); err == nil {
					t.Fatalf("expected error for %s, got nil", tc.name)
				}
			})
		}
	})

	t.Run("path traversal in document names rejected for OutputDir and ExportOutputDir", func(t *testing.T) {
		traversalDocs := []struct {
			name string
			doc  string
		}{
			{
				name: "traversal in productName",
				doc:  strings.Replace(minimalItemDoc(`"id":{"type":"string"}`), `"name": "compute"`, `"name": "../../escape"`, 1),
			},
			{
				name: "traversal in version",
				doc:  strings.Replace(minimalItemDoc(`"id":{"type":"string"}`), `"version": "v1"`, `"version": "../../v1"`, 1),
			},
			{
				name: "traversal in resourceName",
				doc:  strings.Replace(minimalItemDoc(`"id":{"type":"string"}`), `"items": {`, `"../../../escape": {`, 1),
			},
		}

		for _, tc := range traversalDocs {
			t.Run(tc.name, func(t *testing.T) {
				_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
					DocumentBytes:   []byte(tc.doc),
					DocumentURL:     "file:///workspace/doc.json",
					OutputDir:       t.TempDir(),
					ExportOutputDir: t.TempDir(),
					CopyrightYear:   testCopyrightYear,
				})
				if err == nil {
					t.Fatalf("expected containment error for %s, got nil", tc.name)
				}
			})
		}
	})

	t.Run("symlink escape inside OutputDir rejected", func(t *testing.T) {
		outsideDir := t.TempDir()
		outDir := t.TempDir()
		linkParent := filepath.Join(outDir, "google/cloud/compute/v1")
		if err := os.MkdirAll(linkParent, 0o755); err != nil {
			t.Fatalf("MkdirAll() failed: %v", err)
		}
		if err := os.Symlink(outsideDir, filepath.Join(linkParent, "internal")); err != nil {
			t.Fatalf("Symlink() failed: %v", err)
		}

		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes: []byte(minimalItemDoc(`"id":{"type":"string"}`)),
			DocumentURL:   "file:///workspace/doc.json",
			OutputDir:     outDir,
			CopyrightYear: testCopyrightYear,
		})
		if err == nil {
			t.Fatalf("expected error when OutputDir contains symlink escaping root, got nil")
		}
		assertDirEmpty(t, outsideDir)
	})

	t.Run("symlink escape inside ExportOutputDir rejected", func(t *testing.T) {
		outsideDir := t.TempDir()
		exportDir := t.TempDir()
		linkParent := filepath.Join(exportDir, "google/cloud/compute/items")
		if err := os.MkdirAll(linkParent, 0o755); err != nil {
			t.Fatalf("MkdirAll() failed: %v", err)
		}
		if err := os.Symlink(outsideDir, filepath.Join(linkParent, "v1")); err != nil {
			t.Fatalf("Symlink() failed: %v", err)
		}

		_, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
			DocumentBytes:   []byte(minimalItemDoc(`"id":{"type":"string"}`)),
			DocumentURL:     "file:///workspace/doc.json",
			OutputDir:       t.TempDir(),
			ExportOutputDir: exportDir,
			CopyrightYear:   testCopyrightYear,
		})
		if err == nil {
			t.Fatalf("expected error when ExportOutputDir contains symlink escaping root, got nil")
		}
		assertDirEmpty(t, outsideDir)
	})

	t.Run("cancelled context returns context.Canceled without writing files", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		outDir := t.TempDir()
		exportDir := t.TempDir()
		_, err := discoveryproto.Generate(ctx, &discoveryproto.Options{
			DocumentBytes:   []byte(minimalItemDoc(`"id":{"type":"string"}`)),
			DocumentURL:     "file:///workspace/doc.json",
			OutputDir:       outDir,
			ExportOutputDir: exportDir,
			CopyrightYear:   testCopyrightYear,
		})
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context.Canceled, got: %v", err)
		}
		assertDirEmpty(t, outDir)
		assertDirEmpty(t, exportDir)
	})
}

// TestComputeDiscoveryByteForByteEquivalence verifies end-to-end byte-for-byte
// equivalence against the real Compute Discovery document and reference files
// when COMPUTE_DISCOVERY_DOC, COMPUTE_REFERENCE_PROTOS_DIR, and
// COMPUTE_REFERENCE_EXPORT_DIR are set in the environment.
func TestComputeDiscoveryByteForByteEquivalence(t *testing.T) {
	docPath := os.Getenv("COMPUTE_DISCOVERY_DOC")
	refProtosDir := os.Getenv("COMPUTE_REFERENCE_PROTOS_DIR")
	refExportDir := os.Getenv("COMPUTE_REFERENCE_EXPORT_DIR")
	if docPath == "" || refProtosDir == "" || refExportDir == "" {
		t.Skip("set COMPUTE_DISCOVERY_DOC, COMPUTE_REFERENCE_PROTOS_DIR, and COMPUTE_REFERENCE_EXPORT_DIR to run full Compute equivalence test")
	}

	protoOutDir := t.TempDir()
	exportOutDir := t.TempDir()

	res, err := discoveryproto.Generate(t.Context(), &discoveryproto.Options{
		DocumentPath:     docPath,
		DocumentURL:      "file:///workspace/generator/discovery/compute_public_google_rest_v1.json",
		OutputDir:        protoOutDir,
		ExistingProtoDir: refProtosDir,
		ExportOutputDir:  exportOutDir,
		CopyrightYear:    testCopyrightYear,
		OperationServices: []string{
			"GlobalOperations",
			"GlobalOrganizationOperations",
			"RegionOperations",
			"ZoneOperations",
		},
	})
	if err != nil {
		t.Fatalf("discoveryproto.Generate() failed: %v", err)
	}

	if res.ProductName != "compute" || res.Version != "v1" {
		t.Fatalf("unexpected Result product/version: %q/%q", res.ProductName, res.Version)
	}
	if len(res.ProtoFiles) != 320 {
		t.Errorf("len(res.ProtoFiles) = %d, want 320", len(res.ProtoFiles))
	}
	if len(res.ExportFiles) != 131 {
		t.Errorf("len(res.ExportFiles) = %d, want 131", len(res.ExportFiles))
	}

	// Verify exact total regular files written in brand-new output dirs (no stray files).
	allGeneratedProtos := collectRelativeFiles(t, protoOutDir, "")
	if len(allGeneratedProtos) != 320 {
		t.Errorf("total files written to protoOutDir = %d, want 320", len(allGeneratedProtos))
	}
	allGeneratedExports := collectRelativeFiles(t, exportOutDir, "")
	if len(allGeneratedExports) != 131 {
		t.Errorf("total files written to exportOutDir = %d, want 131", len(allGeneratedExports))
	}

	// Compare all 320 .proto files under google/cloud/compute byte-for-byte.
	genComputeProtosDir := filepath.Join(protoOutDir, "google/cloud/compute")
	refComputeProtosDir := filepath.Join(refProtosDir, "google/cloud/compute")
	compareDirectoryTrees(t, "compute .proto", refComputeProtosDir, genComputeProtosDir, ".proto", 320)

	// Compare all 131 *_proto_export.h headers byte-for-byte.
	// Accept COMPUTE_REFERENCE_EXPORT_DIR pointing either directly at
	// .../google/cloud/compute or at the repository root containing it.
	refComputeExportDir := refExportDir
	if nested := filepath.Join(refExportDir, "google/cloud/compute"); dirExists(nested) {
		refComputeExportDir = nested
	}
	genComputeExportDir := filepath.Join(exportOutDir, "google/cloud/compute")
	compareDirectoryTrees(t, "compute *_proto_export.h", refComputeExportDir, genComputeExportDir, "_proto_export.h", 131)
}

func minimalItemDoc(propertiesJSON string) string {
	return fmt.Sprintf(`{
		"name": "compute",
		"version": "v1",
		"revision": "20261106",
		"basePath": "/compute/v1/",
		"rootUrl": "https://compute.googleapis.com/",
		"schemas": {
			"Item": {
				"id": "Item",
				"type": "object",
				"properties": {
					%s
				}
			}
		},
		"resources": {
			"items": {
				"methods": {
					"get": {
						"httpMethod": "GET",
						"path": "projects/{project}/items/{item}",
						"parameterOrder": ["project", "item"],
						"parameters": {
							"item": {"type": "string", "required": true},
							"project": {"type": "string", "required": true}
						},
						"response": {"$ref": "Item"},
						"scopes": ["https://www.googleapis.com/auth/compute"]
					}
				}
			}
		}
	}`, propertiesJSON)
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("os.ReadFile(%q) failed: %v", path, err)
	}
	return string(b)
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("os.MkdirAll(%q) failed: %v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("os.WriteFile(%q) failed: %v", path, err)
	}
}

func assertContainsAll(t *testing.T, label, content string, substrings []string) {
	t.Helper()
	for _, sub := range substrings {
		if !strings.Contains(content, sub) {
			t.Errorf("%s missing expected substring:\n%q\n--- full content ---\n%s", label, sub, content)
		}
	}
}

func assertWhitespaceHygiene(t *testing.T, path string) {
	t.Helper()
	data := mustReadFile(t, path)
	if !strings.HasSuffix(data, "\n") {
		t.Errorf("%s does not end with a newline", path)
	}
	if strings.HasSuffix(data, "\n\n") {
		t.Errorf("%s ends with multiple trailing newlines", path)
	}
	lines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
	for i, line := range lines {
		if strings.HasSuffix(line, " ") || strings.HasSuffix(line, "\t") {
			t.Errorf("%s:%d has trailing horizontal whitespace: %q", path, i+1, line)
		}
	}
}

func assertDirEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("os.ReadDir(%q) failed: %v", dir, err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected directory %q to remain empty, found %d entries", dir, len(entries))
	}
}

func dirExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func collectRelativeFiles(t *testing.T, root, suffix string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if suffix != "" && !strings.HasSuffix(d.Name(), suffix) {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatalf("filepath.WalkDir(%q) failed: %v", root, err)
	}
	slices.Sort(files)
	return files
}

func compareDirectoryTrees(t *testing.T, label, refDir, genDir, suffix string, wantCount int) {
	t.Helper()

	refFiles := collectRelativeFiles(t, refDir, suffix)
	genFiles := collectRelativeFiles(t, genDir, suffix)

	if len(refFiles) != wantCount {
		t.Fatalf("%s reference file count = %d, want %d (dir=%s)", label, len(refFiles), wantCount, refDir)
	}
	if len(genFiles) != wantCount {
		t.Fatalf("%s generated file count = %d, want %d (dir=%s)", label, len(genFiles), wantCount, genDir)
	}
	if diff := cmp.Diff(refFiles, genFiles); diff != "" {
		t.Fatalf("%s file set mismatch (-ref +gen):\n%s", label, diff)
	}

	mismatches := 0
	for _, rel := range refFiles {
		refBytes, err := os.ReadFile(filepath.Join(refDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read reference %s: %v", rel, err)
		}
		genBytes, err := os.ReadFile(filepath.Join(genDir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read generated %s: %v", rel, err)
		}
		if !bytes.Equal(refBytes, genBytes) {
			mismatches++
			if mismatches <= 5 {
				t.Errorf("%s byte mismatch in %s (-ref +gen):\n%s", label, rel, cmp.Diff(string(refBytes), string(genBytes)))
			}
		}
	}
	if mismatches > 0 {
		t.Fatalf("%s had %d file(s) with byte differences out of %d", label, mismatches, wantCount)
	}
}
