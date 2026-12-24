package contract

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// Where the parts of the contract are, below contract/courier and below the
// spec repository.
const (
	OpenAPIFile   = "openapi/courier-api.yaml"
	EventSchemas  = "schemas/webhooks/v2"
	EventFixtures = "fixtures/webhooks/v2"
)

// Spec is the copy of the contract in one folder.
type Spec struct {
	Dir  string
	Doc  *Object
	docs map[string]any
}

// Operation is one call of the API.
type Operation struct {
	// Name is the operationId.
	Name string
	// Method is upper case, Path is the full path with {name} for ids.
	Method, Path string
	Node         *Object
}

// Event is one webhook event type.
type Event struct {
	Type, Summary, Description string
}

// ErrorCode is one row of the contract's table of error codes.
type ErrorCode struct {
	Code    string
	Status  int
	Meaning string
	Todo    string
}

// Load reads the OpenAPI file in dir.
func Load(dir string) (*Spec, error) {
	s := &Spec{Dir: dir, docs: map[string]any{}}
	doc, err := s.File(filepath.Join(dir, OpenAPIFile))
	if err != nil {
		return nil, err
	}
	var ok bool
	if s.Doc, ok = doc.(*Object); !ok {
		return nil, fmt.Errorf("%s is not a mapping", OpenAPIFile)
	}
	return s, nil
}

// File reads and keeps one YAML or JSON file.
func (s *Spec) File(path string) (any, error) {
	if doc, ok := s.docs[path]; ok {
		return doc, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc any
	if strings.HasSuffix(path, ".yaml") {
		doc, err = ParseYAML(string(raw))
	} else {
		doc, err = ParseJSON(raw)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	s.docs[path] = doc
	return doc, nil
}

// EventSchema is the schema of one event type.
func (s *Spec) EventSchema(eventType string) (*Object, error) {
	doc, err := s.File(filepath.Join(s.Dir, EventSchemas, eventType+".v1.json"))
	if err != nil {
		return nil, err
	}
	o, ok := doc.(*Object)
	if !ok {
		return nil, fmt.Errorf("%s: not an object", eventType)
	}
	return o, nil
}

func pointer(doc any, ptr string) (any, error) {
	at := doc
	for _, raw := range strings.Split(strings.TrimPrefix(ptr, "/"), "/") {
		if ptr == "" {
			break
		}
		key := strings.ReplaceAll(strings.ReplaceAll(raw, "~1", "/"), "~0", "~")
		o, ok := at.(*Object)
		if !ok || !o.Has(key) {
			return nil, fmt.Errorf("nothing at %s", ptr)
		}
		at = o.Get(key)
	}
	return at, nil
}

// Deref follows a local $ref of the OpenAPI file; other nodes come back as they are.
func (s *Spec) Deref(node *Object) (*Object, error) {
	ref := node.Str("$ref")
	if ref == "" {
		return node, nil
	}
	target, err := pointer(s.Doc, strings.TrimPrefix(ref, "#"))
	if err != nil {
		return nil, fmt.Errorf("$ref %s: %w", ref, err)
	}
	o, ok := target.(*Object)
	if !ok {
		return nil, fmt.Errorf("$ref %s is not an object", ref)
	}
	return o, nil
}

// Operations are the calls of the API, in the contract's order.
func (s *Spec) Operations() []Operation {
	var out []Operation
	paths := s.Doc.Obj("paths")
	for _, path := range paths.Keys {
		methods := paths.Obj(path)
		for _, method := range methods.Keys {
			node := methods.Obj(method)
			out = append(out, Operation{
				Name:   node.Str("operationId"),
				Method: strings.ToUpper(method),
				Path:   path,
				Node:   node,
			})
		}
	}
	return out
}

// Events are the webhook event types, in the contract's order.
func (s *Spec) Events() []Event {
	var out []Event
	hooks := s.Doc.Obj("webhooks")
	for _, t := range hooks.Keys {
		post := hooks.Obj(t, "post")
		out = append(out, Event{Type: t, Summary: post.Str("summary"), Description: post.Str("description")})
	}
	return out
}

var errorRow = regexp.MustCompile("(?m)^\\| `(\\w+)` \\| (\\d+) \\| (.+?) \\| (.+?) \\|$")

// ErrorCodes are the codes of CourierErrorCode with their row of its table.
func (s *Spec) ErrorCodes() ([]ErrorCode, error) {
	schema := s.Doc.Obj("components", "schemas", "CourierErrorCode")
	rows := map[string]ErrorCode{}
	for _, m := range errorRow.FindAllStringSubmatch(schema.Str("description"), -1) {
		status, err := strconv.Atoi(m[2])
		if err != nil {
			return nil, err
		}
		rows[m[1]] = ErrorCode{Code: m[1], Status: status, Meaning: m[3], Todo: m[4]}
	}
	var out []ErrorCode
	for _, code := range schema.Strings("enum") {
		row, ok := rows[code]
		if !ok {
			return nil, fmt.Errorf("%s is not in the table of error codes", code)
		}
		out = append(out, row)
	}
	return out, nil
}

// Parameters are the operation's parameters with their $refs followed.
func (s *Spec) Parameters(op Operation) ([]*Object, error) {
	var out []*Object
	for _, p := range op.Node.List("parameters") {
		node, ok := p.(*Object)
		if !ok {
			return nil, fmt.Errorf("%s: bad parameter", op.Name)
		}
		resolved, err := s.Deref(node)
		if err != nil {
			return nil, err
		}
		out = append(out, resolved)
	}
	return out, nil
}

// Body is the request body's content type and media object, or "" and nil.
func (op Operation) Body() (string, *Object) {
	content := op.Node.Obj("requestBody", "content")
	if content == nil || len(content.Keys) == 0 {
		return "", nil
	}
	return content.Keys[0], content.Obj(content.Keys[0])
}

// Answer is the success answer: its status, the schema of its data and the
// whole example.
func (op Operation) Answer() (status int, data, example *Object, err error) {
	responses := op.Node.Obj("responses")
	for _, code := range responses.Obj().Keys {
		if !strings.HasPrefix(code, "2") {
			continue
		}
		status, err = strconv.Atoi(code)
		media := responses.Obj(code, "content", "application/json")
		for _, part := range media.Obj("schema").List("allOf") {
			if o, ok := part.(*Object); ok && o.Obj("properties", "data") != nil {
				return status, o.Obj("properties", "data"), media.Obj("example"), err
			}
		}
	}
	return 0, nil, nil, fmt.Errorf("%s has no success answer with data", op.Name)
}

// Plain turns the ordered form into what encoding/json gives.
func Plain(v any) any {
	raw, err := json.Marshal(v)
	if err != nil {
		panic(err) // only values ParseYAML and ParseJSON make
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}
