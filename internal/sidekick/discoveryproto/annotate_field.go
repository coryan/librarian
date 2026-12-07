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
	"strings"
)

type fieldOptionAnnotation struct {
	Key      string
	Value    string
	IsString bool
	HasComma bool
}

type fieldAnnotation struct {
	CommentLines  []string
	Introducer    string
	TypeName      string
	Name          string
	Number        int
	Options       []fieldOptionAnnotation
	HasOptions    bool
	NestedMessage *messageAnnotation
	HasPreceding  bool
}

type fieldTypeInfo struct {
	TypeName       string
	ComparePackage bool
	IsMessage      bool
	IsMap          bool
	NestedSchema   *schema
	NestedName     string
}

func determineIntroducer(field *schema) string {
	if field.Required {
		return ""
	}
	if field.Type == "array" {
		return "repeated "
	}
	if field.Type == "object" && field.AdditionalProperties != nil {
		return ""
	}
	return "optional "
}

func determineScalarType(s *schema) (string, bool) {
	switch s.Type {
	case "string":
		return "string", true
	case "boolean":
		return "bool", true
	case "integer":
		if s.Format != "" {
			return s.Format, true
		}
		return "int32", true
	case "number":
		if s.Format != "" {
			return s.Format, true
		}
		return "float", true
	default:
		return "", false
	}
}

func determineTypeAndSynthesis(jsonFieldName string, field *schema) (fieldTypeInfo, error) {
	if field.Ref != "" {
		return fieldTypeInfo{
			TypeName:       field.Ref,
			ComparePackage: true,
			IsMessage:      true,
		}, nil
	}
	if field.Type == "" {
		return fieldTypeInfo{}, fmt.Errorf(`field %q missing both "$ref" and "type"`, jsonFieldName)
	}
	if scalar, ok := determineScalarType(field); ok {
		return fieldTypeInfo{TypeName: scalar}, nil
	}
	switch field.Type {
	case "any":
		t := field.Format
		if t == "" {
			t = "google.protobuf.Value"
		}
		return fieldTypeInfo{TypeName: t}, nil
	case "object":
		if field.Properties != nil {
			nestedName := capitalizeFirstLetter(jsonFieldName)
			return fieldTypeInfo{
				TypeName:     nestedName,
				IsMessage:    true,
				NestedSchema: field,
				NestedName:   nestedName,
			}, nil
		}
		if field.AdditionalProperties != nil {
			return determineMapType(jsonFieldName, field, field.AdditionalProperties)
		}
		return fieldTypeInfo{}, fmt.Errorf(`object field %q has neither "properties" nor "additionalProperties"`, jsonFieldName)
	case "array":
		if field.Items == nil {
			return fieldTypeInfo{}, fmt.Errorf(`array field %q missing "items"`, jsonFieldName)
		}
		return determineArrayElementType(jsonFieldName, field.Items)
	default:
		return fieldTypeInfo{}, fmt.Errorf("field %q has unsupported type %q", jsonFieldName, field.Type)
	}
}

func determineMapType(jsonFieldName string, field, ap *schema) (fieldTypeInfo, error) {
	if ap.Ref != "" {
		return fieldTypeInfo{
			TypeName:       ap.Ref,
			ComparePackage: true,
			IsMap:          true,
		}, nil
	}
	if scalar, ok := determineScalarType(ap); ok {
		return fieldTypeInfo{
			TypeName: scalar,
			IsMap:    true,
		}, nil
	}
	if ap.Type == "object" && ap.Properties != nil {
		nestedName := capitalizeFirstLetter(jsonFieldName + "Item")
		return fieldTypeInfo{
			TypeName:     nestedName,
			IsMessage:    true,
			IsMap:        true,
			NestedSchema: ap,
			NestedName:   nestedName,
		}, nil
	}
	if ap.Type == "any" {
		t := ap.Format
		if t == "" {
			t = field.Format
		}
		if t == "" {
			t = "google.protobuf.Struct"
		}
		return fieldTypeInfo{
			TypeName: t,
			IsMap:    true,
		}, nil
	}
	return fieldTypeInfo{}, fmt.Errorf("map field %q has unsupported additionalProperties type %q", jsonFieldName, ap.Type)
}

