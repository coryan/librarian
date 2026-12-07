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

type typeVertex struct {
	Name                     string
	PackageName              string
	Schema                   *schema
	IsSynthesizedRequest     bool
	RequestResourceFieldName string

	NeedsTypes         map[string]*typeVertex
	NeededByTypes      map[string]*typeVertex
	NeedsProtobufTypes map[string]bool
	NeededByResources  map[string]bool
}

type resourcePlan struct {
	Name                 string
	PackageName          string
	Resource             *resource
	GetMethodResponseRef string
	RequestTypes         map[string]*typeVertex
	MethodRequestVertex  map[string]*typeVertex
	ResponseTypes        map[string]*typeVertex
	RequiresEmptyImport  bool
	RequiresLROImport    bool
}

type protoFilePlan struct {
	Resource          *resourcePlan
	ResourceKey       string
	RelativeProtoPath string
	PackageName       string
	Imports           []string
	Types             []*typeVertex
}

type exportHeaderPlan struct {
	RelativeHeaderPath string
	Headers            []string
}

type discoveryGraph struct {
	Doc           *discoveryDocument
	Types         map[string]*typeVertex
	Resources     map[string]*resourcePlan
	CommonFiles   []*protoFilePlan
	ResourceFiles []*protoFilePlan
	ExportHeaders []*exportHeaderPlan
}

func newTypeVertex(name, pkg string, s *schema, isSynth bool) *typeVertex {
	return &typeVertex{
		Name:                 name,
		PackageName:          pkg,
		Schema:               s,
		IsSynthesizedRequest: isSynth,
		NeedsTypes:           make(map[string]*typeVertex),
		NeededByTypes:        make(map[string]*typeVertex),
		NeedsProtobufTypes:   make(map[string]bool),
		NeededByResources:    make(map[string]bool),
	}
}

func buildDiscoveryGraph(doc *discoveryDocument) (*discoveryGraph, error) {
	props := doc.Properties
	commonPkg := commonPackageName(props)
	types := make(map[string]*typeVertex, len(doc.Schemas))

	for _, key := range slices.Sorted(maps.Keys(doc.Schemas)) {
		s := doc.Schemas[key]
		if _, exists := types[s.ID]; exists {
			return nil, fmt.Errorf("duplicate schema id %q", s.ID)
		}
		types[s.ID] = newTypeVertex(s.ID, commonPkg, s, false)
	}

	resources := make(map[string]*resourcePlan, len(doc.Resources))
	sortedResourceNames := slices.Sorted(maps.Keys(doc.Resources))
	for _, rName := range sortedResourceNames {
		res := doc.Resources[rName]
		getRespRef := ""
		if getMethod, ok := res.Methods["get"]; ok && getMethod.Response != nil {
			getRespRef = getMethod.Response.Ref
		}
		rp := &resourcePlan{
			Name:                 rName,
			PackageName:          resourcePackageName(props, rName),
			Resource:             res,
			GetMethodResponseRef: getRespRef,
			RequestTypes:         make(map[string]*typeVertex),
			MethodRequestVertex:  make(map[string]*typeVertex),
			ResponseTypes:        make(map[string]*typeVertex),
		}
		if err := processResourceMethods(rp, types); err != nil {
			return nil, err
		}
		resources[rName] = rp
	}

	if err := establishDependencyEdges(types); err != nil {
		return nil, err
	}
	applyResourceLabelsToTypes(sortedResourceNames, resources)

	commonFiles, commonFilesByKey, err := buildCommonFilePlans(props, commonPkg, types)
	if err != nil {
		return nil, err
	}
	resourceFiles, err := buildResourceFilePlans(props, sortedResourceNames, resources, commonFilesByKey)
	if err != nil {
		return nil, err
	}
	exportHeaders := buildExportHeaderPlans(props, sortedResourceNames, commonFiles)

	return &discoveryGraph{
		Doc:           doc,
		Types:         types,
		Resources:     resources,
		CommonFiles:   commonFiles,
		ResourceFiles: resourceFiles,
		ExportHeaders: exportHeaders,
	}, nil
}

