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

func TestAnnotateTopLevelMessage_EmptyNestedReservedAndMap(t *testing.T) {
	existing := &existingSchemaIndex{
		messages: map[string]*existingMessage{
			"google.cloud.cpp.compute.v1.Holder": {
				FQN: "google.cloud.cpp.compute.v1.Holder",
				Fields: map[string]*existingField{
					"kept":    {Name: "kept", Number: 5, Optional: true, Signature: "optional string"},
					"deleted": {Name: "deleted", Number: 2, Optional: true, Signature: "optional string"},
				},
				ReservedNumbers: map[int]bool{9: true},
			},
		},
	}

	holderSchema := &schema{
		ID:          "Holder",
		Type:        "object",
		Description: "Top-level comment.",
		Properties: map[string]*schema{
			"added": {
				Type: "object",
				Properties: map[string]*schema{
					"inner": {ID: "overrideName", Type: "string"},
				},
				Description: "Field comment only (nested message must not emit comment).",
			},
			"emptyNested": {
				Type:       "object",
				Properties: map[string]*schema{},
			},
			"kept": {
				Type: "string",
			},
			"mapNested": {
				Type: "object",
				AdditionalProperties: &schema{
					Type: "object",
					Properties: map[string]*schema{
						"flag": {Type: "boolean"},
					},
				},
			},
		},
	}
	v := newTypeVertex("Holder", "google.cloud.cpp.compute.v1", holderSchema, false)
	types := map[string]*typeVertex{"Holder": v}

	got, err := annotateTopLevelMessage(types, existing, v)
	if err != nil {
		t.Fatalf("annotateTopLevelMessage() unexpected error: %v", err)
	}
	if got.IsEmpty {
		t.Error("Holder should not be empty")
	}
	if diff := cmp.Diff([]string{"Top-level comment."}, got.CommentLines); diff != "" {
		t.Errorf("CommentLines mismatch (-want +got):\n%s", diff)
	}
	// Reserved must include existing 9 AND deleted field 2 -> "2, 9".
	if got.ReservedSpec != "2, 9" {
		t.Errorf("ReservedSpec = %q, want %q", got.ReservedSpec, "2, 9")
	}
	// Field numbers: nextAvailable starts at max(9+1, 5+1)=10.
	// Sorted properties: added (10), emptyNested (11), kept (reused 5), mapNested (12).
	wantNums := map[string]int{
		"added":        10,
		"empty_nested": 11,
		"kept":         5,
		"map_nested":   12,
	}
	for _, f := range got.Fields {
		if want := wantNums[f.Name]; f.Number != want {
			t.Errorf("field %q number = %d, want %d", f.Name, f.Number, want)
		}
		if f.Name == "added" {
			if f.NestedMessage == nil || f.NestedMessage.Name != "Added" {
				t.Fatalf("expected nested message Added, got %v", f.NestedMessage)
			}
			if len(f.NestedMessage.CommentLines) != 0 {
				t.Errorf("nested message must not emit comment lines, got %v", f.NestedMessage.CommentLines)
			}
			if f.NestedMessage.Fields[0].Name != "override_name" {
				t.Errorf("property id override failed: got %q, want override_name", f.NestedMessage.Fields[0].Name)
			}
		}
		if f.Name == "empty_nested" {
			if f.NestedMessage == nil || !f.NestedMessage.IsEmpty {
				t.Errorf("expected empty nested message, got %v", f.NestedMessage)
			}
		}
		if f.Name == "map_nested" {
			if f.NestedMessage == nil || f.NestedMessage.Name != "MapNestedItem" {
				t.Errorf("expected nested map item message MapNestedItem, got %v", f.NestedMessage)
			}
			if f.TypeName != "map<string, MapNestedItem>" {
				t.Errorf("map_nested TypeName = %q", f.TypeName)
			}
		}
	}
}

func TestAnnotateTopLevelMessage_TopLevelMapSchema(t *testing.T) {
	s := &schema{
		ID:                   "JsonObject",
		Type:                 "object",
		AdditionalProperties: &schema{Type: "string"},
	}
	v := newTypeVertex("JsonObject", "google.cloud.cpp.bigquery.v2", s, false)
	got, err := annotateTopLevelMessage(map[string]*typeVertex{"JsonObject": v}, nil, v)
	if err != nil {
		t.Fatalf("annotateTopLevelMessage() unexpected error: %v", err)
	}
	if len(got.Fields) != 1 || got.Fields[0].Name != "json_object" || got.Fields[0].TypeName != "map<string, string>" {
		t.Errorf("unexpected top-level map field: %+v", got.Fields)
	}
}

func TestAnnotateTopLevelMessage_Error(t *testing.T) {
	t.Run("field type change rejected", func(t *testing.T) {
		existing := &existingSchemaIndex{
			messages: map[string]*existingMessage{
				"p.M": {
					FQN: "p.M",
					Fields: map[string]*existingField{
						"x": {Name: "x", Number: 1, Optional: true, Signature: "optional string"},
					},
				},
			},
		}
		v := newTypeVertex("M", "p", &schema{
			ID:         "M",
			Type:       "object",
			Properties: map[string]*schema{"x": {Type: "integer"}},
		}, false)
		if _, err := annotateTopLevelMessage(map[string]*typeVertex{"M": v}, existing, v); err == nil {
			t.Fatal("expected error for field type change, got nil")
		}
	})

	t.Run("max nesting depth exceeded", func(t *testing.T) {
		root := &schema{ID: "Deep", Type: "object"}
		cur := root
		for range maxMessageNestingDepth + 2 {
			child := &schema{Type: "object"}
			cur.Properties = map[string]*schema{"a": child}
			cur = child
		}
		cur.Properties = map[string]*schema{}
		v := newTypeVertex("Deep", "p", root, false)
		if _, err := annotateTopLevelMessage(map[string]*typeVertex{"Deep": v}, nil, v); err == nil {
			t.Fatal("expected error for nesting depth > 32, got nil")
		}
	})

	t.Run("null property rejected", func(t *testing.T) {
		v := newTypeVertex("M", "p", &schema{
			ID:         "M",
			Type:       "object",
			Properties: map[string]*schema{"x": nil},
		}, false)
		if _, err := annotateTopLevelMessage(map[string]*typeVertex{"M": v}, nil, v); err == nil {
			t.Fatal("expected error for null property, got nil")
		}
	})
}
