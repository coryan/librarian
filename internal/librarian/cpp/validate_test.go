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

package cpp

import (
	"errors"
	"strings"
	"testing"

	"github.com/googleapis/librarian/internal/config"
)

func TestValidate(t *testing.T) {
	validCfg := &config.Config{
		Language: config.LanguageCpp,
		Libraries: []*config.Library{
			nil,
			{Name: "non_cpp"},
			{
				Name: "empty_discovery_protos",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{},
				},
			},
			{
				Name: "compute_protos_only",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath:      "generator/discovery/compute_public_google_rest_v1.json",
						DocumentURL:       "file:///workspace/generator/discovery/compute_public_google_rest_v1.json",
						OutputPath:        "protos",
						ExportOutputPath:  ".",
						CopyrightYear:     "2026",
						OperationServices: []string{"GlobalOperations", "ZoneOperations"},
					},
				},
			},
			{
				Name: "compute_protos_export_subdir",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath:     "generator/discovery/compute.json",
						ExportOutputPath: "exports/headers",
					},
				},
			},
			{
				Name:          "widget_v1",
				Output:        "google/cloud/widget_v1",
				CopyrightYear: "2026",
				Cpp: &config.CppLibrary{
					HTTPOperationServices: []*config.CppHTTPOperationService{
						{
							Service:                    "ZoneOperations",
							IncludeHeader:              "google/cloud/compute/zone_operations/v1/zone_operations.pb.h",
							GetOperationRequestType:    "::google::cloud::cpp::compute::zone_operations::v1::GetOperationRequest",
							CancelOperationRequestType: "::google::cloud::cpp::compute::zone_operations::v1::DeleteOperationRequest",
							OperationPathTemplate:      "/compute/v1/projects/{project}/zones/{zone}/operations/{operation}",
						},
					},
					PaginationOverrides: []*config.CppPaginationOverride{
						{
							FieldName:   "items",
							MessageType: "google.cloud.widget.v1.Item",
						},
					},
					Services: []*config.CppService{
						nil,
						{
							ServiceProtoPath:      "google/cloud/widget/v1/widget.proto",
							ProductPath:           "google/cloud/widget_v1/v1",
							ProtoFileSource:       "googleapis",
							EndpointLocationStyle: "LOCATION_DEPENDENT",
							RetryableStatusCodes:  []string{"kUnavailable"},
							ServiceNameMapping:    map[string]string{"OldSvc": "NewSvc"},
							IdempotencyOverrides: []*config.CppIdempotencyOverride{
								{RPCName: "WidgetService.GetWidget", Idempotency: "IDEMPOTENT"},
							},
						},
						{
							ServiceProtoPath: "google/cloud/widget/v1/omit_conn.proto",
							ProductPath:      "google/cloud/widget_v1/v1",
							OmitConnection:   true,
						},
						{
							ServiceProtoPath: "google/cloud/widget/v1/omit_retry.proto",
							ProductPath:      "google/cloud/widget_v1/v1",
							OmitRetryTraits:  true,
						},
					},
				},
			},
		},
	}

	if err := Validate(nil); err != nil {
		t.Fatalf("Validate(nil) = %v, want nil", err)
	}
	if err := Validate(validCfg); err != nil {
		t.Fatalf("Validate(validCfg) = %v, want nil", err)
	}
}

