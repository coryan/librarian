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

const protoColumnLimit = 80

func formatProto(src string) string {
	rawLines := strings.Split(src, "\n")
	// Remove trailing empty elements produced by a trailing newline so we always
	// emit a single trailing newline at the end.
	for len(rawLines) > 0 && rawLines[len(rawLines)-1] == "" {
		rawLines = rawLines[:len(rawLines)-1]
	}

	out := make([]string, 0, len(rawLines))
	for _, raw := range rawLines {
		line := strings.TrimRight(raw, " \t")
		formatted := formatProtoLine(line)
		for _, fl := range formatted {
			out = append(out, strings.TrimRight(fl, " \t"))
		}
	}
	if len(out) == 0 {
		return "\n"
	}
	return strings.Join(out, "\n") + "\n"
}

func formatProtoLine(line string) []string {
	if line == "" {
		return []string{""}
	}
	indentLen := countLeadingSpaces(line)
	ind := line[:indentLen]
	trimmed := line[indentLen:]

	if isNeverWrapLine(trimmed) {
		return []string{line}
	}
	if wrapped, ok := formatMessageHeaderLine(ind, trimmed); ok {
		return wrapped
	}
	if wrapped, ok := formatSingleOAuthScopeLine(ind, trimmed); ok {
		return wrapped
	}
	if wrapped, ok := formatMethodSignatureLine(ind, trimmed); ok {
		return wrapped
	}
	if wrapped, ok := formatRPCHeaderLine(ind, trimmed); ok {
		return wrapped
	}
	if wrapped, ok := formatFieldDeclLine(indentLen, trimmed); ok {
		return wrapped
	}
	return []string{line}
}

func countLeadingSpaces(s string) int {
	i := 0
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return i
}

func isNeverWrapLine(trimmed string) bool {
	if strings.HasPrefix(trimmed, "//") ||
		trimmed == "}" ||
		trimmed == "};" ||
		strings.HasPrefix(trimmed, "syntax ") ||
		strings.HasPrefix(trimmed, "package ") ||
		strings.HasPrefix(trimmed, "import ") ||
		(strings.HasPrefix(trimmed, "service ") && strings.HasSuffix(trimmed, "{")) ||
		strings.HasPrefix(trimmed, "reserved ") ||
		strings.HasPrefix(trimmed, `"`) ||
		strings.HasPrefix(trimmed, "option (google.api.default_host)") ||
		strings.HasPrefix(trimmed, "option (google.api.api_version)") ||
		strings.HasPrefix(trimmed, "option (google.cloud.operation_service)") ||
		strings.HasPrefix(trimmed, "option (google.api.http)") ||
		trimmed == "option (google.api.oauth_scopes) =" ||
		strings.HasPrefix(trimmed, "get:") ||
		strings.HasPrefix(trimmed, "post:") ||
		strings.HasPrefix(trimmed, "put:") ||
		strings.HasPrefix(trimmed, "patch:") ||
		strings.HasPrefix(trimmed, "delete:") ||
		strings.HasPrefix(trimmed, "body:") {
		return true
	}
	return false
}

func formatMessageHeaderLine(ind, trimmed string) ([]string, bool) {
	rest, ok := strings.CutPrefix(trimmed, "message ")
	if !ok {
		return nil, false
	}
	if !strings.HasSuffix(rest, " {") && !strings.HasSuffix(rest, " {}") {
		return nil, false
	}
	full := ind + trimmed
	if len(full) <= protoColumnLimit {
		return []string{full}, true
	}
	return []string{ind + "message", ind + rest}, true
}

func formatSingleOAuthScopeLine(ind, trimmed string) ([]string, bool) {
	const prefix = "option (google.api.oauth_scopes) = "
	rest, ok := strings.CutPrefix(trimmed, prefix)
	if !ok {
		return nil, false
	}
	full := ind + trimmed
	if len(full) <= protoColumnLimit {
		return []string{full}, true
	}
	return []string{
		ind + "option (google.api.oauth_scopes) =",
		ind + "    " + rest,
	}, true
}

func formatMethodSignatureLine(ind, trimmed string) ([]string, bool) {
	const prefix = "option (google.api.method_signature) = "
	rest, ok := strings.CutPrefix(trimmed, prefix)
	if !ok {
		return nil, false
	}
	full := ind + trimmed
	if len(full) <= protoColumnLimit {
		return []string{full}, true
	}
	return []string{
		ind + "option (google.api.method_signature) =",
		ind + "    " + rest,
	}, true
}

