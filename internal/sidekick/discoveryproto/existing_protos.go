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
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	minProtoFieldNumber  = 1
	maxProtoFieldNumber  = 536870911 // (1 << 29) - 1
	reservedRangeStart   = 19000
	reservedRangeEnd     = 19999
	maxReservedRangeSpan = 100000
)

type existingSchemaIndex struct {
	messages map[string]*existingMessage
}

type existingMessage struct {
	FQN             string
	Fields          map[string]*existingField
	ReservedNumbers map[int]bool
	ReservedMaxFrom int
}

type existingField struct {
	Name       string
	Number     int
	Optional   bool
	Repeated   bool
	IsMap      bool
	MapKeyType string
	RawType    string
	Signature  string
}

type parsedProtoFile struct {
	Package  string
	Imports  []string
	Messages []*existingMessage
}

var protoScalars = map[string]bool{
	"double":   true,
	"float":    true,
	"int32":    true,
	"int64":    true,
	"uint32":   true,
	"uint64":   true,
	"sint32":   true,
	"sint64":   true,
	"fixed32":  true,
	"fixed64":  true,
	"sfixed32": true,
	"sfixed64": true,
	"bool":     true,
	"string":   true,
	"bytes":    true,
}

func loadExistingProtos(existingDir string, plannedRelPaths []string) (*existingSchemaIndex, error) {
	idx := &existingSchemaIndex{
		messages: make(map[string]*existingMessage),
	}
	if existingDir == "" {
		return idx, nil
	}
	absRoot, err := filepath.Abs(existingDir)
	if err != nil {
		return nil, fmt.Errorf("resolving existing proto dir %q: %w", existingDir, err)
	}
	rootInfo, err := os.Stat(absRoot)
	if errors.Is(err, fs.ErrNotExist) {
		return idx, nil
	}
	if err != nil {
		return nil, fmt.Errorf("inspecting existing proto dir %q: %w", existingDir, err)
	}
	if !rootInfo.IsDir() {
		return nil, fmt.Errorf("existing proto dir %q is not a directory", existingDir)
	}
	realRoot, err := filepath.EvalSymlinks(absRoot)
	if err != nil {
		return nil, fmt.Errorf("resolving symlinks for existing proto dir %q: %w", existingDir, err)
	}

	visited := make(map[string]bool)
	queue := slices.Clone(plannedRelPaths)
	slices.Sort(queue)

	for len(queue) > 0 {
		relPath := queue[0]
		queue = queue[1:]
		if visited[relPath] {
			continue
		}
		visited[relPath] = true

		fullPath, ok, err := resolveConfinedExistingPath(absRoot, realRoot, relPath)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		data, err := os.ReadFile(fullPath)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("reading existing proto %q: %w", fullPath, err)
		}
		parsed, err := parseProto3File(relPath, string(data))
		if err != nil {
			return nil, err
		}
		for _, msg := range parsed.Messages {
			idx.messages[msg.FQN] = msg
		}
		for _, imp := range parsed.Imports {
			if !visited[imp] {
				queue = append(queue, imp)
			}
		}
	}

	idx.resolveSignatures()
	return idx, nil
}

func resolveConfinedExistingPath(absRoot, realRoot, relPath string) (string, bool, error) {
	if relPath == "" || strings.Contains(relPath, "\\") || strings.HasPrefix(relPath, "/") || filepath.IsAbs(relPath) {
		return "", false, nil
	}
	for seg := range strings.SplitSeq(relPath, "/") {
		if seg == ".." {
			return "", false, nil
		}
	}
	cleanRel := filepath.Clean(filepath.FromSlash(relPath))
	if cleanRel == "." || cleanRel == ".." || strings.HasPrefix(cleanRel, ".."+string(filepath.Separator)) || filepath.IsAbs(cleanRel) {
		return "", false, nil
	}
	fullPath := filepath.Join(absRoot, cleanRel)
	// Walk path components under absRoot to detect symlinks escaping realRoot.
	cur := absRoot
	for comp := range strings.SplitSeq(filepath.ToSlash(cleanRel), "/") {
		cur = filepath.Join(cur, comp)
		info, err := os.Lstat(cur)
		if errors.Is(err, fs.ErrNotExist) {
			return "", false, nil
		}
		if err != nil {
			return "", false, fmt.Errorf("inspecting existing proto path %q: %w", relPath, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			resolved, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", false, nil
			}
			rel, err := filepath.Rel(realRoot, resolved)
			if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
				return "", false, nil
			}
		}
	}
	resolved, err := filepath.EvalSymlinks(fullPath)
	if errors.Is(err, fs.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, nil
	}
	rel, err := filepath.Rel(realRoot, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", false, nil
	}
	info, err := os.Stat(resolved)
	if err != nil || info.IsDir() {
		return "", false, nil
	}
	return resolved, true, nil
}