func determineArrayElementType(jsonFieldName string, items *schema) (fieldTypeInfo, error) {
	if items.Ref != "" {
		return fieldTypeInfo{
			TypeName:       items.Ref,
			ComparePackage: true,
			IsMessage:      true,
		}, nil
	}
	if scalar, ok := determineScalarType(items); ok {
		return fieldTypeInfo{TypeName: scalar}, nil
	}
	if items.Type == "any" {
		t := items.Format
		if t == "" {
			t = "google.protobuf.Value"
		}
		return fieldTypeInfo{TypeName: t}, nil
	}
	if items.Type == "object" && items.Properties != nil {
		nestedName := capitalizeFirstLetter(jsonFieldName + "Item")
		return fieldTypeInfo{
			TypeName:     nestedName,
			IsMessage:    true,
			NestedSchema: items,
			NestedName:   nestedName,
		}, nil
	}
	if items.Type == "object" && items.AdditionalProperties != nil && items.AdditionalProperties.Type == "any" {
		t := items.Format
		if t == "" {
			t = items.AdditionalProperties.Format
		}
		if t == "" {
			t = "google.protobuf.Struct"
		}
		return fieldTypeInfo{TypeName: t}, nil
	}
	return fieldTypeInfo{}, fmt.Errorf("array field %q has unsupported items type %q", jsonFieldName, items.Type)
}

func buildFieldOptions(field *schema, jsonFieldName, protoFieldName string, hasSiblingValue bool) []fieldOptionAnnotation {
	var opts []fieldOptionAnnotation
	if field.Required {
		opts = append(opts, fieldOptionAnnotation{
			Key:   "(google.api.field_behavior)",
			Value: "REQUIRED",
		})
	}
	if field.OperationRequestField {
		opts = append(opts, fieldOptionAnnotation{
			Key:      "(google.cloud.operation_request_field)",
			Value:    protoFieldName,
			IsString: true,
		})
	}
	if isStringOrBytes(field) && containsKeyWord(protoFieldName) && (protoFieldName != "key" || !hasSiblingValue) {
		opts = append(opts, fieldOptionAnnotation{
			Key:   "debug_redact",
			Value: "true",
		})
	}
	jsonName := jsonFieldName
	if field.IsResource {
		jsonName = "__json_request_body"
	}
	opts = append(opts, fieldOptionAnnotation{
		Key:      "json_name",
		Value:    jsonName,
		IsString: true,
	})
	for i := range len(opts) - 1 {
		opts[i].HasComma = true
	}
	return opts
}

func isCompatibleExistingType(existingSig, newSig string) bool {
	if existingSig == newSig {
		return true
	}
	if strings.Contains(existingSig, "google.protobuf.Any") &&
		(strings.Contains(newSig, "google.protobuf.Struct") || strings.Contains(newSig, "google.protobuf.Value")) {
		return true
	}
	return false
}

func allocateFieldNumber(qualifiedMsgName, protoFieldName string, nextAvailable *int, reservedMaxFrom int) (int, error) {
	num := skipProtobufReservedRange(*nextAvailable)
	if reservedMaxFrom > 0 && num >= reservedMaxFrom {
		return 0, fmt.Errorf("message %s field %s cannot allocate field number %d inside reserved range %d to max",
			qualifiedMsgName, protoFieldName, num, reservedMaxFrom)
	}
	if num > maxProtoFieldNumber {
		return 0, fmt.Errorf("message %s field %s field number %d exceeds maximum protobuf field number %d",
			qualifiedMsgName, protoFieldName, num, maxProtoFieldNumber)
	}
	*nextAvailable = skipProtobufReservedRange(num + 1)
	return num, nil
}