func processResourceMethods(rp *resourcePlan, types map[string]*typeVertex) error {
	for _, methodKey := range slices.Sorted(maps.Keys(rp.Resource.Methods)) {
		m := rp.Resource.Methods[methodKey]
		responseTypeName := ""
		if m.Response != nil {
			if m.Response.Ref == "" {
				return fmt.Errorf(`resource %q method %q response missing "$ref"`, rp.Name, methodKey)
			}
			respVertex, ok := types[m.Response.Ref]
			if !ok {
				return fmt.Errorf("resource %q method %q references unknown response type %q", rp.Name, methodKey, m.Response.Ref)
			}
			rp.ResponseTypes[m.Response.Ref] = respVertex
			responseTypeName = m.Response.Ref
			if m.Response.Ref == "Operation" {
				rp.RequiresLROImport = true
			}
		} else {
			rp.RequiresEmptyImport = true
		}

		if m.Parameters == nil {
			rp.RequiresEmptyImport = true
			continue
		}

		formattedMethod := formatMethodName(rp.Name, methodKey, rp.GetMethodResponseRef)
		reqID := formattedMethod + "Request"
		reqSchema := &schema{
			ID:          reqID,
			Type:        "object",
			Description: fmt.Sprintf("Request message for %s.", formattedMethod),
			Properties:  make(map[string]*schema, len(m.Parameters)+1),
		}
		for _, paramName := range slices.Sorted(maps.Keys(m.Parameters)) {
			param := m.Parameters[paramName]
			if param == nil {
				return fmt.Errorf("resource %q method %q parameter %q is null", rp.Name, methodKey, paramName)
			}
			copied := *param
			if responseTypeName == "Operation" && (paramName == "project" || paramName == "zone" || paramName == "region") {
				copied.OperationRequestField = true
			}
			reqSchema.Properties[paramName] = &copied
		}

		reqResourceFieldName := ""
		if m.Request != nil {
			if m.Request.Ref == "" {
				return fmt.Errorf(`resource %q method %q request missing "$ref"`, rp.Name, methodKey)
			}
			reqFieldName := camelCaseToSnakeCase(m.Request.Ref)
			if !strings.HasSuffix(reqFieldName, "_resource") {
				reqFieldName += "_resource"
			}
			reqResourceFieldName = reqFieldName
			reqSchema.Properties[reqFieldName] = &schema{
				Ref:         m.Request.Ref,
				IsResource:  true,
				Description: fmt.Sprintf("The %s for this request.", m.Request.Ref),
			}
		}

		reqVertex := newTypeVertex(reqID, rp.PackageName, reqSchema, true)
		reqVertex.RequestResourceFieldName = reqResourceFieldName

		typeKey := capitalizeFirstLetter(rp.Name) + "." + reqID
		if _, exists := types[typeKey]; exists {
			return fmt.Errorf("duplicate synthesized request type %q", typeKey)
		}
		types[typeKey] = reqVertex
		rp.RequestTypes[reqID] = reqVertex
		rp.MethodRequestVertex[methodKey] = reqVertex
	}
	return nil
}

func findAllTypesToImport(root *schema) []string {
	found := make(map[string]bool)
	worklist := []*schema{root}
	for len(worklist) > 0 {
		node := worklist[len(worklist)-1]
		worklist = worklist[:len(worklist)-1]
		if node == nil {
			continue
		}
		if node.Ref != "" {
			found[node.Ref] = true
		}
		if strings.HasPrefix(node.Format, "google.protobuf.") {
			found[node.Format] = true
			continue
		}
		if node.Type == "any" {
			found["google.protobuf.Value"] = true
		}
		if len(node.Properties) > 0 {
			for _, propKey := range slices.Sorted(maps.Keys(node.Properties)) {
				worklist = append(worklist, node.Properties[propKey])
			}
		}
		if node.Type == "array" && node.Items != nil {
			if node.Items.Type == "object" &&
				node.Items.AdditionalProperties != nil &&
				node.Items.AdditionalProperties.Type == "any" &&
				node.Items.Format == "" &&
				node.Items.AdditionalProperties.Format == "" {
				found["google.protobuf.Struct"] = true
			} else {
				worklist = append(worklist, node.Items)
			}
		}
		if node.Type == "object" && node.AdditionalProperties != nil {
			if node.AdditionalProperties.Type == "any" &&
				node.AdditionalProperties.Format == "" &&
				node.Format == "" {
				found["google.protobuf.Struct"] = true
			} else {
				worklist = append(worklist, node.AdditionalProperties)
			}
		}
	}
	return slices.Sorted(maps.Keys(found))
}

