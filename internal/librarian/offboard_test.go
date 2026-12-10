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

package librarian

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/googleapis/librarian/internal/config"
	"github.com/googleapis/librarian/internal/yaml"
)

func TestSupportsTombstone(t *testing.T) {
	for _, test := range []struct {
		language string
		want     bool
	}{
		{config.LanguageRust, true},
		{config.LanguageSwift, true},
		{config.LanguageDart, false},
		{config.LanguageDotnet, false},
		{config.LanguageFake, false},
		{config.LanguageGo, false},
		{config.LanguageJava, false},
		{config.LanguageNodejs, false},
		{config.LanguagePhp, false},
		{config.LanguagePython, false},
		{config.LanguageRuby, false},
	} {
		t.Run(test.language, func(t *testing.T) {
			if got := supportsTombstone(test.language); got != test.want {
				t.Errorf("supportsTombstone(%q) = %v, want %v", test.language, got, test.want)
			}
		})
	}
}

func TestOffboardCommand(t *testing.T) {
	// Use commit+sha256 without dir to verify offboard never fetches sources
	// or reads protos from disk.
	googleapisSource := &config.Sources{
		Googleapis: &config.Source{
			Commit: "94ccedca05acb0bb60780789e93371c9e4100ddc",
			SHA256: "fff40946e897d96bbdccd566cb993048a87029b7e08eacee3fe99eac792721ba",
		},
	}

	for _, test := range []struct {
		name        string
		libraryName string
		cfg         *config.Config
		want        *config.Library
	}{
		{
			name:        "rust standard library",
			libraryName: "google-cloud-beyondcorp-appconnections-v1",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:                "google-cloud-beyondcorp-appconnections-v1",
						Version:             "1.16.0",
						Comment:             "legacy comment",
						CopyrightYear:       "2025",
						APIs:                []*config.API{{Path: "google/cloud/beyondcorp/appconnections/v1"}},
						Keep:                []string{"Cargo.toml"},
						Roots:               []string{"googleapis"},
						SkipGenerate:        true,
						SkipRelease:         true,
						SpecificationFormat: config.SpecProtobuf,
						Rust: &config.RustCrate{
							PackageDependencies: []*config.RustPackageDependency{{Name: "wkt", Package: "google-cloud-wkt"}},
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-beyondcorp-appconnections-v1",
				Version:       "1.16.0",
				CopyrightYear: "2025",
				Offboarded:    true,
			},
		},
		{
			name:        "rust custom api path preserves resolved output",
			libraryName: "google-cloud-trace-v1",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-trace-v1",
						Version:       "1.10.0",
						CopyrightYear: "2025",
						APIs:          []*config.API{{Path: "google/devtools/cloudtrace/v1"}},
						Rust: &config.RustCrate{
							PackageNameOverride: "google-cloud-trace-v1",
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-trace-v1",
				Version:       "1.10.0",
				CopyrightYear: "2025",
				Offboarded:    true,
				Output:        "src/generated/devtools/cloudtrace/v1",
			},
		},
		{
			name:        "rust custom output with roots and skip_release",
			libraryName: "google-cloud-showcase-v1beta1",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-showcase-v1beta1",
						Version:       "1.0.0",
						CopyrightYear: "2026",
						APIs:          []*config.API{{Path: "schema/google/showcase/v1beta1"}},
						Output:        "src/generated/showcase/",
						Roots:         []string{"showcase", "googleapis"},
						SkipRelease:   true,
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-showcase-v1beta1",
				Version:       "1.0.0",
				CopyrightYear: "2026",
				Offboarded:    true,
				Output:        "src/generated/showcase",
			},
		},
		{
			name:        "rust veneer preserves output and title_override",
			libraryName: "google-cloud-storage",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-storage",
						Version:       "0.35.0",
						CopyrightYear: "2025",
						TitleOverride: "Cloud Storage API",
						Output:        "src/storage",
						Rust: &config.RustCrate{
							Modules: []*config.RustModule{{Output: "src/storage/src/generated/gapic", APIPath: "google/storage/v2"}},
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-storage",
				Version:       "0.35.0",
				CopyrightYear: "2025",
				TitleOverride: "Cloud Storage API",
				Offboarded:    true,
				Output:        "src/storage",
			},
		},
		{
			name:        "swift standard library without override",
			libraryName: "google-cloud-tpu-v2",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-tpu-v2",
						Version:       "0.7.0",
						CopyrightYear: "2026",
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-tpu-v2",
				Version:       "0.7.0",
				CopyrightYear: "2026",
				Offboarded:    true,
			},
		},
		{
			name:        "swift preserves non-default library_name_override and clears skip_generate",
			libraryName: "google-cloud-beyondcorp-appconnections-v1",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-beyondcorp-appconnections-v1",
						Version:       "0.7.0",
						CopyrightYear: "2026",
						SkipGenerate:  true,
						Swift: &config.SwiftPackage{
							LibraryNameOverride: "GoogleCloudBeyondCorpAppConnectionsV1",
							IncludeList:         []string{"foo.proto"},
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-beyondcorp-appconnections-v1",
				Version:       "0.7.0",
				CopyrightYear: "2026",
				Offboarded:    true,
				Swift: &config.SwiftPackage{
					LibraryNameOverride: "GoogleCloudBeyondCorpAppConnectionsV1",
				},
			},
		},
		{
			name:        "swift strips redundant library_name_override and default output",
			libraryName: "google-showcase-v1beta1",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-showcase-v1beta1",
						Version:       "0.3.0",
						CopyrightYear: "2026",
						APIs:          []*config.API{{Path: "schema/google/showcase/v1beta1"}},
						Output:        "generated/swift-google-showcase-v1beta1",
						Roots:         []string{"showcase", "googleapis"},
						SkipRelease:   true,
						Swift: &config.SwiftPackage{
							LibraryNameOverride: "GoogleShowcaseV1Beta1",
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-showcase-v1beta1",
				Version:       "0.3.0",
				CopyrightYear: "2026",
				Offboarded:    true,
			},
		},
		{
			name:        "swift preserves package_name_override",
			libraryName: "google-cloud-tpu-v2",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-tpu-v2",
						Version:       "0.7.0",
						CopyrightYear: "2026",
						Swift: &config.SwiftPackage{
							PackageNameOverride: "swift-custom-tpu",
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-tpu-v2",
				Version:       "0.7.0",
				CopyrightYear: "2026",
				Offboarded:    true,
				Swift: &config.SwiftPackage{
					PackageNameOverride: "swift-custom-tpu",
				},
			},
		},
		{
			name:        "swift migrates legacy package-version tombstone",
			libraryName: "google-cloud-timeseriesinsights-v1",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-timeseriesinsights-v1",
						Version:       "0.5.0",
						CopyrightYear: "2026",
						Output:        "generated/swift-google-cloud-timeseriesinsights-v1/Sources/GoogleCloudTimeseriesInsightsV1/version",
						Swift: &config.SwiftPackage{
							LibraryNameOverride: "GoogleCloudTimeseriesInsightsV1",
							Modules: []*config.SwiftModule{
								{
									Output:     "generated/swift-google-cloud-timeseriesinsights-v1/Sources/GoogleCloudTimeseriesInsightsV1/version",
									ModuleType: "package-version",
								},
							},
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-timeseriesinsights-v1",
				Version:       "0.5.0",
				CopyrightYear: "2026",
				Offboarded:    true,
				Swift: &config.SwiftPackage{
					LibraryNameOverride: "GoogleCloudTimeseriesInsightsV1",
				},
			},
		},
		{
			name:        "swift veneer collapses output to package root",
			libraryName: "google-cloud-storage",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-storage",
						Version:       "0.7.0",
						CopyrightYear: "2026",
						Output:        "pkgs/swift-google-cloud-storage/Sources/generated/StorageControlProtos",
						Swift: &config.SwiftPackage{
							LibraryNameOverride: "GoogleCloudStorage",
							Modules: []*config.SwiftModule{
								{
									Output:  "pkgs/swift-google-cloud-storage/Sources/generated/StorageControlProtos",
									APIPath: "google/storage/control/v2",
								},
							},
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-storage",
				Version:       "0.7.0",
				CopyrightYear: "2026",
				Offboarded:    true,
				Output:        "pkgs/swift-google-cloud-storage",
			},
		},
		{
			name:        "go clears output and language config",
			libraryName: "secretmanager",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "."},
				Libraries: []*config.Library{
					{
						Name:          "secretmanager",
						Version:       "1.14.0",
						CopyrightYear: "2025",
						TitleOverride: "Secret Manager API",
						Output:        "custom/secretmanager",
						APIs:          []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Keep:          []string{"README.md"},
						Postprocess:   &config.Postprocess{RemoveFile: []string{"foo.txt"}},
						Go:            &config.GoModule{ModulePathVersion: "v1"},
					},
				},
			},
			want: &config.Library{
				Name:          "secretmanager",
				Version:       "1.14.0",
				CopyrightYear: "2025",
				TitleOverride: "Secret Manager API",
				Offboarded:    true,
			},
		},
		{
			name:        "python clears output and language config",
			libraryName: "google-cloud-secret-manager",
			cfg: &config.Config{
				Language: config.LanguagePython,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-secret-manager",
						Version:       "2.20.0",
						CopyrightYear: "2024",
						Output:        "packages/google-cloud-secret-manager",
						APIs:          []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						SkipRelease:   true,
						Python:        &config.PythonPackage{DefaultVersion: "v1"},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-secret-manager",
				Version:       "2.20.0",
				CopyrightYear: "2024",
				Offboarded:    true,
			},
		},
		{
			name:        "java clears output and passes validation",
			libraryName: "secretmanager",
			cfg: &config.Config{
				Language: config.LanguageJava,
				Sources:  googleapisSource,
				Default: &config.Default{
					Output: ".",
					Java:   &config.JavaDefault{LibrariesBOMVersion: "26.0.0"},
				},
				Libraries: []*config.Library{
					{Name: "google-cloud-java", Version: "1.0.0"},
					{Name: "google-cloud-pom-parent", Version: "1.0.0"},
					{
						Name:          "secretmanager",
						Version:       "2.50.0",
						CopyrightYear: "2025",
						Output:        "java-secretmanager",
						APIs:          []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Java:          &config.JavaModule{ReleasedVersion: "2.49.0"},
					},
				},
			},
			want: &config.Library{
				Name:          "secretmanager",
				Version:       "2.50.0",
				CopyrightYear: "2025",
				Offboarded:    true,
			},
		},
		{
			name:        "dart clears output and passes validation",
			libraryName: "google_cloud_secretmanager_v1",
			cfg: &config.Config{
				Language: config.LanguageDart,
				Sources:  googleapisSource,
				Default: &config.Default{
					Output: "generated",
					Dart:   &config.DartPackage{SDKVersion: "^3.9.0"},
				},
				Libraries: []*config.Library{
					{
						Name:          "google_cloud_secretmanager_v1",
						Version:       "0.2.0",
						CopyrightYear: "2025",
						Output:        "generated/google_cloud_secretmanager_v1",
						APIs:          []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Dart:          &config.DartPackage{Dependencies: "http"},
					},
				},
			},
			want: &config.Library{
				Name:          "google_cloud_secretmanager_v1",
				Version:       "0.2.0",
				CopyrightYear: "2025",
				Offboarded:    true,
			},
		},
		{
			name:        "ruby clears output and language config",
			libraryName: "google-cloud-secret_manager-v1",
			cfg: &config.Config{
				Language: config.LanguageRuby,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-secret_manager-v1",
						Version:       "1.2.0",
						CopyrightYear: "2025",
						Output:        "google-cloud-secret_manager-v1",
						APIs:          []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Ruby:          &config.RubyPackage{ToysTasks: []string{"test"}},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-secret_manager-v1",
				Version:       "1.2.0",
				CopyrightYear: "2025",
				Offboarded:    true,
			},
		},
		{
			name:        "fake clears output and apis",
			libraryName: "fake-lib",
			cfg: &config.Config{
				Language: config.LanguageFake,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:          "fake-lib",
						Version:       "0.1.0",
						CopyrightYear: "2026",
						Output:        "out/fake-lib",
						APIs:          []*config.API{{Path: "google/cloud/fake/v1"}},
					},
				},
			},
			want: &config.Library{
				Name:          "fake-lib",
				Version:       "0.1.0",
				CopyrightYear: "2026",
				Offboarded:    true,
			},
		},
		{
			name:        "library preview name offboards preview variant only",
			libraryName: "secretmanager-preview",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "secretmanager",
						Version: "1.14.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Preview: &config.Library{
							Version: "1.15.0-preview.1",
							APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1beta"}},
						},
					},
				},
			},
			want: &config.Library{
				Name:    "secretmanager",
				Version: "1.14.0",
				APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
				Preview: &config.Library{
					Version:    "1.15.0-preview.1",
					Offboarded: true,
				},
			},
		},
		{
			name:        "rust preview name preserves preview output",
			libraryName: "google-cloud-secretmanager-v1-preview",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:    "google-cloud-secretmanager-v1",
						Version: "1.0.0",
						Preview: &config.Library{
							Version: "1.1.0-preview.1",
							Output:  "src/generated/preview/secretmanager/v1",
							APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1beta"}},
						},
					},
				},
			},
			want: &config.Library{
				Name:    "google-cloud-secretmanager-v1",
				Version: "1.0.0",
				Preview: &config.Library{
					Version:    "1.1.0-preview.1",
					Output:     "src/generated/preview/secretmanager/v1",
					Offboarded: true,
				},
			},
		},
		{
			name:        "offboarding stable after preview preserves offboarded preview",
			libraryName: "google-cloud-secretmanager-v1",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-secretmanager-v1",
						Version:       "1.0.0",
						CopyrightYear: "2026",
						Preview: &config.Library{
							Version:    "1.1.0-preview.1",
							Output:     "src/generated/preview/secretmanager/v1",
							Offboarded: true,
						},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-secretmanager-v1",
				Version:       "1.0.0",
				CopyrightYear: "2026",
				Offboarded:    true,
				Preview: &config.Library{
					Version:    "1.1.0-preview.1",
					Output:     "src/generated/preview/secretmanager/v1",
					Offboarded: true,
				},
			},
		},
		{
			name:        "ruby versioned gem offboards after wrapper is offboarded",
			libraryName: "google-cloud-secret_manager-v1",
			cfg: &config.Config{
				Language: config.LanguageRuby,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:       "google-cloud-secret_manager",
						Version:    "1.0.0",
						Offboarded: true,
					},
					{
						Name:          "google-cloud-secret_manager-v1",
						Version:       "1.2.0",
						CopyrightYear: "2026",
						APIs:          []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					},
				},
			},
			want: &config.Library{
				Name:          "google-cloud-secret_manager-v1",
				Version:       "1.2.0",
				CopyrightYear: "2026",
				Offboarded:    true,
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			tempDir := t.TempDir()
			t.Chdir(tempDir)
			if err := yaml.Write(config.LibrarianYAML, test.cfg); err != nil {
				t.Fatal(err)
			}
			if err := Run(t.Context(), "librarian", "offboard", test.libraryName); err != nil {
				t.Fatal(err)
			}
			gotCfg, err := yaml.Read[config.Config](config.LibrarianYAML)
			if err != nil {
				t.Fatal(err)
			}
			got, err := FindLibrary(gotCfg, trimPreviewName(test.libraryName))
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(test.want, got); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestOffboardCommand_Idempotent(t *testing.T) {
	googleapisSource := &config.Sources{
		Googleapis: &config.Source{
			Commit: "94ccedca05acb0bb60780789e93371c9e4100ddc",
			SHA256: "fff40946e897d96bbdccd566cb993048a87029b7e08eacee3fe99eac792721ba",
		},
	}
	for _, test := range []struct {
		name        string
		libraryName string
		cfg         *config.Config
	}{
		{
			name:        "rust standard",
			libraryName: "google-cloud-beyondcorp-appconnections-v1",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-beyondcorp-appconnections-v1",
						Version:       "1.16.0",
						CopyrightYear: "2025",
					},
				},
			},
		},
		{
			name:        "rust custom output",
			libraryName: "google-cloud-showcase-v1beta1",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-showcase-v1beta1",
						Version:       "1.0.0",
						CopyrightYear: "2026",
						Output:        "src/generated/showcase",
					},
				},
			},
		},
		{
			name:        "swift with library_name_override",
			libraryName: "google-cloud-beyondcorp-appconnections-v1",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-beyondcorp-appconnections-v1",
						Version:       "0.7.0",
						CopyrightYear: "2026",
						Swift: &config.SwiftPackage{
							LibraryNameOverride: "GoogleCloudBeyondCorpAppConnectionsV1",
						},
					},
				},
			},
		},
		{
			name:        "go",
			libraryName: "secretmanager",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:          "secretmanager",
						Version:       "1.14.0",
						CopyrightYear: "2025",
						APIs:          []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					},
				},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			tempDir := t.TempDir()
			t.Chdir(tempDir)
			if err := yaml.Write(config.LibrarianYAML, test.cfg); err != nil {
				t.Fatal(err)
			}
			if err := Run(t.Context(), "librarian", "offboard", test.libraryName); err != nil {
				t.Fatal(err)
			}
			first, err := os.ReadFile(filepath.Join(tempDir, config.LibrarianYAML))
			if err != nil {
				t.Fatal(err)
			}
			if err := Run(t.Context(), "librarian", "offboard", test.libraryName); err != nil {
				t.Fatal(err)
			}
			second, err := os.ReadFile(filepath.Join(tempDir, config.LibrarianYAML))
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(first), string(second)); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestOffboardCommand_Error(t *testing.T) {
	cfg := &config.Config{
		Language: config.LanguageRust,
		Sources: &config.Sources{
			Googleapis: &config.Source{Commit: "abc", SHA256: "def"},
		},
		Libraries: []*config.Library{
			{Name: "google-cloud-secretmanager-v1"},
		},
	}
	for _, test := range []struct {
		name        string
		args        []string
		writeConfig bool
		wantErr     error
	}{
		{
			name:        "no args",
			args:        []string{"librarian", "offboard"},
			writeConfig: true,
			wantErr:     errWrongLibraryCount,
		},
		{
			name:        "too many args",
			args:        []string{"librarian", "offboard", "lib1", "lib2"},
			writeConfig: true,
			wantErr:     errWrongLibraryCount,
		},
		{
			name:        "missing library",
			args:        []string{"librarian", "offboard", "nonexistent"},
			writeConfig: true,
			wantErr:     ErrLibraryNotFound,
		},
		{
			name:        "missing librarian.yaml",
			args:        []string{"librarian", "offboard", "google-cloud-secretmanager-v1"},
			writeConfig: false,
			wantErr:     fs.ErrNotExist,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			tempDir := t.TempDir()
			t.Chdir(tempDir)
			if test.writeConfig {
				if err := yaml.Write(config.LibrarianYAML, cfg); err != nil {
					t.Fatal(err)
				}
			}
			gotErr := Run(t.Context(), test.args...)
			if !errors.Is(gotErr, test.wantErr) {
				t.Errorf("Run(%v) error = %v, wantErr %v", test.args, gotErr, test.wantErr)
			}
		})
	}
}

