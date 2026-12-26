// Package altcha provides HTTP middleware that requires visitors to solve an ALTCHA (https://altcha.org)
// proof-of-work challenge before they can access a handler. Sessions are stored in a signed cookie so no
// database is necessary.
package altcha

import (
	"context"
	"net/http"
	"time"

	"github.com/aaronland/go-roster/v2"
)

// DefaultPrefix is the default URL path under which a Gate serves its routes.
const DefaultPrefix = "/_altcha/"

// Gate is an interface for issuing and checking proof-of-work sessions.
type Gate interface {
	// Handler returns the handler for the gate's challenge, verification and asset routes. It must be
	// mounted at the path returned by Prefix and must not itself be gated.
	Handler() http.Handler
	// Prefix returns the URL path, with leading and trailing slashes, under which Handler is mounted.
	Prefix() string
	// HasSession returns true if the request carries a valid session.
	HasSession(*http.Request) bool
	// RateLimit counts a request against its session. It returns zero if the request may proceed and
	// otherwise how long the client should wait.
	RateLimit(*http.Request) time.Duration
}

// GateInitializeFunc is a function used to initialize packages that implement the `Gate` interface.
type GateInitializeFunc = roster.Factory[Gate]

var gates = roster.NewRegistry[Gate]()

// RegisterGate registers 'scheme' with 'f' for URIs passed to the `NewGate` method.
func RegisterGate(ctx context.Context, scheme string, f GateInitializeFunc) error {
	return gates.Register(ctx, scheme, f)
}

// MustRegisterGate is like `RegisterGate` but panics if 'scheme' can not be registered. It is intended
// for use in `init` functions.
func MustRegisterGate(ctx context.Context, scheme string, f GateInitializeFunc) {

	err := RegisterGate(ctx, scheme, f)

	if err != nil {
		panic(err)
	}
}

// NewGate returns a new `Gate` instance for 'uri'. It is assumed that the scheme of 'uri' has been registered
// using the `RegisterGate` method.
func NewGate(ctx context.Context, uri string) (Gate, error) {
	return gates.New(ctx, uri)
}

// Schemes returns the list of schemes that have been registered for use with the `NewGate` method.
func Schemes() []string {
	return gates.Schemes(context.Background())
}
