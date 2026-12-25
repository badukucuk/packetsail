package doh

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestLookup(t *testing.T) {
	tests := []struct {
		name       string
		recordType int
		response   string
		want       string
		wantErr    bool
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