func (idx *existingSchemaIndex) resolveSignatures() {
	for _, fqn := range slices.Sorted(maps.Keys(idx.messages)) {
		msg := idx.messages[fqn]
		for _, fname := range slices.Sorted(maps.Keys(msg.Fields)) {
			ef := msg.Fields[fname]
			qualType := idx.qualifyType(msg.FQN, ef.RawType)
			switch {
			case ef.IsMap:
				ef.Signature = fmt.Sprintf("map<%s, %s>", ef.MapKeyType, qualType)
			case ef.Repeated:
				ef.Signature = "repeated " + qualType
			case ef.Optional:
				ef.Signature = "optional " + qualType
			default:
				ef.Signature = qualType
			}
		}
	}
}

func (idx *existingSchemaIndex) qualifyType(enclosingFQN, rawType string) string {
	if protoScalars[rawType] {
		return rawType
	}
	if stripped, ok := strings.CutPrefix(rawType, "."); ok {
		return stripped
	}
	scope := enclosingFQN
	for scope != "" {
		candidate := scope + "." + rawType
		if _, ok := idx.messages[candidate]; ok {
			return candidate
		}
		if dot := strings.LastIndexByte(scope, '.'); dot >= 0 {
			scope = scope[:dot]
		} else {
			scope = ""
		}
	}
	if _, ok := idx.messages[rawType]; ok {
		return rawType
	}
	return rawType
}

// --- Token-based recursive-descent proto3 lexer and parser ---

type protoTokenKind int

const (
	tokEOF protoTokenKind = iota
	tokIdent
	tokInt
	tokString
	tokPunct
)

type protoToken struct {
	kind protoTokenKind
	text string
	line int
}

func lexProto3(fileName, src string) ([]protoToken, error) {
	var tokens []protoToken
	line := 1
	i := 0
	n := len(src)

	for i < n {
		ch := src[i]
		// Skip whitespace.
		if ch == ' ' || ch == '\t' || ch == '\r' {
			i++
			continue
		}
		if ch == '\n' {
			line++
			i++
			continue
		}
		// Comments.
		if ch == '/' && i+1 < n && src[i+1] == '/' {
			i += 2
			for i < n && src[i] != '\n' {
				i++
			}
			continue
		}
		if ch == '/' && i+1 < n && src[i+1] == '*' {
			startLine := line
			i += 2
			closed := false
			for i+1 < n {
				if src[i] == '\n' {
					line++
				}
				if src[i] == '*' && src[i+1] == '/' {
					i += 2
					closed = true
					break
				}
				i++
			}
			if !closed {
				return nil, fmt.Errorf("%s:%d: unterminated block comment", fileName, startLine)
			}
			continue
		}
		// String literals.
		if ch == '"' || ch == '\'' {
			quote := ch
			startLine := line
			i++
			var sb strings.Builder
			closed := false
			for i < n {
				c := src[i]
				if c == '\n' || c == '\r' || c == 0 {
					return nil, fmt.Errorf("%s:%d: unterminated string literal", fileName, startLine)
				}
				if c == '\\' {
					i++
					if i >= n || src[i] == '\n' || src[i] == '\r' || src[i] == 0 {
						return nil, fmt.Errorf("%s:%d: unterminated string escape", fileName, startLine)
					}
					switch src[i] {
					case 'n':
						sb.WriteByte('\n')
					case 'r':
						sb.WriteByte('\r')
					case 't':
						sb.WriteByte('\t')
					case '\\', '"', '\'':
						sb.WriteByte(src[i])
					default:
						sb.WriteByte(src[i])
					}
					i++
					continue
				}
				if c == quote {
					i++
					closed = true
					break
				}
				sb.WriteByte(c)
				i++
			}
			if !closed {
				return nil, fmt.Errorf("%s:%d: unterminated string literal", fileName, startLine)
			}
			tokens = append(tokens, protoToken{kind: tokString, text: sb.String(), line: startLine})
			continue
		}
		// Identifiers.
		if isUpperASCII(ch) || isLowerASCII(ch) || ch == '_' {
			start := i
			i++
			for i < n && (isUpperASCII(src[i]) || isLowerASCII(src[i]) || isDigitASCII(src[i]) || src[i] == '_') {
				i++
			}
			tokens = append(tokens, protoToken{kind: tokIdent, text: src[start:i], line: line})
			continue
		}
		// Integers.
		if isDigitASCII(ch) {
			start := i
			i++
			for i < n && isDigitASCII(src[i]) {
				i++
			}
			tokens = append(tokens, protoToken{kind: tokInt, text: src[start:i], line: line})
			continue
		}
		// Punctuation.
		switch ch {
		case '{', '}', '[', ']', '<', '>', '(', ')', ';', ',', '=', '.', '-', '+', ':':
			tokens = append(tokens, protoToken{kind: tokPunct, text: string(ch), line: line})
			i++
		default:
			return nil, fmt.Errorf("%s:%d: unexpected character %q", fileName, line, ch)
		}
	}
	tokens = append(tokens, protoToken{kind: tokEOF, line: line})
	return tokens, nil
}

