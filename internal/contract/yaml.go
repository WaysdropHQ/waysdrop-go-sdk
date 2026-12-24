package contract

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// ParseYAML reads the YAML subset the spec repository's OpenAPI files use:
// block mappings and sequences, plain and quoted scalars, block scalars
// (| and >), flow sequences and mappings, comments and multi-line plain
// scalars. It is a port of that repository's own reader. Anything outside the
// subset (anchors, aliases, tags, several documents, tabs in indentation) is
// an error, never a silent misread. Numbers are json.Number. O(len(text)).
func ParseYAML(text string) (any, error) {
	raw := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	p := &yamlParser{lines: make([]yamlLine, len(raw))}
	for i, src := range raw {
		if i == 0 && strings.TrimRightFunc(src, unicode.IsSpace) == "---" {
			src = ""
		}
		if docMarker.MatchString(src) {
			return nil, fmt.Errorf("line %d: several documents are not supported", i+1)
		}
		p.lines[i] = yamlLine{src: src, text: stripComment(src), n: i}
	}
	var doc any
	err := p.run(func() {
		doc = p.node(0)
		p.skipBlank()
		if p.pos < len(p.lines) {
			p.fail(p.lines[p.pos].n, "unexpected content")
		}
	})
	return doc, err
}

type yamlLine struct {
	src, text string
	n         int
}

type yamlParser struct {
	lines []yamlLine
	pos   int
}

type yamlError struct{ err error }

var (
	docMarker  = regexp.MustCompile(`^(---|\.\.\.)(\s|$)`)
	yamlInt    = regexp.MustCompile(`^[-+]?(0|[1-9][0-9]*)$`)
	yamlFloat  = regexp.MustCompile(`^[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?$`)
	colonSpace = regexp.MustCompile(`:(\s|$)`)
	blockHead  = regexp.MustCompile(`^([|>])([+-]?)$`)
)

func (p *yamlParser) fail(line int, format string, args ...any) {
	panic(yamlError{fmt.Errorf("line %d: %s", line+1, fmt.Sprintf(format, args...))})
}

func (p *yamlParser) run(parse func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(yamlError)
			if !ok {
				panic(r)
			}
			err = e.err
		}
	}()
	parse()
	return nil
}

// commentStart is the index of a comment "#" outside quotes, or -1.
func commentStart(s string) int {
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if quote == '"' && c == '\\' {
				i++
			} else if c == quote {
				if quote == '\'' && i+1 < len(s) && s[i+1] == '\'' {
					i++
				} else {
					quote = 0
				}
			}
		case c == '"' || c == '\'':
			// A quote opens a quoted scalar only at the start of a token.
			if i == 0 || strings.IndexByte(" \t:[{,-", s[i-1]) >= 0 {
				quote = c
			}
		case c == '#' && (i == 0 || s[i-1] == ' ' || s[i-1] == '\t'):
			return i
		}
	}
	return -1
}

func stripComment(s string) string {
	if i := commentStart(s); i >= 0 {
		s = s[:i]
	}
	return strings.TrimRightFunc(s, unicode.IsSpace)
}

func (p *yamlParser) indentOf(s string, line int) int {
	n := 0
	for n < len(s) && s[n] == ' ' {
		n++
	}
	if n < len(s) && s[n] == '\t' {
		p.fail(line, "tab in indentation")
	}
	return n
}

func (p *yamlParser) skipBlank() {
	for p.pos < len(p.lines) && strings.TrimSpace(p.lines[p.pos].text) == "" {
		p.pos++
	}
}

func (p *yamlParser) plainScalar(raw string, line int) any {
	s := strings.TrimSpace(raw)
	switch s {
	case "", "~", "null", "Null", "NULL":
		return nil
	case "true", "True", "TRUE":
		return true
	case "false", "False", "FALSE":
		return false
	}
	if yamlInt.MatchString(s) || yamlFloat.MatchString(s) {
		return json.Number(strings.TrimPrefix(s, "+"))
	}
	if strings.IndexByte("&*!%@`|>", s[0]) >= 0 {
		p.fail(line, "unsupported YAML construct: %.20s", s)
	}
	if colonSpace.MatchString(s) {
		p.fail(line, `unquoted ": " in %.40s`, s)
	}
	return s
}

// quoted reads the quoted scalar at s[i]; it returns the value and the index after it.
func (p *yamlParser) quoted(s string, i, line int) (string, int) {
	q := s[i]
	j := i + 1
	for ; j < len(s); j++ {
		if q == '"' && s[j] == '\\' {
			j++
		} else if s[j] == q {
			if q == '\'' && j+1 < len(s) && s[j+1] == '\'' {
				j++
			} else {
				break
			}
		}
	}
	if j >= len(s) {
		p.fail(line, "unterminated quoted scalar")
	}
	body := s[i+1 : j]
	if q == '\'' {
		return strings.ReplaceAll(body, "''", "'"), j + 1
	}
	var out string
	if err := json.Unmarshal([]byte(`"`+strings.ReplaceAll(body, `\/`, "/")+`"`), &out); err != nil {
		p.fail(line, "unsupported escape in double-quoted scalar %.30s", body)
	}
	return out, j + 1
}