func TestValidate_Errors(t *testing.T) {
	baseService := func() *config.CppService {
		return &config.CppService{
			ServiceProtoPath:     "google/cloud/foo/v1/foo.proto",
			ProductPath:          "google/cloud/foo/v1",
			CopyrightYear:        "2026",
			RetryableStatusCodes: []string{"kUnavailable"},
		}
	}

	for _, test := range []struct {
		name    string
		lib     *config.Library
		wantErr error
		wantSub string
	}{
		{
			name: "invalid library name",
			lib: &config.Library{
				Name: "1bad-name",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{baseService()},
				},
			},
			wantErr: ErrInvalidLibraryName,
		},
		{
			name: "empty service_proto_path",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						{
							ProductPath:          "google/cloud/foo/v1",
							CopyrightYear:        "2026",
							RetryableStatusCodes: []string{"kUnavailable"},
						},
					},
				},
			},
			wantErr: ErrMissingServiceProtoPath,
		},
		{
			name: "product_path segment is not valid C++ identifier",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						{
							ServiceProtoPath:     "google/cloud/foo/v1/foo.proto",
							ProductPath:          "google/cloud/foo/bad-seg",
							CopyrightYear:        "2026",
							RetryableStatusCodes: []string{"kUnavailable"},
						},
					},
				},
			},
			wantErr: ErrInvalidProductPath,
		},
		{
			name: "product_path outside library output",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						{
							ServiceProtoPath:     "google/cloud/foo/v1/foo.proto",
							ProductPath:          "google/cloud/other/v1",
							CopyrightYear:        "2026",
							RetryableStatusCodes: []string{"kUnavailable"},
						},
					},
				},
			},
			wantErr: ErrInvalidProductPath,
		},
		{
			name: "unsupported proto_file_source",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						func() *config.CppService {
							s := baseService()
							s.ProtoFileSource = "s3"
							return s
						}(),
					},
				},
			},
			wantErr: ErrUnsupportedProtoFileSource,
		},
		{
			name: "invalid endpoint_location_style",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						func() *config.CppService {
							s := baseService()
							s.EndpointLocationStyle = "UNKNOWN_STYLE"
							return s
						}(),
					},
				},
			},
			wantSub: "endpoint_location_style",
		},
		{
			name: "invalid idempotency override",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						func() *config.CppService {
							s := baseService()
							s.IdempotencyOverrides = []*config.CppIdempotencyOverride{
								{RPCName: "Svc.Get", Idempotency: "MAYBE"},
							}
							return s
						}(),
					},
				},
			},
			wantSub: "idempotency override",
		},
		{
			name: "empty retryable_status_codes without omit flags",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						{
							ServiceProtoPath: "google/cloud/foo/v1/foo.proto",
							ProductPath:      "google/cloud/foo/v1",
							CopyrightYear:    "2026",
						},
					},
				},
			},
			wantSub: "retryable_status_codes must not be empty",
		},
		{
			name: "missing copyright_year",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						{
							ServiceProtoPath:     "google/cloud/foo/v1/foo.proto",
							ProductPath:          "google/cloud/foo/v1",
							RetryableStatusCodes: []string{"kUnavailable"},
						},
					},
				},
			},
			wantSub: "copyright_year is required",
		},
		{
			name: "invalid service_name_mapping target",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					Services: []*config.CppService{
						func() *config.CppService {
							s := baseService()
							s.ServiceNameMapping = map[string]string{"Svc": "Invalid-Name"}
							return s
						}(),
					},
				},
			},
			wantSub: "service_name_mapping",
		},
		{
			name: "incomplete http_operation_services",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					HTTPOperationServices: []*config.CppHTTPOperationService{
						{Service: "ZoneOperations"},
					},
					Services: []*config.CppService{baseService()},
				},
			},
			wantSub: "http_operation_services",
		},
		{
			name: "incomplete pagination_overrides",
			lib: &config.Library{
				Name:   "foo",
				Output: "google/cloud/foo",
				Cpp: &config.CppLibrary{
					PaginationOverrides: []*config.CppPaginationOverride{
						{FieldName: "items"},
					},
					Services: []*config.CppService{baseService()},
				},
			},
			wantSub: "pagination_overrides",
		},
		{
			name: "discovery_protos missing document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						OutputPath: "protos",
					},
				},
			},
			wantSub: "document_path is required",
		},
		{
			name: "discovery_protos whitespace document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "   ",
					},
				},
			},
			wantSub: "document_path is required",
		},
		{
			name: "discovery_protos copyright_year without document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						CopyrightYear: "2026",
					},
				},
			},
			wantSub: "document_path is required",
		},
		{
			name: "discovery_protos absolute document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "/etc/compute.json",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
			wantSub: "document_path",
		},
		{
			name: "discovery_protos traversal document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "../compute.json",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
			wantSub: "document_path",
		},
		{
			name: "discovery_protos backslash document_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: `generator\compute.json`,
					},
				},
			},
			wantErr: ErrInvalidProductPath,
			wantSub: "document_path",
		},
		{
			name: "discovery_protos dot output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "generator/compute.json",
						OutputPath:   ".",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
			wantSub: "output_path",
		},
		{
			name: "discovery_protos traversal output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "generator/compute.json",
						OutputPath:   "../protos",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
			wantSub: "output_path",
		},
		{
			name: "discovery_protos absolute output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath: "generator/compute.json",
						OutputPath:   "/tmp/protos",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
			wantSub: "output_path",
		},
		{
			name: "discovery_protos absolute export_output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath:     "generator/compute.json",
						ExportOutputPath: "/tmp/exports",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
			wantSub: "export_output_path",
		},
		{
			name: "discovery_protos traversal export_output_path",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath:     "generator/compute.json",
						ExportOutputPath: "../exports",
					},
				},
			},
			wantErr: ErrInvalidProductPath,
			wantSub: "export_output_path",
		},
		{
			name: "discovery_protos empty operation_services entry",
			lib: &config.Library{
				Name: "compute",
				Cpp: &config.CppLibrary{
					DiscoveryProtos: &config.CppDiscoveryProtos{
						DocumentPath:      "generator/compute.json",
						OperationServices: []string{"GlobalOperations", "   "},
					},
				},
			},
			wantSub: "operation_services[1]",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := Validate(&config.Config{
				Language:  config.LanguageCpp,
				Libraries: []*config.Library{test.lib},
			})
			if err == nil {
				t.Fatal("Validate() = nil, want error")
			}
			if test.wantErr != nil && !errors.Is(err, test.wantErr) {
				t.Errorf("Validate() error = %v, wantErr %v", err, test.wantErr)
			}
			if test.wantSub != "" && !strings.Contains(err.Error(), test.wantSub) {
				t.Errorf("Validate() error = %q, want substring %q", err.Error(), test.wantSub)
			}
		})
	}
}
