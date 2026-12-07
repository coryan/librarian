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
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

const minimalValidDiscoveryJSON = `{
	"name": "sample",
	"version": "v1",
	"revision": "20261106",
	"basePath": "/sample/v1/",
	"rootUrl": "https://sample.googleapis.com/",
	"schemas": {
		"Item": {
			"id": "Item",
			"type": "object",
			"properties": {
				"id": {"type": "string"}
			}
		}
	},
	"resources": {
		"items": {
			"methods": {
				"get": {
					"httpMethod": "GET",
					"path": "projects/{project}/items/{item}",
					"parameters": {
						"project": {"type": "string", "required": true},
						"item": {"type": "string", "required": true}
					},
					"parameterOrder": ["project", "item"],
					"response": {"$ref": "Item"},
					"scopes": ["https://www.googleapis.com/auth/cloud-platform"]
				}
			}
		}
	}
}`

func TestGenerate_Error(t *testing.T) {
	t.Run("nil options", func(t *testing.T) {
		if _, err := Generate(t.Context(), nil); err == nil {
			t.Fatal("expected error for nil options")
		}
	})

	t.Run("cancelled context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		_, err := Generate(ctx, &Options{
			DocumentBytes: []byte(minimalValidDiscoveryJSON),
			DocumentURL:   "file:///sample.json",
			OutputDir:     t.TempDir(),
			CopyrightYear: "2026",
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("expected context.Canceled, got %v", err)
		}
	})

	t.Run("missing output dir", func(t *testing.T) {
		if _, err := Generate(t.Context(), &Options{
			DocumentBytes: []byte(minimalValidDiscoveryJSON),
			DocumentURL:   "file:///sample.json",
		}); err == nil {
			t.Fatal("expected error for missing OutputDir")
		}
	})

	t.Run("missing document input", func(t *testing.T) {
		if _, err := Generate(t.Context(), &Options{
			DocumentURL: "file:///sample.json",
			OutputDir:   t.TempDir(),
		}); err == nil {
			t.Fatal("expected error for missing document path and bytes")
		}
	})

	t.Run("missing document URL with DocumentBytes", func(t *testing.T) {
		if _, err := Generate(t.Context(), &Options{
			DocumentBytes: []byte(minimalValidDiscoveryJSON),
			OutputDir:     t.TempDir(),
		}); err == nil {
			t.Fatal("expected error for missing DocumentURL")
		}
	})

	t.Run("unreadable document path", func(t *testing.T) {
		if _, err := Generate(t.Context(), &Options{
			DocumentPath: filepath.Join(t.TempDir(), "missing.json"),
			OutputDir:    t.TempDir(),
		}); err == nil {
			t.Fatal("expected error for missing DocumentPath")
		}
	})

	t.Run("symlink output dir rejected", func(t *testing.T) {
		target := t.TempDir()
		link := filepath.Join(t.TempDir(), "outlink")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		_, err := Generate(t.Context(), &Options{
			DocumentBytes: []byte(minimalValidDiscoveryJSON),
			DocumentURL:   "file:///sample.json",
			OutputDir:     link,
			CopyrightYear: "2026",
		})
		if !errors.Is(err, errOutputPathEscape) {
			t.Errorf("expected errOutputPathEscape for symlink OutputDir, got %v", err)
		}
	})

	t.Run("symlink inside output dir rejected", func(t *testing.T) {
		outDir := t.TempDir()
		outside := t.TempDir()
		if err := os.MkdirAll(filepath.Join(outDir, "google"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(outDir, "google", "cloud")); err != nil {
			t.Fatal(err)
		}
		_, err := Generate(t.Context(), &Options{
			DocumentBytes: []byte(minimalValidDiscoveryJSON),
			DocumentURL:   "file:///sample.json",
			OutputDir:     outDir,
			CopyrightYear: "2026",
		})
		if !errors.Is(err, errOutputPathEscape) {
			t.Errorf("expected errOutputPathEscape for symlink traversal, got %v", err)
		}
	})

	t.Run("product name traversal rejected", func(t *testing.T) {
		evilJSON := `{
			"name": "../../evil",
			"version": "v1",
			"basePath": "/evil/v1/",
			"rootUrl": "https://evil.googleapis.com/",
			"schemas": {"Item": {"id": "Item", "type": "object", "properties": {}}},
			"resources": {"items": {"methods": {"get": {"httpMethod": "GET", "path": "items", "scopes": ["s"]}}}}
		}`
		_, err := Generate(t.Context(), &Options{
			DocumentBytes: []byte(evilJSON),
			DocumentURL:   "file:///evil.json",
			OutputDir:     t.TempDir(),
			CopyrightYear: "2026",
		})
		if !errors.Is(err, errOutputPathEscape) {
			t.Errorf("expected errOutputPathEscape for traversal product name, got %v", err)
		}
	})

	t.Run("output dir is a file", func(t *testing.T) {
		f := filepath.Join(t.TempDir(), "notadir")
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err := Generate(t.Context(), &Options{
			DocumentBytes: []byte(minimalValidDiscoveryJSON),
			DocumentURL:   "file:///sample.json",
			OutputDir:     f,
			CopyrightYear: "2026",
		})
		if !errors.Is(err, errOutputPathEscape) {
			t.Errorf("expected errOutputPathEscape when OutputDir is file, got %v", err)
		}
	})

	t.Run("duplicate output path rejected", func(t *testing.T) {
		dupJSON := `{
			"name": "sample",
			"version": "v1",
			"basePath": "/sample/v1/",
			"rootUrl": "https://sample.googleapis.com/",
			"schemas": {
				"Item": {"id": "Item", "type": "object", "properties": {"id": {"type": "string"}}}
			},
			"resources": {
				"fooBar": {
					"methods": {
						"get": {"httpMethod": "GET", "path": "a", "response": {"$ref": "Item"}, "scopes": ["s"]}
					}
				},
				"foo_bar": {
					"methods": {
						"get": {"httpMethod": "GET", "path": "b", "response": {"$ref": "Item"}, "scopes": ["s"]}
					}
				}
			}
		}`
		outDir := t.TempDir()
		_, err := Generate(t.Context(), &Options{
			DocumentBytes:   []byte(dupJSON),
			DocumentURL:     "file:///dup.json",
			OutputDir:       outDir,
			ExportOutputDir: t.TempDir(),
			CopyrightYear:   "2026",
		})
		if !errors.Is(err, errDuplicateOutputPath) {
			t.Errorf("expected errDuplicateOutputPath for colliding resources, got %v", err)
		}
	})
}

func TestValidateOutputPath(t *testing.T) {
	outDir := t.TempDir()
	for _, test := range []struct {
		name    string
		outDir  string
		relPath string
		wantErr bool
	}{
		{name: "valid relative", outDir: outDir, relPath: "google/cloud/compute/v1/internal/common_000.proto"},
		{name: "empty outdir", outDir: "", relPath: "a.proto", wantErr: true},
		{name: "empty relpath", outDir: outDir, relPath: "", wantErr: true},
		{name: "backslash", outDir: outDir, relPath: `google\cloud\a.proto`, wantErr: true},
		{name: "absolute", outDir: outDir, relPath: "/etc/passwd", wantErr: true},
		{name: "parent traversal", outDir: outDir, relPath: "google/../../escape.proto", wantErr: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			err := validateOutputPath(test.outDir, test.relPath)
			if (err != nil) != test.wantErr {
				t.Errorf("validateOutputPath() err = %v, wantErr %v", err, test.wantErr)
			}
		})
	}
}
