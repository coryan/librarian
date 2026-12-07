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

func TestCamelCaseToSnakeCase(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "simple camelCase", input: "acceleratorTypes", want: "accelerator_types"},
		{name: "acronym prefix", input: "AWSV4Signature", want: "awsv4_signature"},
		{name: "digit before upper", input: "L2Forwarding", want: "l2_forwarding"},
		{name: "BigQuery exception", input: "BigQueryTable", want: "bigquery_table"},
		{name: "ipv6 digit before upper", input: "ipv6CidrRange", want: "ipv6_cidr_range"},
		{name: "short prefix", input: "osLogin", want: "os_login"},
		{name: "already snake", input: "already_snake_case", want: "already_snake_case"},
		{name: "underscore before upper", input: "foo_Bar", want: "foo_bar"},
		{name: "all caps", input: "HTTP", want: "http"},
		{name: "empty", input: "", want: ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := camelCaseToSnakeCase(test.input)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("camelCaseToSnakeCase(%q) mismatch (-want +got):\n%s", test.input, diff)
			}
		})
	}
}

func TestCapitalizeFirstLetter(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{name: "lowercase", input: "acceleratorTypes", want: "AcceleratorTypes"},
		{name: "already uppercase", input: "Instance", want: "Instance"},
		{name: "empty", input: "", want: ""},
		{name: "digit start", input: "1foo", want: "1foo"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := capitalizeFirstLetter(test.input)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("capitalizeFirstLetter(%q) mismatch (-want +got):\n%s", test.input, diff)
			}
		})
	}
}

func TestFormatURLPath(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "simple params",
			input: "projects/{project}/zones/{zone}/acceleratorTypes/{acceleratorType}",
			want:  "projects/{project}/zones/{zone}/acceleratorTypes/{accelerator_type}",
		},
		{
			name:  "multi-segment plus template",
			input: "projects/{project}/zones/{zone}/{+parentName}/reservationSlots/{reservationSlot}",
			want:  "projects/{project}/zones/{zone}/{parent_name=**}/reservationSlots/{reservation_slot}",
		},
		{
			name:  "no braces",
			input: "projects/global/items",
			want:  "projects/global/items",
		},
		{
			name:  "unclosed brace passthrough",
			input: "projects/{unclosed",
			want:  "projects/{unclosed",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := formatURLPath(test.input)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("formatURLPath(%q) mismatch (-want +got):\n%s", test.input, diff)
			}
		})
	}
}

func TestFormatMethodName(t *testing.T) {
	for _, test := range []struct {
		name                 string
		resourceName         string
		methodKey            string
		getMethodResponseRef string
		want                 string
	}{
		{name: "list", resourceName: "acceleratorTypes", methodKey: "list", getMethodResponseRef: "AcceleratorType", want: "ListAcceleratorTypes"},
		{name: "aggregatedList", resourceName: "instances", methodKey: "aggregatedList", getMethodResponseRef: "Instance", want: "AggregatedListInstances"},
		{name: "get with response ref", resourceName: "acceleratorTypes", methodKey: "get", getMethodResponseRef: "AcceleratorType", want: "GetAcceleratorType"},
		{name: "delete with response ref", resourceName: "addresses", methodKey: "delete", getMethodResponseRef: "Address", want: "DeleteAddress"},
		{name: "insert without get ref", resourceName: "widgets", methodKey: "insert", getMethodResponseRef: "", want: "InsertWidgets"},
		{name: "patch with response ref", resourceName: "disks", methodKey: "patch", getMethodResponseRef: "Disk", want: "PatchDisk"},
		{name: "update without get ref", resourceName: "disks", methodKey: "update", getMethodResponseRef: "", want: "UpdateDisks"},
		{name: "custom method", resourceName: "instances", methodKey: "attachDisk", getMethodResponseRef: "Instance", want: "AttachDisk"},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := formatMethodName(test.resourceName, test.methodKey, test.getMethodResponseRef)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("formatMethodName() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFormatHeaderIncludeGuard(t *testing.T) {
	got := formatHeaderIncludeGuard("google/cloud/compute/accelerator_types/v1/accelerator_types_proto_export.h")
	want := "GOOGLE_CLOUD_CPP_GOOGLE_CLOUD_COMPUTE_ACCELERATOR_TYPES_V1_ACCELERATOR_TYPES_PROTO_EXPORT_H"
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("formatHeaderIncludeGuard() mismatch (-want +got):\n%s", diff)
	}
}

func TestIsStringOrBytes(t *testing.T) {
	for _, test := range []struct {
		name  string
		field *schema
		want  bool
	}{
		{name: "nil", field: nil, want: false},
		{name: "string", field: &schema{Type: "string"}, want: true},
		{name: "bytes", field: &schema{Type: "bytes"}, want: true},
		{name: "integer", field: &schema{Type: "integer"}, want: false},
		{name: "array of string", field: &schema{Type: "array", Items: &schema{Type: "string"}}, want: true},
		{name: "array of bytes", field: &schema{Type: "array", Items: &schema{Type: "bytes"}}, want: true},
		{name: "array of int", field: &schema{Type: "array", Items: &schema{Type: "integer"}}, want: false},
		{name: "array nil items", field: &schema{Type: "array"}, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := isStringOrBytes(test.field); got != test.want {
				t.Errorf("isStringOrBytes() = %v, want %v", got, test.want)
			}
		})
	}
}

func TestContainsKeyWord(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  bool
	}{
		{name: "exact key", input: "key", want: true},
		{name: "access_key", input: "access_key", want: true},
		{name: "access_key_id", input: "access_key_id", want: true},
		{name: "key_name", input: "key_name", want: true},
		{name: "keys plural", input: "keys", want: false},
		{name: "keyword substring", input: "monkey", want: false},
		{name: "no key", input: "origin_region", want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := containsKeyWord(test.input); got != test.want {
				t.Errorf("containsKeyWord(%q) = %v, want %v", test.input, got, test.want)
			}
		})
	}
}
