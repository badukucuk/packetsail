package dns

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"
)

// Resolver performs IPv4 DNS lookups over HTTP.
type Resolver struct {
	client   *http.Client
	endpoint string
}

type response struct {
	Status *int `json:"Status"`
	TC     bool `json:"TC"`
	Answer []struct {
		Type int    `json:"type"`
		Data string `json:"data"`
	} `json:"Answer"`
}

// NewResolver creates a DNS resolver for the given endpoint.
func NewResolver(endpoint string) *Resolver {
	return &Resolver{
		client: &http.Client{
			Timeout: 10 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
		endpoint: endpoint,
	}
}

// LookupIPv4 resolves a hostname to IPv4 addresses.
func (r *Resolver) LookupIPv4(ctx context.Context, hostname string) ([]net.IP, error) {
	if hostname == "" {
		return nil, fmt.Errorf("DNS hostname must not be empty")
	}

	query := url.Values{}
	query.Set("name", hostname)
	query.Set("type", "A")

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		r.endpoint+"?"+query.Encode(),
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("create DNS request: %w", err)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("perform DNS request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("DNS server returned HTTP status %d", resp.StatusCode)
	}

	return parseResponse(resp.Body)
}

func parseResponse(body io.Reader) ([]net.IP, error) {
	const maxResponseSize = 1 << 20

	// Read one extra byte to detect oversized responses.
	data, err := io.ReadAll(io.LimitReader(body, maxResponseSize+1))
	if err != nil {
		return nil, fmt.Errorf("read DNS response: %w", err)
	}

	if len(data) > maxResponseSize {
		return nil, fmt.Errorf("DNS response exceeds size limit")
	}

	var result response

	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode DNS response: %w", err)
	}

	if result.TC {
		return nil, fmt.Errorf("DNS response was truncated")
	}

	if result.Status == nil {
		return nil, fmt.Errorf("missing DNS response status")
	}

	if *result.Status != 0 {
		return nil, fmt.Errorf("DNS lookup failed with response code %d", *result.Status)
	}

	var addresses []net.IP

	for _, answer := range result.Answer {
		if answer.Type != 1 {
			continue
		}

		ip := net.ParseIP(answer.Data).To4()
		if ip != nil {
			addresses = append(addresses, ip)
		}
	}

	if len(addresses) == 0 {
		return nil, fmt.Errorf("no IPv4 addresses found")
	}

	return addresses, nil
}
