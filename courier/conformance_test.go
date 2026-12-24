package courier_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/internal/contract"
)

const contractDir = "../contract/courier"

func loadContract(t *testing.T) *contract.Spec {
	t.Helper()
	spec, err := contract.Load(contractDir)
	if err != nil {
		t.Fatal(err)
	}
	return spec
}

// asJSON is a value as encoding/json reads what it writes.
func asJSON(t *testing.T, value any) any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func decodeInto(t *testing.T, from any, into any) {
	t.Helper()
	raw, err := json.Marshal(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		t.Fatal(err)
	}
}

func TestMethodsAreTheOperationsOfTheContract(t *testing.T) {
	var want, have []string
	for _, op := range loadContract(t).Operations() {
		want = append(want, strings.ToLower(op.Name))
	}
	methods := reflect.TypeOf(&courier.CourierClient{})
	for i := range methods.NumMethod() {
		if name := methods.Method(i).Name; name != "Format" && name != "String" {
			have = append(have, strings.ToLower(name))
		}
	}
	slices.Sort(want)
	slices.Sort(have)
	if len(want) != 29 || !slices.Equal(want, have) {
		t.Fatalf("operations %v\nmethods %v", want, have)
	}
}

func TestErrorCodesAndEventTypesAreThoseOfTheContract(t *testing.T) {
	spec := loadContract(t)
	rows, err := spec.ErrorCodes()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 || len(rows) != len(courier.CourierErrorCodes) {
		t.Fatalf("%d rows, %d codes", len(rows), len(courier.CourierErrorCodes))
	}
	for _, row := range rows {
		info := courier.CourierErrorCodes[courier.CourierErrorCode(row.Code)]
		if info.Status != row.Status || info.Meaning != row.Meaning || info.NextStep != row.Todo {
			t.Errorf("%s: %+v", row.Code, info)
		}
	}
	var types []courier.CourierEventType
	for _, event := range spec.Events() {
		types = append(types, courier.CourierEventType(event.Type))
	}
	if len(types) != 10 || !slices.Equal(types, courier.CourierEventTypes) {
		t.Fatalf("%v", courier.CourierEventTypes)
	}
}

