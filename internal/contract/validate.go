package contract

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// The JSON Schema keywords the contract uses. Any other keyword is an error,
// so that a rule can never pass because the checker did not know it.
var (
	annotations = map[string]bool{
		"title": true, "description": true, "examples": true, "example": true, "default": true,
		"deprecated": true, "readOnly": true, "writeOnly": true, "$comment": true, "$schema": true,
		"$id": true, "$defs": true, "discriminator": true, "contentMediaType": true,
	}
	assertions = map[string]bool{
		"type": true, "enum": true, "const": true, "required": true, "properties": true,
		"additionalProperties": true, "items": true, "minItems": true, "maxItems": true,
		"uniqueItems": true, "minLength": true, "maxLength": true, "pattern": true,
		"minimum": true, "maximum": true, "minProperties": true, "allOf": true, "anyOf": true,
		"oneOf": true, "$ref": true, "format": true,
	}
	formats = map[string]*regexp.Regexp{
		"date":  regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`),
		"uuid":  regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`),
		"email": regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`),
		"uri":   regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:\S*$`),
	}
)

// Validate checks a value (as encoding/json decodes it) against a schema that
// stands in file, and returns what is wrong. O(value × schema).
func (s *Spec) Validate(value any, schema *Object, file string) []string {
	var problems []string
	s.check(value, schema, filepath.Clean(file), "$", &problems)
	return problems
}

func kindOf(v any) string {
	switch n := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case string:
		return "string"
	case float64:
		if n == math.Trunc(n) {
			return "integer"
		}
		return "number"
	case []any:
		return "array"
	}
	return "object"
}

func number(v any) (float64, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return 0, false
	}
	f, err := n.Float64()
	return f, err == nil
}

func (s *Spec) check(v any, schema *Object, file, at string, problems *[]string) {
	bad := func(format string, args ...any) {
		*problems = append(*problems, at+": "+fmt.Sprintf(format, args...))
	}
	for _, key := range schema.Keys {
		if !assertions[key] && !annotations[key] && !strings.HasPrefix(key, "x-") {
			bad("unsupported keyword %q", key)
		}
	}
	if ref := schema.Str("$ref"); ref != "" {
		target, pointerText, _ := strings.Cut(ref, "#")
		next := file
		if target != "" {
			next = filepath.Join(filepath.Dir(file), target)
		}
		doc, err := s.File(next)
		if err != nil {
			bad("%v", err)
			return
		}
		node, err := pointer(doc, pointerText)
		o, ok := node.(*Object)
		if err != nil || !ok {
			bad("$ref %s does not resolve", ref)
			return
		}
		s.check(v, o, next, at, problems)
	}
	kind := kindOf(v)
	if want := schema.Get("type"); want != nil {
		types := []string{schema.Str("type")}
		if list, ok := want.([]any); ok {
			types = nil
			for _, t := range list {
				types = append(types, fmt.Sprint(t))
			}
		}
		matched := false
		for _, t := range types {
			matched = matched || t == kind || (t == "number" && kind == "integer")
		}
		if !matched {
			bad("is %s, not %s", kind, strings.Join(types, " or "))
			return
		}
	}
	if schema.Has("const") && !reflect.DeepEqual(v, Plain(schema.Get("const"))) {
		bad("is not %v", schema.Get("const"))
	}
	if schema.Has("enum") {
		found := false
		for _, e := range schema.List("enum") {
			found = found || reflect.DeepEqual(v, Plain(e))
		}
		if !found {
			bad("%v is not in the enum", v)
		}
	}
	switch value := v.(type) {
	case string:
		if n, ok := number(schema.Get("minLength")); ok && float64(utf8.RuneCountInString(value)) < n {
			bad("too short")
		}
		if n, ok := number(schema.Get("maxLength")); ok && float64(utf8.RuneCountInString(value)) > n {
			bad("too long")
		}
		if p := schema.Str("pattern"); p != "" && !regexp.MustCompile(p).MatchString(value) {
			bad("does not match %s", p)
		}
		switch format := schema.Str("format"); {
		case format == "":
		case format == "date-time":
			if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
				bad("is not a date-time")
			}
		case formats[format] == nil:
			bad("unsupported format %q", format)
		case !formats[format].MatchString(value):
			bad("is not a %s", format)
		}
	case float64:
		if n, ok := number(schema.Get("minimum")); ok && value < n {
			bad("below the minimum")
		}
		if n, ok := number(schema.Get("maximum")); ok && value > n {
			bad("above the maximum")
		}
	case []any:
		if n, ok := number(schema.Get("minItems")); ok && float64(len(value)) < n {
			bad("too few items")
		}
		if n, ok := number(schema.Get("maxItems")); ok && float64(len(value)) > n {
			bad("too many items")
		}
		if schema.Get("uniqueItems") == true {
			for i := range value {
				for j := range i {
					if reflect.DeepEqual(value[i], value[j]) {
						bad("items are not unique")
					}
				}
			}
		}
		if items := schema.Obj("items"); items != nil {
			for i, item := range value {
				s.check(item, items, file, fmt.Sprintf("%s[%d]", at, i), problems)
			}
		}
	case map[string]any:
		if n, ok := number(schema.Get("minProperties")); ok && float64(len(value)) < n {
			bad("too few properties")
		}
		for _, name := range schema.Strings("required") {
			if _, ok := value[name]; !ok {
				bad("missing %q", name)
			}
		}
		properties := schema.Obj("properties")
		for name, inner := range value {
			switch {
			case properties.Has(name):
				s.check(inner, properties.Obj(name), file, at+"."+name, problems)
			case schema.Get("additionalProperties") == false:
				bad("unexpected property %q", name)
			case schema.Obj("additionalProperties") != nil:
				s.check(inner, schema.Obj("additionalProperties"), file, at+"."+name, problems)
			}
		}
	}
	for _, sub := range schema.List("allOf") {
		s.check(v, sub.(*Object), file, at, problems)
	}
	passes := func(sub any) bool {
		var inner []string
		s.check(v, sub.(*Object), file, at, &inner)
		return len(inner) == 0
	}
	if choices := schema.List("anyOf"); choices != nil {
		matched := false
		for _, sub := range choices {
			matched = matched || passes(sub)
		}
		if !matched {
			bad("matches none of anyOf")
		}
	}
	if choices := schema.List("oneOf"); choices != nil {
		n := 0
		for _, sub := range choices {
			if passes(sub) {
				n++
			}
		}
		if n != 1 {
			bad("matches %d of oneOf", n)
		}
	}
}
