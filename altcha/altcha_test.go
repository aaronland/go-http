package altcha

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	altcha_lib "github.com/altcha-org/altcha-lib-go/v2"
)

var test_secret = strings.Repeat("a", 32)
var test_key_secret = strings.Repeat("b", 32)
var test_session_secret = strings.Repeat("c", 32)

func testURI(extra url.Values) string {

	q := url.Values{}
	q.Set("secret", test_secret)
	q.Set("session-secret", test_session_secret)
	q.Set("audience", "test")
	q.Set("cost", "1")

	for k := range extra {
		q.Set(k, extra.Get(k))
	}

	gate_uri := url.URL{
		Scheme:   "altcha",
		RawQuery: q.Encode(),
	}

	return gate_uri.String()
}

// routeURI returns the path of 'name' under the default prefix.
func routeURI(name string) string {
	prefix_uri := &url.URL{Path: DefaultPrefix}
	return prefix_uri.JoinPath(name).String()
}

func newTestGate(t *testing.T, extra url.Values) Gate {

	g, err := NewGate(context.Background(), testURI(extra))

	if err != nil {
		t.Fatalf("Failed to create gate, %v", err)
	}

	return g
}

// solve fetches a challenge from 'g' and returns a solved payload, as the widget would.
func solve(t *testing.T, g Gate) altcha_lib.Payload {

	rsp := httptest.NewRecorder()
	g.Handler().ServeHTTP(rsp, httptest.NewRequest(http.MethodGet, routeURI("challenge"), nil))

	var challenge altcha_lib.Challenge

	err := json.Unmarshal(rsp.Body.Bytes(), &challenge)

	if err != nil {
		t.Fatalf("Failed to unmarshal challenge, %v", err)
	}

	solution, err := altcha_lib.SolveChallenge(altcha_lib.SolveChallengeOptions{
		Challenge: challenge,
		DeriveKey: altcha_lib.DeriveKeyPBKDF2(),
	})

	if err != nil || solution == nil {
		t.Fatalf("Failed to solve challenge, %v", err)
	}

	return altcha_lib.Payload{Challenge: challenge, Solution: *solution}
}

