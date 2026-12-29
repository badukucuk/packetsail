package doh

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

func TestLookup(t *testing.T) {
	tests := []struct {
		name       string
		recordType int
		response   string
		want       string
		wantErr    bool
		httpStatus int
	}{
		{
			name:       "IPv4",
			recordType: TypeA,
			response:   `{"Status":0,"Answer":[{"type":1,"data":"192.0.2.1"}]}`,
			want:       "192.0.2.1",
		},
		{
			name:       "IPv6",
			recordType: TypeAAAA,
			response:   `{"Status":0,"Answer":[{"type":28,"data":"2001:db8::1"}]}`,
			want:       "2001:db8::1",
		},
		{
			name:       "no addresses",
			recordType: TypeAAAA,
			response:   `{"Status":0}`,
		},
		{
			name:       "DNS failure",
			recordType: TypeA,
			response:   `{"Status":3}`,
			wantErr:    true,
		},
		{
			name:       "truncated response",
			recordType: TypeA,
			response:   `{"Status":0,"TC":true}`,
			wantErr:    true,
		},
		{
			name:       "invalid address",
			recordType: TypeA,
			response:   `{"Status":0,"Answer":[{"type":1,"data":"invalid"}]}`,
			wantErr:    true,
		},
		{
			name:       "HTTP failure",
			recordType: TypeA,
			httpStatus: http.StatusServiceUnavailable,
			response:   `{"Status":0,"Answer":[{"type":1,"data":"192.0.2.1"}]}`,
			wantErr:    true,
		},
		{
			name:       "missing DNS status",
			recordType: TypeA,
			response:   `{"Answer":[{"type":1,"data":"192.0.2.1"}]}`,
			wantErr:    true,
		},
		{
			name:       "malformed JSON",
			recordType: TypeA,
			response:   `{"Status":`,
			wantErr:    true,
		},
		{
			name:       "unexpected address family",
			recordType: TypeA,
			response:   `{"Status":0,"Answer":[{"type":1,"data":"2001:db8::1"}]}`,
			wantErr:    true,
		},
		{
			name:       "mixed record types",
			recordType: TypeA,
			response:   `{"Status":0,"Answer":[{"type":5,"data":"alias.example.com."},{"type":28,"data":"2001:db8::1"},{"type":1,"data":"192.0.2.1"}]}`,
			want:       "192.0.2.1",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewTLSServer(
				http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Method != http.MethodGet ||
						r.URL.Query().Get("name") != "example.com" ||
						r.URL.Query().Get("type") != strconv.Itoa(tt.recordType) {
						t.Errorf("unexpected DNS request: %s %s", r.Method, r.URL)
					}

					if tt.httpStatus != 0 {
						w.WriteHeader(tt.httpStatus)
					}

					fmt.Fprint(w, tt.response)
				}),
			)
			defer server.Close()

			resolver := &Resolver{
				client:   server.Client(),
				endpoint: server.URL,
			}

			addresses, err := resolver.Lookup(
				context.Background(),
				"example.com",
				tt.recordType,
			)

			if (err != nil) != tt.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantErr {
				return
			}

			if tt.want == "" {
				if len(addresses) != 0 {
					t.Fatalf("expected no addresses, got %v", addresses)
				}
				return
			}

			if len(addresses) != 1 || addresses[0].String() != tt.want {
				t.Fatalf("expected %s, got %v", tt.want, addresses)
			}
		})
	}
}

func TestLookupCancellation(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})

	server := httptest.NewTLSServer(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)

			select {
			case <-r.Context().Done():
			case <-release:
			}
		}),
	)
	defer server.Close()
	defer close(release)

	resolver := &Resolver{
		client:   server.Client(),
		endpoint: server.URL,
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan error, 1)
	go func() {
		_, err := resolver.Lookup(ctx, "example.com", TypeA)
		done <- err
	}()

	// Wait until the HTTP request reaches the server.
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("DoH request did not start")
	}

	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected context cancellation, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("DoH request did not stop")
	}
}
