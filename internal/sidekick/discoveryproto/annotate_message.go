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
	"strconv"
	"strings"
)

const maxMessageNestingDepth = 32

type messageAnnotation struct {
	Name         string
	CommentLines []string
	ReservedSpec string
	Fields       []*fieldAnnotation
	IsEmpty      bool
}

type messageAnnotateContext struct {
	types            map[string]*typeVertex
	existingIdx      *existingSchemaIndex
	currentPkg       string
	qualifiedMsgName string
	indentLevel      int
}

func annotateTopLevelMessage(
	types map[string]*typeVertex,
	existingIdx *existingSchemaIndex,
	vertex *typeVertex,
) (*messageAnnotation, error) {
	qualifiedName := vertex.PackageName + "." + vertex.Name
	return annotateMessage(types, existingIdx, vertex.PackageName, vertex.Name, qualifiedName, vertex.Schema, 0, true)
}

func annotateMessage(
	types map[string]*typeVertex,
	existingIdx *existingSchemaIndex,
	currentPkg string,
	msgName string,
	qualifiedMsgName string,
	msgSchema *schema,
	indentLevel int,
	emitMessageComment bool,
) (*messageAnnotation, error) {
	if indentLevel > maxMessageNestingDepth {
		return nil, fmt.Errorf("message %s exceeds maximum nesting depth (%d)", qualifiedMsgName, maxMessageNestingDepth)
	}

	var commentLines []string
	if emitMessageComment && msgSchema.Description != "" {
		lines, err := formatCommentLines(rewriteRelativeLinks(msgSchema.Description), indentLevel)
		if err != nil {
			return nil, err
		}
		commentLines = lines
	}

	var existingMsg *existingMessage
	if existingIdx != nil {
		existingMsg = existingIdx.messages[qualifiedMsgName]
	}

	reservedSet := make(map[int]bool)
	reservedMaxFrom := 0
	nextAvailable := 1
	if existingMsg != nil {
		reservedMaxFrom = existingMsg.ReservedMaxFrom
		for num := range existingMsg.ReservedNumbers {
			if reservedMaxFrom > 0 && num >= reservedMaxFrom {
				continue
			}
			reservedSet[num] = true
			if num+1 > nextAvailable {
				nextAvailable = num + 1
			}
		}
		for _, ef := range existingMsg.Fields {
			if ef.Number+1 > nextAvailable {
				nextAvailable = ef.Number + 1
			}
		}
		nextAvailable = skipProtobufReservedRange(nextAvailable)
	}

	fieldCtx := &messageAnnotateContext{
		types:            types,
		existingIdx:      existingIdx,
		currentPkg:       currentPkg,
		qualifiedMsgName: qualifiedMsgName,
		indentLevel:      indentLevel + 1,
	}

	_, hasSiblingValue := msgSchema.Properties["value"]
	currentFieldNames := make(map[string]bool)
	var fields []*fieldAnnotation

	for _, propKey := range slices.Sorted(maps.Keys(msgSchema.Properties)) {
		propSchema := msgSchema.Properties[propKey]
		if propSchema == nil {
			return nil, fmt.Errorf("message %s property %q is null", qualifiedMsgName, propKey)
		}
		fAnn, protoFieldName, err := annotateField(
			fieldCtx,
			propKey,
			propSchema,
			hasSiblingValue,
			len(fields) > 0,
			existingMsg,
			&nextAvailable,
		)
		if err != nil {
			return nil, err
		}
		currentFieldNames[protoFieldName] = true
		fields = append(fields, fAnn)
	}

	// Top-level BigQuery-style map schema: emit a map field named after the message.
	if msgSchema.Type == "object" && msgSchema.AdditionalProperties != nil {
		mapSchema := *msgSchema
		mapSchema.ID = ""
		mapSchema.Properties = nil
		fAnn, protoFieldName, err := annotateField(
			fieldCtx,
			msgName,
			&mapSchema,
			hasSiblingValue,
			len(fields) > 0,
			existingMsg,
			&nextAvailable,
		)
		if err != nil {
			return nil, err
		}
		currentFieldNames[protoFieldName] = true
		fields = append(fields, fAnn)
	}

	if existingMsg != nil {
		for _, efName := range slices.Sorted(maps.Keys(existingMsg.Fields)) {
			if !currentFieldNames[efName] {
				reservedSet[existingMsg.Fields[efName].Number] = true
			}
		}
	}

	reservedSpec := formatReservedSpec(reservedSet, reservedMaxFrom)
	return &messageAnnotation{
		Name:         msgName,
		CommentLines: commentLines,
		ReservedSpec: reservedSpec,
		Fields:       fields,
		IsEmpty:      len(fields) == 0 && reservedSpec == "",
	}, nil
}

func skipProtobufReservedRange(n int) int {
	if n >= reservedRangeStart && n <= reservedRangeEnd {
		return reservedRangeEnd + 1
	}
	return n
}

func formatReservedSpec(reservedSet map[int]bool, reservedMaxFrom int) string {
	var parts []string
	for _, n := range slices.Sorted(maps.Keys(reservedSet)) {
		if reservedMaxFrom > 0 && n >= reservedMaxFrom {
			continue
		}
		parts = append(parts, strconv.Itoa(n))
	}
	if reservedMaxFrom > 0 {
		parts = append(parts, fmt.Sprintf("%d to max", reservedMaxFrom))
	}
	return strings.Join(parts, ", ")
}
