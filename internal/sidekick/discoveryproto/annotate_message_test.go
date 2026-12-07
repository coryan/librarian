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

	t.Run("allocation inside reserved to max rejected", func(t *testing.T) {
		existing := &existingSchemaIndex{
			messages: map[string]*existingMessage{
				"p.M": {
					FQN:             "p.M",
					Fields:          map[string]*existingField{"keep": {Name: "keep", Number: 9, Optional: true, Signature: "optional string"}},
					ReservedNumbers: map[int]bool{1: true},
					ReservedMaxFrom: 10,
				},
			},
		}
		v := newTypeVertex("M", "p", &schema{
			ID:   "M",
			Type: "object",
			Properties: map[string]*schema{
				"keep":     {Type: "string"},
				"brandNew": {Type: "string"},
			},
		}, false)
		if _, err := annotateTopLevelMessage(map[string]*typeVertex{"M": v}, existing, v); err == nil {
			t.Fatal("expected error allocating inside reserved 10 to max, got nil")
		}
	})

	t.Run("allocation exceeding max protobuf field number rejected", func(t *testing.T) {
		existing := &existingSchemaIndex{
			messages: map[string]*existingMessage{
				"p.M": {
					FQN:    "p.M",
					Fields: map[string]*existingField{"last": {Name: "last", Number: maxProtoFieldNumber, Optional: true, Signature: "optional string"}},
				},
			},
		}
		v := newTypeVertex("M", "p", &schema{
			ID:   "M",
			Type: "object",
			Properties: map[string]*schema{
				"last":     {Type: "string"},
				"overflow": {Type: "string"},
			},
		}, false)
		if _, err := annotateTopLevelMessage(map[string]*typeVertex{"M": v}, existing, v); err == nil {
			t.Fatal("expected error exceeding max protobuf field number, got nil")
		}
	})

	t.Run("allocation skipping 19000..19999 colliding with 20000 to max rejected", func(t *testing.T) {
		existing := &existingSchemaIndex{
			messages: map[string]*existingMessage{
				"p.M": {
					FQN:             "p.M",
					Fields:          map[string]*existingField{"old": {Name: "old", Number: 18999, Optional: true, Signature: "optional string"}},
					ReservedMaxFrom: 20000,
				},
			},
		}
		v := newTypeVertex("M", "p", &schema{
			ID:   "M",
			Type: "object",
			Properties: map[string]*schema{
				"old":   {Type: "string"},
				"added": {Type: "string"},
			},
		}, false)
		if _, err := annotateTopLevelMessage(map[string]*typeVertex{"M": v}, existing, v); err == nil {
			t.Fatal("expected error when skipped field number hits 20000 to max, got nil")
		}
	})
}

func TestAnnotateTopLevelMessage_ReservedToMaxAndProtobufReservedRange(t *testing.T) {
	t.Run("preserves to max and allocates gap before N", func(t *testing.T) {
		existing := &existingSchemaIndex{
			messages: map[string]*existingMessage{
				"p.Item": {
					FQN: "p.Item",
					Fields: map[string]*existingField{
						"keep": {Name: "keep", Number: 2, Optional: true, Signature: "optional string"},
					},
					ReservedNumbers: map[int]bool{1: true, 3: true, 4: true, 5: true, 12: true},
					ReservedMaxFrom: 10,
				},
			},
		}
		v := newTypeVertex("Item", "p", &schema{
			ID:   "Item",
			Type: "object",
			Properties: map[string]*schema{
				"brandNew": {Type: "string"},
				"keep":     {Type: "string"},
			},
		}, false)
		got, err := annotateTopLevelMessage(map[string]*typeVertex{"Item": v}, existing, v)
		if err != nil {
			t.Fatalf("annotateTopLevelMessage() unexpected error: %v", err)
		}
		if got.ReservedSpec != "1, 3, 4, 5, 10 to max" {
			t.Errorf("ReservedSpec = %q, want %q", got.ReservedSpec, "1, 3, 4, 5, 10 to max")
		}
		wantNums := map[string]int{"brand_new": 6, "keep": 2}
		for _, f := range got.Fields {
			if f.Number != wantNums[f.Name] {
				t.Errorf("field %q number = %d, want %d", f.Name, f.Number, wantNums[f.Name])
			}
		}
	})

	t.Run("reserved-only to max message is not empty", func(t *testing.T) {
		existing := &existingSchemaIndex{
			messages: map[string]*existingMessage{
				"p.EmptyWithMax": {
					FQN:             "p.EmptyWithMax",
					ReservedMaxFrom: 1,
				},
			},
		}
		v := newTypeVertex("EmptyWithMax", "p", &schema{
			ID:         "EmptyWithMax",
			Type:       "object",
			Properties: map[string]*schema{},
		}, false)
		got, err := annotateTopLevelMessage(map[string]*typeVertex{"EmptyWithMax": v}, existing, v)
		if err != nil {
			t.Fatalf("annotateTopLevelMessage() unexpected error: %v", err)
		}
		if got.IsEmpty {
			t.Error("message with reserved 1 to max must not be marked empty")
		}
		if got.ReservedSpec != "1 to max" {
			t.Errorf("ReservedSpec = %q, want %q", got.ReservedSpec, "1 to max")
		}
	})

	t.Run("skips protobuf implementation reserved range 19000..19999", func(t *testing.T) {
		existing := &existingSchemaIndex{
			messages: map[string]*existingMessage{
				"p.Big": {
					FQN: "p.Big",
					Fields: map[string]*existingField{
						"old_field": {Name: "old_field", Number: 18998, Optional: true, Signature: "optional string"},
					},
				},
			},
		}
		v := newTypeVertex("Big", "p", &schema{
			ID:   "Big",
			Type: "object",
			Properties: map[string]*schema{
				"aNew":     {Type: "string"},
				"bNew":     {Type: "string"},
				"oldField": {Type: "string"},
			},
		}, false)
		got, err := annotateTopLevelMessage(map[string]*typeVertex{"Big": v}, existing, v)
		if err != nil {
			t.Fatalf("annotateTopLevelMessage() unexpected error: %v", err)
		}
		wantNums := map[string]int{"a_new": 18999, "b_new": 20000, "old_field": 18998}
		for _, f := range got.Fields {
			if f.Number != wantNums[f.Name] {
				t.Errorf("field %q number = %d, want %d", f.Name, f.Number, wantNums[f.Name])
			}
		}
	})
}
