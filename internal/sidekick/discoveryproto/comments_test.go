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
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestRewriteRelativeLinks(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "relative link rewritten",
			input: "See [Backend services](/load-balancing/docs/backend-service#backends).",
			want:  "See [Backend services](https://cloud.google.com/load-balancing/docs/backend-service#backends).",
		},
		{
			name:  "absolute link untouched",
			input: "See [gRPC](https://github.com/grpc) and [Docs](/apis/design/errors).",
			want:  "See [gRPC](https://github.com/grpc) and [Docs](https://cloud.google.com/apis/design/errors).",
		},
		{
			name:  "literal dollar preserved",
			input: "For example $-1.75 is represented as units=-1.",
			want:  "For example $-1.75 is represented as units=-1.",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := rewriteRelativeLinks(test.input)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("rewriteRelativeLinks() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFormatCommentLines(t *testing.T) {
	for _, test := range []struct {
		name        string
		comment     string
		indentLevel int
		want        []string
	}{
		{
			name:        "empty",
			comment:     "",
			indentLevel: 0,
			want:        nil,
		},
		{
			name:        "single trailing newline stripped",
			comment:     "Service for the widgets resource.\n",
			indentLevel: 0,
			want:        []string{"Service for the widgets resource."},
		},
		{
			name:        "blank paragraph preserved",
			comment:     "First line.\n\nSecond line.",
			indentLevel: 1,
			want:        []string{"First line.", "", "Second line."},
		},
		{
			name:        "wrapping at boundary with indent 1",
			comment:     "Specifies how to determine whether the backend of a load balancer can handle additional traffic or is fully loaded.",
			indentLevel: 1,
			want: []string{
				"Specifies how to determine whether the backend of a load balancer can",
				"handle additional traffic or is fully loaded.",
			},
		},
		{
			name:        "long unbreakable token wraps forward at next space",
			comment:     "https://cloud.google.com/compute/docs/reference/rest/v1/acceleratorTypes/aggregatedList trailing",
			indentLevel: 1,
			want: []string{
				"https://cloud.google.com/compute/docs/reference/rest/v1/acceleratorTypes/aggregatedList",
				"trailing",
			},
		},
		{
			name:        "trailing spaces trimmed",
			comment:     "Value with trailing spaces   ",
			indentLevel: 1,
			want:        []string{"Value with trailing spaces"},
		},
		{
			name:        "utf8 byte length used for wrapping",
			comment:     strings.Repeat("a", 70) + " — " + "next",
			indentLevel: 1,
			want: []string{
				strings.Repeat("a", 70) + " —",
				"next",
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := formatCommentLines(test.comment, test.indentLevel)
			if err != nil {
				t.Fatalf("formatCommentLines() unexpected error: %v", err)
			}
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("formatCommentLines() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestFormatCommentLines_Error(t *testing.T) {
	if _, err := formatCommentLines("hello", 40); err == nil {
		t.Fatal("formatCommentLines() expected error for excessive indentLevel, got nil")
	}
}

func TestFormatEnumCommentLines(t *testing.T) {
	got, err := formatEnumCommentLines(
		[]string{"FIRST", "EMPTY", "LINKED"},
		[]string{"First value.", "", "See [guide](/docs/guide)."},
		1,
	)
	if err != nil {
		t.Fatalf("formatEnumCommentLines() unexpected error: %v", err)
	}
	want := []string{
		"FIRST: First value.",
		"EMPTY:",
		"LINKED: See [guide](https://cloud.google.com/docs/guide).",
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("formatEnumCommentLines() mismatch (-want +got):\n%s", diff)
	}
}

func TestFormatEnumCommentLines_Error(t *testing.T) {
	if _, err := formatEnumCommentLines([]string{"A"}, []string{"desc"}, 40); err == nil {
		t.Fatal("formatEnumCommentLines() expected error for excessive indentLevel, got nil")
	}
}
