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
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

type documentProperties struct {
	BasePath    string
	DefaultHost string
	ProductName string
	Version     string
	Revision    string
}

type discoveryDocument struct {
	Name       string               `json:"name"`
	Version    string               `json:"version"`
	Revision   string               `json:"revision"`
	BasePath   string               `json:"basePath"`
	RootURL    string               `json:"rootUrl"`
	Schemas    map[string]*schema   `json:"schemas"`
	Resources  map[string]*resource `json:"resources"`
	Properties documentProperties   `json:"-"`
}

type schema struct {
	ID                   string             `json:"id"`
	Type                 string             `json:"type"`
	Format               string             `json:"format"`
	Description          string             `json:"description"`
	Ref                  string             `json:"$ref"`
	Required             bool               `json:"required"`
	Enum                 []string           `json:"enum"`
	EnumDescriptions     []string           `json:"enumDescriptions"`
	Properties           map[string]*schema `json:"properties"`
	AdditionalProperties *schema            `json:"additionalProperties"`
	Items                *schema            `json:"items"`

	// Internal flags populated during request message synthesis.
	OperationRequestField bool `json:"-"`
	IsResource            bool `json:"-"`
}

type resource struct {
	Methods    map[string]*method `json:"methods"`
	APIVersion string             `json:"-"`
}

type method struct {
	ID             string             `json:"id"`
	Path           string             `json:"path"`
	HTTPMethod     string             `json:"httpMethod"`
	Description    string             `json:"description"`
	APIVersion     string             `json:"apiVersion"`
	Parameters     map[string]*schema `json:"parameters"`
	ParameterOrder []string           `json:"parameterOrder"`
	Request        *typeRef           `json:"request"`
	Response       *typeRef           `json:"response"`
	Scopes         []string           `json:"scopes"`
}

type typeRef struct {
	Ref string `json:"$ref"`
}

func parseDiscoveryDocument(data []byte) (*discoveryDocument, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, errors.New("discovery document must be a JSON object")
	}
	var doc discoveryDocument
	if err := json.Unmarshal(trimmed, &doc); err != nil {
		return nil, fmt.Errorf("parsing discovery document JSON: %w", err)
	}
	props, err := extractDocumentProperties(&doc)
	if err != nil {
		return nil, err
	}
	doc.Properties = props

	if doc.Schemas == nil {
		return nil, errors.New(`discovery document missing required "schemas" object`)
	}
	for _, key := range slices.Sorted(maps.Keys(doc.Schemas)) {
		s := doc.Schemas[key]
		if s == nil {
			return nil, fmt.Errorf("schema %q is null", key)
		}
		if s.ID == "" {
			return nil, fmt.Errorf(`schema %q missing required non-empty "id"`, key)
		}
		if s.Type != "object" && s.Type != "any" {
			return nil, fmt.Errorf(`schema %q has unsupported type %q (must be "object" or "any")`, key, s.Type)
		}
	}

	if len(doc.Resources) == 0 {
		return nil, errors.New(`discovery document missing required non-empty "resources" object`)
	}
	for _, rName := range slices.Sorted(maps.Keys(doc.Resources)) {
		res := doc.Resources[rName]
		if res == nil || res.Methods == nil {
			return nil, fmt.Errorf(`resource %q missing required "methods" object`, rName)
		}
		apiVersion, err := checkResourceAPIVersion(rName, res.Methods)
		if err != nil {
			return nil, err
		}
		res.APIVersion = apiVersion
	}
	return &doc, nil
}

func extractDocumentProperties(doc *discoveryDocument) (documentProperties, error) {
	defaultHost := ""
	if doc.RootURL != "" {
		host, ok := strings.CutPrefix(doc.RootURL, "https://")
		if !ok {
			return documentProperties{}, fmt.Errorf("discovery document rootUrl %q must start with https://", doc.RootURL)
		}
		defaultHost = strings.TrimSuffix(host, "/")
	}
	props := documentProperties{
		BasePath:    doc.BasePath,
		DefaultHost: defaultHost,
		ProductName: doc.Name,
		Version:     doc.Version,
		Revision:    doc.Revision,
	}
	if props.BasePath == "" {
		return documentProperties{}, errors.New(`discovery document missing required "basePath"`)
	}
	if props.DefaultHost == "" {
		return documentProperties{}, errors.New(`discovery document missing required "rootUrl"`)
	}
	if props.ProductName == "" {
		return documentProperties{}, errors.New(`discovery document missing required "name"`)
	}
	if props.Version == "" {
		return documentProperties{}, errors.New(`discovery document missing required "version"`)
	}
	return props, nil
}

func checkResourceAPIVersion(resourceName string, methods map[string]*method) (string, error) {
	var seen bool
	var version string
	for _, mName := range slices.Sorted(maps.Keys(methods)) {
		m := methods[mName]
		if m == nil {
			return "", fmt.Errorf("resource %q method %q is null", resourceName, mName)
		}
		if !seen {
			version = m.APIVersion
			seen = true
			continue
		}
		if m.APIVersion != version {
			return "", fmt.Errorf("resource %q has inconsistent method apiVersion values (%q vs %q on %q)", resourceName, version, m.APIVersion, mName)
		}
	}
	return version, nil
}

func commonPackageName(props documentProperties) string {
	return fmt.Sprintf("google.cloud.cpp.%s.%s", props.ProductName, props.Version)
}

func resourcePackageName(props documentProperties, resourceName string) string {
	return fmt.Sprintf("google.cloud.cpp.%s.%s.%s",
		camelCaseToSnakeCase(props.ProductName),
		camelCaseToSnakeCase(resourceName),
		props.Version)
}
