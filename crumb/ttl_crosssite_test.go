package crumb

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestNewEncryptedCrumbRejectsNonPositiveTTL(t *testing.T) {

	ctx := context.Background()

	for _, ttl := range []string{"0", "-1"} {

		uri := fmt.Sprintf("encrypted://?extra=x&separator=:&ttl=%s&secret=%s", ttl, strings.Repeat("a", 16))

		if _, err := NewEncryptedCrumb(ctx, uri); err == nil {
			t.Errorf("ttl=%s should be rejected", ttl)
		}
	}
}

func TestEnsureCrumbHandlerRejectsCrossSite(t *testing.T) {

	cr := newTestEncryptedCrumb(t, 60)

	called := false

	next := http.HandlerFunc(func(rsp http.ResponseWriter, req *http.Request) {
		called = true
	})

	h := EnsureCrumbHandler(cr, next)

	get := httptest.NewRequest("GET", "/form", nil)
	crumb_var, err := cr.Generate(get)

	if err != nil {
		t.Fatal(err)
	}

	body := url.Values{"crumb": {crumb_var}}.Encode()

	post := func(site string) *httptest.ResponseRecorder {

		req := httptest.NewRequest("POST", "/form", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

		if site != "" {
			req.Header.Set("Sec-Fetch-Site", site)
		}

		rsp := httptest.NewRecorder()
		h.ServeHTTP(rsp, req)
		return rsp
	}

	if rsp := post("cross-site"); rsp.Code != http.StatusForbidden || called {
		t.Fatalf("cross-site POST got %d (called=%v)", rsp.Code, called)
	}

	if rsp := post("same-origin"); rsp.Code != http.StatusOK || !called {
		t.Fatalf("same-origin POST got %d (called=%v)", rsp.Code, called)
	}
}
