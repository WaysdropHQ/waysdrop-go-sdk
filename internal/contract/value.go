// Package contract reads the copy of the Courier API contract in
// contract/courier: its OpenAPI file (YAML) and its JSON schemas. The code
// generator and the tests use it; the SDK itself does not.
//
// Objects keep the order of their keys, so generated code follows the
// contract's order.
package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

// Object is a mapping that remembers the order of its keys.
type Object struct {
	Keys   []string
	Values map[string]any
}

func newObject() *Object { return &Object{Values: map[string]any{}} }

func (o *Object) set(key string, value any) error {
	if _, ok := o.Values[key]; ok {
		return fmt.Errorf("duplicate key %q", key)
	}
	o.Keys = append(o.Keys, key)
	o.Values[key] = value
	return nil
}

// Get is the value of key, or nil. It is safe on a nil Object.
func (o *Object) Get(key string) any {
	if o == nil {
		return nil
	}
	return o.Values[key]
}

// Has reports whether key is present, also with a null value.
func (o *Object) Has(key string) bool {
	if o == nil {
		return false
	}
	_, ok := o.Values[key]
	return ok
}

// Obj is the object at the path of keys, or nil.
func (o *Object) Obj(path ...string) *Object {
	at := o
	for _, key := range path {
		at, _ = at.Get(key).(*Object)
	}
	return at
}

// Str is the string at key, or "".
func (o *Object) Str(key string) string {
	s, _ := o.Get(key).(string)
	return s
}

// List is the array at key, or nil.
func (o *Object) List(key string) []any {
	l, _ := o.Get(key).([]any)
	return l
}

// Strings is the array of strings at key; other values are left out.
func (o *Object) Strings(key string) []string {
	var out []string
	for _, v := range o.List(key) {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// MarshalJSON writes the keys in their order.
func (o *Object) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.Keys {
		if i > 0 {
			b.WriteByte(',')
		}
		key, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(o.Values[k])
		if err != nil {
			return nil, err
		}
		b.Write(key)
		b.WriteByte(':')
		b.Write(value)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// ParseJSON reads one JSON value, keeping the order of keys. Numbers are
// json.Number. O(len(data)).
func ParseJSON(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := jsonValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, fmt.Errorf("more than one JSON value")
	}
	return v, nil
}

func jsonValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch tok {
	case json.Delim('{'):
		o := newObject()
		for dec.More() {
			key, err := dec.Token()
			if err != nil {
				return nil, err
			}
			value, err := jsonValue(dec)
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, fmt.Errorf("object key is not a string")
			}
			if err := o.set(name, value); err != nil {
				return nil, err
			}
		}
		_, err := dec.Token()
		return o, err
	case json.Delim('['):
		list := []any{}
		for dec.More() {
			value, err := jsonValue(dec)
			if err != nil {
				return nil, err
			}
			list = append(list, value)
		}
		_, err := dec.Token()
		return list, err
	}
	return tok, nil
}
