package crumb

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestNewEncryptedCrumbRequiresKey(t *testing.T) {

	ctx := context.Background()

	uri := fmt.Sprintf("encrypted://?extra=x&separator=:&ttl=10&secret=%s", strings.Repeat("a", 16))

	if _, err := NewEncryptedCrumb(ctx, uri); err == nil {
		t.Fatal("Expected error for missing key")
	}

	if _, err := NewEncryptedCrumb(ctx, uri+"&key="); err == nil {
		t.Fatal("Expected error for empty key")
	}

	if _, err := NewEncryptedCrumb(ctx, uri+"&key=k"); err != nil {
		t.Fatalf("Unexpected error, %v", err)
	}
}

func TestNewEncryptedCrumbInsecureWarns(t *testing.T) {

	var buf bytes.Buffer

	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	ctx := context.Background()

	uri := fmt.Sprintf("encrypted://?extra=x&separator=:&ttl=10&secret=%s", strings.Repeat("a", 16))

	if _, err := NewEncryptedCrumbInsecure(ctx, uri); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(buf.String(), "level=WARN") {
		t.Fatalf("Expected warning, got %q", buf.String())
	}

	buf.Reset()

	if _, err := NewEncryptedCrumbInsecure(ctx, uri+"&key=k"); err != nil {
		t.Fatal(err)
	}

	if buf.Len() != 0 {
		t.Fatalf("Unexpected log output %q", buf.String())
	}
}
