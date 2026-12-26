package altcha

import (
	"bytes"
	_ "embed"
	"html/template"
	"log/slog"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed page.html
var page_html string

var page_template = template.Must(template.New("altcha").Parse(page_html))

// PageVars are the variables passed to the template used to render the challenge page.
type PageVars struct {
	WidgetURL     string
	ScriptURL     string
	StylesheetURL string
	ChallengeURL  string
	VerifyURL     string
}

// HandlerOptions configures the middleware returned by `EnsureSessionHandlerWithOptions`.
type HandlerOptions struct {
	// Exempt is an optional function which returns true for requests that do not require a session.
	Exempt func(*http.Request) bool
	// PageTemplate is an optional replacement for the default challenge page. It is executed with a `PageVars`.
	PageTemplate *template.Template
}

// EnsureSessionHandler wraps 'next' with middleware requiring a session from 'gate'.
func EnsureSessionHandler(gate Gate, next http.Handler) http.Handler {
	return EnsureSessionHandlerWithOptions(gate, next, &HandlerOptions{})
}

// EnsureSessionHandlerWithOptions wraps 'next' with middleware requiring a session from 'gate'. Requests
// without one receive a "401 Unauthorized" response: a challenge page for browser navigations and a JSON
// error for everything else. The gate's own routes (`Gate.Handler`) need to be mounted separately.
// Requests which exceed the gate's rate limit receive "429 Too Many Requests".
//
// CORS preflight requests are not exempt, so any CORS handler needs to wrap this one rather than 'next'.
func EnsureSessionHandlerWithOptions(gate Gate, next http.Handler, opts *HandlerOptions) http.Handler {

	t := opts.PageTemplate

	if t == nil {
		t = page_template
	}

	prefix_uri := &url.URL{Path: gate.Prefix()}

	vars := PageVars{
		WidgetURL:     prefix_uri.JoinPath("altcha.min.js").String(),
		ScriptURL:     prefix_uri.JoinPath("gate.js").String(),
		StylesheetURL: prefix_uri.JoinPath("gate.css").String(),
		ChallengeURL:  prefix_uri.JoinPath("challenge").String(),
		VerifyURL:     prefix_uri.JoinPath("verify").String(),
	}

	// A null gate should leave responses exactly as they were.
	_, is_null := gate.(*NullGate)

	if is_null {
		return next
	}

	fn := func(rsp http.ResponseWriter, req *http.Request) {

		if opts.Exempt != nil && opts.Exempt(req) {
			next.ServeHTTP(rsp, req)
			return
		}

		if gate.HasSession(req) {
			wait := gate.RateLimit(req)

			if wait > 0 {
				tooManyRequests(rsp, req, wait)
				return
			}

			// Keep shared caches from serving gated content to others. 'next' may override this.
			rsp.Header().Set("Cache-Control", "private")
			rsp.Header().Add("Vary", "Cookie")
			next.ServeHTTP(rsp, req)
			return
		}

		rsp.Header().Set("Cache-Control", "no-store")

		if !isNavigation(req) {
			rsp.Header().Set("Content-Type", "application/json")
			rsp.WriteHeader(http.StatusUnauthorized)
			rsp.Write([]byte(`{"error":"altcha session required"}` + "\n"))
			return
		}

		var buf bytes.Buffer

		err := t.Execute(&buf, vars)

		if err != nil {
			slog.Error("Failed to render ALTCHA challenge page", "error", err)
			http.Error(rsp, "Internal server error", http.StatusInternalServerError)
			return
		}

		rsp.Header().Set("Content-Type", "text/html; charset=utf-8")
		rsp.WriteHeader(http.StatusUnauthorized)
		rsp.Write(buf.Bytes())
	}

	return http.HandlerFunc(fn)
}

func tooManyRequests(rsp http.ResponseWriter, req *http.Request, wait time.Duration) {

	rsp.Header().Set("Cache-Control", "no-store")
	rsp.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(wait.Seconds()))))

	if isNavigation(req) {
		http.Error(rsp, "Too many requests. Please wait a moment and try again.", http.StatusTooManyRequests)
		return
	}

	rsp.Header().Set("Content-Type", "application/json")
	rsp.WriteHeader(http.StatusTooManyRequests)
	rsp.Write([]byte(`{"error":"altcha rate limit exceeded"}` + "\n"))
}

// isNavigation returns true if 'req' appears to be a browser loading a page, which can display the challenge.
func isNavigation(req *http.Request) bool {

	if req.Method != http.MethodGet && req.Method != http.MethodHead {
		return false
	}

	mode := req.Header.Get("Sec-Fetch-Mode")

	if mode != "" {
		return mode == "navigate"
	}

	return strings.Contains(req.Header.Get("Accept"), "text/html")
}
