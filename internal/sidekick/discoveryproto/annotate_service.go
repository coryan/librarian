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
	"fmt"
	"maps"
	"slices"
	"strings"
)

type scopeAnnotation struct {
	Value    string
	HasComma bool
	IsLast   bool
}

type rpcAnnotation struct {
	Name             string
	CommentLines     []string
	RequestType      string
	ResponseType     string
	HTTPVerb         string
	HTTPPath         string
	HTTPBody         string
	MethodSignature  string
	OperationService string
}

type serviceAnnotation struct {
	Name         string
	CommentLines []string
	DefaultHost  string
	APIVersion   string
	SingleScope  string
	OAuthScopes  []scopeAnnotation
	RPCs         []*rpcAnnotation
}

func annotateService(
	props documentProperties,
	rp *resourcePlan,
	types map[string]*typeVertex,
	operationServices map[string]bool,
) (*serviceAnnotation, error) {
	serviceName := capitalizeFirstLetter(rp.Name)
	svcCommentRaw := fmt.Sprintf("Service for the %s resource. https://cloud.google.com/%s/docs/reference/rest/%s/%s\n",
		rp.Name, props.ProductName, props.Version, rp.Name)
	svcComments, err := formatCommentLines(svcCommentRaw, 0)
	if err != nil {
		return nil, err
	}

	scopes, err := collectResourceScopes(rp)
	if err != nil {
		return nil, err
	}
	var singleScope string
	var multiScopes []scopeAnnotation
	if len(scopes) == 1 {
		singleScope = scopes[0]
	} else {
		multiScopes = make([]scopeAnnotation, len(scopes))
		for i, s := range scopes {
			multiScopes[i] = scopeAnnotation{
				Value:    s,
				HasComma: i < len(scopes)-1,
				IsLast:   i == len(scopes)-1,
			}
		}
	}

	sortedMethodKeys := slices.Sorted(maps.Keys(rp.Resource.Methods))
	rpcs := make([]*rpcAnnotation, 0, len(sortedMethodKeys))
	for _, methodKey := range sortedMethodKeys {
		m := rp.Resource.Methods[methodKey]
		rpcAnn, err := annotateRPC(props, rp, serviceName, methodKey, m, types, operationServices)
		if err != nil {
			return nil, err
		}
		rpcs = append(rpcs, rpcAnn)
	}

	return &serviceAnnotation{
		Name:         serviceName,
		CommentLines: svcComments,
		DefaultHost:  props.DefaultHost,
		APIVersion:   rp.Resource.APIVersion,
		SingleScope:  singleScope,
		OAuthScopes:  multiScopes,
		RPCs:         rpcs,
	}, nil
}

func collectResourceScopes(rp *resourcePlan) ([]string, error) {
	scopeSet := make(map[string]bool)
	for _, methodKey := range slices.Sorted(maps.Keys(rp.Resource.Methods)) {
		m := rp.Resource.Methods[methodKey]
		if m.Scopes == nil {
			break
		}
		for _, s := range m.Scopes {
			scopeSet[s] = true
		}
	}
	if len(scopeSet) == 0 {
		return nil, fmt.Errorf("resource %q has no oauth scopes", rp.Name)
	}
	return slices.Sorted(maps.Keys(scopeSet)), nil
}

func annotateRPC(
	props documentProperties,
	rp *resourcePlan,
	serviceName string,
	methodKey string,
	m *method,
	types map[string]*typeVertex,
	operationServices map[string]bool,
) (*rpcAnnotation, error) {
	httpVerb := strings.ToLower(m.HTTPMethod)
	if httpVerb == "" {
		return nil, fmt.Errorf(`resource %q method %q missing "httpMethod"`, rp.Name, methodKey)
	}
	if m.Path == "" {
		return nil, fmt.Errorf(`resource %q method %q missing "path"`, rp.Name, methodKey)
	}

	rpcName := formatMethodName(rp.Name, methodKey, rp.GetMethodResponseRef)

	var comments []string
	if m.Description != "" {
		descLines, err := formatCommentLines(rewriteRelativeLinks(m.Description), 1)
		if err != nil {
			return nil, err
		}
		comments = append(comments, descLines...)
	}
	urlLine := fmt.Sprintf("https://cloud.google.com/%s/docs/reference/rest/%s/%s/%s",
		props.ProductName, props.Version, rp.Name, methodKey)
	urlLines, err := formatCommentLines(urlLine, 1)
	if err != nil {
		return nil, err
	}
	comments = append(comments, urlLines...)

	reqVertex := rp.MethodRequestVertex[methodKey]
	reqType := "google.protobuf.Empty"
	reqResourceField := ""
	if reqVertex != nil {
		reqType = reqVertex.Name
		reqResourceField = reqVertex.RequestResourceFieldName
	}

	respType := "google.protobuf.Empty"
	if m.Response != nil {
		respVertex, ok := types[m.Response.Ref]
		if !ok {
			return nil, fmt.Errorf("resource %q method %q response type %q not found", rp.Name, methodKey, m.Response.Ref)
		}
		if respVertex.PackageName != rp.PackageName {
			respType = respVertex.PackageName + "." + respVertex.Name
		} else {
			respType = respVertex.Name
		}
	}

	httpPath := strings.TrimRight(props.BasePath, "/") + "/" + formatURLPath(m.Path)
	httpBody := ""
	if reqVertex != nil && (httpVerb == "post" || httpVerb == "patch" || httpVerb == "put") {
		if reqResourceField != "" {
			httpBody = reqResourceField
		} else {
			httpBody = "*"
		}
	}

	augmentedParams := buildAugmentedParameterOrder(m, httpVerb, reqResourceField)

	methodSig := ""
	if len(m.ParameterOrder) > 0 {
		sigParts := make([]string, len(augmentedParams))
		for i, p := range augmentedParams {
			sigParts[i] = camelCaseToSnakeCase(strings.ReplaceAll(p, ".", "_"))
		}
		methodSig = strings.Join(sigParts, ",")
	}

	opSvc := ""
	if m.Response != nil && m.Response.Ref == "Operation" && !operationServices[serviceName] {
		opSvc = determineOperationService(augmentedParams)
	}

	return &rpcAnnotation{
		Name:             rpcName,
		CommentLines:     comments,
		RequestType:      reqType,
		ResponseType:     respType,
		HTTPVerb:         httpVerb,
		HTTPPath:         httpPath,
		HTTPBody:         httpBody,
		MethodSignature:  methodSig,
		OperationService: opSvc,
	}, nil
}

func buildAugmentedParameterOrder(m *method, httpVerb, reqResourceField string) []string {
	params := slices.Clone(m.ParameterOrder)
	if httpVerb == "patch" && !slices.Contains(params, "updateMask") {
		if _, ok := m.Parameters["updateMask"]; ok {
			params = append(params, "updateMask")
		}
	}
	if reqResourceField != "" {
		params = append(params, reqResourceField)
	}
	return params
}

func determineOperationService(params []string) string {
	switch {
	case slices.Contains(params, "zone"):
		return "ZoneOperations"
	case slices.Contains(params, "region"):
		return "RegionOperations"
	case slices.Contains(params, "project"):
		return "GlobalOperations"
	default:
		return "GlobalOrganizationOperations"
	}
}