func submit(t *testing.T, g Gate, payload altcha_lib.Payload) *httptest.ResponseRecorder {

	body, err := json.Marshal(payload)

	if err != nil {
		t.Fatalf("Failed to marshal payload, %v", err)
	}

	form := url.Values{"altcha": {base64.StdEncoding.EncodeToString(body)}}

	req := httptest.NewRequest(http.MethodPost, routeURI("verify"), strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	rsp := httptest.NewRecorder()
	g.Handler().ServeHTTP(rsp, req)

	return rsp
}

func requestWithCookie(c *http.Cookie) *http.Request {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.AddCookie(c)
	return req
}

func TestSession(t *testing.T) {

	modes := map[string]url.Values{
		"derive on verify": nil,
		"key signature":    {"key-secret": {test_key_secret}, "max-counter": {"10"}},
	}

	for name, extra := range modes {

		t.Run(name, func(t *testing.T) {

			g := newTestGate(t, extra)
			payload := solve(t, g)

			rsp := submit(t, g, payload)

			if rsp.Code != http.StatusNoContent {
				t.Fatalf("Unexpected status %d", rsp.Code)
			}

			c := rsp.Result().Cookies()[0]

			if c.Name != "altcha_session_test" || !c.Secure || !c.HttpOnly || c.MaxAge <= 0 {
				t.Fatalf("Unexpected cookie %v", c)
			}

			if !g.HasSession(requestWithCookie(c)) {
				t.Fatalf("Expected a session")
			}

			// Replaying a solution must not produce a session that ends any later.
			time.Sleep(1100 * time.Millisecond)

			replay := submit(t, g, payload).Result().Cookies()[0]

			if replay.Value != c.Value {
				t.Fatalf("Replaying a solution changed the session")
			}

			if submit(t, g, solve(t, g)).Result().Cookies()[0].Value == c.Value {
				t.Fatalf("Different challenges yielded the same session")
			}
		})
	}
}

func TestForgedSolutions(t *testing.T) {

	key_signature_params := url.Values{
		"key-secret":  {test_key_secret},
		"max-counter": {"10"},
	}

	modes := map[string]url.Values{
		"derive on verify": nil,
		"key signature":    key_signature_params,
	}

	for name, extra := range modes {

		g := newTestGate(t, extra)

		forgeries := map[string]func(*altcha_lib.Payload){
			"derived key": func(p *altcha_lib.Payload) { p.Solution.DerivedKey = strings.Repeat("00", 32) },
			"signature":   func(p *altcha_lib.Payload) { p.Challenge.Signature = strings.Repeat("00", 32) },
			"unsigned":    func(p *altcha_lib.Payload) { p.Challenge.Signature = "" },
			"parameters": func(p *altcha_lib.Payload) {
				p.Challenge.Parameters.Data = map[string]any{"aud": "test", "exp": time.Now().Add(1000 * time.Hour).Unix()}
			},
		}

		for label, forge := range forgeries {

			payload := solve(t, g)
			forge(&payload)

			rsp := submit(t, g, payload)

			if rsp.Code != http.StatusForbidden || len(rsp.Result().Cookies()) != 0 {
				t.Errorf("%s: forged %s was accepted, %d", name, label, rsp.Code)
			}
		}
	}
}

func TestAudienceAndExpiry(t *testing.T) {

	g := newTestGate(t, nil)
	other := newTestGate(t, url.Values{"audience": {"other"}})

	if submit(t, other, solve(t, g)).Code != http.StatusForbidden {
		t.Errorf("Solution for one audience was accepted by another")
	}

	now := time.Now()

	tests := map[string]struct {
		claims session_claims
		secret string
		ok     bool
	}{
		"valid":     {session_claims{1, "test", now.Unix() + 60, "id"}, test_session_secret, true},
		"expired":   {session_claims{1, "test", now.Unix() - 1, "id"}, test_session_secret, false},
		"audience":  {session_claims{1, "other", now.Unix() + 60, "id"}, test_session_secret, false},
		"version":   {session_claims{2, "test", now.Unix() + 60, "id"}, test_session_secret, false},
		"no id":     {session_claims{1, "test", now.Unix() + 60, ""}, test_session_secret, false},
		"wrong key": {session_claims{1, "test", now.Unix() + 60, "id"}, test_secret, false},
	}

	for name, tt := range tests {

		value, err := encodeSession(&tt.claims, tt.secret)

		if err != nil {
			t.Fatalf("Failed to encode session, %v", err)
		}

		req := requestWithCookie(&http.Cookie{Name: "altcha_session_test", Value: value})

		if g.HasSession(req) != tt.ok {
			t.Errorf("%s: expected %t", name, tt.ok)
		}
	}
}

func TestNewSessionCookie(t *testing.T) {

	g := newTestGate(t, url.Values{"domain": {"example.com"}}).(*ProofOfWorkGate)

	expires := time.Now().Add(time.Hour)

	c, err := g.NewSessionCookie(expires)

	if err != nil {
		t.Fatalf("Failed to create cookie, %v", err)
	}

	other, err := g.NewSessionCookie(expires)

	if err != nil || other.Value == c.Value {
		t.Errorf("Expected a distinct session, %v", err)
	}

	if !strings.Contains(c.String(), "; Domain=example.com;") || !g.HasSession(requestWithCookie(c)) {
		t.Errorf("Unexpected cookie %v", c)
	}

	_, err = g.NewSessionCookie(time.Now())

	if err == nil {
		t.Errorf("Expected an error for an expiry which is not in the future")
	}
}

func TestInvalidURIs(t *testing.T) {

	tests := map[string]url.Values{
		"no secret":         {"secret": {""}},
		"short secret":      {"secret": {"abc"}},
		"no session secret": {"session-secret": {""}},
		"reused secret":     {"session-secret": {test_secret}},
		"no audience":       {"audience": {""}},
		"algorithm":         {"algorithm": {"SCRYPT"}},
		"root prefix":       {"prefix": {"/"}},
		"wildcard prefix":   {"prefix": {"/{x}/"}},
		"domain":            {"domain": {"example.com; Path=/"}},
		"session ttl":       {"session-ttl": {"0s"}},
	}

	for name, extra := range tests {

		_, err := NewGate(context.Background(), testURI(extra))

		if err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestEnsureSessionHandler(t *testing.T) {

	g := newTestGate(t, nil)

	next := http.HandlerFunc(func(rsp http.ResponseWriter, req *http.Request) {
		rsp.Write([]byte("secret content"))
	})

	h := EnsureSessionHandlerWithOptions(g, next, &HandlerOptions{
		Exempt: func(req *http.Request) bool { return req.URL.Path == "/robots.txt" },
	})

	cookie := submit(t, g, solve(t, g)).Result().Cookies()[0]

	tests := []struct {
		name         string
		method       string
		path         string
		headers      map[string]string
		session      bool
		status       int
		content_type string
	}{
		{"navigation", "GET", "/", map[string]string{"Sec-Fetch-Mode": "navigate"}, false, 401, "text/html"},
		{"old browser", "GET", "/", map[string]string{"Accept": "text/html"}, false, 401, "text/html"},
		{"fetch", "GET", "/", map[string]string{"Sec-Fetch-Mode": "cors", "Accept": "text/html"}, false, 401, "application/json"},
		{"post", "POST", "/", map[string]string{"Accept": "text/html"}, false, 401, "application/json"},
		{"preflight", "OPTIONS", "/", map[string]string{"Access-Control-Request-Method": "GET"}, false, 401, "application/json"},
		{"exempt", "GET", "/robots.txt", nil, false, 200, "text/plain"},
		{"session", "GET", "/", nil, true, 200, "text/plain"},
	}

	for _, tt := range tests {

		req := httptest.NewRequest(tt.method, tt.path, nil)

		for k, v := range tt.headers {
			req.Header.Set(k, v)
		}

		if tt.session {
			req.AddCookie(cookie)
		}

		rsp := httptest.NewRecorder()
		h.ServeHTTP(rsp, req)

		res := rsp.Result()

		if res.StatusCode != tt.status || !strings.HasPrefix(res.Header.Get("Content-Type"), tt.content_type) {
			t.Errorf("%s: unexpected response %d %s", tt.name, res.StatusCode, res.Header.Get("Content-Type"))
		}

		if tt.status == 401 && strings.Contains(rsp.Body.String(), "secret content") {
			t.Errorf("%s: content leaked", tt.name)
		}
	}
}

func TestRateLimiter(t *testing.T) {

	l := newRateLimiter(2)
	start := time.Unix(6000, 0)

	tests := []struct {
		id     string
		offset time.Duration
		wait   time.Duration
	}{
		{"a", 0, 0},
		{"a", time.Second, 0},
		{"a", 15 * time.Second, 45 * time.Second},
		{"b", 15 * time.Second, 0},
		{"a", time.Minute, 0},
		// A request from the previous minute arriving late must not reset the counts.
		{"a", 59 * time.Second, 0},
		{"a", time.Minute, time.Minute},
	}

	for i, tt := range tests {

		wait := l.allow(tt.id, start.Add(tt.offset))

		if wait != tt.wait {
			t.Errorf("Request %d: unexpected wait %v", i, wait)
		}
	}
}

func TestRateLimitedHandler(t *testing.T) {

	g := newTestGate(t, url.Values{"rate-limit": {"1"}}).(*ProofOfWorkGate)

	// Stop the counts being reset if the clock minute changes during the test.
	g.limiter.minute = math.MaxInt64

	h := EnsureSessionHandler(g, http.HandlerFunc(func(rsp http.ResponseWriter, req *http.Request) {}))

	get := func(c *http.Cookie) *http.Response {
		rsp := httptest.NewRecorder()
		h.ServeHTTP(rsp, requestWithCookie(c))
		return rsp.Result()
	}

	first := submit(t, g, solve(t, g)).Result().Cookies()[0]
	second := submit(t, g, solve(t, g)).Result().Cookies()[0]

	if get(first).StatusCode != http.StatusOK {
		t.Fatalf("Expected the first request to be allowed")
	}

	res := get(first)

	if res.StatusCode != http.StatusTooManyRequests || res.Header.Get("Retry-After") == "" {
		t.Errorf("Expected the second request to be limited, %d", res.StatusCode)
	}

	if get(second).StatusCode != http.StatusOK {
		t.Errorf("Expected another session to have its own allowance")
	}
}

func TestAssets(t *testing.T) {

	g := newTestGate(t, nil)

	asset_names := []string{
		"altcha.min.js",
		"altcha.LICENSE.txt",
		"gate.js",
		"gate.css",
	}

	for _, name := range asset_names {

		rsp := httptest.NewRecorder()
		g.Handler().ServeHTTP(rsp, httptest.NewRequest(http.MethodGet, routeURI(name), nil))

		if rsp.Code != http.StatusOK {
			t.Errorf("%s: unexpected status %d", name, rsp.Code)
		}
	}
}
