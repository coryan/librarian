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
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseProto3File(t *testing.T) {
	src := `// Line comment
/* Multi-line
   block comment */
syntax = "proto3";

package google.cloud.cpp.compute.v1;

import "google/api/annotations.proto";
import public "google/cloud/compute/v1/internal/common_001.proto";
import weak "google/protobuf/any.proto";

option go_package = "example.com/pkg";

service Dummy {
  option (google.api.default_host) = "compute.googleapis.com";
  option (google.api.oauth_scopes) =
      "scope1,"
      "scope2";
  rpc Get(Req) returns (Resp) {
    option (google.api.http) = {
      get: "/v1/items"
    };
  }
}

enum UnusedEnum {
  UNSPECIFIED = 0;
}

message
LongWrappedMessageName {
  reserved 7, 10 to 12, "old_name";
  reserved 20 to max;
  option deprecated = false;
  oneof choice {
    string a = 99;
  }
  enum InnerEnum {
    ZERO = 0;
  }

  // Keyword field names across multiple lines.
  optional string message = 1 [json_name = "message"];
  optional string service = 2 [debug_redact = true, json_name = "service"];
  optional string group = 3 [json_name = "group"];
  optional int32 max = 4 [json_name = "max"];

  // Wrapped cross-package type reference and map field.
  repeated google.cloud.cpp.compute.v1
      .OtherType others = 5 [
    (google.api.field_behavior) = REQUIRED,
    json_name = "others"
  ];
  map<string,
      Nested> items = 6 [json_name = "items"];
  repeated google.protobuf.Any details = 8 [json_name = "details"];
  string bare_req = 9 [json_name = "bareReq"];

  message Nested {
    optional string key = 1 [json_name = "key"];
  }
}
`
	parsed, err := parseProto3File("test.proto", src)
	if err != nil {
		t.Fatalf("parseProto3File() unexpected error: %v", err)
	}
	if parsed.Package != "google.cloud.cpp.compute.v1" {
		t.Errorf("Package = %q, want google.cloud.cpp.compute.v1", parsed.Package)
	}
	wantImports := []string{
		"google/api/annotations.proto",
		"google/cloud/compute/v1/internal/common_001.proto",
		"google/protobuf/any.proto",
	}
	if diff := cmp.Diff(wantImports, parsed.Imports); diff != "" {
		t.Errorf("Imports mismatch (-want +got):\n%s", diff)
	}

	idx := &existingSchemaIndex{messages: make(map[string]*existingMessage)}
	for _, m := range parsed.Messages {
		idx.messages[m.FQN] = m
	}
	// Add imported symbol for two-pass qualification test.
	idx.messages["google.cloud.cpp.compute.v1.OtherType"] = &existingMessage{
		FQN:             "google.cloud.cpp.compute.v1.OtherType",
		Fields:          map[string]*existingField{},
		ReservedNumbers: map[int]bool{},
	}
	idx.resolveSignatures()

	msg := idx.messages["google.cloud.cpp.compute.v1.LongWrappedMessageName"]
	if msg == nil {
		t.Fatal("LongWrappedMessageName not found")
	}
	wantReserved := map[int]bool{7: true, 10: true, 11: true, 12: true}
	if diff := cmp.Diff(wantReserved, msg.ReservedNumbers); diff != "" {
		t.Errorf("ReservedNumbers mismatch (-want +got):\n%s", diff)
	}
	if msg.ReservedMaxFrom != 20 {
		t.Errorf("ReservedMaxFrom = %d, want 20", msg.ReservedMaxFrom)
	}
	wantSigs := map[string]string{
		"message":  "optional string",
		"service":  "optional string",
		"group":    "optional string",
		"max":      "optional int32",
		"others":   "repeated google.cloud.cpp.compute.v1.OtherType",
		"items":    "map<string, google.cloud.cpp.compute.v1.LongWrappedMessageName.Nested>",
		"details":  "repeated google.protobuf.Any",
		"bare_req": "string",
	}
	for fname, wantSig := range wantSigs {
		ef := msg.Fields[fname]
		if ef == nil {
			t.Errorf("missing parsed field %q", fname)
			continue
		}
		if ef.Signature != wantSig {
			t.Errorf("field %q signature = %q, want %q", fname, ef.Signature, wantSig)
		}
	}
}

