package doh

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type failingTransport struct{}

func (failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, errors.New("private connection details")
}

func TestLookupDiagnostic(t *testing.T) {
	resolver := &Resolver{
		client:   &http.Client{Transport: failingTransport{}},
		endpoint: "https://dns.example/resolve",
	}

	_, err := resolver.Lookup(context.Background(), "private.example", TypeA)
	if err == nil || err.Error() != "send DoH request: unexpected error" {
		t.Fatal("DoH error was not sanitized")
	}
}
