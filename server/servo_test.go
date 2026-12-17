//go:build darwin || linux

package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

const testServoToken = "0123456789abcdef0123456789abcdef" +
	"0123456789abcdef0123456789abcdef"

func newTestServoServer(t *testing.T) (*ServoServer, *os.File, *os.File) {

	t.Helper()

	inputReader, inputWriter, err := os.Pipe()

	if err != nil {
		t.Fatal(err)
	}

	outputReader, outputWriter, err := os.Pipe()

	if err != nil {
		inputReader.Close()
		inputWriter.Close()
		t.Fatal(err)
	}

	t.Cleanup(func() {
		inputReader.Close()
		inputWriter.Close()
		outputReader.Close()
		outputWriter.Close()
	})

	input := &servoPipe{
		file: inputReader,
	}

	s, err := newServoServer(
		context.Background(),
		input,
		outputWriter,
	)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		s.Close()
	})

	return s, inputWriter, outputReader
}

func TestServoServerRegistration(t *testing.T) {

	ctx := context.Background()

	s, err := NewServer(ctx, "servo://")

	if err != nil {
		t.Fatal(err)
	}

	srv, ok := s.(*ServoServer)

	if !ok {
		t.Fatalf("Unexpected server type %T", s)
	}

	defer srv.Close()

	if srv.Address() == "" {
		t.Fatal("Missing server address")
	}
}

func TestServoServerAddress(t *testing.T) {

	s, _, _ := newTestServoServer(t)

	u, err := url.Parse(s.Address())

	if err != nil {
		t.Fatal(err)
	}

	if u.Scheme != "http" {
		t.Fatalf("Unexpected scheme %q", u.Scheme)
	}

	if u.Hostname() != "127.0.0.1" {
		t.Fatalf("Unexpected hostname %q", u.Hostname())
	}

	if u.Port() == "" || u.Port() == "0" {
		t.Fatalf("Invalid port %q", u.Port())
	}
}

func TestServoServerReadToken(t *testing.T) {

	s, parent, _ := newTestServoServer(t)

	_, err := io.WriteString(parent, testServoToken+"\n")

	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Second,
	)

	defer cancel()

	err = s.readToken(ctx)

	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Equal(s.token, []byte(testServoToken)) {
		t.Fatal("Unexpected authentication token")
	}
}

func TestServoServerInvalidToken(t *testing.T) {

	tests := []struct {
		name  string
		token string
	}{
		{
			name:  "empty",
			token: "",
		},
		{
			name:  "short",
			token: "abc\n",
		},
		{
			name:  "invalid hexadecimal",
			token: strings.Repeat("z", 64) + "\n",
		},
		{
			name:  "invalid terminator",
			token: testServoToken + "!",
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			s, parent, _ := newTestServoServer(t)

			_, err := io.WriteString(parent, tt.token)

			if err != nil {
				t.Fatal(err)
			}

			parent.Close()

			err = s.readToken(context.Background())

			if err == nil {
				t.Fatal("Expected invalid token error")
			}
		})
	}
}

func TestServoServerHandshakeTimeout(t *testing.T) {

	s, _, _ := newTestServoServer(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		100*time.Millisecond,
	)

	defer cancel()

	err := s.readToken(ctx)

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Expected deadline exceeded, got %v", err)
	}
}

func TestServoServerAuthentication(t *testing.T) {

	tests := []struct {
		name   string
		tokens []string
		status int
	}{
		{
			name:   "missing token",
			status: http.StatusForbidden,
		},
		{
			name:   "incorrect token",
			tokens: []string{"incorrect"},
			status: http.StatusForbidden,
		},
		{
			name:   "duplicate token",
			tokens: []string{testServoToken, testServoToken},
			status: http.StatusForbidden,
		},
		{
			name:   "valid token",
			tokens: []string{testServoToken},
			status: http.StatusOK,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			s, _, _ := newTestServoServer(t)

			s.token = []byte(testServoToken)

			handler := http.HandlerFunc(
				func(rsp http.ResponseWriter, req *http.Request) {

					if req.Header.Get(servoTokenHeader) != "" {
						t.Error("Backend token exposed to handler")
					}

					rsp.WriteHeader(http.StatusOK)
				},
			)

			req := httptest.NewRequest(
				http.MethodGet,
				"/test",
				nil,
			)

			for _, token := range tt.tokens {
				req.Header.Add(servoTokenHeader, token)
			}

			rsp := httptest.NewRecorder()

			s.authenticate(handler).ServeHTTP(rsp, req)

			if rsp.Code != tt.status {
				t.Fatalf(
					"Expected status %d, got %d",
					tt.status,
					rsp.Code,
				)
			}
		})
	}
}

func TestServoServerLifecycle(t *testing.T) {

	tests := []struct {
		name         string
		cancelParent bool
	}{
		{
			name:         "parent EOF",
			cancelParent: true,
		},
		{
			name:         "context cancellation",
			cancelParent: false,
		},
	}

	for _, tt := range tests {

		t.Run(tt.name, func(t *testing.T) {

			s, parent, output := newTestServoServer(t)

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			handler := http.HandlerFunc(
				func(rsp http.ResponseWriter, req *http.Request) {
					io.WriteString(rsp, "Hello Servo")
				},
			)

			done := make(chan error, 1)

			go func() {
				done <- s.ListenAndServe(ctx, handler)
			}()

			_, err := io.WriteString(parent, testServoToken+"\n")

			if err != nil {
				t.Fatal(err)
			}

			err = output.SetReadDeadline(
				time.Now().Add(2 * time.Second),
			)

			if err != nil {
				t.Fatal(err)
			}

			var ready servoReadyMessage

			err = json.NewDecoder(output).Decode(&ready)

			if err != nil {
				t.Fatal(err)
			}

			if ready.Status != "ready" {
				t.Fatalf("Unexpected status %q", ready.Status)
			}

			if ready.Protocol != servoProtocolVersion {
				t.Fatalf("Unexpected protocol %d", ready.Protocol)
			}

			if ready.Port == 0 {
				t.Fatal("Missing listening port")
			}

			req, err := http.NewRequestWithContext(
				ctx,
				http.MethodGet,
				s.Address()+"/test",
				nil,
			)

			if err != nil {
				t.Fatal(err)
			}

			req.Header.Set(servoTokenHeader, testServoToken)

			client := &http.Client{
				Timeout: 2 * time.Second,
			}

			rsp, err := client.Do(req)

			if err != nil {
				t.Fatal(err)
			}

			body, err := io.ReadAll(rsp.Body)
			rsp.Body.Close()

			if err != nil {
				t.Fatal(err)
			}

			if rsp.StatusCode != http.StatusOK {
				t.Fatalf("Unexpected HTTP status %d", rsp.StatusCode)
			}

			if string(body) != "Hello Servo" {
				t.Fatalf("Unexpected response %q", body)
			}

			if tt.cancelParent {
				parent.Close()
			} else {
				cancel()
			}

			select {
			case err := <-done:

				if err != nil {
					t.Fatal(err)
				}

			case <-time.After(2 * time.Second):

				t.Fatal("Timed out waiting for server shutdown")
			}
		})
	}
}