func TestParseProto3File_Error(t *testing.T) {
	for _, test := range []struct {
		name string
		src  string
	}{
		{name: "unterminated string", src: "syntax = \"proto3;\n"},
		{name: "unterminated string EOF", src: `syntax = "proto3`},
		{name: "unterminated escape", src: "syntax = \"\\"},
		{name: "escaped newline in string", src: "syntax = \"proto3\";\nmessage M {\n  optional string x = 1 [json_name = \"foo\\\nbar\"];\n}\n"},
		{name: "escaped CR in string", src: "syntax = \"proto3\";\nmessage M {\n  optional string x = 1 [json_name = \"foo\\\rbar\"];\n}\n"},
		{name: "raw CR in string", src: "syntax = \"proto3\";\nmessage M {\n  optional string x = 1 [json_name = \"foo\rbar\"];\n}\n"},
		{name: "unterminated block comment", src: "/* missing end"},
		{name: "unexpected char", src: "syntax = @;"},
		{name: "missing semicolon on field", src: "message A { optional string x = 1 }"},
		{name: "zero field number", src: "message A { optional string x = 0; }"},
		{name: "field number above max", src: "message A { optional string x = 536870912; }"},
		{name: "field number in reserved range", src: "message A { optional string x = 19000; }"},
		{name: "map field number above max", src: "message A { map<string, string> m = 536870912; }"},
		{name: "reserved zero", src: "message A { reserved 0; }"},
		{name: "reserved zero to range", src: "message A { reserved 0 to 5; }"},
		{name: "reserved zero to max", src: "message A { reserved 0 to max; }"},
		{name: "reserved above max", src: "message A { reserved 536870912; }"},
		{name: "reserved range end above max", src: "message A { reserved 1 to 536870912; }"},
		{name: "reserved to max above max", src: "message A { reserved 536870912 to max; }"},
		{name: "unclosed message brace", src: "message A { optional string x = 1;"},
		{name: "unclosed option bracket", src: "message A { optional string x = 1 [json_name = \"x\"; }"},
		{name: "inverted reserved range", src: "message A { reserved 10 to 5; }"},
		{name: "excessive reserved range", src: "message A { reserved 1 to 200000; }"},
		{name: "unexpected top-level token", src: "foobar baz;"},
		{name: "bad syntax value", src: "syntax = 123;"},
		{name: "bad import path", src: "import 123;"},
		{name: "unclosed option statement", src: "option foo = { bar: 1"},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := parseProto3File("bad.proto", test.src)
			if err == nil {
				t.Fatalf("parseProto3File() expected error for %s, got nil", test.name)
			}
			if !strings.Contains(err.Error(), "bad.proto:") {
				t.Errorf("error %q should include file:line prefix", err.Error())
			}
		})
	}
}

func TestParseProto3File_KeywordNamedTypesAndMultipleToMax(t *testing.T) {
	src := `syntax = "proto3";
package test.v1;

message Outer {
  reserved 25;
  reserved 30 to max;
  reserved 15 to max;
  reserved 1, 3 to 4;
  message optional {
    string v = 1;
  }
  message repeated {
    string v = 1;
  }
  message required {
    string v = 1;
  }
  optional x = 1;
  repeated y = 2;
  required z = 3;
  optional optional a = 4;
  optional .test.v1.Outer.optional b = 5;
}
`
	parsed, err := parseProto3File("keyword_types.proto", src)
	if err != nil {
		t.Fatalf("parseProto3File() unexpected error: %v", err)
	}
	idx := &existingSchemaIndex{messages: make(map[string]*existingMessage)}
	for _, m := range parsed.Messages {
		idx.messages[m.FQN] = m
	}
	idx.resolveSignatures()

	outer := idx.messages["test.v1.Outer"]
	if outer == nil {
		t.Fatal("test.v1.Outer not found")
	}
	if outer.ReservedMaxFrom != 15 {
		t.Errorf("ReservedMaxFrom = %d, want 15", outer.ReservedMaxFrom)
	}
	wantReserved := map[int]bool{1: true, 3: true, 4: true}
	if diff := cmp.Diff(wantReserved, outer.ReservedNumbers); diff != "" {
		t.Errorf("ReservedNumbers mismatch (-want +got):\n%s", diff)
	}
	wantSigs := map[string]string{
		"x": "test.v1.Outer.optional",
		"y": "test.v1.Outer.repeated",
		"z": "test.v1.Outer.required",
		"a": "optional test.v1.Outer.optional",
		"b": "optional test.v1.Outer.optional",
	}
	for fname, wantSig := range wantSigs {
		ef := outer.Fields[fname]
		if ef == nil {
			t.Errorf("missing parsed field %q", fname)
			continue
		}
		if ef.Signature != wantSig {
			t.Errorf("field %q signature = %q, want %q", fname, ef.Signature, wantSig)
		}
	}
}

