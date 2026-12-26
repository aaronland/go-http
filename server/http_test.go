package server

import (
	"context"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func testHandler() http.Handler {

	fn := func(rsp http.ResponseWriter, req *http.Request) {
		rsp.Write([]byte("Hello world"))
	}

	h := http.HandlerFunc(fn)
	return h
}

func TestHTTPServer(t *testing.T) {

	ctx := context.Background()

	// Reserve a free port so that tests in other packages can't collide with this one.
	listener, err := net.Listen("tcp", "127.0.0.1:0")

	if err != nil {
		t.Fatalf("Failed to find a free port, %v", err)
	}

	addr := listener.Addr().String()
	listener.Close()

	server_uri := url.URL{
		Scheme: "http",
		Host:   addr,
	}

	s, err := NewServer(ctx, server_uri.String())

	if err != nil {
		t.Fatalf("Failed to create server, %v", err)
	}

	go func() {
		err := s.ListenAndServe(ctx, testHandler())

		if err != nil {
			log.Fatalf("Failed to start server, %v", err)
		}
	}()

	var rsp *http.Response

	// Wait for the server to start listening.
	for range 100 {

		rsp, err = http.Get(server_uri.String())

		if err == nil {
			break
		}

		time.Sleep(10 * time.Millisecond)
	}

	if err != nil {
		t.Fatalf("Failed to GET request, %v", err)
	}

	defer rsp.Body.Close()

	body, err := io.ReadAll(rsp.Body)

	if err != nil {
		t.Fatalf("Failed to read response, %v", err)
	}

	if string(body) != "Hello world" {
		t.Fatalf("Unexpected response")
	}

}
