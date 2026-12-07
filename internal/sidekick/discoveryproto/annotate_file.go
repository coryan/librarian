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

type licenseAnnotation struct {
	CopyrightYear string
}

type protoFileAnnotation struct {
	License     licenseAnnotation
	DocumentURL string
	Revision    string
	PackageName string
	Imports     []string
	HasImports  bool
	Service     *serviceAnnotation
	Messages    []*messageAnnotation
}

type exportHeaderAnnotation struct {
	License      licenseAnnotation
	IncludeGuard string
	Headers      []string
}

func annotateProtoFile(
	graph *discoveryGraph,
	plan *protoFilePlan,
	existingIdx *existingSchemaIndex,
	operationServices map[string]bool,
	documentURL string,
	copyrightYear string,
) (*protoFileAnnotation, error) {
	var svcAnn *serviceAnnotation
	if plan.Resource != nil {
		var err error
		svcAnn, err = annotateService(graph.Doc.Properties, plan.Resource, graph.Types, operationServices)
		if err != nil {
			return nil, err
		}
	}

	msgs := make([]*messageAnnotation, 0, len(plan.Types))
	for _, vertex := range plan.Types {
		mAnn, err := annotateTopLevelMessage(graph.Types, existingIdx, vertex)
		if err != nil {
			return nil, err
		}
		msgs = append(msgs, mAnn)
	}

	return &protoFileAnnotation{
		License:     licenseAnnotation{CopyrightYear: copyrightYear},
		DocumentURL: documentURL,
		Revision:    graph.Doc.Properties.Revision,
		PackageName: plan.PackageName,
		Imports:     plan.Imports,
		HasImports:  len(plan.Imports) > 0,
		Service:     svcAnn,
		Messages:    msgs,
	}, nil
}

func annotateExportHeader(plan *exportHeaderPlan, copyrightYear string) *exportHeaderAnnotation {
	return &exportHeaderAnnotation{
		License:      licenseAnnotation{CopyrightYear: copyrightYear},
		IncludeGuard: formatHeaderIncludeGuard(plan.RelativeHeaderPath),
		Headers:      plan.Headers,
	}
}