func formatRPCHeaderLine(ind, trimmed string) ([]string, bool) {
	rest, ok := strings.CutPrefix(trimmed, "rpc ")
	if !ok || !strings.HasSuffix(rest, ") {") {
		return nil, false
	}
	name, afterOpen, ok := strings.Cut(rest, "(")
	if !ok {
		return nil, false
	}
	req, afterMid, ok := strings.Cut(afterOpen, ") returns (")
	if !ok {
		return nil, false
	}
	resp := strings.TrimSuffix(afterMid, ") {")

	full := ind + "rpc " + name + "(" + req + ") returns (" + resp + ") {"
	if len(full) <= protoColumnLimit {
		return []string{full}, true
	}

	ind4 := ind + "    "
	ind8 := ind + "        "
	retAlign := ind4 + strings.Repeat(" ", len("returns (")+4)
	l1 := ind + "rpc " + name + "(" + req + ")"
	l1Ret := l1 + " returns ("

	if len(l1) <= protoColumnLimit {
		if len(ind4+"returns ("+resp+") {") <= protoColumnLimit {
			return []string{l1, ind4 + "returns (" + resp + ") {"}, true
		}
		if len(l1Ret) <= protoColumnLimit && len(ind4+resp+") {") <= protoColumnLimit {
			return []string{l1Ret, ind4 + resp + ") {"}, true
		}
		if pkg, cls, ok := strings.CutLast(resp, "."); ok {
			if len(retAlign+"."+cls+") {") <= protoColumnLimit {
				return []string{l1, ind4 + "returns (" + pkg, retAlign + "." + cls + ") {"}, true
			}
			if len(l1Ret) <= protoColumnLimit {
				return []string{l1Ret, ind4 + pkg, ind8 + "." + cls + ") {"}, true
			}
			return []string{l1, ind4 + "returns (", ind8 + resp + ") {"}, true
		}
		return []string{l1, ind4 + "returns (", ind8 + resp + ") {"}, true
	}

	head := []string{ind + "rpc " + name + "(", ind4 + req + ")"}
	if len(ind4+"returns ("+resp+") {") <= protoColumnLimit {
		return append(head, ind4+"returns ("+resp+") {"), true
	}
	if len(ind8+resp+") {") <= protoColumnLimit {
		return append(head, ind4+"returns (", ind8+resp+") {"), true
	}
	if pkg, cls, ok := strings.CutLast(resp, "."); ok {
		return append(head, ind4+"returns ("+pkg, retAlign+"."+cls+") {"), true
	}
	return append(head, ind4+"returns (", ind8+resp+") {"), true
}

type parsedFieldLine struct {
	intro string
	typ   string
	name  string
	num   string
	opts  []string
	isMap bool
	mapK  string
	mapV  string
}

func parseFieldDeclLine(trimmed string) (parsedFieldLine, bool) {
	if !strings.HasSuffix(trimmed, ";") {
		return parsedFieldLine{}, false
	}
	body := strings.TrimSuffix(trimmed, ";")
	var f parsedFieldLine
	var rest string

	if strings.HasPrefix(body, "map<") {
		gt := strings.IndexByte(body, '>')
		if gt < 0 {
			return parsedFieldLine{}, false
		}
		inner := body[len("map<"):gt]
		rawK, rawV, ok := strings.Cut(inner, ",")
		if !ok {
			return parsedFieldLine{}, false
		}
		f.isMap = true
		f.mapK = strings.TrimSpace(rawK)
		f.mapV = strings.TrimSpace(rawV)
		f.typ = "map<" + f.mapK + ", " + f.mapV + ">"
		rest = strings.TrimSpace(body[gt+1:])
	} else {
		afterIntro := body
		if s, ok := strings.CutPrefix(body, "optional "); ok {
			f.intro = "optional "
			afterIntro = s
		} else if s, ok := strings.CutPrefix(body, "repeated "); ok {
			f.intro = "repeated "
			afterIntro = s
		}
		sp := strings.IndexByte(afterIntro, ' ')
		if sp < 0 {
			return parsedFieldLine{}, false
		}
		f.typ = afterIntro[:sp]
		rest = strings.TrimSpace(afterIntro[sp+1:])
	}

	eqIdx := strings.Index(rest, " = ")
	if eqIdx <= 0 {
		return parsedFieldLine{}, false
	}
	f.name = strings.TrimSpace(rest[:eqIdx])
	if f.name == "" || strings.ContainsAny(f.name, " \t") {
		return parsedFieldLine{}, false
	}
	afterEq := strings.TrimSpace(rest[eqIdx+len(" = "):])
	if afterEq == "" {
		return parsedFieldLine{}, false
	}

	var optPart string
	if num, afterNum, ok := strings.Cut(afterEq, " "); ok {
		f.num = num
		optPart = strings.TrimSpace(afterNum)
	} else {
		f.num = afterEq
	}
	if !isAllDigits(f.num) {
		return parsedFieldLine{}, false
	}
	if optPart != "" {
		if !strings.HasPrefix(optPart, "[") || !strings.HasSuffix(optPart, "]") {
			return parsedFieldLine{}, false
		}
		innerOpts := optPart[1 : len(optPart)-1]
		f.opts = splitTopLevelCSV(innerOpts)
	}
	return f, true
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if !isDigitASCII(s[i]) {
			return false
		}
	}
	return true
}