func TestOffboardCommand_ErrorNoMutation(t *testing.T) {
	googleapisSource := &config.Sources{
		Googleapis: &config.Source{Commit: "abc", SHA256: "def"},
	}
	for _, test := range []struct {
		name    string
		target  string
		cfg     *config.Config
		wantErr error
	}{
		{
			name:   "preview library name without preview variant",
			target: "secretmanager-preview",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name: "secretmanager",
						APIs: []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					},
				},
			},
			wantErr: errNoPreviewVariant,
		},
		{
			name:   "stable library with active preview fails fast",
			target: "secretmanager",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "secretmanager",
						Version: "1.14.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Preview: &config.Library{
							Version: "1.15.0-preview.1",
							APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1beta"}},
						},
					},
				},
			},
			wantErr: errActivePreview,
		},
		{
			name:   "ruby versioned gem referenced by active wrapper apis fails fast",
			target: "google-cloud-secret_manager-v1",
			cfg: &config.Config{
				Language: config.LanguageRuby,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-cloud-secret_manager",
						Version: "1.0.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Ruby:    &config.RubyPackage{WrapperOf: []string{"v1:0.0"}},
					},
					{
						Name:    "google-cloud-secret_manager-v1",
						Version: "1.2.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					},
				},
			},
			wantErr: errActiveRubyWrapper,
		},
		{
			name:   "ruby versioned gem referenced by active wrapper_of fails fast",
			target: "google-cloud-secret_manager-v1beta1",
			cfg: &config.Config{
				Language: config.LanguageRuby,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-cloud-secret_manager",
						Version: "1.0.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Ruby:    &config.RubyPackage{WrapperOf: []string{"v1:0.0;v1beta1:0.1"}},
					},
					{
						Name:    "google-cloud-secret_manager-v1beta1",
						Version: "0.5.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1beta1"}},
					},
				},
			},
			wantErr: errActiveRubyWrapper,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			tempDir := t.TempDir()
			t.Chdir(tempDir)
			if err := yaml.Write(config.LibrarianYAML, test.cfg); err != nil {
				t.Fatal(err)
			}
			wantYAML, err := os.ReadFile(config.LibrarianYAML)
			if err != nil {
				t.Fatal(err)
			}
			gotErr := Run(t.Context(), "librarian", "offboard", test.target)
			if !errors.Is(gotErr, test.wantErr) {
				t.Errorf("Run(offboard %q) error = %v, want %v", test.target, gotErr, test.wantErr)
			}
			gotYAML, err := os.ReadFile(config.LibrarianYAML)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(wantYAML), string(gotYAML)); diff != "" {
				t.Errorf("librarian.yaml mutated (-want +got):\n%s", diff)
			}
		})
	}
}

