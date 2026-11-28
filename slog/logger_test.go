package slog

import (
	"bytes"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTextLogger(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, nil))
}

func TestLoggerWithRequestNilEveryCall(t *testing.T) {

	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(newTextLogger(&buf))
	defer slog.SetDefault(old)

	for _, p := range []string{"/one", "/two", "/three"} {

		req := httptest.NewRequest("GET", p, nil)
		req.Header.Set("X-Real-Ip", "10.0.0.1")

		buf.Reset()
		LoggerWithRequest(req, nil).Info("hello")

		out := buf.String()

		for _, want := range []string{"path=" + p, "method=GET", `"remote addr"=`, `"user ip"=10.0.0.1`} {

			if !strings.Contains(out, want) {
				t.Fatalf("Request %s: missing %q in %q", p, want, out)
			}
		}
	}
}

func TestLoggerWithRequestRepeatedDoesNotDuplicate(t *testing.T) {

	var buf bytes.Buffer

	req := httptest.NewRequest("GET", "/a", nil)

	l := LoggerWithRequest(req, newTextLogger(&buf))
	l = LoggerWithRequest(req, l)
	l = LoggerWithRequest(req, l)

	l.Info("hi")

	if strings.Count(buf.String(), "method=") != 1 || strings.Count(buf.String(), "path=") != 1 {
		t.Fatalf("Duplicated attributes: %q", buf.String())
	}
}

func TestLoggerWithRequestReplacesAndKeepsExtras(t *testing.T) {

	var buf bytes.Buffer

	l := LoggerWithRequest(httptest.NewRequest("GET", "/first", nil), newTextLogger(&buf))
	l = l.With("extra", "yes").WithGroup("g")
	l = LoggerWithRequest(httptest.NewRequest("POST", "/second", nil), l)

	l.Info("hi", "k", "v")

	out := buf.String()

	if strings.Contains(out, "/first") || strings.Contains(out, "method=GET") {
		t.Fatalf("Old request attributes retained: %q", out)
	}

	for _, want := range []string{"path=/second", "method=POST", "extra=yes", "g.k=v"} {

		if !strings.Contains(out, want) {
			t.Fatalf("Missing %q in %q", want, out)
		}
	}

	if strings.Count(out, "method=") != 1 {
		t.Fatalf("Duplicated attributes: %q", out)
	}
}

func TestReadUserIP(t *testing.T) {

	req := httptest.NewRequest("GET", "/", nil)

	if ReadUserIP(req) != req.RemoteAddr {
		t.Fatal("Expected remote addr")
	}

	req.Header.Set("X-Forwarded-For", "1.1.1.1")

	if ReadUserIP(req) != "1.1.1.1" {
		t.Fatal("Expected X-Forwarded-For")
	}

	req.Header.Set("X-Real-Ip", "2.2.2.2")

	if ReadUserIP(req) != "2.2.2.2" {
		t.Fatal("Expected X-Real-Ip")
	}
}
