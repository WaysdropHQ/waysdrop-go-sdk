package waysdrop

import (
	"bytes"
	"errors"
	"io"
	"net/http"
)

// maxWebhookBody is far above any event. Anyone can call a webhook address, so
// no more is read before the signature is checked.
const maxWebhookBody = 1 << 20

// VerifyMiddleware checks the signature of a webhook before next gets the
// request, with the body unread and exactly as it arrived. It answers 413 to a
// body over 1 MB and 401 to a wrong signature, without calling next.
func VerifyMiddleware(apiKey string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sig := r.Header.Get("x-waysdrop-signature")
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxWebhookBody))
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "body too large", http.StatusRequestEntityTooLarge)
			return
		}
		if err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if !VerifySignature(body, sig, apiKey) {
			http.Error(w, "invalid signature", http.StatusUnauthorized)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		next.ServeHTTP(w, r)
	})
}
