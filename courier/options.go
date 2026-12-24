package courier

import "time"

// The options of a call. Stop a call, or limit all its tries together, with
// its context.

type callOptions struct {
	timeout        *time.Duration
	correlationID  string
	idempotencyKey *string
}

// WriteOption is an option of a call that changes something: every
// RequestOption, and WithIdempotencyKey.
type WriteOption interface{ apply(*callOptions) }

// RequestOption is an option any call takes.
type RequestOption interface {
	WriteOption
	anyCall()
}

type requestOption func(*callOptions)

func (o requestOption) apply(c *callOptions) { o(c) }
func (requestOption) anyCall()               {}

type writeOption func(*callOptions)

func (o writeOption) apply(c *callOptions) { o(c) }

// WithTimeout sets how long one try of this call may take, instead of the
// client's Timeout. It must be above 0.
func WithTimeout(limit time.Duration) RequestOption {
	return requestOption(func(c *callOptions) { c.timeout = &limit })
}

// WithCorrelationID sends your own id with the call, to find it in your logs
// and ours. A UUID is best. Without it (or with ""), Waysdrop makes one.
func WithCorrelationID(id string) RequestOption {
	return requestOption(func(c *callOptions) { c.correlationID = id })
}

// WithIdempotencyKey makes an action safe to repeat: for 24 hours, the same
// key never acts twice. The client makes one for you and uses it again on its
// own retries. Pass your own, saved with the action, when you want to be able
// to repeat the call after your program restarts. A new key for each action:
// 1 to 255 letters, digits, _ . : or -. A UUID is best.
func WithIdempotencyKey(key string) WriteOption {
	return writeOption(func(c *callOptions) { c.idempotencyKey = &key })
}

// asWrite lets a read be sent like a write.
func asWrite(options []RequestOption) []WriteOption {
	out := make([]WriteOption, len(options))
	for i, o := range options {
		out[i] = o
	}
	return out
}