func establishDependencyEdges(types map[string]*typeVertex) error {
	for _, key := range slices.Sorted(maps.Keys(types)) {
		v := types[key]
		for _, ref := range findAllTypesToImport(v.Schema) {
			if strings.HasPrefix(ref, "google.protobuf.") {
				v.NeedsProtobufTypes[ref] = true
				continue
			}
			dep, ok := types[ref]
			if !ok {
				return fmt.Errorf("type %q references unknown type %q", key, ref)
			}
			v.NeedsTypes[ref] = dep
			dep.NeededByTypes[key] = v
		}
	}
	return nil
}

func applyResourceLabelsToTypes(sortedResourceNames []string, resources map[string]*resourcePlan) {
	for _, rName := range sortedResourceNames {
		rp := resources[rName]
		var dfs func(v *typeVertex)
		dfs = func(v *typeVertex) {
			if v.NeededByResources[rName] {
				return
			}
			v.NeededByResources[rName] = true
			for _, depKey := range slices.Sorted(maps.Keys(v.NeedsTypes)) {
				dfs(v.NeedsTypes[depKey])
			}
		}
		for _, reqKey := range slices.Sorted(maps.Keys(rp.RequestTypes)) {
			dfs(rp.RequestTypes[reqKey])
		}
		for _, respKey := range slices.Sorted(maps.Keys(rp.ResponseTypes)) {
			dfs(rp.ResponseTypes[respKey])
		}
	}
}

func resourceSetKey(v *typeVertex) string {
	return strings.Join(slices.Sorted(maps.Keys(v.NeededByResources)), ":")
}

func protobufImportPath(pbType string) (string, error) {
	switch pbType {
	case "google.protobuf.Any":
		return "google/protobuf/any.proto", nil
	case "google.protobuf.ListValue", "google.protobuf.Struct", "google.protobuf.Value":
		return "google/protobuf/struct.proto", nil
	default:
		return "", fmt.Errorf("unsupported well-known protobuf type %q", pbType)
	}
}

func buildCommonFilePlans(props documentProperties, commonPkg string, types map[string]*typeVertex) ([]*protoFilePlan, map[string]*protoFilePlan, error) {
	commonFilesByKey := make(map[string]*protoFilePlan)
	var commonFiles []*protoFilePlan
	nextCommon := 0

	for _, key := range slices.Sorted(maps.Keys(types)) {
		v := types[key]
		if v.IsSynthesizedRequest {
			continue
		}
		resKey := resourceSetKey(v)
		if file, ok := commonFilesByKey[resKey]; ok {
			file.Types = append(file.Types, v)
			continue
		}
		relPath := fmt.Sprintf("google/cloud/%s/%s/internal/common_%03d.proto", props.ProductName, props.Version, nextCommon)
		nextCommon++
		file := &protoFilePlan{
			ResourceKey:       resKey,
			RelativeProtoPath: relPath,
			PackageName:       commonPkg,
			Types:             []*typeVertex{v},
		}
		commonFilesByKey[resKey] = file
		commonFiles = append(commonFiles, file)
	}

	for _, file := range commonFiles {
		impSet := make(map[string]bool)
		for _, t := range file.Types {
			for _, depKey := range slices.Sorted(maps.Keys(t.NeedsTypes)) {
				dep := t.NeedsTypes[depKey]
				depFile, ok := commonFilesByKey[resourceSetKey(dep)]
				if !ok {
					return nil, nil, fmt.Errorf("missing common file for dependency %q of %q", dep.Name, t.Name)
				}
				if depFile.RelativeProtoPath != file.RelativeProtoPath {
					impSet[depFile.RelativeProtoPath] = true
				}
			}
			for _, pbType := range slices.Sorted(maps.Keys(t.NeedsProtobufTypes)) {
				impPath, err := protobufImportPath(pbType)
				if err != nil {
					return nil, nil, err
				}
				impSet[impPath] = true
			}
		}
		file.Imports = slices.Sorted(maps.Keys(impSet))
	}

	return commonFiles, commonFilesByKey, nil
}

