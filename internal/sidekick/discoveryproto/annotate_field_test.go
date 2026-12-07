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

func TestDetermineIntroducer(t *testing.T) {
	for _, test := range []struct {
		name  string
		field *schema
		want  string
	}{
		{name: "required", field: &schema{Type: "string", Required: true}, want: ""},
		{name: "array", field: &schema{Type: "array"}, want: "repeated "},
		{name: "map", field: &schema{Type: "object", AdditionalProperties: &schema{Type: "string"}}, want: ""},
		{name: "optional scalar", field: &schema{Type: "string"}, want: "optional "},
		{name: "optional ref", field: &schema{Ref: "Widget"}, want: "optional "},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := determineIntroducer(test.field); got != test.want {
				t.Errorf("determineIntroducer() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestDetermineTypeAndSynthesis(t *testing.T) {
	for _, test := range []struct {
		name      string
		fieldName string
		field     *schema
		want      fieldTypeInfo
	}{
		{name: "ref", fieldName: "w", field: &schema{Ref: "Widget"}, want: fieldTypeInfo{TypeName: "Widget", ComparePackage: true, IsMessage: true}},
		{name: "string ignores format", fieldName: "ts", field: &schema{Type: "string", Format: "int64"}, want: fieldTypeInfo{TypeName: "string"}},
		{name: "boolean", fieldName: "ok", field: &schema{Type: "boolean"}, want: fieldTypeInfo{TypeName: "bool"}},
		{name: "integer default", fieldName: "n", field: &schema{Type: "integer"}, want: fieldTypeInfo{TypeName: "int32"}},
		{name: "integer format", fieldName: "u", field: &schema{Type: "integer", Format: "uint32"}, want: fieldTypeInfo{TypeName: "uint32"}},
		{name: "number default", fieldName: "f", field: &schema{Type: "number"}, want: fieldTypeInfo{TypeName: "float"}},
		{name: "number double", fieldName: "d", field: &schema{Type: "number", Format: "double"}, want: fieldTypeInfo{TypeName: "double"}},
		{name: "any default", fieldName: "a", field: &schema{Type: "any"}, want: fieldTypeInfo{TypeName: "google.protobuf.Value"}},
		{name: "any format", fieldName: "a", field: &schema{Type: "any", Format: "google.protobuf.Any"}, want: fieldTypeInfo{TypeName: "google.protobuf.Any"}},
		{name: "map scalar", fieldName: "m", field: &schema{Type: "object", AdditionalProperties: &schema{Type: "string"}}, want: fieldTypeInfo{TypeName: "string", IsMap: true}},
		{name: "map ref", fieldName: "m", field: &schema{Type: "object", AdditionalProperties: &schema{Ref: "Item"}}, want: fieldTypeInfo{TypeName: "Item", ComparePackage: true, IsMap: true}},
		{name: "map any", fieldName: "m", field: &schema{Type: "object", AdditionalProperties: &schema{Type: "any"}}, want: fieldTypeInfo{TypeName: "google.protobuf.Struct", IsMap: true}},
		{name: "array scalar", fieldName: "arr", field: &schema{Type: "array", Items: &schema{Type: "string"}}, want: fieldTypeInfo{TypeName: "string"}},
		{name: "array ref", fieldName: "arr", field: &schema{Type: "array", Items: &schema{Ref: "Item"}}, want: fieldTypeInfo{TypeName: "Item", ComparePackage: true, IsMessage: true}},
		{name: "array any", fieldName: "arr", field: &schema{Type: "array", Items: &schema{Type: "any"}}, want: fieldTypeInfo{TypeName: "google.protobuf.Value"}},
		{
			name:      "array of map any with Any format",
			fieldName: "details",
			field: &schema{
				Type: "array",
				Items: &schema{
					Type:                 "object",
					Format:               "google.protobuf.Any",
					AdditionalProperties: &schema{Type: "any"},
				},
			},
			want: fieldTypeInfo{TypeName: "google.protobuf.Any"},
		},
		{
			name:      "array of map any default Struct",
			fieldName: "objs",
			field: &schema{
				Type: "array",
				Items: &schema{
					Type:                 "object",
					AdditionalProperties: &schema{Type: "any"},
				},
			},
			want: fieldTypeInfo{TypeName: "google.protobuf.Struct"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := determineTypeAndSynthesis(test.fieldName, test.field)
			if err != nil {
				t.Fatalf("determineTypeAndSynthesis() unexpected error: %v", err)
			}
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("determineTypeAndSynthesis() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDetermineTypeAndSynthesis_Error(t *testing.T) {
	for _, test := range []struct {
		name  string
		field *schema
	}{
		{name: "missing type and ref", field: &schema{}},
		{name: "bare object", field: &schema{Type: "object"}},
		{name: "map unsupported value", field: &schema{Type: "object", AdditionalProperties: &schema{Type: "array"}}},
		{name: "array missing items", field: &schema{Type: "array"}},
		{name: "array unsupported items", field: &schema{Type: "array", Items: &schema{Type: "object"}}},
		{name: "unsupported scalar type", field: &schema{Type: "null"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := determineTypeAndSynthesis("f", test.field); err == nil {
				t.Errorf("determineTypeAndSynthesis() expected error for %s, got nil", test.name)
			}
		})
	}
}

func TestBuildFieldOptions(t *testing.T) {
	for _, test := range []struct {
		name            string
		field           *schema
		jsonName        string
		protoName       string
		hasSiblingValue bool
		want            []fieldOptionAnnotation
	}{
		{
			name:      "required operation request field",
			field:     &schema{Type: "string", Required: true, OperationRequestField: true},
			jsonName:  "project",
			protoName: "project",
			want: []fieldOptionAnnotation{
				{Key: "(google.api.field_behavior)", Value: "REQUIRED", HasComma: true},
				{Key: "(google.cloud.operation_request_field)", Value: "project", IsString: true, HasComma: true},
				{Key: "json_name", Value: "project", IsString: true},
			},
		},
		{
			name:            "key without sibling value gets debug_redact",
			field:           &schema{Type: "string"},
			jsonName:        "key",
			protoName:       "key",
			hasSiblingValue: false,
			want: []fieldOptionAnnotation{
				{Key: "debug_redact", Value: "true", HasComma: true},
				{Key: "json_name", Value: "key", IsString: true},
			},
		},
		{
			name:            "key WITH sibling value omits debug_redact",
			field:           &schema{Type: "string"},
			jsonName:        "key",
			protoName:       "key",
			hasSiblingValue: true,
			want: []fieldOptionAnnotation{
				{Key: "json_name", Value: "key", IsString: true},
			},
		},
		{
			name:            "access_key gets debug_redact even with sibling value",
			field:           &schema{Type: "string"},
			jsonName:        "accessKey",
			protoName:       "access_key",
			hasSiblingValue: true,
			want: []fieldOptionAnnotation{
				{Key: "debug_redact", Value: "true", HasComma: true},
				{Key: "json_name", Value: "accessKey", IsString: true},
			},
		},
		{
			name:      "resource request body",
			field:     &schema{Ref: "Address", IsResource: true},
			jsonName:  "address_resource",
			protoName: "address_resource",
			want: []fieldOptionAnnotation{
				{Key: "json_name", Value: "__json_request_body", IsString: true},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := buildFieldOptions(test.field, test.jsonName, test.protoName, test.hasSiblingValue)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("buildFieldOptions() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestIsCompatibleExistingType(t *testing.T) {
	if !isCompatibleExistingType("optional string", "optional string") {
		t.Error("identical types should be compatible")
	}
	if !isCompatibleExistingType("repeated google.protobuf.Any", "repeated google.protobuf.Struct") {
		t.Error("Any -> Struct should be compatible")
	}
	if !isCompatibleExistingType("optional google.protobuf.Any", "optional google.protobuf.Value") {
		t.Error("Any -> Value should be compatible")
	}
	if isCompatibleExistingType("optional string", "optional int32") {
		t.Error("string -> int32 should NOT be compatible")
	}
}
