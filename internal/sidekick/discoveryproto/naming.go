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

import "strings"

func isUpperASCII(b byte) bool {
	return b >= 'A' && b <= 'Z'
}

func isLowerASCII(b byte) bool {
	return b >= 'a' && b <= 'z'
}

func isDigitASCII(b byte) bool {
	return b >= '0' && b <= '9'
}

func toLowerASCII(b byte) byte {
	if isUpperASCII(b) {
		return b + ('a' - 'A')
	}
	return b
}

func toUpperASCII(b byte) byte {
	if isLowerASCII(b) {
		return b - ('a' - 'A')
	}
	return b
}

func camelCaseToSnakeCase(input string) string {
	var b strings.Builder
	b.Grow(len(input) + 4)
	for i := range len(input) {
		ch := input[i]
		lower := toLowerASCII(ch)
		b.WriteByte(lower)
		if ch == '_' {
			continue
		}
		if i+2 < len(input) && isUpperASCII(input[i+1]) && isLowerASCII(input[i+2]) {
			b.WriteByte('_')
			continue
		}
		if i+1 < len(input) && (isLowerASCII(ch) || isDigitASCII(ch)) && isUpperASCII(input[i+1]) {
			b.WriteByte('_')
		}
	}
	return strings.ReplaceAll(b.String(), "big_query", "bigquery")
}

func capitalizeFirstLetter(s string) string {
	if s == "" {
		return ""
	}
	if !isLowerASCII(s[0]) {
		return s
	}
	return string(toUpperASCII(s[0])) + s[1:]
}

func formatURLPath(raw string) string {
	var b strings.Builder
	b.Grow(len(raw) + 8)
	pos := 0
	for pos < len(raw) {
		openIdx := strings.IndexByte(raw[pos:], '{')
		if openIdx < 0 {
			b.WriteString(raw[pos:])
			break
		}
		openAbs := pos + openIdx
		closeIdx := strings.IndexByte(raw[openAbs+1:], '}')
		if closeIdx < 0 {
			b.WriteString(raw[pos:])
			break
		}
		closeAbs := openAbs + 1 + closeIdx
		b.WriteString(raw[pos : openAbs+1])
		inner := raw[openAbs+1 : closeAbs]
		if varName, multi := strings.CutPrefix(inner, "+"); multi {
			b.WriteString(camelCaseToSnakeCase(varName))
			b.WriteString("=**")
		} else {
			b.WriteString(camelCaseToSnakeCase(inner))
		}
		b.WriteByte('}')
		pos = closeAbs + 1
	}
	return b.String()
}

func formatMethodName(resourceName, methodKey, getMethodResponseRef string) string {
	capMethod := capitalizeFirstLetter(methodKey)
	switch capMethod {
	case "AggregatedList", "List":
		return capMethod + capitalizeFirstLetter(resourceName)
	case "Delete", "Get", "Insert", "Patch", "Update":
		if getMethodResponseRef != "" {
			return capMethod + capitalizeFirstLetter(getMethodResponseRef)
		}
		return capMethod + capitalizeFirstLetter(resourceName)
	default:
		return capMethod
	}
}

func formatHeaderIncludeGuard(relativeHeaderPath string) string {
	raw := "GOOGLE_CLOUD_CPP_" + relativeHeaderPath
	var b strings.Builder
	b.Grow(len(raw))
	for i := range len(raw) {
		ch := raw[i]
		if ch == '/' || ch == '.' {
			b.WriteByte('_')
		} else {
			b.WriteByte(toUpperASCII(ch))
		}
	}
	return b.String()
}

func isStringOrBytes(field *schema) bool {
	if field == nil {
		return false
	}
	if field.Type == "string" || field.Type == "bytes" {
		return true
	}
	if field.Type == "array" && field.Items != nil {
		return field.Items.Type == "string" || field.Items.Type == "bytes"
	}
	return false
}

func containsKeyWord(fieldName string) bool {
	for tok := range strings.SplitSeq(fieldName, "_") {
		if tok == "key" {
			return true
		}
	}
	return false
}
