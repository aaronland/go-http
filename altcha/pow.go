package altcha

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aaronland/go-http/v5/altcha/static"
	altcha_lib "github.com/altcha-org/altcha-lib-go/v2"
)

const (
	default_algorithm     = "PBKDF2/SHA-256"
	default_cost          = 5000
	default_max_counter   = 512
	default_challenge_ttl = 5 * time.Minute
	default_session_ttl   = 4 * time.Hour
	min_secret_length     = 32
	max_body_size         = 16 * 1024
	cookie_prefix         = "altcha_session_"
)

// The audience is used in a cookie name so it is limited to characters that are safe there.
var re_audience = regexp.MustCompile(`^[A-Za-z0-9_\-]+$`)

var re_prefix = regexp.MustCompile(`^/([A-Za-z0-9_\-.~]+/)+$`)

func init() {
	MustRegisterGate(context.Background(), "altcha", NewProofOfWorkGate)
}

// ProofOfWorkGate implements the `Gate` interface using ALTCHA (v2) proof-of-work challenges and signed
// session cookies. Solved challenges are not recorded so a solution may be submitted more than once, but
// every session it yields ends at the time fixed when the challenge was issued.
type ProofOfWorkGate struct {
	secret         string
	key_secret     string
	session_secret string
	audience       string
	algorithm      string
	derive_key     altcha_lib.DeriveKeyFunc
	cost           int
	max_counter    int
	challenge_ttl  time.Duration
	session_ttl    time.Duration
	secure         bool
	domain         string
	prefix         string
	limiter        *rate_limiter
}

// NewProofOfWorkGate returns a new `ProofOfWorkGate` instance. 'uri' is expected to take the form of:
//
//	altcha://?{PARAMETERS}
//
// Required parameters are:
//   - secret: the key used to sign challenges, at least 32 characters.
//   - session-secret: the key used to sign session cookies, at least 32 characters and different from secret.
//   - audience: the name of the service sessions are valid for, using letters, numbers, "-" and "_".
//
// Optional parameters are:
//   - key-secret: if set, verifying a solution requires only an HMAC, but issuing a challenge requires a key derivation.
//   - algorithm: "PBKDF2/SHA-256" (default), "PBKDF2/SHA-384", "PBKDF2/SHA-512", "SHA-256", "SHA-384" or "SHA-512".
//   - cost: the number of iterations for each key derivation (default 5000).
//   - max-counter: with key-secret, the largest number of derivations a client may need to try (default 512).
//   - challenge-ttl: how long a challenge may be solved for, as a `time.Duration` string (default "5m").
//   - session-ttl: how long a session lasts, as a `time.Duration` string (default "4h").
//   - secure: set to "false" to omit the cookie's Secure attribute, for local development over HTTP (default "true").
//   - prefix: the URL path the gate's routes are served from (default "/_altcha/").
//   - domain: the cookie's Domain attribute, to share sessions with other hosts in that domain. By default
//     the cookie is only sent to the host which set it.
//   - rate-limit: the number of requests each session may make in a clock minute. By default there is no limit.
func NewProofOfWorkGate(ctx context.Context, uri string) (Gate, error) {

	u, err := url.Parse(uri)

	if err != nil {
		// Do not include the error since it contains the URI and therefore the secrets.
		return nil, fmt.Errorf("Failed to parse gate URI")
	}

	q, err := url.ParseQuery(u.RawQuery)

	if err != nil {
		return nil, fmt.Errorf("Failed to parse gate URI query")
	}

	g := &ProofOfWorkGate{
		secret:         q.Get("secret"),
		key_secret:     q.Get("key-secret"),
		session_secret: q.Get("session-secret"),
		audience:       q.Get("audience"),
		algorithm:      default_algorithm,
		cost:           default_cost,
		max_counter:    default_max_counter,
		challenge_ttl:  default_challenge_ttl,
		session_ttl:    default_session_ttl,
		secure:         true,
		prefix:         DefaultPrefix,
	}

	if len(g.secret) < min_secret_length {
		return nil, fmt.Errorf("?secret= must be at least %d characters", min_secret_length)
	}

	if len(g.session_secret) < min_secret_length {
		return nil, fmt.Errorf("?session-secret= must be at least %d characters", min_secret_length)
	}

	if g.key_secret != "" && len(g.key_secret) < min_secret_length {
		return nil, fmt.Errorf("?key-secret= must be at least %d characters", min_secret_length)
	}

	// Anything that verifies cookies holds session-secret and must not be able to sign challenges.
	if g.session_secret == g.secret || g.session_secret == g.key_secret {
		return nil, fmt.Errorf("?session-secret= must be different from the other secrets")
	}

	if !re_audience.MatchString(g.audience) {
		return nil, fmt.Errorf("?audience= is required and may only contain letters, numbers, '-' and '_'")
	}

	if q.Has("algorithm") {
		g.algorithm = q.Get("algorithm")
	}

	switch g.algorithm {
	case "PBKDF2/SHA-256", "PBKDF2/SHA-384", "PBKDF2/SHA-512":
		g.derive_key = altcha_lib.DeriveKeyPBKDF2()
	case "SHA-256", "SHA-384", "SHA-512":
		g.derive_key = altcha_lib.DeriveKeySHA()
	default:
		return nil, fmt.Errorf("Unsupported ?algorithm=")
	}

	rate_limit := 0

	int_params := map[string]*int{
		"cost":        &g.cost,
		"max-counter": &g.max_counter,
		"rate-limit":  &rate_limit,
	}

	for key, ptr := range int_params {

		if !q.Has(key) {
			continue
		}

		v, err := strconv.Atoi(q.Get(key))

		if err != nil || v < 1 {
			return nil, fmt.Errorf("?%s= must be a positive integer", key)
		}

		*ptr = v
	}

	if rate_limit > 0 {
		g.limiter = newRateLimiter(rate_limit)
	}

	duration_params := map[string]*time.Duration{
		"challenge-ttl": &g.challenge_ttl,
		"session-ttl":   &g.session_ttl,
	}

	for key, ptr := range duration_params {

		if !q.Has(key) {
			continue
		}

		v, err := time.ParseDuration(q.Get(key))

		if err != nil || v < time.Second {
			return nil, fmt.Errorf("?%s= must be a duration of at least one second", key)
		}

		*ptr = v
	}

	if q.Has("secure") {

		v, err := strconv.ParseBool(q.Get("secure"))

		if err != nil {
			return nil, fmt.Errorf("?secure= must be a boolean")
		}

		g.secure = v
	}

	if q.Has("domain") {

		g.domain = q.Get("domain")

		c := &http.Cookie{Name: cookie_prefix, Domain: g.domain}

		if g.domain == "" || c.Valid() != nil {
			return nil, fmt.Errorf("?domain= is not a valid cookie domain")
		}
	}

	if q.Has("prefix") {
		g.prefix = q.Get("prefix")
	}

	if !re_prefix.MatchString(g.prefix) {
		return nil, fmt.Errorf("?prefix= must be a path, other than '/', which starts and ends with '/'")
	}

	return g, nil
}

