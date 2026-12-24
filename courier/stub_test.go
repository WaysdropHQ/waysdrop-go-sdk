package courier_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
)

var testKey = "wsc_test_" + strings.Repeat("ab12", 16)

// reply is what the stand-in server answers. A string body is sent as it is.
type reply struct {
	status  int
	headers map[string]string
	body    any
	// drop cuts the connection; hang says nothing.
	drop, hang bool
}

type seen struct {
	method, path, rawQuery string
	header                 http.Header
	body                   []byte
}

type stub struct {
	url      string
	mu       sync.Mutex
	requests []seen
}

func (s *stub) all() []seen {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]seen(nil), s.requests...)
}

// newStub is a real HTTP server that answers with answer(request, index).
func newStub(t *testing.T, answer func(seen, int) reply) *stub {
	t.Helper()
	s := &stub{}
	done := make(chan struct{})
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		request := seen{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Clone(), body}
		s.mu.Lock()
		s.requests = append(s.requests, request)
		index := len(s.requests) - 1
		s.mu.Unlock()
		out := answer(request, index)
		switch {
		case out.hang:
			select {
			case <-done:
			case <-r.Context().Done():
			}
			return
		case out.drop:
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			}
			return
		}
		w.Header().Set("Content-Type", "application/json")
		for name, value := range out.headers {
			w.Header().Set(name, value)
		}
		if out.status == 0 {
			out.status = 200
		}
		w.WriteHeader(out.status)
		if text, ok := out.body.(string); ok {
			_, _ = io.WriteString(w, text)
			return
		}
		_ = json.NewEncoder(w).Encode(out.body)
	}))
	// One connection per request: Go's transport must not send one again by itself.
	server.Config.SetKeepAlivesEnabled(false)
	server.Start()
	t.Cleanup(func() {
		close(done)
		server.Close()
	})
	s.url = server.URL
	return s
}

// inTurn answers with each reply in turn.
func inTurn(replies ...reply) func(seen, int) reply {
	return func(_ seen, i int) reply { return replies[min(i, len(replies)-1)] }
}

func always(r reply) func(seen, int) reply { return inTurn(r) }

func ok(data any) reply {
	return reply{body: map[string]any{"success": true, "message": "OK", "data": data}}
}

const supportID = "0f9a6c1e-7b8d-4c2a-9e51-3d2f1a7b6c90"

// apiError is an error body of the Courier API.
func apiError(status int, code courier.CourierErrorCode, more map[string]any, headers ...string) reply {
	details := map[string]any{"code": code, "nextStep": "What to do about " + string(code) + "."}
	for k, v := range more {
		details[k] = v
	}
	out := reply{status: status, headers: map[string]string{}, body: map[string]any{
		"statusCode": status, "correlationId": supportID, "message": "Words about " + string(code) + ".", "details": details,
	}}
	for i := 0; i+1 < len(headers); i += 2 {
		out.headers[headers[i]] = headers[i+1]
	}
	return out
}

// newClient is a client of the stub, with waits that have no random part.
func newClient(t *testing.T, s *stub, change ...func(*courier.Options)) *courier.CourierClient {
	t.Helper()
	options := courier.Options{APIKey: testKey, BaseURL: s.url}
	for _, c := range change {
		c(&options)
	}
	client, err := courier.NewCourierClient(options)
	if err != nil {
		t.Fatal(err)
	}
	courier.NoRandom(client)
	return client
}

// failed is the *CourierError in err; the test stops when there is none.
func failed(t *testing.T, err error) *courier.CourierError {
	t.Helper()
	var out *courier.CourierError
	if !asCourierError(err, &out) {
		t.Fatalf("not a CourierError: %v", err)
	}
	return out
}