type proto3Parser struct {
	fileName string
	tokens   []protoToken
	pos      int
}

func parseProto3File(fileName, src string) (*parsedProtoFile, error) {
	tokens, err := lexProto3(fileName, src)
	if err != nil {
		return nil, err
	}
	p := &proto3Parser{fileName: fileName, tokens: tokens}
	return p.parseFile()
}

func (p *proto3Parser) peek(offset int) protoToken {
	idx := p.pos + offset
	if idx >= len(p.tokens) {
		return p.tokens[len(p.tokens)-1]
	}
	return p.tokens[idx]
}

func (p *proto3Parser) next() protoToken {
	tok := p.peek(0)
	if p.pos < len(p.tokens)-1 {
		p.pos++
	}
	return tok
}

func (p *proto3Parser) expectPunct(punct string) error {
	tok := p.next()
	if tok.kind != tokPunct || tok.text != punct {
		return fmt.Errorf("%s:%d: expected %q, got %q", p.fileName, tok.line, punct, tok.text)
	}
	return nil
}

func (p *proto3Parser) expectIdent() (protoToken, error) {
	tok := p.next()
	if tok.kind != tokIdent {
		return tok, fmt.Errorf("%s:%d: expected identifier, got %q", p.fileName, tok.line, tok.text)
	}
	return tok, nil
}

func (p *proto3Parser) expectInt() (int, int, error) {
	tok := p.next()
	if tok.kind != tokInt {
		return 0, tok.line, fmt.Errorf("%s:%d: expected integer, got %q", p.fileName, tok.line, tok.text)
	}
	v, err := strconv.Atoi(tok.text)
	if err != nil {
		return 0, tok.line, fmt.Errorf("%s:%d: invalid integer %q: %w", p.fileName, tok.line, tok.text, err)
	}
	return v, tok.line, nil
}