func TestLoadExistingProtos_ImportsAndConfinement(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	// Write a secret proto outside ExistingProtoDir.
	outsideProto := filepath.Join(outside, "secret.proto")
	if err := os.WriteFile(outsideProto, []byte(`syntax = "proto3"; package p; message Secret { optional string x = 99; }`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Write a valid imported proto inside ExistingProtoDir.
	depRel := "google/cloud/test/v1/internal/common_001.proto"
	depPath := filepath.Join(root, filepath.FromSlash(depRel))
	if err := os.MkdirAll(filepath.Dir(depPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(depPath, []byte(`
syntax = "proto3";
package google.cloud.cpp.test.v1;
message Dep {
  optional string name = 7 [json_name = "name"];
}
`), 0o644); err != nil {
		t.Fatal(err)
	}

	// Create a symlink inside root pointing outside root.
	symlinkRel := "google/cloud/test/v1/internal/escape_link.proto"
	if err := os.Symlink(outsideProto, filepath.Join(root, filepath.FromSlash(symlinkRel))); err != nil {
		t.Fatal(err)
	}

	// Write main proto referencing valid dep + unsafe traversal/abs/symlink imports.
	mainRel := "google/cloud/test/v1/internal/common_000.proto"
	mainPath := filepath.Join(root, filepath.FromSlash(mainRel))
	mainContent := `
syntax = "proto3";
package google.cloud.cpp.test.v1;
import "google/cloud/test/v1/internal/common_001.proto";
import "../../../../../secret.proto";
import "/etc/passwd";
import "google\\cloud\\evil.proto";
import "google/cloud/test/v1/internal/escape_link.proto";
import "google/api/annotations.proto";
message Main {
  optional Dep dep = 3 [json_name = "dep"];
}
`
	if err := os.WriteFile(mainPath, []byte(mainContent), 0o644); err != nil {
		t.Fatal(err)
	}

	idx, err := loadExistingProtos(root, []string{mainRel})
	if err != nil {
		t.Fatalf("loadExistingProtos() unexpected error: %v", err)
	}
	if idx.messages["p.Secret"] != nil {
		t.Errorf("Secret message outside ExistingProtoDir should NOT have been loaded")
	}
	mainMsg := idx.messages["google.cloud.cpp.test.v1.Main"]
	if mainMsg == nil {
		t.Fatal("Main message not loaded")
	}
	if got := mainMsg.Fields["dep"].Signature; got != "optional google.cloud.cpp.test.v1.Dep" {
		t.Errorf("dep signature = %q, want optional google.cloud.cpp.test.v1.Dep", got)
	}
	if idx.messages["google.cloud.cpp.test.v1.Dep"] == nil {
		t.Errorf("imported Dep message should have been loaded")
	}
}

func TestLoadExistingProtos_EmptyAndMissingDir(t *testing.T) {
	idx, err := loadExistingProtos("", []string{"a.proto"})
	if err != nil || len(idx.messages) != 0 {
		t.Fatalf("loadExistingProtos(\"\") = (%v, %v), want empty, nil", idx, err)
	}

	idx, err = loadExistingProtos(filepath.Join(t.TempDir(), "does-not-exist"), []string{"a.proto"})
	if err != nil || len(idx.messages) != 0 {
		t.Fatalf("loadExistingProtos(missing) = (%v, %v), want empty, nil", idx, err)
	}

	notADir := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(notADir, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := loadExistingProtos(notADir, []string{"a.proto"}); err == nil {
		t.Fatal("loadExistingProtos(file) expected error, got nil")
	}
}
