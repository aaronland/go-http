// Command example starts a web server whose only page is protected by an `altcha.Gate`.
package main

import (
	"context"
	"crypto/rand"
	"log"
	"net/http"

	"github.com/aaronland/go-http/v5/altcha"
	"github.com/aaronland/go-http/v5/server"
	"github.com/sfomuseum/go-flags/flagset"
)

func main() {

	var server_uri string
	var gate_uri string

	fs := flagset.NewFlagSet("altcha")

	fs.StringVar(&server_uri, "server-uri", "http://localhost:8080", "A valid aaronland/go-http/v5/server URI.")
	fs.StringVar(&gate_uri, "gate-uri", "", "A valid aaronland/go-http/v5/altcha URI. If empty, one with random secrets for local (HTTP) development is used.")

	flagset.Parse(fs)

	err := flagset.SetFlagsFromEnvVars(fs, "AARONLAND")

	if err != nil {
		log.Fatalf("Failed to set flags from environment variables, %v", err)
	}

	if gate_uri == "" {
		gate_uri = "altcha://?audience=example&secure=false&secret=" + rand.Text() + rand.Text() + "&session-secret=" + rand.Text() + rand.Text()
	}

	ctx := context.Background()

	gate, err := altcha.NewGate(ctx, gate_uri)

	if err != nil {
		log.Fatalf("Failed to create gate, %v", err)
	}

	app := http.HandlerFunc(func(rsp http.ResponseWriter, req *http.Request) {
		rsp.Write([]byte("Hello world"))
	})

	mux := http.NewServeMux()
	mux.Handle(gate.Prefix(), gate.Handler())
	mux.Handle("/", altcha.EnsureSessionHandler(gate, app))

	s, err := server.NewServer(ctx, server_uri)

	if err != nil {
		log.Fatalf("Failed to create server, %v", err)
	}

	log.Printf("Listening for requests on %s", s.Address())

	err = s.ListenAndServe(ctx, mux)

	if err != nil {
		log.Fatalf("Failed to serve requests, %v", err)
	}
}