func (p *proto3Parser) parseFile() (*parsedProtoFile, error) {
	out := &parsedProtoFile{}
	for p.peek(0).kind != tokEOF {
		tok := p.peek(0)
		if tok.kind == tokPunct && tok.text == ";" {
			p.next()
			continue
		}
		if tok.kind != tokIdent {
			return nil, fmt.Errorf("%s:%d: unexpected token %q at top level", p.fileName, tok.line, tok.text)
		}
		switch tok.text {
		case "syntax", "edition":
			p.next()
			if err := p.expectPunct("="); err != nil {
				return nil, err
			}
			strTok := p.next()
			if strTok.kind != tokString {
				return nil, fmt.Errorf("%s:%d: expected string literal after %s =", p.fileName, strTok.line, tok.text)
			}
			if err := p.expectPunct(";"); err != nil {
				return nil, err
			}
		case "package":
			p.next()
			pkg, err := p.parseQualifiedIdent(false)
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(";"); err != nil {
				return nil, err
			}
			out.Package = pkg
		case "import":
			p.next()
			if p.peek(0).kind == tokIdent && (p.peek(0).text == "public" || p.peek(0).text == "weak") {
				p.next()
			}
			strTok := p.next()
			if strTok.kind != tokString {
				return nil, fmt.Errorf("%s:%d: expected import path string, got %q", p.fileName, strTok.line, strTok.text)
			}
			if err := p.expectPunct(";"); err != nil {
				return nil, err
			}
			out.Imports = append(out.Imports, strTok.text)
		case "option":
			p.next()
			if err := p.skipUntilSemicolon(); err != nil {
				return nil, err
			}
		case "message":
			msgs, err := p.parseMessage(out.Package)
			if err != nil {
				return nil, err
			}
			out.Messages = append(out.Messages, msgs...)
		case "enum", "service":
			p.next()
			if _, err := p.expectIdent(); err != nil {
				return nil, err
			}
			if err := p.skipBraceBlock(); err != nil {
				return nil, err
			}
		case "extend":
			p.next()
			if _, err := p.parseQualifiedIdent(true); err != nil {
				return nil, err
			}
			if err := p.skipBraceBlock(); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("%s:%d: unexpected top-level declaration %q", p.fileName, tok.line, tok.text)
		}
	}
	return out, nil
}

func (p *proto3Parser) parseQualifiedIdent(allowLeadingDot bool) (string, error) {
	var b strings.Builder
	if allowLeadingDot && p.peek(0).kind == tokPunct && p.peek(0).text == "." {
		b.WriteByte('.')
		p.next()
	}
	first, err := p.expectIdent()
	if err != nil {
		return "", err
	}
	b.WriteString(first.text)
	for p.peek(0).kind == tokPunct && p.peek(0).text == "." {
		p.next()
		part, err := p.expectIdent()
		if err != nil {
			return "", err
		}
		b.WriteByte('.')
		b.WriteString(part.text)
	}
	return b.String(), nil
}

func (p *proto3Parser) parseMessage(parentScope string) ([]*existingMessage, error) {
	p.next() // consume "message"
	nameTok, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct("{"); err != nil {
		return nil, err
	}
	fqn := nameTok.text
	if parentScope != "" {
		fqn = parentScope + "." + nameTok.text
	}
	msg := &existingMessage{
		FQN:             fqn,
		Fields:          make(map[string]*existingField),
		ReservedNumbers: make(map[int]bool),
	}
	all := []*existingMessage{msg}

	for {
		tok := p.peek(0)
		if tok.kind == tokEOF {
			return nil, fmt.Errorf("%s:%d: unexpected EOF inside message %s", p.fileName, tok.line, fqn)
		}
		if tok.kind == tokPunct && tok.text == "}" {
			p.next()
			break
		}
		if tok.kind == tokPunct && tok.text == ";" {
			p.next()
			continue
		}
		if tok.kind == tokIdent {
			switch {
			case tok.text == "message" && p.peek(1).kind == tokIdent && p.peek(2).kind == tokPunct && p.peek(2).text == "{":
				nested, err := p.parseMessage(fqn)
				if err != nil {
					return nil, err
				}
				all = append(all, nested...)
				continue
			case (tok.text == "enum" || tok.text == "oneof") && p.peek(1).kind == tokIdent && p.peek(2).kind == tokPunct && p.peek(2).text == "{":
				p.next()
				p.next()
				if err := p.skipBraceBlock(); err != nil {
					return nil, err
				}
				continue
			case tok.text == "option" && (p.peek(1).text == "(" || (p.peek(1).kind == tokIdent && (p.peek(2).text == "." || p.peek(2).text == "="))):
				p.next()
				if err := p.skipUntilSemicolon(); err != nil {
					return nil, err
				}
				continue
			case tok.text == "reserved" && (p.peek(1).kind == tokInt || p.peek(1).kind == tokString):
				if err := p.parseReserved(msg); err != nil {
					return nil, err
				}
				continue
			case tok.text == "extensions" && p.peek(1).kind == tokInt:
				p.next()
				if err := p.skipUntilSemicolon(); err != nil {
					return nil, err
				}
				continue
			case tok.text == "extend" && p.looksLikeExtend():
				p.next()
				if _, err := p.parseQualifiedIdent(true); err != nil {
					return nil, err
				}
				if err := p.skipBraceBlock(); err != nil {
					return nil, err
				}
				continue
			case tok.text == "map" && p.peek(1).kind == tokPunct && p.peek(1).text == "<":
				ef, err := p.parseMapField()
				if err != nil {
					return nil, err
				}
				msg.Fields[ef.Name] = ef
				continue
			}
		}
		ef, err := p.parseRegularField()
		if err != nil {
			return nil, err
		}
		msg.Fields[ef.Name] = ef
	}
	if msg.ReservedMaxFrom > 0 {
		for n := range msg.ReservedNumbers {
			if n >= msg.ReservedMaxFrom {
				delete(msg.ReservedNumbers, n)
			}
		}
	}
	return all, nil
}