func TestOffboardCommand_API(t *testing.T) {
	googleapisSource := &config.Sources{
		Googleapis: &config.Source{
			Commit: "94ccedca05acb0bb60780789e93371c9e4100ddc",
			SHA256: "fff40946e897d96bbdccd566cb993048a87029b7e08eacee3fe99eac792721ba",
		},
	}

	for _, test := range []struct {
		name   string
		target string
		cfg    *config.Config
		want   []*config.Library
	}{
		{
			name:   "go multi-api removes only offboarded version",
			target: "google/shopping/merchant/accounts/v1beta",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "shopping",
						Version: "1.5.0",
						APIs: []*config.API{
							{Path: "google/shopping/merchant/accounts/v1"},
							{
								Path: "google/shopping/merchant/accounts/v1beta",
								Go: &config.GoAPI{
									ImportPath: "shopping/merchant/accounts/apiv1beta",
									NoSnippets: true,
								},
							},
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "shopping",
					Version: "1.5.0",
					APIs: []*config.API{
						{Path: "google/shopping/merchant/accounts/v1"},
					},
				},
			},
		},
		{
			name:   "java multi-api removes only offboarded version and api config",
			target: "google/shopping/merchant/accounts/v1beta",
			cfg: &config.Config{
				Language: config.LanguageJava,
				Sources:  googleapisSource,
				Default: &config.Default{
					Java: &config.JavaDefault{LibrariesBOMVersion: "26.50.0"},
				},
				Libraries: []*config.Library{
					{Name: "google-cloud-java", Version: "1.50.0"},
					{Name: "google-cloud-pom-parent", Version: "1.50.0"},
					{
						Name:    "google-shopping-merchant-accounts",
						Version: "1.2.0-SNAPSHOT",
						APIs: []*config.API{
							{Path: "google/shopping/merchant/accounts/v1"},
							{
								Path: "google/shopping/merchant/accounts/v1beta",
								Java: &config.JavaAPI{
									GAPICArtifactIDOverride: "google-shopping-merchant-accounts-v1beta",
								},
							},
						},
					},
				},
			},
			want: []*config.Library{
				{Name: "google-cloud-java", Version: "1.50.0"},
				{Name: "google-cloud-pom-parent", Version: "1.50.0"},
				{
					Name:    "google-shopping-merchant-accounts",
					Version: "1.2.0-SNAPSHOT",
					APIs: []*config.API{
						{Path: "google/shopping/merchant/accounts/v1"},
					},
				},
			},
		},
		{
			name:   "php multi-api removes only offboarded version and api config",
			target: "google/shopping/merchant/accounts/v1beta",
			cfg: &config.Config{
				Language: config.LanguagePhp,
				Sources:  googleapisSource,
				Default: &config.Default{
					PHP: &config.PHPDefault{CommonResources: new(false)},
				},
				Libraries: []*config.Library{
					{
						Name:    "google-shopping-merchant-accounts",
						Version: "1.3.0",
						APIs: []*config.API{
							{Path: "google/shopping/merchant/accounts/v1"},
							{
								Path: "google/shopping/merchant/accounts/v1beta",
								PHP: &config.PHPAPI{
									StagingSubdir: "AccountsV1beta",
								},
							},
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "google-shopping-merchant-accounts",
					Version: "1.3.0",
					APIs: []*config.API{
						{Path: "google/shopping/merchant/accounts/v1"},
					},
				},
			},
		},
		{
			name:   "python multi-api removes per-api fields and updates default_version",
			target: "google/shopping/merchant/accounts/v1beta",
			cfg: &config.Config{
				Language: config.LanguagePython,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-shopping-merchant-accounts",
						Version: "1.4.0",
						APIs: []*config.API{
							{Path: "google/shopping/merchant/accounts/v1"},
							{Path: "google/shopping/merchant/accounts/v1beta"},
						},
						Python: &config.PythonPackage{
							DefaultVersion: "v1beta",
							OptArgsByAPI: map[string][]string{
								"google/shopping/merchant/accounts/v1":     {"python-gapic-name=accounts_v1"},
								"google/shopping/merchant/accounts/v1beta": {"python-gapic-name=accounts_v1beta"},
							},
							ProtoOnlyAPIs: []string{"google/shopping/merchant/accounts/v1beta"},
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "google-shopping-merchant-accounts",
					Version: "1.4.0",
					APIs: []*config.API{
						{Path: "google/shopping/merchant/accounts/v1"},
					},
					Python: &config.PythonPackage{
						DefaultVersion: "v1",
						OptArgsByAPI: map[string][]string{
							"google/shopping/merchant/accounts/v1": {"python-gapic-name=accounts_v1"},
						},
					},
				},
			},
		},
		{
			name:   "python multi-api preserves default_version when non-default removed",
			target: "google/shopping/merchant/accounts/v1beta",
			cfg: &config.Config{
				Language: config.LanguagePython,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-shopping-merchant-accounts",
						Version: "1.4.0",
						APIs: []*config.API{
							{Path: "google/shopping/merchant/accounts/v1"},
							{Path: "google/shopping/merchant/accounts/v1beta"},
						},
						Python: &config.PythonPackage{
							DefaultVersion: "v1",
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "google-shopping-merchant-accounts",
					Version: "1.4.0",
					APIs: []*config.API{
						{Path: "google/shopping/merchant/accounts/v1"},
					},
					Python: &config.PythonPackage{
						DefaultVersion: "v1",
					},
				},
			},
		},
		{
			name:   "nodejs multi-api updates default_version and preserves package_name",
			target: "google/shopping/merchant/accounts/v1beta",
			cfg: &config.Config{
				Language: config.LanguageNodejs,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-shopping-merchant-accounts",
						Version: "1.1.0",
						APIs: []*config.API{
							{Path: "google/shopping/merchant/accounts/v1"},
							{Path: "google/shopping/merchant/accounts/v1beta"},
						},
						Nodejs: &config.NodejsPackage{
							PackageName:    "@google-shopping/accounts",
							DefaultVersion: "v1beta",
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "google-shopping-merchant-accounts",
					Version: "1.1.0",
					APIs: []*config.API{
						{Path: "google/shopping/merchant/accounts/v1"},
					},
					Nodejs: &config.NodejsPackage{
						PackageName:    "@google-shopping/accounts",
						DefaultVersion: "v1",
					},
				},
			},
		},
		{
			name:   "nodejs multi-api preserves default_version when non-default removed",
			target: "google/shopping/merchant/accounts/v1beta",
			cfg: &config.Config{
				Language: config.LanguageNodejs,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-shopping-merchant-accounts",
						Version: "1.1.0",
						APIs: []*config.API{
							{Path: "google/shopping/merchant/accounts/v1"},
							{Path: "google/shopping/merchant/accounts/v1beta"},
						},
						Nodejs: &config.NodejsPackage{
							PackageName:    "@google-shopping/accounts",
							DefaultVersion: "v1",
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "google-shopping-merchant-accounts",
					Version: "1.1.0",
					APIs: []*config.API{
						{Path: "google/shopping/merchant/accounts/v1"},
					},
					Nodejs: &config.NodejsPackage{
						PackageName:    "@google-shopping/accounts",
						DefaultVersion: "v1",
					},
				},
			},
		},
		{
			name:   "last explicit api in go offboards entire library",
			target: "google/area120/tables/v1alpha1",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:          "area120",
						Version:       "0.8.0",
						CopyrightYear: "2024",
						APIs:          []*config.API{{Path: "google/area120/tables/v1alpha1"}},
						SkipGenerate:  true,
					},
				},
			},
			want: []*config.Library{
				{
					Name:          "area120",
					Version:       "0.8.0",
					CopyrightYear: "2024",
					Offboarded:    true,
				},
			},
		},
		{
			name:   "rust derived api path offboards entire library",
			target: "google/cloud/beyondcorp/appconnections/v1",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "src/generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-beyondcorp-appconnections-v1",
						Version:       "1.16.0",
						CopyrightYear: "2025",
					},
				},
			},
			want: []*config.Library{
				{
					Name:          "google-cloud-beyondcorp-appconnections-v1",
					Version:       "1.16.0",
					CopyrightYear: "2025",
					Offboarded:    true,
				},
			},
		},
		{
			name:   "swift custom api path preserves output when offboarded via api",
			target: "google/devtools/cloudtrace/v1",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Default:  &config.Default{Output: "generated"},
				Libraries: []*config.Library{
					{
						Name:          "google-cloud-trace-v1",
						Version:       "1.10.0",
						CopyrightYear: "2026",
						APIs:          []*config.API{{Path: "google/devtools/cloudtrace/v1"}},
					},
				},
			},
			want: []*config.Library{
				{
					Name:          "google-cloud-trace-v1",
					Version:       "1.10.0",
					CopyrightYear: "2026",
					Offboarded:    true,
					Output:        "generated/swift-google-devtools-cloudtrace-v1",
				},
			},
		},
		{
			name:   "ruby versioned api offboards only versioned gem",
			target: "google/cloud/secretmanager/v1beta1",
			cfg: &config.Config{
				Language: config.LanguageRuby,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-cloud-secret_manager",
						Version: "1.0.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Ruby:    &config.RubyPackage{WrapperOf: []string{"v1:0.0"}},
					},
					{
						Name:    "google-cloud-secret_manager-v1beta1",
						Version: "0.5.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1beta1"}},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "google-cloud-secret_manager",
					Version: "1.0.0",
					APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					Ruby:    &config.RubyPackage{WrapperOf: []string{"v1:0.0"}},
				},
				{
					Name:       "google-cloud-secret_manager-v1beta1",
					Version:    "0.5.0",
					Offboarded: true,
				},
			},
		},
		{
			name:   "ruby unversioned api offboards wrapper gem",
			target: "google/cloud/secretmanager",
			cfg: &config.Config{
				Language: config.LanguageRuby,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-cloud-secret_manager",
						Version: "1.0.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Ruby:    &config.RubyPackage{WrapperOf: []string{"v1:0.0"}},
					},
					{
						Name:    "google-cloud-secret_manager-v1",
						Version: "1.2.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					},
				},
			},
			want: []*config.Library{
				{
					Name:       "google-cloud-secret_manager",
					Version:    "1.0.0",
					Offboarded: true,
				},
				{
					Name:    "google-cloud-secret_manager-v1",
					Version: "1.2.0",
					APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
				},
			},
		},
		{
			name:   "preview api prefix removes single api from multi-api preview",
			target: "preview/google/cloud/secretmanager/v1beta",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "secretmanager",
						Version: "1.14.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Preview: &config.Library{
							Version: "1.15.0-preview.1",
							APIs: []*config.API{
								{Path: "google/cloud/secretmanager/v1"},
								{Path: "google/cloud/secretmanager/v1beta"},
							},
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "secretmanager",
					Version: "1.14.0",
					APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					Preview: &config.Library{
						Version: "1.15.0-preview.1",
						APIs: []*config.API{
							{Path: "google/cloud/secretmanager/v1"},
						},
					},
				},
			},
		},
		{
			name:   "preview api prefix offboards preview when last preview api removed",
			target: "preview/google/cloud/secretmanager/v1beta",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "secretmanager",
						Version: "1.14.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Preview: &config.Library{
							Version: "1.15.0-preview.1",
							APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1beta"}},
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "secretmanager",
					Version: "1.14.0",
					APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					Preview: &config.Library{
						Version:    "1.15.0-preview.1",
						Offboarded: true,
					},
				},
			},
		},
		{
			name:   "unprefixed api removes matching api from both base and preview",
			target: "google/cloud/secretmanager/v1beta",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "secretmanager",
						Version: "1.14.0",
						APIs: []*config.API{
							{Path: "google/cloud/secretmanager/v1"},
							{Path: "google/cloud/secretmanager/v1beta"},
						},
						Preview: &config.Library{
							Version: "1.15.0-preview.1",
							APIs: []*config.API{
								{Path: "google/cloud/secretmanager/v1"},
								{Path: "google/cloud/secretmanager/v1beta"},
							},
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:    "secretmanager",
					Version: "1.14.0",
					APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					Preview: &config.Library{
						Version: "1.15.0-preview.1",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					},
				},
			},
		},
		{
			name:   "unprefixed api offboards both base and preview when last api matches both",
			target: "google/cloud/secretmanager/v1beta",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "secretmanager",
						Version: "1.14.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1beta"}},
						Preview: &config.Library{
							Version: "1.15.0-preview.1",
							APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1beta"}},
						},
					},
				},
			},
			want: []*config.Library{
				{
					Name:       "secretmanager",
					Version:    "1.14.0",
					Offboarded: true,
					Preview: &config.Library{
						Version:    "1.15.0-preview.1",
						Offboarded: true,
					},
				},
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			tempDir := t.TempDir()
			t.Chdir(tempDir)
			if err := yaml.Write(config.LibrarianYAML, test.cfg); err != nil {
				t.Fatal(err)
			}
			if err := Run(t.Context(), "librarian", "offboard", test.target); err != nil {
				t.Fatal(err)
			}
			got, err := yaml.Read[config.Config](config.LibrarianYAML)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(test.want, got.Libraries); diff != "" {
				t.Errorf("mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestOffboardCommand_APIError(t *testing.T) {
	googleapisSource := &config.Sources{
		Googleapis: &config.Source{Commit: "abc", SHA256: "def"},
	}
	for _, test := range []struct {
		name    string
		target  string
		cfg     *config.Config
		wantErr error
	}{
		{
			name:   "unknown api path",
			target: "google/cloud/nonexistent/v1",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name: "secretmanager",
						APIs: []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					},
				},
			},
			wantErr: ErrLibraryNotFound,
		},
		{
			name:   "already offboarded api path",
			target: "google/cloud/secretmanager/v1",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:       "secretmanager",
						Offboarded: true,
					},
				},
			},
			wantErr: ErrLibraryNotFound,
		},
		{
			name:   "unprefixed api removing last stable api fails fast when preview keeps other apis",
			target: "google/cloud/secretmanager/v1",
			cfg: &config.Config{
				Language: config.LanguageGo,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "secretmanager",
						Version: "1.14.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Preview: &config.Library{
							Version: "1.15.0-preview.1",
							APIs: []*config.API{
								{Path: "google/cloud/secretmanager/v1"},
								{Path: "google/cloud/secretmanager/v1beta"},
							},
						},
					},
				},
			},
			wantErr: errActivePreview,
		},
		{
			name:   "ruby versioned api referenced by active wrapper fails fast",
			target: "google/cloud/secretmanager/v1",
			cfg: &config.Config{
				Language: config.LanguageRuby,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:    "google-cloud-secret_manager",
						Version: "1.0.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
						Ruby:    &config.RubyPackage{WrapperOf: []string{"v1:0.0"}},
					},
					{
						Name:    "google-cloud-secret_manager-v1",
						Version: "1.2.0",
						APIs:    []*config.API{{Path: "google/cloud/secretmanager/v1"}},
					},
				},
			},
			wantErr: errActiveRubyWrapper,
		},
		{
			name:   "rust mixed library module api returns error without mutating config",
			target: "google/storage/v2",
			cfg: &config.Config{
				Language: config.LanguageRust,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:   "google-cloud-storage",
						Output: "src/storage",
						Rust: &config.RustCrate{
							Modules: []*config.RustModule{
								{APIPath: "google/storage/v2", Output: "src/storage/src/generated/gapic", Template: "grpc-client"},
							},
						},
					},
				},
			},
			wantErr: errMixedLibraryAPI,
		},
		{
			name:   "swift mixed library module api returns error without mutating config",
			target: "google/storage/v2",
			cfg: &config.Config{
				Language: config.LanguageSwift,
				Sources:  googleapisSource,
				Libraries: []*config.Library{
					{
						Name:   "google-cloud-storage",
						Output: "generated/storage",
						Swift: &config.SwiftPackage{
							Modules: []*config.SwiftModule{
								{APIPath: "google/storage/v2", Output: "generated/storage/Sources/Storage"},
							},
						},
					},
				},
			},
			wantErr: errMixedLibraryAPI,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			tempDir := t.TempDir()
			t.Chdir(tempDir)
			if err := yaml.Write(config.LibrarianYAML, test.cfg); err != nil {
				t.Fatal(err)
			}
			wantYAML, err := os.ReadFile(config.LibrarianYAML)
			if err != nil {
				t.Fatal(err)
			}
			gotErr := Run(t.Context(), "librarian", "offboard", test.target)
			if !errors.Is(gotErr, test.wantErr) {
				t.Errorf("Run(offboard %q) error = %v, want %v", test.target, gotErr, test.wantErr)
			}
			gotYAML, err := os.ReadFile(config.LibrarianYAML)
			if err != nil {
				t.Fatal(err)
			}
			if diff := cmp.Diff(string(wantYAML), string(gotYAML)); diff != "" {
				t.Errorf("librarian.yaml mutated (-want +got):\n%s", diff)
			}
		})
	}
}
