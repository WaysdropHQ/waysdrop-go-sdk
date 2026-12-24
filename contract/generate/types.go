package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/internal/contract"
)

// renamed gives an inline schema, found at "Type.field", a better name than
// TypeField, or one it shares with a schema of the same shape.
var renamed = map[string]string{
	"Goods.handling":               "Handling",
	"InvitedRider.role":            "RiderRole",
	"JobRequestClosed.closeReason": "CloseReason",
	"ListRidersQuery.status":       "RiderStatus",
	"PracticeHelp.standHere":       "LatLon",
	"PracticeHelp.standTooFar":     "LatLon",
	"JobChanged.changes":           "JobChange",
	"JobChanged.stops":             "JobEventStop",
	"JobCompleted.stops":           "JobEventStop",
	"JobEventStop.kind":            "StopKind",
	"JobEventStop.status":          "StopStatus",
	"JobAssigned.status":           "JobStatus",
	"JobChanged.status":            "JobStatus",
	"JobCompleted.status":          "JobStatus",
	"JobRequested.status":          "JobStatus",
	"JobCancelled.status":          "JobStatus",
	"JobRequested.offers":          "JobEventOffer",
	"JobUnassigned.reason":         "UnassignReason",
	"RiderLocationsResult.results": "RiderLocationResult",
	"RiderLocationResult.reason":   "LocationRefusal",
	"RiderUpdated.status":          "RiderStatus",
	"UploadProofRequest.kind":      "ProofKind",
	"Proof.kind":                   "ProofKind",
	"Vehicle.type":                 "VehicleType",
	"VehicleUpdated.status":        "VehicleStatus",
	"VehicleUpdated.approval":      "VehicleApproval",
	"VehiclePaper.paper":           "PaperKind",
}

// Schemas the SDK does not show: it opens the envelopes itself, the error
// codes are written apart, and pages are the generic Page.
var envelopes = []string{"ApiSuccessResponse", "ApiErrorResponse", "CourierErrorCode"}

type generator struct {
	spec *contract.Spec
	// asked are the component schemas a request body reaches.
	asked map[string]bool
	// shapes holds what each written type was made of, to catch two meanings of one name.
	shapes map[string]string
	types  strings.Builder
	// eventTypes are the types the webhook events need.
	eventTypes strings.Builder
}