// Every operation is really called, and what arrives is compared with the contract.
func TestEveryOperation(t *testing.T) {
	spec := loadContract(t)
	image := []byte("not a real image")
	yamlFile := contractDir + "/" + contract.OpenAPIFile
	for _, op := range spec.Operations() {
		t.Run(op.Name, func(t *testing.T) {
			status, dataSchema, example, err := op.Answer()
			if err != nil {
				t.Fatal(err)
			}
			server := newStub(t, always(reply{status: status, body: contract.Plain(example)}))
			client := newClient(t, server)

			parameters, err := spec.Parameters(op)
			if err != nil {
				t.Fatal(err)
			}
			path := op.Path
			var ids []string
			query := map[string]any{}
			keyed := ""
			for _, p := range parameters {
				sample := contract.Plain(p.Obj("schema").Get("example"))
				switch p.Str("in") {
				case "path":
					ids = append(ids, sample.(string))
					path = strings.Replace(path, "{"+p.Str("name")+"}", sample.(string), 1)
				case "query":
					query[p.Str("name")] = sample
				case "header":
					if p.Str("name") == "Idempotency-Key" {
						keyed = p.Obj("schema").Str("pattern")
					}
				}
			}
			contentType, media := op.Body()
			var body any
			if media != nil {
				body = contract.Plain(media.Get("example"))
			}

			var method reflect.Value
			value := reflect.ValueOf(client)
			for i := range value.NumMethod() {
				if strings.EqualFold(value.Type().Method(i).Name, op.Name) {
					method = value.Method(i)
				}
			}
			args := []reflect.Value{reflect.ValueOf(context.Background())}
			for i := 1; i < method.Type().NumIn()-1; i++ { // the last is the options
				kind := method.Type().In(i)
				if kind.Kind() == reflect.String {
					args = append(args, reflect.ValueOf(ids[0]))
					ids = ids[1:]
					continue
				}
				pointer := kind.Kind() == reflect.Pointer
				if pointer {
					kind = kind.Elem()
				}
				arg := reflect.New(kind)
				if strings.HasSuffix(kind.Name(), "Query") {
					decodeInto(t, query, arg.Interface())
				} else {
					decodeInto(t, body, arg.Interface())
					if file := arg.Elem().FieldByName("File"); file.IsValid() {
						file.Set(reflect.ValueOf(courier.FileBytes(image)))
					}
				}
				if !pointer {
					arg = arg.Elem()
				}
				args = append(args, arg)
			}
			out := method.Call(args)
			if len(out) == 1 { // a list
				out = out[0].MethodByName("Page").Call(nil)
			}
			if failure := out[1].Interface(); failure != nil {
				t.Fatal(failure)
			}

			// The answer: its data, whole and unchanged.
			got := asJSON(t, out[0].Interface())
			want := contract.Plain(example.Get("data"))
			if !reflect.DeepEqual(got, want) {
				t.Errorf("answer\n got %v\nwant %v", got, want)
			}
			if problems := spec.Validate(got, dataSchema, yamlFile); len(problems) > 0 {
				t.Error(problems)
			}

			// The request.
			requests := server.all()
			if len(requests) != 1 {
				t.Fatalf("%d requests", len(requests))
			}
			request := requests[0]
			if request.method != op.Method || request.path != path {
				t.Errorf("%s %s, want %s %s", request.method, request.path, op.Method, path)
			}
			wantQuery := url.Values{}
			for name, v := range query {
				if n, isNumber := v.(float64); isNumber {
					v = strconv.Itoa(int(n))
				}
				wantQuery.Set(name, v.(string))
			}
			if request.rawQuery != wantQuery.Encode() {
				t.Errorf("query %q, want %q", request.rawQuery, wantQuery.Encode())
			}

			// The headers: the key, and an Idempotency-Key exactly where the contract has one.
			var headers []string
			for name := range request.header {
				if !slices.Contains([]string{"User-Agent", "Accept-Encoding", "Content-Length", "Connection"}, name) {
					headers = append(headers, name)
				}
			}
			wantHeaders := []string{"Accept", "Api-Key"}
			if keyed != "" {
				wantHeaders = append(wantHeaders, "Idempotency-Key")
				if !regexp.MustCompile(keyed).MatchString(request.header.Get("Idempotency-Key")) {
					t.Errorf("idempotency key %q", request.header.Get("Idempotency-Key"))
				}
			}
			if body != nil {
				wantHeaders = append(wantHeaders, "Content-Type")
			}
			slices.Sort(headers)
			slices.Sort(wantHeaders)
			if !slices.Equal(headers, wantHeaders) {
				t.Errorf("headers %v, want %v", headers, wantHeaders)
			}
			if request.header.Get("Api-Key") != testKey || request.header.Get("Accept") != "application/json" {
				t.Error("wrong key or Accept header")
			}

			// The body.
			if body == nil {
				if len(request.body) != 0 {
					t.Errorf("a body: %s", request.body)
				}
				return
			}
			schema := media.Obj("schema")
			sentType, params, err := mime.ParseMediaType(request.header.Get("Content-Type"))
			if err != nil || sentType != contentType {
				t.Fatalf("content type %q, want %q", sentType, contentType)
			}
			var sent map[string]any
			if contentType == "application/json" {
				// "Left out: false": this flag is not written when it is false.
				leaveOutFalse(body, "mocked")
				if err := json.Unmarshal(request.body, &sent); err != nil {
					t.Fatal(err)
				}
				if !reflect.DeepEqual(any(sent), body) {
					t.Errorf("body\n got %v\nwant %v", sent, body)
				}
			} else {
				sent = map[string]any{}
				form := multipart.NewReader(bytes.NewReader(request.body), params["boundary"])
				var last string
				for {
					part, err := form.NextPart()
					if err == io.EOF {
						break
					}
					if err != nil {
						t.Fatal(err)
					}
					content, _ := io.ReadAll(part)
					last = part.FormName()
					if last != "file" {
						sent[last] = string(content)
						continue
					}
					if part.FileName() != "image" || !bytes.Equal(content, image) {
						t.Errorf("file %q of %d bytes", part.FileName(), len(content))
					}
					sent[last] = ""
				}
				if last != "file" {
					t.Error("the file is not last")
				}
				want := body.(map[string]any)
				want["file"] = ""
				if !reflect.DeepEqual(sent, want) {
					t.Errorf("form\n got %v\nwant %v", sent, want)
				}
			}
			if problems := spec.Validate(sent, schema, yamlFile); len(problems) > 0 {
				t.Error(problems)
			}
		})
	}
}

// leaveOutFalse removes name where it is false, at any depth.
func leaveOutFalse(value any, name string) {
	switch v := value.(type) {
	case map[string]any:
		if v[name] == false {
			delete(v, name)
		}
		for _, inner := range v {
			leaveOutFalse(inner, name)
		}
	case []any:
		for _, inner := range v {
			leaveOutFalse(inner, name)
		}
	}
}
