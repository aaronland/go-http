package route

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestRouteRejectsNoncanonicalPaths(t *testing.T) {
	for _, end_anchored := range []bool{false, true} {
		calls := 0
		factory := func(ctx context.Context) (http.Handler, error) {
			calls++
			return http.FileServerFS(fstest.MapFS{
				"private/report.txt": {Data: []byte("confidential")},
			}), nil
		}

		h, err := RouteHandlerWithOptions(&RouteHandlerOptions{
			Handlers: map[string]RouteHandlerFunc{
				"/private/": tagHandler("authentication required"),
				"/":         factory,
			},
			EndAnchored: end_anchored,
		})

		if err != nil {
			t.Fatal(err)
		}

		for _, method := range []string{"GET", "POST", "CONNECT"} {
			for _, path := range []string{
				"/public/../private/report.txt",
				"/public/%2e%2e/private/report.txt",
				"/public%2f..%2fprivate/report.txt",
				"//private/report.txt",
				"/%2fprivate/report.txt",
				"/./private/report.txt",
				"/%2e/private/report.txt",
				"/private//report.txt",
				"/private/report.txt//",
				"/private%2freport.txt",
			} {
				rsp := httptest.NewRecorder()
				req := httptest.NewRequest(method, path, nil)
				h.ServeHTTP(rsp, req)

				if rsp.Code != http.StatusBadRequest {
					t.Fatalf("anchored %t, %s %s: got %d, want 400", end_anchored, method, path, rsp.Code)
				}
			}
		}

		if calls != 0 {
			t.Fatalf("initialized fallback %d times for rejected paths", calls)
		}

		rsp := serve(t, h, "GET", "", "/private/report.txt")

		if rsp.Body.String() != "authentication required" {
			t.Fatalf("protected route not selected: %q", rsp.Body.String())
		}
	}
}

func TestRoutePreservesEscapedSlashWildcard(t *testing.T) {
	for _, end_anchored := range []bool{false, true} {
		h, err := RouteHandlerWithOptions(&RouteHandlerOptions{
			Handlers: map[string]RouteHandlerFunc{
				"/files/{id}": func(ctx context.Context) (http.Handler, error) {
					return http.HandlerFunc(func(rsp http.ResponseWriter, req *http.Request) {
						rsp.Write([]byte(req.PathValue("id")))
					}), nil
				},
				"/": tagHandler("fallback"),
			},
			EndAnchored: end_anchored,
		})

		if err != nil {
			t.Fatal(err)
		}

		rsp := serve(t, h, "GET", "", "/files/a%2fb")

		if rsp.Code != http.StatusOK || rsp.Body.String() != "a/b" {
			t.Fatalf("anchored %t: got %d %q", end_anchored, rsp.Code, rsp.Body.String())
		}
	}
}

func TestCanonicalPath(t *testing.T) {
	for _, path := range []string{"", "/", "/private/", "/private/report.txt", "/files/a/b", "/files/a..b"} {
		if !isCanonicalPath(path) {
			t.Errorf("rejected canonical path %q", path)
		}
	}
}
