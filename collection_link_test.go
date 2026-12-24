package waysdrop_test

import (
	"slices"
	"testing"
	"time"

	"github.com/WaysdropHQ/waysdrop-go-sdk/v2"
)

const deliveryID = "0193b2f4-0000-7000-8000-00000000d101"

func TestResendCollectionLinkPostsNoBodyAndReadsWhereItWent(t *testing.T) {
	s := newStub(t, 200, ok(obj{"sentTo": []any{"SMS", "EMAIL", "PIGEON"}, "expiresAt": "2026-12-11T10:00:00.000Z"}), nil)
	// A display currency is not added: the route takes none.
	out, err := s.client(t, "USD").ResendCollectionLink(deliveryID)
	if err != nil {
		t.Fatal(err)
	}
	wantURIs(t, s, "POST /api/deliveries/"+deliveryID+"/collection-link")
	if c := s.calls[0]; len(c.Body) != 0 || c.Header.Get("api-key") != apiKey {
		t.Errorf("headers %v body %q", c.Header, c.Body)
	}
	want := []waysdrop.CollectionLinkChannel{waysdrop.CollectionLinkSMS, waysdrop.CollectionLinkEmail, "PIGEON"}
	if !slices.Equal(out.SentTo, want) || out.ExpiresAt != "2026-12-11T10:00:00.000Z" {
		t.Errorf("%+v", out)
	}
}

func TestResendCollectionLinkLimitCarriesItsWait(t *testing.T) {
	s := newStub(t, 429, apiError(429, "A link was just sent. Try again later.", obj{"code": "COLLECTION_LINK_LIMIT"}), map[string]string{"Retry-After": "42"})
	_, err := s.client(t, "").ResendCollectionLink(deliveryID)
	e := apiErrorOf(t, err)
	if e.Code() != "COLLECTION_LINK_LIMIT" || e.StatusCode != waysdrop.CollectionLinkErrorStatus[e.Code()] || e.RetryAfter != 42*time.Second || len(s.calls) != 1 {
		t.Fatalf("%+v, %d calls", e, len(s.calls))
	}
}
