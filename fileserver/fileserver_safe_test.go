package fileserver

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestFileServerHidesDotfilesListingsAndSymlinks(t *testing.T) {

	root := newTestRoot(t)

	if err := os.WriteFile(filepath.Join(root, ".env"), []byte("SECRET"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, ".git"), 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("SECRET"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, "listed"), 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "listed", "a.txt"), []byte("a"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.Mkdir(filepath.Join(root, "site"), 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(root, "site", "index.html"), []byte("INDEX"), 0644); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join(filepath.Dir(root), "secret.txt"), filepath.Join(root, "link.txt")); err != nil {
		t.Skipf("symlinks unavailable, %v", err)
	}

	h, err := NewFileServerHandler(&FileServerOptions{Root: root})

	if err != nil {
		t.Fatal(err)
	}

	tests := map[string]int{
		"/hello.txt":        http.StatusOK,
		"/site/":            http.StatusOK,
		"/.env":             http.StatusNotFound,
		"/.git/config":      http.StatusNotFound,
		"/.git/":            http.StatusNotFound,
		"/listed/":          http.StatusNotFound,
		"/listed/a.txt":     http.StatusOK,
		"/":                 http.StatusNotFound,
		"/link.txt":         http.StatusNotFound,
		"/site/../.env":     http.StatusNotFound,
		"/%2e%2e/secret":    http.StatusNotFound,
		"/.%2fenv":          http.StatusNotFound,
		"/listed/..%2f.env": http.StatusNotFound,
	}

	for path, want := range tests {

		rsp := httptest.NewRecorder()
		h.ServeHTTP(rsp, httptest.NewRequest("GET", path, nil))

		if rsp.Code != want {
			t.Errorf("%s: got %d, want %d", path, rsp.Code, want)
		}

		if rsp.Code == http.StatusOK && (rsp.Body.String() == "SECRET" || rsp.Body.String() == "TOPSECRET") {
			t.Errorf("%s: leaked %q", path, rsp.Body.String())
		}
	}
}

func TestFileServerCORSRequiresOrigins(t *testing.T) {

	for _, origins := range [][]string{nil, {}, {""}, {" "}} {

		_, err := NewFileServerHandler(&FileServerOptions{
			Root:        newTestRoot(t),
			EnableCORS:  true,
			CORSOrigins: origins,
		})

		if err == nil {
			t.Errorf("Expected error for origins %q", origins)
		}
	}
}