func (p *proto3Parser) looksLikeExtend() bool {
	// Look ahead past optional '.' and qualified identifier to see if '{' follows.
	i := 1
	if p.peek(i).kind == tokPunct && p.peek(i).text == "." {
		i++
	}
	if p.peek(i).kind != tokIdent {
		return false
	}
	i++
	for p.peek(i).kind == tokPunct && p.peek(i).text == "." {
		i++
		if p.peek(i).kind != tokIdent {
			return false
		}
		i++
	}
	return p.peek(i).kind == tokPunct && p.peek(i).text == "{"
}

func (p *proto3Parser) parseReserved(msg *existingMessage) error {
	p.next() // consume "reserved"
	for {
		tok := p.peek(0)
		switch tok.kind {
		case tokString:
			p.next()
		case tokInt:
			start, line, err := p.expectInt()
			if err != nil {
				return err
			}
			if start < minProtoFieldNumber || start > maxProtoFieldNumber {
				return fmt.Errorf("%s:%d: invalid reserved field number %d", p.fileName, line, start)
			}
			if p.peek(0).kind == tokIdent && p.peek(0).text == "to" {
				p.next()
				if p.peek(0).kind == tokIdent && p.peek(0).text == "max" {
					p.next()
					if msg.ReservedMaxFrom == 0 || start < msg.ReservedMaxFrom {
						msg.ReservedMaxFrom = start
					}
				} else {
					end, endLine, err := p.expectInt()
					if err != nil {
						return err
					}
					if end < minProtoFieldNumber || end > maxProtoFieldNumber {
						return fmt.Errorf("%s:%d: invalid reserved field number %d", p.fileName, endLine, end)
					}
					if end < start {
						return fmt.Errorf("%s:%d: invalid reserved range %d to %d", p.fileName, endLine, start, end)
					}
					if end-start > maxReservedRangeSpan {
						return fmt.Errorf("%s:%d: reserved range %d to %d exceeds limit", p.fileName, line, start, end)
					}
					for n := start; n <= end; n++ {
						msg.ReservedNumbers[n] = true
					}
				}
			} else {
				msg.ReservedNumbers[start] = true
			}
		default:
			return fmt.Errorf("%s:%d: expected reserved number or string, got %q", p.fileName, tok.line, tok.text)
		}
		sep := p.next()
		if sep.kind == tokPunct && sep.text == "," {
			continue
		}
		if sep.kind == tokPunct && sep.text == ";" {
			return nil
		}
		return fmt.Errorf("%s:%d: expected ',' or ';' in reserved statement, got %q", p.fileName, sep.line, sep.text)
	}
}