func resolveFieldTypeNames(
	info fieldTypeInfo,
	currentPkg string,
	qualifiedEnclosingMsg string,
	types map[string]*typeVertex,
) (string, string, error) {
	typeName := info.TypeName
	qualifiedTypeName := info.TypeName

	if info.ComparePackage {
		target, ok := types[info.TypeName]
		if !ok {
			return "", "", fmt.Errorf("referenced type %q not found in discovery types", info.TypeName)
		}
		if target.PackageName != currentPkg {
			typeName = target.PackageName + "." + typeName
		}
		qualifiedTypeName = target.PackageName + "." + target.Name
	} else if info.IsMessage {
		qualifiedTypeName = qualifiedEnclosingMsg + "." + typeName
	}

	if info.IsMap {
		typeName = fmt.Sprintf("map<string, %s>", typeName)
		qualifiedTypeName = fmt.Sprintf("map<string, %s>", qualifiedTypeName)
	}
	return typeName, qualifiedTypeName, nil
}

func annotateField(
	ctx *messageAnnotateContext,
	propertyKey string,
	field *schema,
	hasSiblingValue bool,
	hasPreceding bool,
	existingMsg *existingMessage,
	nextAvailable *int,
) (*fieldAnnotation, string, error) {
	jsonFieldName := propertyKey
	if field.ID != "" {
		jsonFieldName = field.ID
	}
	protoFieldName := camelCaseToSnakeCase(jsonFieldName)

	introducer := determineIntroducer(field)
	typeInfo, err := determineTypeAndSynthesis(jsonFieldName, field)
	if err != nil {
		return nil, "", fmt.Errorf("in message %s: %w", ctx.qualifiedMsgName, err)
	}

	var nestedMsg *messageAnnotation
	if typeInfo.NestedSchema != nil {
		nestedFQN := ctx.qualifiedMsgName + "." + typeInfo.NestedName
		nestedMsg, err = annotateMessage(
			ctx.types,
			ctx.existingIdx,
			ctx.currentPkg,
			typeInfo.NestedName,
			nestedFQN,
			typeInfo.NestedSchema,
			ctx.indentLevel,
			false,
		)
		if err != nil {
			return nil, "", err
		}
	}

	typeName, qualifiedTypeName, err := resolveFieldTypeNames(typeInfo, ctx.currentPkg, ctx.qualifiedMsgName, ctx.types)
	if err != nil {
		return nil, "", fmt.Errorf("in message %s field %s: %w", ctx.qualifiedMsgName, protoFieldName, err)
	}

	newSig := introducer + qualifiedTypeName
	var fieldNum int
	reservedMaxFrom := 0
	if existingMsg != nil {
		reservedMaxFrom = existingMsg.ReservedMaxFrom
	}
	if existingMsg != nil {
		if ef, ok := existingMsg.Fields[protoFieldName]; ok {
			if !isCompatibleExistingType(ef.Signature, newSig) {
				return nil, "", fmt.Errorf("message %s field %s type changed from %s to %s", ctx.qualifiedMsgName, protoFieldName, ef.Signature, newSig)
			}
			fieldNum = ef.Number
		} else {
			fieldNum, err = allocateFieldNumber(ctx.qualifiedMsgName, protoFieldName, nextAvailable, reservedMaxFrom)
			if err != nil {
				return nil, "", err
			}
		}
	} else {
		fieldNum, err = allocateFieldNumber(ctx.qualifiedMsgName, protoFieldName, nextAvailable, reservedMaxFrom)
		if err != nil {
			return nil, "", err
		}
	}

	var commentLines []string
	if field.Description != "" {
		descLines, err := formatCommentLines(rewriteRelativeLinks(field.Description), ctx.indentLevel)
		if err != nil {
			return nil, "", err
		}
		commentLines = append(commentLines, descLines...)
	}
	if len(field.Enum) > 0 {
		enumLines, err := formatEnumCommentLines(field.Enum, field.EnumDescriptions, ctx.indentLevel)
		if err != nil {
			return nil, "", err
		}
		commentLines = append(commentLines, enumLines...)
	}

	opts := buildFieldOptions(field, jsonFieldName, protoFieldName, hasSiblingValue)
	return &fieldAnnotation{
		CommentLines:  commentLines,
		Introducer:    introducer,
		TypeName:      typeName,
		Name:          protoFieldName,
		Number:        fieldNum,
		Options:       opts,
		HasOptions:    len(opts) > 0,
		NestedMessage: nestedMsg,
		HasPreceding:  hasPreceding,
	}, protoFieldName, nil
}
