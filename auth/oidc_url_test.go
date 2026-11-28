package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestOIDCSigninURLConstruction(t *testing.T) {

	var issuer string
	var discovery_path string

	mux := http.NewServeMux()

	mux.HandleFunc("/", func(rsp http.ResponseWriter, req *http.Request) {

		discovery_path = req.URL.Path

		json.NewEncoder(rsp).Encode(map[string]string{
			"issuer": issuer,
			// Existing parameters, some of which we also set, must not be duplicated.
			"authorization_endpoint": issuer + "/authorize?foo=bar&client_id=stale&state=stale&scope=stale",
			"token_endpoint":         issuer + "/token",
			"jwks_uri":               issuer + "/keys",
		})
	})

	idp := httptest.NewServer(mux)
	defer idp.Close()

	// An issuer with a path (and a trailing slash, which is trimmed).
	issuer = idp.URL + "/tenant/v2"

	uri := "oidc://?issuer=" + url.QueryEscape(issuer+"/") + "&client_id=cid&redirect_uri=" + url.QueryEscape("http://localhost/callback") +
		"&cookie_secret=0123456789abcdef0123456789abcdef&cookie_salt=salt1234&secure_cookies=false"

	a, err := NewOIDCAuthenticator(context.Background(), uri)

	if err != nil {
		t.Fatal(err)
	}

	oa := a.(*OIDCAuthenticator)

	rec := httptest.NewRecorder()
	oa.SigninHandler().ServeHTTP(rec, httptest.NewRequest("GET", "/signin", nil))

	if rec.Code != http.StatusFound {
		t.Fatalf("Unexpected status %d: %s", rec.Code, rec.Body.String())
	}

	if discovery_path != "/tenant/v2/.well-known/openid-configuration" {
		t.Fatalf("Unexpected discovery path %q", discovery_path)
	}

	loc, err := url.Parse(rec.Header().Get("Location"))

	if err != nil {
		t.Fatal(err)
	}

	if loc.Path != "/tenant/v2/authorize" {
		t.Fatalf("Unexpected authorization path %q", loc.Path)
	}

	q := loc.Query()

	for _, k := range []string{"client_id", "state", "scope", "response_type", "redirect_uri", "nonce", "code_challenge", "code_challenge_method"} {

		if len(q[k]) != 1 {
			t.Fatalf("Expected exactly one %q parameter, got %v", k, q[k])
		}
	}

	if q.Get("client_id") != "cid" || q.Get("state") == "stale" || q.Get("scope") == "stale" {
		t.Fatalf("Stale parameters not replaced: %v", q)
	}

	if q.Get("foo") != "bar" {
		t.Fatalf("Existing unrelated parameter dropped: %v", q)
	}

	if q.Get("redirect_uri") != "http://localhost/callback" {
		t.Fatalf("Unexpected redirect_uri %q", q.Get("redirect_uri"))
	}
}

func TestOIDCRejectsRelativeIssuer(t *testing.T) {

	uri := "oidc://?issuer=example.com&client_id=cid&redirect_uri=" + url.QueryEscape("http://localhost/callback") +
		"&cookie_secret=0123456789abcdef0123456789abcdef&cookie_salt=salt1234"

	_, err := NewOIDCAuthenticator(context.Background(), uri)

	if err == nil {
		t.Fatal("Expected an error for a non-absolute issuer")
	}
}
