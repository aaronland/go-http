package rewrite

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func baseAppendHandler() http.Handler {

	fn := func(rsp http.ResponseWriter, req *http.Request) {
		rsp.Header().Set("Content-type", "text/html")
		rsp.Write([]byte(`<html><head><title>Test</title></head><body>Hello world</body><html>`))
	}

	h := http.HandlerFunc(fn)
	return h
}

func TestAppendHTMLHandler(t *testing.T) {

	append_opts := &AppendResourcesOptions{
		JavaScript:     []string{"test.js"},
		Stylesheets:    []string{"test.css"},
		DataAttributes: map[string]string{"example": "example"},
	}

	append_handler := baseAppendHandler()

	append_handler = AppendResourcesHandler(append_handler, append_opts)

	s := httptest.NewServer(append_handler)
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

	expected := `<html><head><title>Test</title><script type="text/javascript" src="test.js"></script><link type="text/css" rel="stylesheet" href="test.css"/></head><body data-example="example">Hello world</body></html>`

	if string(body) != expected {
		t.Fatalf("Invalid output: '%s'", string(body))
	}

}

func TestAppendHTMLHandlerWithJavaScriptAtEOF(t *testing.T) {

	append_opts := &AppendResourcesOptions{
		JavaScript:            []string{"test.js"},
		Stylesheets:           []string{"test.css"},
		DataAttributes:        map[string]string{"example": "example"},
		AppendJavaScriptAtEOF: true,
	}

	append_handler := baseAppendHandler()

	append_handler = AppendResourcesHandler(append_handler, append_opts)

	s := httptest.NewServer(append_handler)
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

	expected := `<html><head><title>Test</title><link type="text/css" rel="stylesheet" href="test.css"/></head><body data-example="example">Hello world</body><script type="text/javascript" src="test.js"></script></html>`

	if string(body) != expected {
		t.Fatalf("Invalid output: '%s'", string(body))
	}

}
