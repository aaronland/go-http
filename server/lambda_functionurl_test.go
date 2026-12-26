package server

import (
	"context"
	"testing"

	"github.com/aws/aws-lambda-go/events"
)

func TestLambdaFunctionURLCookies(t *testing.T) {

	event := events.LambdaFunctionURLRequest{
		RawPath: "/",
		Cookies: []string{
			"a=1",
			"b=2",
		},
	}

	req, err := newHTTPRequest(context.Background(), event)

	if err != nil {
		t.Fatalf("Failed to create request, %v", err)
	}

	cookies := req.Cookies()

	if len(cookies) != 2 || cookies[0].Value != "1" || cookies[1].Value != "2" {
		t.Fatalf("Unexpected cookies: %v", cookies)
	}
}

func TestLambdaFunctionURLServer(t *testing.T) {

	ctx := context.Background()

	s, err := NewServer(ctx, "functionurl://")

	if err != nil {
		t.Fatalf("Failed to create new server, %v", err)
	}

	if s.Address() != "functionurl://" {
		t.Fatalf("Unexpected address: %s", s.Address())
	}
}
