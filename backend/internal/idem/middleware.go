package idem

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"uuid"

	"soussabet/backend/internal/httpx"
)

// Request is what Require hands a money handler: the client's key and the hash of the request it guards.
type Request struct {
	Key  uuid.UUID
	Hash [32]byte
}

type ctxKey struct{}

// Require guards a money-moving route: without a UUID Idempotency-Key it answers 400 IDEMPOTENCY_KEY_REQUIRED.
// The handler gets the key and the SHA-256 of method, path and body from FromContext; the body stays readable.
func Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key, err := uuid.Parse(r.Header.Get("Idempotency-Key"))
		if err != nil {
			httpx.WriteProblem(w, http.StatusBadRequest, "IDEMPOTENCY_KEY_REQUIRED", "Send an Idempotency-Key header with a UUID.", nil)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			if tooLarge := new(http.MaxBytesError); errors.As(err, &tooLarge) {
				httpx.WriteProblem(w, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", "The request is too large.", nil)
				return
			}
			httpx.WriteProblem(w, http.StatusBadRequest, "VALIDATION", "The request body couldn't be read.", nil)
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(body))
		// The escaped path has no raw newline, so the separator can't be forged from the path.
		h := sha256.New()
		h.Write([]byte(r.Method + " " + r.URL.EscapedPath() + "\n"))
		h.Write(body)
		req := Request{Key: key}
		h.Sum(req.Hash[:0])
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, req)))
	})
}

// FromContext returns the Request that Require put in a money handler's context.
func FromContext(ctx context.Context) (Request, bool) {
	req, ok := ctx.Value(ctxKey{}).(Request)
	return req, ok
}