func newGenerator(spec *contract.Spec) (*generator, error) {
	g := &generator{spec: spec, asked: map[string]bool{}, shapes: map[string]string{}}
	var visit func(v any) error
	visit = func(v any) error {
		switch node := v.(type) {
		case []any:
			for _, item := range node {
				if err := visit(item); err != nil {
					return err
				}
			}
		case *contract.Object:
			if ref := node.Str("$ref"); ref != "" {
				name, err := componentName(ref)
				if err != nil {
					return err
				}
				if g.asked[name] {
					return nil
				}
				g.asked[name] = true
				return visit(g.component(name))
			}
			for _, key := range node.Keys {
				if err := visit(node.Get(key)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	for _, op := range spec.Operations() {
		_, media := op.Body()
		if media != nil {
			if err := visit(media.Obj("schema")); err != nil {
				return nil, err
			}
		}
	}
	return g, nil
}

func (g *generator) component(name string) *contract.Object {
	return g.spec.Doc.Obj("components", "schemas", name)
}

func componentName(ref string) (string, error) {
	if strings.HasSuffix(ref, "/envelope.json") {
		return "CourierEvent", nil
	}
	name, ok := strings.CutPrefix(ref, "#/components/schemas/")
	if !ok || strings.Contains(name, "/") {
		return "", fmt.Errorf("unknown $ref %s", ref)
	}
	return name, nil
}

// shape is a schema without its words, to compare two of them.
func shape(schema any) string {
	var strip func(v any) any
	strip = func(v any) any {
		switch node := v.(type) {
		case map[string]any:
			delete(node, "description")
			delete(node, "example")
			for k, inner := range node {
				node[k] = strip(inner)
			}
		case []any:
			for i, inner := range node {
				node[i] = strip(inner)
			}
		}
		return v
	}
	out, _ := json.Marshal(strip(contract.Plain(schema)))
	return string(out)
}

// claim reports whether the type still has to be written. The same name for a
// different shape is an error. Enums compare their values only.
func (g *generator) claim(name, signature string) (bool, error) {
	old, ok := g.shapes[name]
	if !ok {
		g.shapes[name] = signature
		return true, nil
	}
	if old != signature {
		return false, fmt.Errorf("%s has two shapes:\n%s\n%s", name, old, signature)
	}
	return false, nil
}

// split takes "or null" off a schema.
func split(schema *contract.Object) (inner *contract.Object, nullable bool) {
	if types, ok := schema.Get("type").([]any); ok {
		copy := &contract.Object{Keys: schema.Keys, Values: map[string]any{}}
		for k, v := range schema.Values {
			copy.Values[k] = v
		}
		for _, t := range types {
			if t == "null" {
				nullable = true
			} else {
				copy.Values["type"] = t
			}
		}
		return copy, nullable
	}
	choices := schema.List("anyOf")
	if len(choices) == 2 {
		for i, c := range choices {
			if o, ok := c.(*contract.Object); ok && o.Str("type") == "null" {
				other, _ := choices[1-i].(*contract.Object)
				return other, true
			}
		}
	}
	return schema, false
}

func enumValues(schema *contract.Object) []string {
	var out []string
	for _, v := range schema.List("enum") {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// enum writes `type name string` with its values.
func (g *generator) enum(name string, schema *contract.Object) error {
	values := enumValues(schema)
	if nullableEnum := slices.Contains(schema.List("enum"), any(nil)); len(values) == 0 && !nullableEnum {
		return fmt.Errorf("%s: an enum of no text", name)
	}
	if old, ok := g.shapes[name]; ok {
		// A name may stand for part of an enum, such as a filter's values.
		for _, v := range values {
			if !strings.Contains(old, `"`+v+`"`) {
				return fmt.Errorf("%s has no value %s", name, v)
			}
		}
		return nil
	}
	list, _ := json.Marshal(values)
	g.shapes[name] = string(list)
	text := schema.Str("description")
	if text == "" {
		text = "The values of " + name + "."
	}
	g.types.WriteString(comment(name+": "+text, "") +
		comment("A newer API can send a value that is not listed here: always have a default.", "") +
		"type " + name + " string\n\n// The values of " + name + " this version knows.\nconst (\n")
	for _, v := range values {
		g.types.WriteString(fmt.Sprintf("\t%s%s %s = %q\n", name, member(v), name, v))
	}
	g.types.WriteString(")\n\n")
	return nil
}

var scalars = map[string]string{"string": "string", "integer": "int", "number": "float64", "boolean": "bool"}

// typeOf is the Go type of a schema found at "owner.field". It writes the
// types it needs. The second result says whether the value can be null.
func (g *generator) typeOf(schema *contract.Object, owner, field string) (string, bool, error) {
	schema, nullable := split(schema)
	name := owner + exported(field)
	if other, ok := renamed[owner+"."+field]; ok {
		name = other
	}
	if ref := schema.Str("$ref"); ref != "" {
		target, err := componentName(ref)
		if err != nil {
			return "", false, err
		}
		// A $ref to an "or null" component is written as that component.
		return target, nullable, nil
	}
	if schema.Has("enum") {
		nullable = nullable || slices.Contains(schema.List("enum"), any(nil))
		return name, nullable, g.enum(name, schema)
	}
	if c, ok := schema.Get("const").(string); ok && c != "" {
		// One value of an enum that has a name keeps that name.
		if _, isEnum := g.shapes[name]; isEnum {
			return name, nullable, nil
		}
		return "string", nullable, nil
	}
	if _, ok := schema.Get("const").(bool); ok {
		return "bool", nullable, nil
	}
	if schema.Has("contentMediaType") {
		return "CourierFile", nullable, nil
	}
	switch t := schema.Str("type"); t {
	case "array":
		items := schema.Obj("items")
		if ref := items.Str("$ref"); strings.HasSuffix(ref, "/envelope.json") {
			return "CourierEvents", nullable, nil
		}
		inner, innerNull, err := g.typeOf(items, owner, field)
		if err != nil {
			return "", false, err
		}
		if innerNull {
			inner = "*" + inner
		}
		return "[]" + inner, nullable, nil
	case "object":
		if schema.Obj("properties") == nil {
			return "map[string]any", nullable, nil
		}
		return name, nullable, g.object(name, schema, false, false)
	default:
		if scalar, ok := scalars[t]; ok {
			return scalar, nullable, nil
		}
		return "", false, fmt.Errorf("%s.%s: unknown schema %s", owner, field, shape(schema))
	}
}

// fieldType is the type of a property as a struct field, with its JSON tag options.
func (g *generator) fieldType(owner, field string, schema *contract.Object, required, request, patch bool) (string, string, error) {
	t, nullable, err := g.typeOf(schema, owner, field)
	if err != nil {
		return "", "", err
	}
	slice := strings.HasPrefix(t, "[]") || strings.HasPrefix(t, "map[") || t == "CourierEvents"
	if required {
		if nullable && !slice {
			t = "*" + t
		}
		return t, "", nil
	}
	const omit = ",omitempty"
	switch {
	case slice:
		return t, omit, nil
	case !request:
		return "*" + t, omit, nil
	case nullable && t == "string":
		return "*OptionalID", omit, nil
	case nullable:
		return "", "", fmt.Errorf("%s.%s: an optional value that can be null is not supported", owner, field)
	case t == "bool" && strings.Contains(schema.Str("description"), "Left out: false"):
		return t, omit, nil
	case t == "string":
		// In a change, "" can mean "clear it": it must be possible to send it.
		if patch && !schema.Has("minLength") && !schema.Has("pattern") && !schema.Has("format") {
			return "*" + t, omit, nil
		}
		return t, omit, nil
	case g.component(t) != nil && g.component(t).Has("enum"):
		return t, omit, nil
	default:
		return "*" + t, omit, nil
	}
}

// object writes a struct. request: it is sent; patch: only what changes is sent.
func (g *generator) object(name string, schema *contract.Object, request, patch bool) error {
	fresh, err := g.claim(name, shape(schema))
	if err != nil || !fresh {
		return err
	}
	text := schema.Str("description")
	if text == "" {
		text = "see the fields."
	}
	required := schema.Strings("required")
	properties := schema.Obj("properties")
	var b strings.Builder
	b.WriteString(comment(name+": "+text, "") + "type " + name + " struct {\n")
	for _, field := range properties.Keys {
		property := properties.Obj(field)
		t, omit, err := g.fieldType(name, field, property, slices.Contains(required, field), request, patch)
		if err != nil {
			return err
		}
		tag := field + omit
		if t == "CourierFile" {
			tag = "-"
		}
		about := property.Str("description")
		if about == "" && property.Str("$ref") != "" {
			target, err := componentName(property.Str("$ref"))
			if err != nil {
				return err
			}
			about = g.component(target).Str("description")
		}
		if about == "" {
			about = exported(field) + " is `" + field + "` in the API."
		}
		if patch && t == "*OptionalID" {
			about += "\nLeave it nil to keep it; use SetID or ClearID."
		}
		b.WriteString(comment(about, "\t") + fmt.Sprintf("\t%s %s `json:%q`\n", exported(field), t, tag))
	}
	b.WriteString("}\n\n")
	g.types.WriteString(b.String())
	return nil
}

// union writes a schema that is one of several objects, told apart by a field.
func (g *generator) union(name string, schema *contract.Object) error {
	by := schema.Obj("discriminator").Str("propertyName")
	mapping := schema.Obj("discriminator", "mapping")
	if mapping == nil {
		return fmt.Errorf("%s: oneOf without a discriminator", name)
	}
	var fields, cases, marshal strings.Builder
	for _, value := range mapping.Keys {
		target, err := componentName(mapping.Str(value))
		if err != nil {
			return err
		}
		field := member(strings.TrimPrefix(value, "job_"))
		fields.WriteString(fmt.Sprintf("\t// %s is set when %s is %q.\n\t%s *%s\n", field, exported(by), value, field, target))
		cases.WriteString(fmt.Sprintf("\tcase %q:\n\t\tv.%s = new(%s)\n\t\treturn json.Unmarshal(data, v.%s)\n", value, field, target, field))
		marshal.WriteString(fmt.Sprintf("\tif v.%s != nil {\n\t\treturn json.Marshal(v.%s)\n\t}\n", field, field))
	}
	goBy := exported(by)
	fmt.Fprintf(&g.types, `%s// Exactly one of the pointers is set. A kind this version does not know sets
// none of them: its JSON is in Raw.
type %[2]s struct {
	// %[3]s says which kind it is.
	%[3]s string
%[4]s	// Raw is the whole JSON object.
	Raw json.RawMessage
}

// UnmarshalJSON reads the object by its %[5]q field.
func (v *%[2]s) UnmarshalJSON(data []byte) error {
	var head struct {
		%[3]s string %[6]s
	}
	if err := json.Unmarshal(data, &head); err != nil {
		return err
	}
	*v = %[2]s{%[3]s: head.%[3]s, Raw: append(json.RawMessage(nil), data...)}
	switch head.%[3]s {
%[7]s	}
	return nil
}

// MarshalJSON writes the object that is set, else Raw.
func (v %[2]s) MarshalJSON() ([]byte, error) {
%[8]s	return json.Marshal(v.Raw)
}

`, comment(name+": "+schema.Str("description"), ""), name, goBy, fields.String(), by, "`json:\""+by+"\"`", cases.String(), marshal.String())
	return nil
}

func isPage(schema *contract.Object) bool {
	return schema.Obj("properties", "page") != nil && schema.Obj("properties", "items") != nil
}

// components writes every schema of the contract.
func (g *generator) components() error {
	schemas := g.spec.Doc.Obj("components", "schemas")
	// Enums first: an inline enum may be named after one of them.
	for _, name := range schemas.Keys {
		if s := schemas.Obj(name); s.Has("enum") && !slices.Contains(envelopes, name) {
			if err := g.enum(name, s); err != nil {
				return err
			}
		}
	}
	for _, name := range schemas.Keys {
		s := schemas.Obj(name)
		var err error
		switch {
		case s.Has("enum"), slices.Contains(envelopes, name), isPage(s):
		case s.Has("oneOf"):
			err = g.union(name, s)
		case s.Obj("properties") != nil:
			request := g.asked[name]
			err = g.object(name, s, request, s.Has("minProperties"))
		default:
			err = fmt.Errorf("unknown schema %s: %s", name, shape(s))
		}
		if err != nil {
			return err
		}
	}
	return nil
}