func buildResourceFilePlans(
	props documentProperties,
	sortedResourceNames []string,
	resources map[string]*resourcePlan,
	commonFilesByKey map[string]*protoFilePlan,
) ([]*protoFilePlan, error) {
	resourceFiles := make([]*protoFilePlan, 0, len(sortedResourceNames))
	for _, rName := range sortedResourceNames {
		rp := resources[rName]
		snakeName := camelCaseToSnakeCase(rName)
		relPath := fmt.Sprintf("google/cloud/%s/%s/%s/%s.proto", props.ProductName, snakeName, props.Version, snakeName)

		sortedReqNames := slices.Sorted(maps.Keys(rp.RequestTypes))
		reqTypes := make([]*typeVertex, 0, len(sortedReqNames))
		for _, reqName := range sortedReqNames {
			reqTypes = append(reqTypes, rp.RequestTypes[reqName])
		}

		impSet := map[string]bool{
			"google/api/annotations.proto":    true,
			"google/api/client.proto":         true,
			"google/api/field_behavior.proto": true,
		}
		if rp.RequiresEmptyImport {
			impSet["google/protobuf/empty.proto"] = true
		}
		if rp.RequiresLROImport {
			impSet["google/cloud/extended_operations.proto"] = true
		}
		for _, req := range reqTypes {
			for _, depKey := range slices.Sorted(maps.Keys(req.NeedsTypes)) {
				dep := req.NeedsTypes[depKey]
				depFile, ok := commonFilesByKey[resourceSetKey(dep)]
				if !ok {
					return nil, fmt.Errorf("missing common file for request dependency %q of %q", dep.Name, req.Name)
				}
				if depFile.RelativeProtoPath != relPath {
					impSet[depFile.RelativeProtoPath] = true
				}
			}
			for _, pbType := range slices.Sorted(maps.Keys(req.NeedsProtobufTypes)) {
				impPath, err := protobufImportPath(pbType)
				if err != nil {
					return nil, err
				}
				impSet[impPath] = true
			}
		}
		for _, respKey := range slices.Sorted(maps.Keys(rp.ResponseTypes)) {
			resp := rp.ResponseTypes[respKey]
			respFile, ok := commonFilesByKey[resourceSetKey(resp)]
			if !ok {
				return nil, fmt.Errorf("missing common file for response %q of resource %q", resp.Name, rName)
			}
			if respFile.RelativeProtoPath != relPath {
				impSet[respFile.RelativeProtoPath] = true
			}
		}

		resourceFiles = append(resourceFiles, &protoFilePlan{
			Resource:          rp,
			RelativeProtoPath: relPath,
			PackageName:       rp.PackageName,
			Imports:           slices.Sorted(maps.Keys(impSet)),
			Types:             reqTypes,
		})
	}
	return resourceFiles, nil
}

func buildExportHeaderPlans(props documentProperties, sortedResourceNames []string, commonFiles []*protoFilePlan) []*exportHeaderPlan {
	plans := make([]*exportHeaderPlan, 0, len(sortedResourceNames))
	for _, rName := range sortedResourceNames {
		snakeName := camelCaseToSnakeCase(rName)
		relPath := fmt.Sprintf("google/cloud/%s/%s/%s/%s_proto_export.h", props.ProductName, snakeName, props.Version, snakeName)
		hdrSet := make(map[string]bool)
		for _, cf := range commonFiles {
			if strings.Contains(cf.ResourceKey, rName) {
				hdrSet[strings.TrimSuffix(cf.RelativeProtoPath, ".proto")+".pb.h"] = true
			}
		}
		plans = append(plans, &exportHeaderPlan{
			RelativeHeaderPath: relPath,
			Headers:            slices.Sorted(maps.Keys(hdrSet)),
		})
	}
	return plans
}

func (g *discoveryGraph) allProtoFilePlans() []*protoFilePlan {
	out := make([]*protoFilePlan, 0, len(g.CommonFiles)+len(g.ResourceFiles))
	out = append(out, g.CommonFiles...)
	out = append(out, g.ResourceFiles...)
	return out
}
