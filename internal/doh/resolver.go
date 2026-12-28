package doh

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"time"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

const (
	endpoint = "https://dns.google/resolve"

	TypeA    = 1
	TypeAAAA = 28
)

// Resolver performs DNS lookups over HTTPS.
type Resolver struct {
	client   *http.Client
	endpoint string
}

func NewResolver() *Resolver {
	return &Resolver{
		client: &http.Client{
			Timeout: 5 * time.Second,
		},
		endpoint: endpoint,
	}
}

// Lookup resolves a domain using an A or AAAA query.
// A successful response without address records returns an empty result.
func (r *Resolver) Lookup(
	ctx context.Context,
	domain string,
	recordType int,
) ([]netip.Addr, error) {
	if recordType != TypeA && recordType != TypeAAAA {
		return nil, diagnostic.New(fmt.Sprintf("unsupported DNS record type: %d", recordType))
	}

	query := url.Values{
		"name": {domain},
		"type": {strconv.Itoa(recordType)},
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		r.endpoint+"?"+query.Encode(),
		nil,
	)
	if err != nil {
		return nil, diagnostic.Wrap("create DoH request", err)
	}

	resp, err := r.client.Do(req)
	if err != nil {
		return nil, diagnostic.Wrap("send DoH request", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, diagnostic.New(fmt.Sprintf("DoH HTTP status: %d", resp.StatusCode))
	}

	var result struct {
		Status *int `json:"Status"`
		TC     bool `json:"TC"`
		Answer []struct {
			Type int    `json:"type"`
			Data string `json:"data"`
		} `json:"Answer"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, diagnostic.Wrap("decode DoH response", err)
	}

	// HTTP success does not necessarily indicate DNS success.
	if result.Status == nil {
		return nil, diagnostic.New("missing DNS response status")
	}
	if *result.Status != 0 {
		return nil, diagnostic.New(fmt.Sprintf("DNS response status: %d", *result.Status))
	}
	if result.TC {
		return nil, diagnostic.New("truncated DNS response")
	}

	var addresses []netip.Addr

	for _, answer := range result.Answer {
		// Ignore CNAME and other unrelated record types.
		if answer.Type != recordType {
			continue
		}

		addr, err := netip.ParseAddr(answer.Data)
		if err != nil {
			return nil, diagnostic.New("invalid DNS address")
		}

		if (recordType == TypeA && !addr.Is4()) ||
			(recordType == TypeAAAA && !addr.Is6()) {
			return nil, diagnostic.New("unexpected IP address family")
		}

		addresses = append(addresses, addr)
	}

	return addresses, nil
}
