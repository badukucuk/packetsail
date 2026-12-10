package dns

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestParseResponseErrors(t *testing.T) {
	tests := []struct {
		name string
		body string
	}{
		{
			name: "invalid JSON",
			body: `{"Status":`,
		},
		{
			name: "trailing data",
			body: `{
				"Status": 0,
				"Answer": [
					{"type": 1, "data": "192.0.2.10"}
				]
			} invalid data`,
		},
		{
			name: "multiple JSON values",
			body: `{
				"Status": 0,
				"Answer": [
					{"type": 1, "data": "192.0.2.10"}
				]
			} {"Status": 3}`,
		},
		{
			name: "missing DNS status",
			body: `{
				"Answer": [
					{"type": 1, "data": "192.0.2.10"}
				]
			}`,
		},
		{
			name: "null DNS status",
			body: `{
				"Status": null,
				"Answer": [
					{"type": 1, "data": "192.0.2.10"}
				]
			}`,
		},
		{
			name: "DNS failure",
			body: `{"Status": 3}`,
		},
		{
			name: "truncated response",
			body: `{"Status": 0, "TC": true}`,
		},
		{
			name: "empty answer",
			body: `{"Status": 0, "Answer": []}`,
		},
		{
			name: "invalid IPv4 address",
			body: `{
				"Status": 0,
				"Answer": [
					{"type": 1, "data": "invalid-ip"}
				]
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseResponse(strings.NewReader(tt.body))

			if err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestLookupIPv4(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodGet {
				t.Errorf("unexpected method: %s", r.Method)
			}

			if r.URL.Query().Get("name") != "example.com" {
				t.Error("unexpected hostname")
			}

			if r.URL.Query().Get("type") != "A" {
				t.Error("unexpected DNS record type")
			}

			w.Header().Set("Content-Type", "application/json")

			_, _ = w.Write([]byte(`{
				"Status": 0,
				"Answer": [
					{"type": 1, "data": "192.0.2.10"}
				]
			}`))
		},
	))
	defer server.Close()

	resolver := NewResolver(server.URL)
	resolver.client.Transport = server.Client().Transport

	addresses, err := resolver.LookupIPv4(context.Background(), "example.com")
	if err != nil {
		t.Fatal(err)
	}

	if len(addresses) != 1 || addresses[0].String() != "192.0.2.10" {
		t.Fatalf("unexpected addresses: %v", addresses)
	}
}

func TestLookupIPv4HTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		},
	))
	defer server.Close()

	resolver := NewResolver(server.URL)

	_, err := resolver.LookupIPv4(context.Background(), "example.com")

	if err == nil {
		t.Fatal("expected an error")
	}

	if !strings.Contains(err.Error(), "HTTP status 503") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestLookupIPv4ResponseSize(t *testing.T) {
	const limit = 1 << 20
	const body = `{"Status":0,"Answer":[{"type":1,"data":"192.0.2.10"}]}`

	tests := []struct {
		name    string
		size    int
		wantErr bool
	}{
		{"maximum size", limit, false},
		{"oversized response", limit + 1, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data := body + strings.Repeat(" ", tt.size-len(body))

			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					_, _ = w.Write([]byte(data))
				},
			))
			defer server.Close()

			resolver := NewResolver(server.URL)

			_, err := resolver.LookupIPv4(
				context.Background(),
				"example.com",
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error: %t", err, tt.wantErr)
			}
		})
	}
}
