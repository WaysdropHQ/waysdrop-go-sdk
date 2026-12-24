package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
)

// The test binary is the example when this is set: it then runs as a program.
func TestMain(m *testing.M) {
	if os.Getenv("RUN_EXAMPLE") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

const (
	pickupCode  = "7319"
	dropoffCode = "4826"
)

type object = map[string]any

// practice stands in for practice mode: one job, its stops in order.
type practice struct {
	mu       sync.Mutex
	drops    int
	done     int
	arrived  bool
	accepted bool
	problems []string
	calls    []string
}

func (p *practice) job() object {
	stops := []any{object{"id": "stop-0", "kind": "PICKUP", "codeRequired": true}}
	for i := range p.drops {
		stops = append(stops, object{"id": "stop-" + string(rune('1'+i)), "kind": "DROPOFF", "codeRequired": true})
	}
	job := object{"object": "job", "id": "job-1", "status": "ASSIGNED", "riderId": "rider-1", "stops": stops,
		"nextStopId": nil, "practice": object{"standHere": object{"lat": 6.5, "lon": 3.3}, "dropoffCode": dropoffCode}}
	if p.done < len(stops) {
		job["nextStopId"] = stops[p.done].(object)["id"]
	} else {
		job["status"] = "COMPLETED"
	}
	return job
}

func (p *practice) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p.mu.Lock()
	defer p.mu.Unlock()
	var body object
	_ = json.NewDecoder(r.Body).Decode(&body)
	path := strings.TrimPrefix(r.URL.Path, "/api/courier")
	call := r.Method + " " + path
	p.calls = append(p.calls, call)
	current := "stop-" + string(rune('0'+p.done))
	var data any
	switch {
	case call == "GET /me":
		data = object{"livemode": false, "company": object{"name": "Practice Riders"}}
	case call == "POST /practice/jobs":
		p.drops = 1
		if body["scenario"] == "three_drops" {
			p.drops = 3
		}
		data = object{"jobId": "job-1"}
	case call == "GET /jobs/requests":
		data = object{"page": object{"limit": 20, "nextCursor": nil}, "items": []any{object{"object": "job_request", "id": "job-1",
			"pay":    object{"amountMinor": "150000", "currency": "NGN"},
			"offers": []any{object{"riderId": "rider-1", "riderName": "Ada Example"}}}}}
	case call == "POST /jobs/job-1/accept" && body["riderId"] == "rider-1":
		p.accepted = true
		data = object{"status": "ASSIGNED"}
	case call == "GET /jobs/job-1" && p.accepted:
		data = p.job()
	case call == "POST /stops/"+current+"/arrive":
		p.arrived = true
		data = object{}
	case call == "GET /stops/stop-0/pickup-code" && p.arrived && r.URL.Query().Get("riderId") == "rider-1":
		data = object{"code": pickupCode}
	case call == "POST /practice/jobs/job-1/events" && p.arrived && p.done == 0 && body["event"] == "sender_confirms_pickup":
		p.arrived, p.done = false, 1
		data = object{}
	case call == "POST /stops/"+current+"/complete" && p.arrived && p.done > 0 && body["code"] == dropoffCode:
		p.arrived, p.done = false, p.done+1
		data = object{}
	case call == "GET /practice/events":
		data = object{"items": []any{
			object{"id": "evt_4", "type": "job.completed", "data": object{"object": object{"id": "job-1"}}},
			object{"id": "evt_3", "type": "job.cancelled", "data": object{"object": object{"id": "job-2"}}},
			object{"id": "evt_2", "type": "rider.updated", "data": object{"object": object{"id": "rider-1"}}},
			object{"id": "evt_1", "type": "job.requested", "data": object{"object": object{"id": "job-1"}}},
		}}
	default:
		p.problems = append(p.problems, "unexpected "+call)
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	_ = json.NewEncoder(w).Encode(object{"success": true, "data": data})
}

func TestTheExampleRunsAWholePracticeJob(t *testing.T) {
	key := "wsc_test_" + strings.Repeat("cd34", 16)
	for scenario, drops := range map[string]int{"simple": 1, "three_drops": 3} {
		stand := &practice{}
		server := httptest.NewServer(stand)
		command := exec.Command(os.Args[0], scenario)
		command.Env = append(os.Environ(), "RUN_EXAMPLE=1", "WAYSDROP_COURIER_KEY="+key, "WAYSDROP_COURIER_BASE_URL="+server.URL)
		output, err := command.CombinedOutput()
		server.Close()
		text := string(output)
		if err != nil || len(stand.problems) > 0 {
			t.Fatal(scenario, err, stand.problems, text)
		}
		completed := 0
		for _, call := range stand.calls {
			if strings.HasSuffix(call, "/complete") {
				completed++
			}
		}
		if completed != drops || !slices.Contains(stand.calls, "GET /stops/stop-0/pickup-code") {
			t.Fatal(scenario, stand.calls)
		}
		for _, line := range []string{"Hello, Practice Riders", "150000 NGN", "Ada Example has the job", "The job is COMPLETED", "Events: job.requested, job.completed\n"} {
			if !strings.Contains(text, line) {
				t.Error(scenario, "missing", line, text)
			}
		}
		for _, secret := range []string{key, pickupCode, dropoffCode} {
			if strings.Contains(text, secret) {
				t.Error(scenario, "the output shows a code or the key")
			}
		}
	}
}
