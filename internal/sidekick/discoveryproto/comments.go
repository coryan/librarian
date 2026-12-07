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
	"regexp"
	"strings"
)

const (
	commentLineLength = 80
	commentIndentStep = 2
	commentPrefixLen  = 3 // len("// ")
)

var relativeLinkRE = regexp.MustCompile(`\]\(/([a-zA-Z0-9_#/-]+)\)`)

func rewriteRelativeLinks(s string) string {
	return relativeLinkRE.ReplaceAllString(s, "](https://cloud.google.com/$1)")
}

func formatCommentLines(comment string, indentLevel int) ([]string, error) {
	if comment == "" {
		return nil, nil
	}
	offset := indentLevel*commentIndentStep + commentPrefixLen
	commentWidth := commentLineLength - offset
	if commentWidth <= 0 {
		return nil, fmt.Errorf("comment indent level %d leaves non-positive width %d", indentLevel, commentWidth)
	}
	comment = strings.TrimSuffix(comment, "\n")
	var lines []string
	for paragraph := range strings.SplitSeq(comment, "\n") {
		if paragraph == "" {
			lines = append(lines, "")
			continue
		}
		startPos := 0
		for startPos < len(paragraph) {
			boundary := startPos + commentWidth
			endPos := len(paragraph)
			if boundary < len(paragraph) {
				if rel := strings.LastIndexByte(paragraph[startPos:boundary+1], ' '); rel >= 0 {
					endPos = startPos + rel
				} else if rel := strings.IndexByte(paragraph[boundary:], ' '); rel >= 0 {
					endPos = boundary + rel
				}
			}
			trimmed := strings.TrimRight(paragraph[startPos:endPos], " \t")
			lines = append(lines, trimmed)
			if endPos >= len(paragraph) {
				break
			}
			next := endPos
			for next < len(paragraph) && paragraph[next] == ' ' {
				next++
			}
			if next >= len(paragraph) {
				break
			}
			startPos = next
		}
	}
	return lines, nil
}

func formatEnumCommentLines(values, descriptions []string, indentLevel int) ([]string, error) {
	var lines []string
	for i, val := range values {
		desc := ""
		if i < len(descriptions) {
			desc = rewriteRelativeLinks(descriptions[i])
		}
		entryLines, err := formatCommentLines(val+": "+desc, indentLevel)
		if err != nil {
			return nil, err
		}
		lines = append(lines, entryLines...)
	}
	return lines, nil
}
