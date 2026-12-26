package altcha

import (
	"context"
	"crypto/rand"
	"fmt"
	"log/slog"	
	"net/url"
)

const default_debug_audience = "debug"

func init() {
	MustRegisterGate(context.Background(), "debug", NewDebugGate)
}

// NewDebugGate returns a new `ProofOfWorkGate` instance with randomly generated secrets, for local
// development. 'uri' is expected to take the form of:
//
//	debug://?{PARAMETERS}
//
// Parameters are the same as those for `NewProofOfWorkGate` except that "secret" and "session-secret" are
// always replaced, "audience" defaults to "debug" and "secure" defaults to "false". Sessions do not survive
// a restart and are not shared between servers.
func NewDebugGate(ctx context.Context, uri string) (Gate, error) {

	u, err := url.Parse(uri)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse gate URI")
	}

	q, err := url.ParseQuery(u.RawQuery)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse gate URI query")
	}

	if !q.Has("audience") {
		q.Set("audience", default_debug_audience)
	}

	if !q.Has("secure") {
		q.Set("secure", "false")
	}

	// Each call to rand.Text returns 26 characters which is less than the minimum secret length.
	q.Set("secret", rand.Text()+rand.Text())
	q.Set("session-secret", rand.Text()+rand.Text())

	altcha_uri := url.URL{
		Scheme:   "altcha",
		RawQuery: q.Encode(),
	}

	slog.Warn("Ephemeral debug altcha:// URI in use")
	return NewProofOfWorkGate(ctx, altcha_uri.String())
}
