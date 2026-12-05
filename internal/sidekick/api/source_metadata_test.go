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

package api

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestAPISourceMetadata(t *testing.T) {
	model := NewAPIBuilder().
		AddSourceLocation(".google.protobuf.FieldMask", SourceLocation{
			File: "google/protobuf/field_mask.proto",
			Line: 240,
		}).
		AddSourceLocation("google.rpc.Status", SourceLocation{
			File: "google/rpc/status.proto",
			Line: 35,
		}).
		AddFileDependencies("google/cloud/foo/v1/service.proto", "google/protobuf/empty.proto", "google/rpc/status.proto").
		WithServiceProtoFiles("google/cloud/foo/v1/service.proto").
		BuildWithoutValidations()

	for _, test := range []struct {
		name   string
		symbol string
		want   SourceLocation
	}{
		{
			name:   "lookup with leading dot",
			symbol: ".google.protobuf.FieldMask",
			want:   SourceLocation{File: "google/protobuf/field_mask.proto", Line: 240},
		},
		{
			name:   "lookup without leading dot",
			symbol: "google.protobuf.FieldMask",
			want:   SourceLocation{File: "google/protobuf/field_mask.proto", Line: 240},
		},
		{
			name:   "inserted without leading dot looked up with dot",
			symbol: ".google.rpc.Status",
			want:   SourceLocation{File: "google/rpc/status.proto", Line: 35},
		},
		{
			name:   "missing symbol",
			symbol: "google.cloud.missing.Thing",
			want:   SourceLocation{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got := model.SourceLocation(test.symbol)
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}

	var nilAPI *API
	if got := nilAPI.SourceLocation("google.rpc.Status"); got != (SourceLocation{}) {
		t.Errorf("(*API)(nil).SourceLocation() = %+v, want zero value", got)
	}
	if deps := nilAPI.FileDependencies("foo.proto"); deps != nil {
		t.Errorf("(*API)(nil).FileDependencies() = %v, want nil", deps)
	}
	if files := nilAPI.ServiceProtoFiles(); files != nil {
		t.Errorf("(*API)(nil).ServiceProtoFiles() = %v, want nil", files)
	}

	gotDeps := model.FileDependencies("google/cloud/foo/v1/service.proto")
	wantDeps := []string{"google/protobuf/empty.proto", "google/rpc/status.proto"}
	if diff := cmp.Diff(wantDeps, gotDeps); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	gotDeps[0] = "mutated.proto"
	if diff := cmp.Diff(wantDeps, model.FileDependencies("google/cloud/foo/v1/service.proto")); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}

	gotFiles := model.ServiceProtoFiles()
	wantFiles := []string{"google/cloud/foo/v1/service.proto"}
	if diff := cmp.Diff(wantFiles, gotFiles); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	gotFiles[0] = "mutated.proto"
	if diff := cmp.Diff(wantFiles, model.ServiceProtoFiles()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}

	// Verify NewAPIBuilderFrom and Filter preserve and clone source metadata.
	copied := NewAPIBuilderFrom(model).BuildWithoutValidations()
	filtered := model.Filter(nil)
	for _, clone := range []*API{copied, filtered} {
		if diff := cmp.Diff(SourceLocation{File: "google/protobuf/field_mask.proto", Line: 240}, clone.SourceLocation("google.protobuf.FieldMask")); diff != "" {
			t.Errorf("cloned API SourceLocation mismatch (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(wantDeps, clone.FileDependencies("google/cloud/foo/v1/service.proto")); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
		if diff := cmp.Diff(wantFiles, clone.ServiceProtoFiles()); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	}

	replaced := NewAPIBuilder().
		WithSourceLocations(map[string]SourceLocation{
			".pkg.Msg": {File: "pkg/msg.proto", Line: 10},
		}).
		WithFileDependencies(map[string][]string{
			"pkg/msg.proto": {"dep.proto"},
		}).
		BuildWithoutValidations()
	if diff := cmp.Diff(SourceLocation{File: "pkg/msg.proto", Line: 10}, replaced.SourceLocation("pkg.Msg")); diff != "" {
		t.Errorf("WithSourceLocations lookup mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"dep.proto"}, replaced.FileDependencies("pkg/msg.proto")); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
}

func TestMethodAndServiceSourceMetadata(t *testing.T) {
	rawHTTP := &RawHTTPRule{
		Verb:         "POST",
		Path:         "/v1/{parent=projects/*}/books",
		Body:         "book",
		ResponseBody: "result",
		AdditionalBindings: []*RawHTTPRule{
			{
				Verb: "PUT",
				Path: "/v1/{parent=projects/*}/books:upsert",
				Body: "*",
			},
		},
	}
	protoRawHTTP := &RawHTTPRule{
		Verb: "GET",
		Path: "/v1/{name=operations}",
	}
	rawRouting := []*RawRoutingParameter{
		{Field: "parent", PathTemplate: "{project=projects/*}/**"},
		{Field: "request_id", PathTemplate: ""},
	}
	method := NewMethodBuilder().
		WithName("CreateBook").
		WithID(".test.BookService.CreateBook").
		WithRawDocumentation(" Creates a book.\n").
		WithOperationService("ZoneOperations").
		WithRawMethodSignatures("", "parent,book").
		WithRawHTTP(rawHTTP).
		WithProtoRawHTTP(protoRawHTTP).
		WithRawRoutingParameters(rawRouting...).
		WithMixinFromHTTPRules(true).
		WithMixinInServiceConfigAPIs(true).
		WithConfiguredAutoPopulatedFieldNames("request_id", "trace_id").
		WithIdempotencyLevel(2).
		Build()

	svc := NewServiceBuilder().
		WithName("BookService").
		WithID(".test.BookService").
		WithRawDocumentation(" Manages books.\n").
		WithOAuthScopes("https://www.googleapis.com/auth/cloud-platform").
		WithAPIVersion("v1_20260101").
		WithMethods(method).
		Build()

	// Mutating caller inputs must not affect the built method.
	rawHTTP.Verb = "DELETE"
	rawHTTP.AdditionalBindings[0].Verb = "GET"
	protoRawHTTP.Verb = "PATCH"
	rawRouting[0].Field = "mutated"

	if diff := cmp.Diff(" Manages books.\n", svc.RawDocumentation()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"https://www.googleapis.com/auth/cloud-platform"}, svc.OAuthScopes()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff("v1_20260101", svc.APIVersion()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}

	wantHTTP := &RawHTTPRule{
		Verb:         "POST",
		Path:         "/v1/{parent=projects/*}/books",
		Body:         "book",
		ResponseBody: "result",
		AdditionalBindings: []*RawHTTPRule{
			{
				Verb: "PUT",
				Path: "/v1/{parent=projects/*}/books:upsert",
				Body: "*",
			},
		},
	}
	wantRouting := []*RawRoutingParameter{
		{Field: "parent", PathTemplate: "{project=projects/*}/**"},
		{Field: "request_id", PathTemplate: ""},
	}
	if diff := cmp.Diff(" Creates a book.\n", method.RawDocumentation()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff("ZoneOperations", method.OperationService()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"", "parent,book"}, method.RawMethodSignatures()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	wantProtoHTTP := &RawHTTPRule{
		Verb: "GET",
		Path: "/v1/{name=operations}",
	}
	if diff := cmp.Diff(wantHTTP, method.RawHTTP()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantProtoHTTP, method.ProtoRawHTTP()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantRouting, method.RawRoutingParameters()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if !method.MixinFromHTTPRules() {
		t.Errorf("MixinFromHTTPRules() = false, want true")
	}
	if !method.MixinInServiceConfigAPIs() {
		t.Errorf("MixinInServiceConfigAPIs() = false, want true")
	}
	if diff := cmp.Diff([]string{"request_id", "trace_id"}, method.ConfiguredAutoPopulatedFieldNames()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(int32(2), method.IdempotencyLevel()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}

	// Verify defensive copies on getters and Service.Clone / Method.CloneForService.
	gotHTTP := method.RawHTTP()
	gotHTTP.Verb = "PATCH"
	gotHTTP.AdditionalBindings[0].Path = "/mutated"
	if diff := cmp.Diff(wantHTTP, method.RawHTTP()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	gotProtoHTTP := method.ProtoRawHTTP()
	gotProtoHTTP.Path = "/mutated"
	if diff := cmp.Diff(wantProtoHTTP, method.ProtoRawHTTP()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	gotRouting := method.RawRoutingParameters()
	gotRouting[0].PathTemplate = "mutated"
	if diff := cmp.Diff(wantRouting, method.RawRoutingParameters()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}

	clonedSvc := svc.Clone()
	if diff := cmp.Diff(svc.OAuthScopes(), clonedSvc.OAuthScopes()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(svc.APIVersion(), clonedSvc.APIVersion()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(svc.RawDocumentation(), clonedSvc.RawDocumentation()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	clonedMethod := clonedSvc.Methods()[0]
	if diff := cmp.Diff(wantHTTP, clonedMethod.RawHTTP()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(wantProtoHTTP, clonedMethod.ProtoRawHTTP()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if !clonedMethod.MixinInServiceConfigAPIs() {
		t.Errorf("clonedMethod.MixinInServiceConfigAPIs() = false, want true")
	}
	if diff := cmp.Diff(wantRouting, clonedMethod.RawRoutingParameters()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"", "parent,book"}, clonedMethod.RawMethodSignatures()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"request_id", "trace_id"}, clonedMethod.ConfiguredAutoPopulatedFieldNames()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff("ZoneOperations", clonedMethod.OperationService()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(int32(2), clonedMethod.IdempotencyLevel()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}

	if (*RawHTTPRule)(nil).Clone() != nil {
		t.Errorf("(*RawHTTPRule)(nil).Clone() != nil")
	}
	if (*RawRoutingParameter)(nil).Clone() != nil {
		t.Errorf("(*RawRoutingParameter)(nil).Clone() != nil")
	}
}

func TestMessageFieldOneOfEnumSourceMetadata(t *testing.T) {
	field := NewFieldBuilder().
		WithName("request_id").
		WithNumber(7).
		WithHasPresence(true).
		WithFormatUUID4(true).
		WithRawDocumentation(" Unique request ID.\n").
		Build()

	copiedField := NewFieldBuilderFrom(field).Build()
	for _, f := range []*Field{field, copiedField} {
		if diff := cmp.Diff(int32(7), f.Number()); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
		if !f.HasPresence() {
			t.Errorf("HasPresence() = false, want true")
		}
		if !f.FormatUUID4() {
			t.Errorf("FormatUUID4() = false, want true")
		}
		if diff := cmp.Diff(" Unique request ID.\n", f.RawDocumentation()); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	}

	oneof := NewOneOfBuilder().
		WithName("choice").
		WithRawDocumentation(" Choice oneof.\n").
		Build()
	if diff := cmp.Diff(" Choice oneof.\n", oneof.RawDocumentation()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}

	msg := NewMessageBuilder().
		WithName("CreateRequest").
		WithRawDocumentation(" CreateRequest docs.\n").
		Build()
	copiedMsg := NewMessageBuilderFrom(msg).Build()
	for _, m := range []*Message{msg, copiedMsg} {
		if diff := cmp.Diff(" CreateRequest docs.\n", m.RawDocumentation()); diff != "" {
			t.Errorf("mismatch (-want +got):\n%s", diff)
		}
	}

	ev := NewEnumValueBuilder().
		WithName("STATE_ACTIVE").
		WithNumber(1).
		WithRawDocumentation(" Active enum value.\n").
		Build()
	en := NewEnumBuilder().
		WithName("State").
		WithRawDocumentation(" State enum.\n").
		WithValues(ev).
		Build()
	if diff := cmp.Diff(" State enum.\n", en.RawDocumentation()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(" Active enum value.\n", ev.RawDocumentation()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
}

func TestFluentSourceMetadataHelpers(t *testing.T) {
	f := NewTestField("request_id").
		WithNumber(3).
		WithHasPresence(true).
		WithFormatUUID4(true).
		WithRawDocumentation(" raw field\n")
	o := NewTestOneOf("payload").
		WithRawDocumentation(" raw oneof\n")
	ev := NewTestEnumValue("OK", 0).
		WithRawDocumentation(" raw ev\n")
	en := NewTestEnum("Code").
		WithRawDocumentation(" raw enum\n").
		WithValues(ev)
	msg := NewTestMessage("Req").
		WithRawDocumentation(" raw msg\n").
		WithFields(f)
	meth := NewTestMethod("Call").
		WithInput(msg).
		WithRawDocumentation(" raw method\n").
		WithOperationService("GlobalOperations").
		WithRawMethodSignatures("", "request_id").
		WithRawHTTP(&RawHTTPRule{Verb: "POST", Path: "/v1/call"}).
		WithProtoRawHTTP(&RawHTTPRule{Verb: "GET", Path: "/v1/{name=call}"}).
		WithRawRoutingParameters(&RawRoutingParameter{Field: "request_id"}).
		WithMixinFromHTTPRules(true).
		WithMixinInServiceConfigAPIs(true).
		WithConfiguredAutoPopulatedFieldNames("request_id").
		WithIdempotencyLevel(1)
	svc := NewTestService("Svc").
		WithRawDocumentation(" raw svc\n").
		WithOAuthScopes("scope1").
		WithAPIVersion("v1").
		WithMethods(meth)
	model := NewTestAPI([]*Message{msg}, []*Enum{en}, []*Service{svc}).
		WithSourceLocation(".test.Req", "a.proto", 8).
		WithFileDependencies("a.proto", "b.proto").
		WithServiceProtoFiles("a.proto")

	if diff := cmp.Diff(SourceLocation{File: "a.proto", Line: 8}, model.SourceLocation("test.Req")); diff != "" {
		t.Errorf("SourceLocation() mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"b.proto"}, model.FileDependencies("a.proto")); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"a.proto"}, model.ServiceProtoFiles()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if f.Number() != 3 || !f.HasPresence() || !f.FormatUUID4() || f.RawDocumentation() != " raw field\n" {
		t.Errorf("unexpected field fluent metadata: %+v", f)
	}
	if o.RawDocumentation() != " raw oneof\n" {
		t.Errorf("unexpected oneof fluent metadata: %+v", o)
	}
	if en.RawDocumentation() != " raw enum\n" {
		t.Errorf("unexpected enum fluent metadata: %+v", en)
	}
	if ev.RawDocumentation() != " raw ev\n" {
		t.Errorf("unexpected enum value fluent metadata: %+v", ev)
	}
	if msg.RawDocumentation() != " raw msg\n" || msg.SourceLocation() != (SourceLocation{File: "a.proto", Line: 8}) {
		t.Errorf("unexpected message fluent metadata: %+v", msg)
	}
	if meth.RawDocumentation() != " raw method\n" || meth.OperationService() != "GlobalOperations" || !meth.MixinFromHTTPRules() || !meth.MixinInServiceConfigAPIs() || meth.IdempotencyLevel() != 1 {
		t.Errorf("unexpected method fluent metadata: %+v", meth)
	}
	if diff := cmp.Diff([]string{"", "request_id"}, meth.RawMethodSignatures()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(&RawHTTPRule{Verb: "POST", Path: "/v1/call"}, meth.RawHTTP()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff(&RawHTTPRule{Verb: "GET", Path: "/v1/{name=call}"}, meth.ProtoRawHTTP()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]*RawRoutingParameter{{Field: "request_id"}}, meth.RawRoutingParameters()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if diff := cmp.Diff([]string{"request_id"}, meth.ConfiguredAutoPopulatedFieldNames()); diff != "" {
		t.Errorf("mismatch (-want +got):\n%s", diff)
	}
	if svc.RawDocumentation() != " raw svc\n" || svc.APIVersion() != "v1" || len(svc.OAuthScopes()) != 1 {
		t.Errorf("unexpected service fluent metadata: %+v", svc)
	}
}