func skipSpaces(s string, i int) int {
	for i < len(s) && s[i] == ' ' {
		i++
	}
	return i
}

func at(s string, i int) byte {
	if i < len(s) {
		return s[i]
	}
	return 0
}

// flowValue reads one flow value at s[i]; it returns the value and the index after it.
func (p *yamlParser) flowValue(s string, i, line int) (any, int) {
	i = skipSpaces(s, i)
	switch at(s, i) {
	case '[':
		out := []any{}
		for i++; ; {
			i = skipSpaces(s, i)
			if at(s, i) == ']' {
				return out, i + 1
			}
			if i >= len(s) {
				p.fail(line, "bad flow sequence")
			}
			v, j := p.flowValue(s, i, line)
			out = append(out, v)
			i = skipSpaces(s, j)
			if at(s, i) == ',' {
				i++
			} else if at(s, i) != ']' {
				p.fail(line, "bad flow sequence")
			}
		}
	case '{':
		out := newObject()
		for i++; ; {
			i = skipSpaces(s, i)
			if at(s, i) == '}' {
				return out, i + 1
			}
			key, j := p.flowKey(s, i, line)
			i = skipSpaces(s, j)
			if at(s, i) != ':' {
				p.fail(line, "bad flow mapping")
			}
			v, j2 := p.flowValue(s, i+1, line)
			p.set(out, key, v, line)
			i = skipSpaces(s, j2)
			if at(s, i) == ',' {
				i++
			} else if at(s, i) != '}' {
				p.fail(line, "bad flow mapping")
			}
		}
	case '"', '\'':
		return p.quoted(s, i, line)
	}
	j := i
	for j < len(s) && strings.IndexByte(",]}", s[j]) < 0 {
		j++
	}
	return p.plainScalar(s[i:j], line), j
}

func (p *yamlParser) flowKey(s string, i, line int) (string, int) {
	if c := at(s, i); c == '"' || c == '\'' {
		return p.quoted(s, i, line)
	}
	j := i
	for j < len(s) && strings.IndexByte(":,}", s[j]) < 0 {
		j++
	}
	return strings.TrimSpace(s[i:j]), j
}

func (p *yamlParser) set(o *Object, key string, value any, line int) {
	if err := o.set(key, value); err != nil {
		p.fail(line, "%v", err)
	}
}

// splitKey splits "key: rest" at the first mapping colon; ok is false when t is not a mapping line.
func (p *yamlParser) splitKey(t string) (key, rest string, ok bool) {
	i := 0
	if t != "" && (t[0] == '"' || t[0] == '\'') {
		k, j := p.quoted(t, 0, p.pos)
		if at(t, j) != ':' {
			return "", "", false
		}
		key, i = k, j
	} else {
		for ; i < len(t); i++ {
			if t[i] == ':' && (i+1 == len(t) || t[i+1] == ' ') {
				break
			}
			if i == 0 && (t[i] == '[' || t[i] == '{') {
				return "", "", false
			}
		}
		if i == len(t) {
			return "", "", false
		}
		key = strings.TrimSpace(t[:i])
		if key == "" || strings.HasPrefix(key, "? ") {
			return "", "", false
		}
	}
	return key, strings.TrimSpace(t[i+1:]), true
}

func isItem(body string) bool { return body == "-" || strings.HasPrefix(body, "- ") }

func (p *yamlParser) blockScalar(header string, parentIndent, line int) string {
	m := blockHead.FindStringSubmatch(header)
	if m == nil {
		p.fail(line, "unsupported block scalar header %s", header)
	}
	style, chomp := m[1], m[2]
	var body []string
	ind := -1
	for p.pos < len(p.lines) {
		src := p.lines[p.pos].src
		if strings.TrimSpace(src) == "" {
			body = append(body, "")
			p.pos++
			continue
		}
		n := p.indentOf(src, p.lines[p.pos].n)
		if n <= parentIndent {
			break
		}
		if ind == -1 {
			ind = n
		}
		if n < ind {
			break
		}
		body = append(body, src[ind:])
		p.pos++
	}
	trailing := 0
	for len(body) > 0 && body[len(body)-1] == "" {
		body = body[:len(body)-1]
		trailing++
	}
	if len(body) == 0 {
		return ""
	}
	var out string
	if style == "|" {
		out = strings.Join(body, "\n")
	} else {
		var b strings.Builder
		for k, l := range body {
			switch {
			case k == 0:
			case l == "":
				b.WriteString("\n")
			case body[k-1] == "":
			case startsWithSpace(l) || startsWithSpace(body[k-1]):
				b.WriteString("\n")
			default:
				b.WriteString(" ")
			}
			b.WriteString(l)
		}
		out = b.String()
	}
	switch chomp {
	case "-":
		return out
	case "+":
		return out + strings.Repeat("\n", trailing+1)
	}
	return out + "\n"
}