// Prefix returns the URL path under which Handler is mounted.
func (g *ProofOfWorkGate) Prefix() string {
	return g.prefix
}

// HasSession returns true if the request carries a valid session cookie.
func (g *ProofOfWorkGate) HasSession(req *http.Request) bool {
	_, ok := g.SessionID(req)
	return ok
}

// SessionID returns the session ID, and true, if the request carries a valid session cookie.
func (g *ProofOfWorkGate) SessionID(req *http.Request) (string, bool) {

	now := time.Now()

	// A browser may send more than one cookie with the same name.
	for _, c := range req.CookiesNamed(cookie_prefix + g.audience) {

		id, ok := validSession(c.Value, g.session_secret, g.audience, now)

		if ok {
			return id, true
		}
	}

	return "", false
}

// RateLimit counts the request against its session's allowance. It returns zero if the request may proceed,
// which is always the case without a ?rate-limit= or a valid session, and otherwise how long to wait.
func (g *ProofOfWorkGate) RateLimit(req *http.Request) time.Duration {

	if g.limiter == nil {
		return 0
	}

	id, ok := g.SessionID(req)

	if !ok {
		return 0
	}

	return g.limiter.allow(id, time.Now())
}

// Handler returns the handler for "{prefix}challenge", "{prefix}verify" and the browser assets.
func (g *ProofOfWorkGate) Handler() http.Handler {

	mux := http.NewServeMux()

	prefix_uri := &url.URL{Path: g.prefix}
	challenge_path := prefix_uri.JoinPath("challenge").Path
	verify_path := prefix_uri.JoinPath("verify").Path

	mux.HandleFunc("GET "+challenge_path, g.serveChallenge)
	mux.HandleFunc("POST "+verify_path, g.serveVerify)

	assets := http.StripPrefix(g.prefix, http.FileServerFS(static.FS))

	asset_names := []string{
		"altcha.min.js",
		"altcha.LICENSE.txt",
		"gate.js",
		"gate.css",
	}

	for _, name := range asset_names {
		asset_path := prefix_uri.JoinPath(name).Path
		mux.Handle("GET "+asset_path, assets)
	}

	return mux
}

func (g *ProofOfWorkGate) newChallenge() (altcha_lib.Challenge, error) {

	now := time.Now()
	expires := now.Add(g.challenge_ttl)

	opts := altcha_lib.CreateChallengeOptions{
		Algorithm:           g.algorithm,
		Cost:                g.cost,
		ExpiresAt:           &expires,
		HMACSignatureSecret: g.secret,
		// The end of the session is fixed (and signed) now so that replaying a solution cannot extend it.
		Data: map[string]any{
			"aud": g.audience,
			"exp": now.Add(g.session_ttl).Unix(),
		},
	}

	if g.key_secret != "" {

		n, err := rand.Int(rand.Reader, big.NewInt(int64(g.max_counter)))

		if err != nil {
			return altcha_lib.Challenge{}, fmt.Errorf("Failed to generate counter, %w", err)
		}

		counter := int(n.Int64())

		opts.Counter = &counter
		opts.DeriveKey = g.derive_key
		opts.HMACKeySignatureSecret = g.key_secret
	}

	return altcha_lib.CreateChallenge(opts)
}

