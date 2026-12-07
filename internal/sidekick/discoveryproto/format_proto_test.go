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

func TestFormatProto_MessageAndOptions(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "empty input",
			input: "",
			want:  "\n",
		},
		{
			name:  "trailing whitespace stripped and never-wrap lines preserved",
			input: "// " + "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa   \nsyntax = \"proto3\";   \npackage google.cloud.cpp.compute.very_long_resource_name_that_exceeds_eighty_columns.v1;\nimport \"google/cloud/compute/v1/internal/very_long_import_path_that_exceeds_eighty_columns.proto\";\n  reserved 1, 2, 3;\n",
			want:  "// aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\nsyntax = \"proto3\";\npackage google.cloud.cpp.compute.very_long_resource_name_that_exceeds_eighty_columns.v1;\nimport \"google/cloud/compute/v1/internal/very_long_import_path_that_exceeds_eighty_columns.proto\";\n  reserved 1, 2, 3;\n",
		},
		{
			name:  "short message stays single line",
			input: "message Short {\n}\nmessage Empty {}\n",
			want:  "message Short {\n}\nmessage Empty {}\n",
		},
		{
			name:  "long non-empty message wraps",
			input: "message CapacityAdviceRequestInstanceFlexibilityPolicyInstanceSelectionAttachedDisk {\n}\n",
			want:  "message\nCapacityAdviceRequestInstanceFlexibilityPolicyInstanceSelectionAttachedDisk {\n}\n",
		},
		{
			name:  "long empty message wraps",
			input: "message VeryLongEmptyMessageNameExceedingEightyColumnsTotalLengthWithBracesIncluded {}\n",
			want:  "message\nVeryLongEmptyMessageNameExceedingEightyColumnsTotalLengthWithBracesIncluded {}\n",
		},
		{
			name:  "short single oauth_scope stays single line",
			input: "  option (google.api.oauth_scopes) = \"https://www.googleapis.com/auth/compute\";\n",
			want:  "  option (google.api.oauth_scopes) = \"https://www.googleapis.com/auth/compute\";\n",
		},
		{
			name:  "long single oauth_scope wraps",
			input: "  option (google.api.oauth_scopes) = \"https://www.googleapis.com/auth/compute.readonly.extended\";\n",
			want:  "  option (google.api.oauth_scopes) =\n      \"https://www.googleapis.com/auth/compute.readonly.extended\";\n",
		},
		{
			name:  "short method_signature stays single line",
			input: "    option (google.api.method_signature) = \"project,zone\";\n",
			want:  "    option (google.api.method_signature) = \"project,zone\";\n",
		},
		{
			name:  "long method_signature wraps",
			input: "    option (google.api.method_signature) = \"project,zone,instance,network_interface\";\n",
			want:  "    option (google.api.method_signature) =\n        \"project,zone,instance,network_interface\";\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := formatProto(test.input)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("formatProto() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFormatProto_RPCHeaders(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "single line rpc",
			input: "  rpc DeleteOperation(DeleteOperationRequest) returns (google.protobuf.Empty) {\n",
			want:  "  rpc DeleteOperation(DeleteOperationRequest) returns (google.protobuf.Empty) {\n",
		},
		{
			name:  "wrap before returns",
			input: "  rpc GetAcceleratorType(GetAcceleratorTypeRequest) returns (google.cloud.cpp.compute.v1.AcceleratorType) {\n",
			want:  "  rpc GetAcceleratorType(GetAcceleratorTypeRequest)\n      returns (google.cloud.cpp.compute.v1.AcceleratorType) {\n",
		},
		{
			name:  "wrap after returns open paren when resp exceeds 62 chars",
			input: "  rpc GetEffectiveFirewalls(GetEffectiveFirewallsRequest) returns (google.cloud.cpp.compute.v1.InstancesGetEffectiveFirewallsResponse) {\n",
			want:  "  rpc GetEffectiveFirewalls(GetEffectiveFirewallsRequest) returns (\n      google.cloud.cpp.compute.v1.InstancesGetEffectiveFirewallsResponse) {\n",
		},
		{
			name:  "split dotted response under returns",
			input: "  rpc GetVeryLongThing(GetVeryLongThingRequestWithLongName) returns (google.cloud.cpp.compute.v1.VeryLongResponseMessageNameExceedingColumnLimit) {\n",
			want:  "  rpc GetVeryLongThing(GetVeryLongThingRequestWithLongName)\n      returns (google.cloud.cpp.compute.v1\n                   .VeryLongResponseMessageNameExceedingColumnLimit) {\n",
		},
		{
			name:  "split dotted response when cls also overflows retAlign",
			input: "  rpc GetX(GetXRequest) returns (google.cloud.cpp.compute.v1.ExtremelyLongResponseMessageNameThatOverflowsRetAlignColumnLimit) {\n",
			want:  "  rpc GetX(GetXRequest) returns (\n      google.cloud.cpp.compute.v1\n          .ExtremelyLongResponseMessageNameThatOverflowsRetAlignColumnLimit) {\n",
		},
		{
			name:  "long l1 splits request and wraps returns",
			input: "  rpc PerformVeryLongOperationOnSubBlocks(PerformVeryLongOperationOnSubBlocksRequest) returns (google.cloud.cpp.compute.v1.Operation) {\n",
			want:  "  rpc PerformVeryLongOperationOnSubBlocks(\n      PerformVeryLongOperationOnSubBlocksRequest)\n      returns (google.cloud.cpp.compute.v1.Operation) {\n",
		},
		{
			name:  "long l1 with long resp wraps returns open paren",
			input: "  rpc PerformVeryLongOperationOnSubBlocks(PerformVeryLongOperationOnSubBlocksRequest) returns (google.cloud.cpp.compute.v1.InstancesGetEffectiveFirewallsResponse) {\n",
			want:  "  rpc PerformVeryLongOperationOnSubBlocks(\n      PerformVeryLongOperationOnSubBlocksRequest)\n      returns (\n          google.cloud.cpp.compute.v1.InstancesGetEffectiveFirewallsResponse) {\n",
		},
		{
			name:  "long l1 with very long dotted resp splits dot",
			input: "  rpc PerformVeryLongOperationOnSubBlocks(PerformVeryLongOperationOnSubBlocksRequest) returns (google.cloud.cpp.compute.v1.VeryLongResponseMessageNameThatExceedsSeventyColumns) {\n",
			want:  "  rpc PerformVeryLongOperationOnSubBlocks(\n      PerformVeryLongOperationOnSubBlocksRequest)\n      returns (google.cloud.cpp.compute.v1\n                   .VeryLongResponseMessageNameThatExceedsSeventyColumns) {\n",
		},
		{
			name:  "long l1 with non-dotted long resp",
			input: "  rpc PerformVeryLongOperationOnSubBlocks(PerformVeryLongOperationOnSubBlocksRequest) returns (NonDottedExtremelyLongResponseMessageNameThatExceedsSeventyColumnsLimit) {\n",
			want:  "  rpc PerformVeryLongOperationOnSubBlocks(\n      PerformVeryLongOperationOnSubBlocksRequest)\n      returns (\n          NonDottedExtremelyLongResponseMessageNameThatExceedsSeventyColumnsLimit) {\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := formatProto(test.input)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("formatProto() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFormatProto_Fields(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "single line field",
			input: "  optional string filter = 1 [json_name = \"filter\"];\n",
			want:  "  optional string filter = 1 [json_name = \"filter\"];\n",
		},
		{
			name:  "single line field without options",
			input: "  optional string bare = 1;\n",
			want:  "  optional string bare = 1;\n",
		},
		{
			name:  "wrap options onto next line",
			input: "  repeated BackendCustomMetric custom_metrics = 14 [json_name = \"customMetrics\"];\n",
			want:  "  repeated BackendCustomMetric custom_metrics = 14\n      [json_name = \"customMetrics\"];\n",
		},
		{
			name:  "expand multi-option block when exceeding 80 cols",
			input: "  string project = 2 [(google.api.field_behavior) = REQUIRED, (google.cloud.operation_request_field) = \"project\", json_name = \"project\"];\n",
			want: "  string project = 2 [\n" +
				"    (google.api.field_behavior) = REQUIRED,\n" +
				"    (google.cloud.operation_request_field) = \"project\",\n" +
				"    json_name = \"project\"\n" +
				"  ];\n",
		},
		{
			name:  "wrap field name and options",
			input: "  repeated InterconnectApplicationAwareInterconnectBandwidthPercentage bandwidth_percentages = 1 [json_name = \"bandwidthPercentages\"];\n",
			want:  "  repeated InterconnectApplicationAwareInterconnectBandwidthPercentage\n      bandwidth_percentages = 1 [json_name = \"bandwidthPercentages\"];\n",
		},
		{
			name:  "wrap after equals when name fits with equals",
			input: "  optional VeryLongMessageTypeNameFortyFiveChars long_field_name_thirty_chars = 12 [json_name = \"long\"];\n",
			want:  "  optional VeryLongMessageTypeNameFortyFiveChars long_field_name_thirty_chars =\n      12 [json_name = \"long\"];\n",
		},
		{
			name:  "long map splits after comma",
			input: "  map<string, VeryLongMapValueTypeNameExceedingEightyColumnLineLengthLimitHereNow> items = 1 [json_name = \"items\"];\n",
			want:  "  map<string,\n      VeryLongMapValueTypeNameExceedingEightyColumnLineLengthLimitHereNow>\n      items = 1 [json_name = \"items\"];\n",
		},
		{
			name:  "short map with long options",
			input: "  map<string, AcceleratorType> accelerator_types = 1 [json_name = \"acceleratorTypes\"];\n",
			want:  "  map<string, AcceleratorType> accelerator_types = 1\n      [json_name = \"acceleratorTypes\"];\n",
		},
		{
			name:  "long dotted type splits package and class",
			input: "  optional google.cloud.cpp.compute.v1.ExtremelyLongMessageClassNameThatCausesTypeToExceedEightyColumns field = 1 [json_name = \"field\"];\n",
			want:  "  optional google.cloud.cpp.compute.v1\n      .ExtremelyLongMessageClassNameThatCausesTypeToExceedEightyColumns\n          field = 1 [json_name = \"field\"];\n",
		},
		{
			name:  "long non-dotted type splits after introducer",
			input: "  optional InterconnectApplicationAwareInterconnectBandwidthPercentagePolicyNameLong field = 1 [json_name = \"field\"];\n",
			want:  "  optional\n      InterconnectApplicationAwareInterconnectBandwidthPercentagePolicyNameLong\n          field = 1 [json_name = \"field\"];\n",
		},
		{
			name:  "required long non-dotted type",
			input: "  ExtremelyLongRequiredMessageTypeNameExceedingEightyColumnLineLengthLimitTotal field = 1 [json_name = \"field\"];\n",
			want:  "  ExtremelyLongRequiredMessageTypeNameExceedingEightyColumnLineLengthLimitTotal\n      field = 1 [json_name = \"field\"];\n",
		},
		{
			name:  "required long dotted type",
			input: "  google.cloud.cpp.compute.v1.ExtremelyLongMessageClassNameThatCausesTypeToExceedEightyColumns field = 1 [json_name = \"field\"];\n",
			want:  "  google.cloud.cpp.compute.v1\n      .ExtremelyLongMessageClassNameThatCausesTypeToExceedEightyColumns\n          field = 1 [json_name = \"field\"];\n",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := formatProto(test.input)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("formatProto() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
