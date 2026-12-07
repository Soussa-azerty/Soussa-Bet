// Package storage keeps the files players upload (spec §10.3): the browser PUTs straight to the bucket through a
// presigned URL, the upload check reads the file's first bytes and size, and reviewers get short-lived presigned
// GETs. Production's bucket is R2 in the EU jurisdiction (backend/TOOLS.md, "R2 presigned uploads").
// shortcut: only the in-memory Fake exists; the R2 adapter (r2.go) waits for the uploads bucket and its keys (M2's
// live steps). Until then production has no Store and the upload routes answer 503.
package storage

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// ErrNotFound: no object under that key.
var ErrNotFound = errors.New("storage: no such object")

// Store is a bucket.
type Store interface {
	// PresignPut is a URL that lets its holder PUT one object at key, of contentType, for ttl. Size is declared, but
	// R2 doesn't document enforcing it: the upload check is the size guard.
	PresignPut(ctx context.Context, key, contentType string, size int64, ttl time.Duration) (string, error)
	// PresignGet is a URL that lets its holder read key for ttl.
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
	// Peek is the object's size and its first n bytes.
	Peek(ctx context.Context, key string, n int) (size int64, head []byte, err error)
	Copy(ctx context.Context, from, to string) error
	Delete(ctx context.Context, key string) error
}

// Fake is an in-memory Store for dev and tests. Put stands in for the browser's upload; its URLs lead nowhere.
type Fake struct {
	mu      sync.Mutex
	objects map[string][]byte
}

// Put stores body at key, as a PUT to a presigned URL would (again and again, until the URL expires).
func (f *Fake) Put(key string, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.objects == nil {
		f.objects = map[string][]byte{}
	}
	f.objects[key] = append([]byte(nil), body...)
}

// Get is the object at key, for tests (a reviewer's presigned GET).
func (f *Fake) Get(key string) ([]byte, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	b, ok := f.objects[key]
	return b, ok
}

func (f *Fake) PresignPut(_ context.Context, key, contentType string, size int64, ttl time.Duration) (string, error) {
	q := url.Values{"X-Amz-Expires": {strconv.Itoa(int(ttl.Seconds()))}, "content-type": {contentType}, "content-length": {strconv.FormatInt(size, 10)}}
	return "https://fake-r2.invalid/uploads/" + key + "?" + q.Encode(), nil
}

func (f *Fake) PresignGet(_ context.Context, key string, ttl time.Duration) (string, error) {
	return fmt.Sprintf("https://fake-r2.invalid/uploads/%s?X-Amz-Expires=%d", key, int(ttl.Seconds())), nil
}

func (f *Fake) Peek(_ context.Context, key string, n int) (int64, []byte, error) {
	b, ok := f.Get(key)
	if !ok {
		return 0, nil, ErrNotFound
	}
	return int64(len(b)), append([]byte(nil), b[:min(n, len(b))]...), nil
}

func (f *Fake) Copy(_ context.Context, from, to string) error {
	b, ok := f.Get(from)
	if !ok {
		return ErrNotFound
	}
	f.Put(to, b)
	return nil
}

func (f *Fake) Delete(_ context.Context, key string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.objects, key)
	return nil
}