func splitTopLevelCSV(s string) []string {
	var parts []string
	start := 0
	inQuote := false
	escaped := false
	for i := range len(s) {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inQuote {
			switch ch {
			case '\\':
				escaped = true
			case '"':
				inQuote = false
			}
			continue
		}
		if ch == '"' {
			inQuote = true
			continue
		}
		if ch == ',' {
			parts = append(parts, strings.TrimSpace(s[start:i]))
			start = i + 1
		}
	}
	if tail := strings.TrimSpace(s[start:]); tail != "" {
		parts = append(parts, tail)
	}
	return parts
}

func formatFieldDeclLine(indentLen int, trimmed string) ([]string, bool) {
	f, ok := parseFieldDeclLine(trimmed)
	if !ok {
		return nil, false
	}

	ind := strings.Repeat(" ", indentLen)
	ind2 := strings.Repeat(" ", indentLen+2)
	ind4 := strings.Repeat(" ", indentLen+4)
	ind8 := strings.Repeat(" ", indentLen+8)
	head := f.intro + f.typ

	optsInline := ";"
	if len(f.opts) > 0 {
		optsInline = "[" + strings.Join(f.opts, ", ") + "];"
	}

	if len(f.opts) == 0 {
		single := ind + head + " " + f.name + " = " + f.num + ";"
		if len(single) <= protoColumnLimit {
			return []string{single}, true
		}
	} else {
		single := ind + head + " " + f.name + " = " + f.num + " " + optsInline
		if len(single) <= protoColumnLimit {
			return []string{single}, true
		}
	}

	expandOpts := len(f.opts) > 1 && (indentLen+4+len(optsInline) > protoColumnLimit)

	appendOpts := func(prefix []string) []string {
		if len(f.opts) == 0 {
			prefix[len(prefix)-1] += ";"
			return prefix
		}
		if expandOpts {
			prefix[len(prefix)-1] += " ["
			for i, opt := range f.opts {
				if i < len(f.opts)-1 {
					prefix = append(prefix, ind2+opt+",")
				} else {
					prefix = append(prefix, ind2+opt)
				}
			}
			return append(prefix, ind+"];")
		}
		if len(prefix[len(prefix)-1])+1+len(optsInline) <= protoColumnLimit {
			prefix[len(prefix)-1] += " " + optsInline
			return prefix
		}
		return append(prefix, ind4+optsInline)
	}

	formatTail := func(prefix []string, nameInd string) []string {
		lineNameNum := nameInd + f.name + " = " + f.num
		if !expandOpts && len(f.opts) > 0 && len(lineNameNum)+1+len(optsInline) <= protoColumnLimit {
			return append(prefix, lineNameNum+" "+optsInline)
		}
		if len(lineNameNum) <= protoColumnLimit {
			return appendOpts(append(prefix, lineNameNum))
		}
		return appendOpts(append(prefix, nameInd+f.name+" =", ind4+f.num))
	}

	if f.isMap {
		if len(ind+head) <= protoColumnLimit {
			if len(ind+head+" "+f.name+" = "+f.num) <= protoColumnLimit {
				return appendOpts([]string{ind + head + " " + f.name + " = " + f.num}), true
			}
			if len(ind+head+" "+f.name+" =") <= protoColumnLimit {
				return appendOpts([]string{ind + head + " " + f.name + " =", ind4 + f.num}), true
			}
			return formatTail([]string{ind + head}, ind4), true
		}
		return formatTail([]string{ind + "map<" + f.mapK + ",", ind4 + f.mapV + ">"}, ind4), true
	}

	if len(ind+head) <= protoColumnLimit {
		if len(ind+head+" "+f.name+" = "+f.num) <= protoColumnLimit {
			return appendOpts([]string{ind + head + " " + f.name + " = " + f.num}), true
		}
		if len(ind+head+" "+f.name+" =") <= protoColumnLimit {
			return appendOpts([]string{ind + head + " " + f.name + " =", ind4 + f.num}), true
		}
		return formatTail([]string{ind + head}, ind4), true
	}

	introKw := strings.TrimSpace(f.intro)
	if dot := strings.LastIndexByte(f.typ, '.'); dot >= 0 && len(ind4+f.typ) > protoColumnLimit {
		pkg, cls := f.typ[:dot], f.typ[dot+1:]
		var headLines []string
		if introKw != "" {
			headLines = []string{ind + introKw + " " + pkg, ind4 + "." + cls}
		} else {
			headLines = []string{ind + pkg, ind4 + "." + cls}
		}
		return formatTail(headLines, ind8), true
	}
	if introKw != "" {
		return formatTail([]string{ind + introKw, ind4 + f.typ}, ind8), true
	}
	return formatTail([]string{ind + f.typ}, ind4), true
}
