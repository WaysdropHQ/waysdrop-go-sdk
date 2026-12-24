package courier_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2/courier"
)

const fixtures = contractDir + "/fixtures/webhooks/v2/"

func signed(body []byte, secret string, at int64) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(at, 10) + "."))
	mac.Write(body)
	return "t=" + strconv.FormatInt(at, 10) + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

func at(seconds int64) *courier.VerifyWebhookV2Options {
	return &courier.VerifyWebhookV2Options{Now: func() int64 { return seconds }}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func reason(err error) string {
	var refused *courier.WebhookSignatureError
	if errors.As(err, &refused) {
		return string(refused.Reason)
	}
	return ""
}

func TestEverySignatureCaseOfTheContract(t *testing.T) {
	var vectors struct {
		Signing []struct {
			Name, RawBody, Header string
			Secrets               []string
			Timestamp             int64
		}
		Verification []struct {
			Name, RawBody, Header, Expected string
			Secrets                         []string
			Now                             int64
			ToleranceSec                    int64
		}
	}
	if err := json.Unmarshal(readFile(t, fixtures+"signature.json"), &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Signing) == 0 || len(vectors.Verification) < 10 {
		t.Fatal("no cases")
	}
	for _, c := range vectors.Signing {
		for _, secret := range c.Secrets {
			// A body that is signed well but is not a whole event still verifies.
			_, err := courier.ConstructCourierEvent([]byte(c.RawBody), c.Header, []string{secret}, at(c.Timestamp))
			if err != nil && reason(err) != "" {
				t.Error(c.Name, err)
			}
		}
	}
	for _, c := range vectors.Verification {
		options := at(c.Now)
		options.ToleranceSeconds = &c.ToleranceSec
		_, err := courier.ConstructCourierEvent([]byte(c.RawBody), c.Header, c.Secrets, options)
		// The signed bodies are a bare `ping`, not a whole event: after the
		// signature passes, reading it as a PingEvent may still fail.
		got := reason(err)
		if got == "" {
			got = "OK"
		}
		if got != c.Expected {
			t.Error(c.Name, got, c.Expected, err)
		}
	}
}

func TestEveryExampleEventIsTypedAndWhole(t *testing.T) {
	const then = 1_764_064_800
	for _, kind := range courier.CourierEventTypes {
		body := readFile(t, fixtures+string(kind)+".json")
		header := signed(body, "whsec_new", then)
		event, err := courier.ConstructCourierEvent(body, header, []string{"", "whsec_new", "whsec_old"}, at(then))
		if err != nil {
			t.Fatal(kind, err)
		}
		if _, unknown := event.(*courier.UnknownEvent); unknown || event.Envelope().Type != kind {
			t.Fatalf("%s: %T", kind, event)
		}
		var want any
		if err := json.Unmarshal(body, &want); err != nil {
			t.Fatal(err)
		}
		if got := asJSON(t, event); !reflect.DeepEqual(got, want) {
			t.Errorf("%s\n got %v\nwant %v", kind, got, want)
		}
		// One changed byte.
		changed := append([]byte(nil), body...)
		changed[len(changed)/2] ^= 1
		if _, err := courier.ConstructCourierEvent(changed, header, []string{"whsec_new"}, at(then)); reason(err) != string(courier.ReasonSignatureMismatch) {
			t.Error(kind, "a changed byte:", err)
		}
		// 300 seconds old is accepted, 301 is not.
		if _, err := courier.ConstructCourierEvent(body, header, []string{"whsec_new"}, at(then+300)); err != nil {
			t.Error(kind, err)
		}
		if _, err := courier.ConstructCourierEvent(body, header, []string{"whsec_new"}, at(then+301)); reason(err) != string(courier.ReasonTimestampOutOfTolerance) {
			t.Error(kind, err)
		}
	}
}

func TestTheContractsPingIsAPingEvent(t *testing.T) {
	body := readFile(t, fixtures+"ping.json")
	now := time.Now().Unix()
	event, err := courier.ConstructCourierEvent(body, signed(body, "whsec_a", now), []string{"whsec_a"}, nil)
	ping, is := event.(*courier.PingEvent)
	if err != nil || !is {
		t.Fatal(err, event)
	}
	if ping.Type != courier.EventPing || !ping.Livemode || ping.Data.Object.Object != "ping" || ping.Data.Object.Message == "" {
		t.Errorf("%+v", ping)
	}
}

func TestATypeOfANewerAPIStillComesThrough(t *testing.T) {
	body := []byte(`{"id":"evt_1","type":"job.something_new","livemode":false,"data":{"object":{"x":1}}}`)
	now := time.Now().Unix()
	event, err := courier.ConstructCourierEvent(body, signed(body, "whsec_a", now), []string{"whsec_a"}, nil)
	unknown, is := event.(*courier.UnknownEvent)
	if err != nil || !is || unknown.Type != "job.something_new" || len(unknown.Data) == 0 {
		t.Fatal(err, event)
	}
}