func (g *ProofOfWorkGate) serveChallenge(rsp http.ResponseWriter, req *http.Request) {

	rsp.Header().Set("Cache-Control", "no-store")

	challenge, err := g.newChallenge()

	if err != nil {
		slog.Error("Failed to create ALTCHA challenge", "error", err)
		http.Error(rsp, "Internal server error", http.StatusInternalServerError)
		return
	}

	rsp.Header().Set("Content-Type", "application/json")

	err = json.NewEncoder(rsp).Encode(challenge)

	if err != nil {
		slog.Debug("Failed to write ALTCHA challenge", "error", err)
	}
}

func (g *ProofOfWorkGate) serveVerify(rsp http.ResponseWriter, req *http.Request) {

	rsp.Header().Set("Cache-Control", "no-store")

	req.Body = http.MaxBytesReader(rsp, req.Body, max_body_size)

	id, expires, err := g.verifyPayload(req.PostFormValue("altcha"))

	if err != nil {
		slog.Debug("Failed to verify ALTCHA payload", "error", err)
		http.Error(rsp, "Invalid solution", http.StatusForbidden)
		return
	}

	cookie, err := g.newSessionCookie(id, time.Unix(expires, 0))

	if err != nil {
		slog.Error("Failed to create ALTCHA session cookie", "error", err)
		http.Error(rsp, "Internal server error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(rsp, cookie)
	rsp.WriteHeader(http.StatusNoContent)
}

// NewSessionCookie returns a signed session cookie, with a new random session ID, which is valid until
// 'expires'. It does not check for a solved challenge, so callers must only use it for clients they have
// already decided to let in.
func (g *ProofOfWorkGate) NewSessionCookie(expires time.Time) (*http.Cookie, error) {
	return g.newSessionCookie(rand.Text(), expires)
}

func (g *ProofOfWorkGate) newSessionCookie(id string, expires time.Time) (*http.Cookie, error) {

	// A MaxAge of zero would omit the attribute rather than expire the cookie.
	max_age := int(expires.Unix() - time.Now().Unix())

	if max_age <= 0 {
		return nil, fmt.Errorf("Session expiry must be in the future")
	}

	claims := &session_claims{
		Version:   session_version,
		Audience:  g.audience,
		Expires:   expires.Unix(),
		SessionID: id,
	}

	value, err := encodeSession(claims, g.session_secret)

	if err != nil {
		return nil, fmt.Errorf("Failed to encode session, %w", err)
	}

	c := &http.Cookie{
		Name:     cookie_prefix + g.audience,
		Value:    value,
		Path:     "/",
		Domain:   g.domain,
		MaxAge:   max_age,
		Secure:   g.secure,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}

	return c, nil
}

// verifyPayload checks a payload submitted by the ALTCHA widget and returns the ID of the session it grants
// and the time, in Unix seconds, at which that session ends. The ID is the challenge's (signed) nonce so
// that submitting a solution again yields the same session.
func (g *ProofOfWorkGate) verifyPayload(str_payload string) (string, int64, error) {

	if strings.TrimSpace(str_payload) == "" {
		return "", 0, fmt.Errorf("Missing payload")
	}

	body, err := base64.StdEncoding.DecodeString(str_payload)

	if err != nil {
		return "", 0, fmt.Errorf("Failed to decode payload, %w", err)
	}

	var payload altcha_lib.Payload

	err = json.Unmarshal(body, &payload)

	if err != nil {
		return "", 0, fmt.Errorf("Failed to unmarshal payload, %w", err)
	}

	result, err := altcha_lib.VerifySolution(altcha_lib.VerifySolutionOptions{
		Challenge:              payload.Challenge,
		Solution:               payload.Solution,
		DeriveKey:              g.derive_key,
		HMACSignatureSecret:    g.secret,
		HMACKeySignatureSecret: g.key_secret,
	})

	if err != nil {
		return "", 0, fmt.Errorf("Failed to verify solution, %w", err)
	}

	if !result.Verified {
		return "", 0, fmt.Errorf("Solution was not verified")
	}

	data := payload.Challenge.Parameters.Data

	aud, _ := data["aud"].(string)

	if aud != g.audience {
		return "", 0, fmt.Errorf("Challenge was issued for a different audience")
	}

	exp, _ := data["exp"].(float64)

	if int64(exp) <= time.Now().Unix() {
		return "", 0, fmt.Errorf("Session has already ended")
	}

	return payload.Challenge.Parameters.Nonce, int64(exp), nil
}
