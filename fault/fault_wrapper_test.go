package fault

import (
	"fmt"
	"html/template"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func okHandler() http.Handler {

	fn := func(rsp http.ResponseWriter, req *http.Request) {
	}

	return http.HandlerFunc(fn)
}

func errorHandler() http.Handler {

	fn := func(rsp http.ResponseWriter, req *http.Request) {

		err := fmt.Errorf("SAD FACE")
		code := 999

		AssignError(req, err, code)
		rsp.WriteHeader(http.StatusBadRequest)

	}

	return http.HandlerFunc(fn)
}

func TestFaultHandlerWrapper(t *testing.T) {

	fault_t, err := template.New("fault").Parse(`{{ .Status }} {{ .Error }}`)

	if err != nil {
		t.Fatalf("Failed to parse template, %v", err)
	}

	fw := NewFaultWrapper(fault_t)

	mux := http.NewServeMux()

	ok_h := okHandler()
	err_h := errorHandler()

	fw.HandleWithMux(mux, "/ok", ok_h)
	fw.HandleWithMux(mux, "/err", err_h)

	s := httptest.NewServer(mux)
	defer s.Close()

	req, err := http.Get(s.URL + "/ok")

	if err != nil {
		t.Fatalf("Failed to GET /ok, %v", err)
	}

	if req.StatusCode != http.StatusOK {
		t.Fatalf("Unexpected response for ok handler, %v", req.StatusCode)
	}

	req2, err := http.Get(s.URL + "/err")

	if err != nil {
		t.Fatalf("Failed to GET /err, %v", err)
	}

	body, err := io.ReadAll(req2.Body)

	if err != nil {
		t.Fatalf("Failed to read response for /err, %v", err)
	}

	if string(body) != "999 SAD FACE" {
		t.Fatalf("Unexpected response, '%s'", string(body))
	}
}