func (p *proto3Parser) parseMapField() (*existingField, error) {
	p.next() // consume "map"
	if err := p.expectPunct("<"); err != nil {
		return nil, err
	}
	keyTok, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct(","); err != nil {
		return nil, err
	}
	valType, err := p.parseQualifiedIdent(true)
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct(">"); err != nil {
		return nil, err
	}
	nameTok, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct("="); err != nil {
		return nil, err
	}
	num, numLine, err := p.expectInt()
	if err != nil {
		return nil, err
	}
	if num < minProtoFieldNumber || num > maxProtoFieldNumber || (num >= reservedRangeStart && num <= reservedRangeEnd) {
		return nil, fmt.Errorf("%s:%d: invalid field number %d", p.fileName, numLine, num)
	}
	if err := p.skipOptionalFieldOptions(); err != nil {
		return nil, err
	}
	if err := p.expectPunct(";"); err != nil {
		return nil, err
	}
	return &existingField{
		Name:       nameTok.text,
		Number:     num,
		IsMap:      true,
		MapKeyType: keyTok.text,
		RawType:    valType,
	}, nil
}

func (p *proto3Parser) parseRegularField() (*existingField, error) {
	var isOptional, isRepeated bool
	tok := p.peek(0)
	if tok.kind == tokIdent && (p.peek(1).kind != tokIdent || p.peek(2).kind != tokPunct || p.peek(2).text != "=") {
		switch tok.text {
		case "optional":
			isOptional = true
			p.next()
		case "repeated":
			isRepeated = true
			p.next()
		case "required":
			p.next()
		}
	}
	rawType, err := p.parseQualifiedIdent(true)
	if err != nil {
		return nil, err
	}
	nameTok, err := p.expectIdent()
	if err != nil {
		return nil, err
	}
	if err := p.expectPunct("="); err != nil {
		return nil, err
	}
	num, numLine, err := p.expectInt()
	if err != nil {
		return nil, err
	}
	if num < minProtoFieldNumber || num > maxProtoFieldNumber || (num >= reservedRangeStart && num <= reservedRangeEnd) {
		return nil, fmt.Errorf("%s:%d: invalid field number %d", p.fileName, numLine, num)
	}
	if err := p.skipOptionalFieldOptions(); err != nil {
		return nil, err
	}
	if err := p.expectPunct(";"); err != nil {
		return nil, err
	}
	return &existingField{
		Name:     nameTok.text,
		Number:   num,
		Optional: isOptional,
		Repeated: isRepeated,
		RawType:  rawType,
	}, nil
}

func (p *proto3Parser) skipOptionalFieldOptions() error {
	if p.peek(0).kind != tokPunct || p.peek(0).text != "[" {
		return nil
	}
	return p.skipBalanced("[", "]")
}

func (p *proto3Parser) skipBraceBlock() error {
	return p.skipBalanced("{", "}")
}

func (p *proto3Parser) skipBalanced(openDelim, closeDelim string) error {
	startLine := p.peek(0).line
	if err := p.expectPunct(openDelim); err != nil {
		return err
	}
	stack := []string{closeDelim}
	for len(stack) > 0 {
		tok := p.next()
		if tok.kind == tokEOF {
			return fmt.Errorf("%s:%d: unexpected EOF waiting for %q", p.fileName, startLine, stack[len(stack)-1])
		}
		if tok.kind != tokPunct {
			continue
		}
		switch tok.text {
		case "{":
			stack = append(stack, "}")
		case "[":
			stack = append(stack, "]")
		case "(":
			stack = append(stack, ")")
		case "}", "]", ")":
			expected := stack[len(stack)-1]
			if tok.text != expected {
				return fmt.Errorf("%s:%d: expected %q, got %q", p.fileName, tok.line, expected, tok.text)
			}
			stack = stack[:len(stack)-1]
		}
	}
	return nil
}

func (p *proto3Parser) skipUntilSemicolon() error {
	startLine := p.peek(0).line
	var stack []string
	for {
		tok := p.next()
		if tok.kind == tokEOF {
			return fmt.Errorf("%s:%d: unexpected EOF waiting for ';'", p.fileName, startLine)
		}
		if tok.kind != tokPunct {
			continue
		}
		if len(stack) == 0 && tok.text == ";" {
			return nil
		}
		switch tok.text {
		case "{":
			stack = append(stack, "}")
		case "[":
			stack = append(stack, "]")
		case "(":
			stack = append(stack, ")")
		case "}", "]", ")":
			if len(stack) == 0 || stack[len(stack)-1] != tok.text {
				return fmt.Errorf("%s:%d: unmatched %q", p.fileName, tok.line, tok.text)
			}
			stack = stack[:len(stack)-1]
		}
	}
}
