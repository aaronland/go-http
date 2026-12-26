package rewrite

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/net/html"
)

func baseRewriteHandler() http.Handler {

	fn := func(rsp http.ResponseWriter, req *http.Request) {
		rsp.Header().Set("Content-type", "text/html")
		rsp.Write([]byte(`<html><head><title>Test</title></head><body><p>hello world</p></body><html>`))
	}

	h := http.HandlerFunc(fn)
	return h
}

func TestRewriteHTMLHandler(t *testing.T) {

	var rewrite_func RewriteHTMLFunc

	rewrite_func = func(n *html.Node, wr io.Writer) {

		if n.Type == html.ElementNode && n.Data == "p" {
			n.FirstChild.Data = "HELLO WORLD"
		}

		for c := n.FirstChild; c != nil; c = c.NextSibling {
			rewrite_func(c, wr)
		}

	}

	rewrite_handler := baseRewriteHandler()

	rewrite_handler = RewriteHTMLHandler(rewrite_handler, rewrite_func)

	s := httptest.NewServer(rewrite_handler)
	defer s.Close()

	rsp, err := http.Get(s.URL)

	if err != nil {
		t.Fatalf("Failed to GET response, %v", err)
	}

	defer rsp.Body.Close()

	body, err := io.ReadAll(rsp.Body)

	if err != nil {
		t.Fatalf("Failed to read response, %v", err)
	}

	expected := `<html><head><title>Test</title></head><body><p>HELLO WORLD</p></body></html>`

	if string(body) != expected {
		t.Fatalf("Invalid output: '%s'", string(body))
	}

}