func startsWithSpace(s string) bool { return s != "" && (s[0] == ' ' || s[0] == '\t') }

// inlineValue is the value after "key:" or "- "; it may use up continuation lines.
func (p *yamlParser) inlineValue(rest string, ownIndent, line int) any {
	switch rest[0] {
	case '|', '>':
		return p.blockScalar(rest, ownIndent, line)
	case '[', '{', '"', '\'':
		acc := rest
		for {
			var v any
			err := p.run(func() {
				value, j := p.flowValue(acc, 0, line)
				if trail := strings.TrimSpace(acc[j:]); trail != "" {
					p.fail(line, "text after the value: %.40s", trail)
				}
				v = value
			})
			if err == nil {
				return v
			}
			// Flow collections and quoted scalars may go on over the next lines.
			if p.pos >= len(p.lines) || p.indentOf(p.lines[p.pos].src, p.lines[p.pos].n) <= ownIndent {
				panic(yamlError{err})
			}
			if !strings.HasSuffix(acc, "[") && !strings.HasSuffix(acc, "{") {
				acc += " "
			}
			acc += strings.TrimSpace(p.lines[p.pos].text)
			p.pos++
		}
	}
	s := rest
	for p.pos < len(p.lines) {
		t := p.lines[p.pos].text
		if strings.TrimSpace(t) == "" || p.indentOf(t, p.lines[p.pos].n) <= ownIndent {
			break
		}
		s += " " + strings.TrimSpace(t)
		p.pos++
	}
	return p.plainScalar(s, line)
}

func (p *yamlParser) node(indent int) any {
	p.skipBlank()
	if p.pos >= len(p.lines) {
		return nil
	}
	t, line := p.lines[p.pos].text, p.lines[p.pos].n
	n := p.indentOf(t, line)
	if n < indent {
		return nil
	}
	body := t[n:]
	if isItem(body) {
		return p.sequence(n)
	}
	if _, _, ok := p.splitKey(body); ok {
		return p.mapping(n)
	}
	p.pos++
	return p.inlineValue(body, n-1, line)
}

func (p *yamlParser) mapping(indent int) *Object {
	out := newObject()
	for {
		p.skipBlank()
		if p.pos >= len(p.lines) {
			return out
		}
		t, line := p.lines[p.pos].text, p.lines[p.pos].n
		n := p.indentOf(t, line)
		if n < indent {
			return out
		}
		if n > indent {
			p.fail(line, "bad indentation")
		}
		body := t[n:]
		if isItem(body) {
			return out
		}
		key, rest, ok := p.splitKey(body)
		if !ok {
			p.fail(line, `expected "key: value", got: %.40s`, body)
		}
		p.pos++
		var v any
		if rest != "" {
			v = p.inlineValue(rest, indent, line)
		} else {
			p.skipBlank()
			if p.pos < len(p.lines) {
				nt := p.lines[p.pos].text
				nn := p.indentOf(nt, p.lines[p.pos].n)
				if nn > indent || (nn == indent && isItem(nt[nn:])) {
					v = p.node(nn)
				}
			}
		}
		p.set(out, key, v, line)
	}
}

func (p *yamlParser) sequence(indent int) []any {
	out := []any{}
	for {
		p.skipBlank()
		if p.pos >= len(p.lines) {
			return out
		}
		t, line := p.lines[p.pos].text, p.lines[p.pos].n
		n := p.indentOf(t, line)
		if n != indent {
			if n > indent {
				p.fail(line, "bad indentation in sequence")
			}
			return out
		}
		body := t[n:]
		if !isItem(body) {
			return out
		}
		rest := strings.TrimLeft(body[1:], " ")
		if rest == "" {
			p.pos++
			out = append(out, p.node(indent+1))
			continue
		}
		restIndent := n + len(body) - len(rest)
		if _, _, ok := p.splitKey(rest); ok || isItem(rest) {
			// "- key: v" or "- - x": read the line again as a block at the item's column.
			p.lines[p.pos].text = strings.Repeat(" ", restIndent) + rest
			out = append(out, p.node(restIndent))
			continue
		}
		p.pos++
		out = append(out, p.inlineValue(rest, indent, line))
	}
}
