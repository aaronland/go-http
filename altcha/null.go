package altcha

import (
	"context"
	"net/http"
	"time"
)

func init() {
	MustRegisterGate(context.Background(), "null", NewNullGate)
}

// NullGate implements the `Gate` interface and lets every request through.
type NullGate struct{}

// NewNullGate returns a new `NullGate` instance. 'uri' is expected to take the form of:
//
//	null://
func NewNullGate(ctx context.Context, uri string) (Gate, error) {
	return &NullGate{}, nil
}

// Handler returns a handler that responds with "404 Not Found".
func (g *NullGate) Handler() http.Handler {
	return http.NotFoundHandler()
}

// Prefix returns `DefaultPrefix`.
func (g *NullGate) Prefix() string {
	return DefaultPrefix
}

// HasSession always returns true.
func (g *NullGate) HasSession(req *http.Request) bool {
	return true
}

// RateLimit always returns zero.
func (g *NullGate) RateLimit(req *http.Request) time.Duration {
	return 0
}
