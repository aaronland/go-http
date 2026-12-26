package altcha

import (
	"context"
	"testing"
)

func TestDebugGate(t *testing.T) {

	ctx := context.Background()

	gate, err := NewGate(ctx, "debug://?secret=ignored")

	if err != nil {
		t.Fatalf("Failed to create debug gate, %v", err)
	}

	g := gate.(*ProofOfWorkGate)

	if g.audience != "debug" || g.secure {
		t.Fatalf("Unexpected defaults, audience '%s' secure %t", g.audience, g.secure)
	}

	other, err := NewGate(ctx, "debug://?audience=example&secure=true")

	if err != nil {
		t.Fatalf("Failed to create debug gate, %v", err)
	}

	o := other.(*ProofOfWorkGate)

	if o.audience != "example" || !o.secure {
		t.Fatalf("Parameters were not preserved, audience '%s' secure %t", o.audience, o.secure)
	}

	if g.secret == o.secret || g.session_secret == o.session_secret {
		t.Fatalf("Expected each gate to have its own secrets")
	}
}
