package tlsrelay

import (
	"context"
	"crypto/tls"
	"net"
	"testing"
	"time"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

func TestUnsupportedHostDiagnostic(t *testing.T) {
	server, client := net.Pipe()
	defer client.Close()

	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	result := make(chan error, 1)
	go func() {
		result <- handleConnection(context.Background(), server, nil)
	}()

	// Send a ClientHello over an in-memory connection, not a real network socket.
	tlsClient := tls.Client(client, &tls.Config{ServerName: "private.example"})
	_ = tlsClient.Handshake()

	if got := diagnostic.Message(<-result); got != "unsupported hostname" {
		t.Fatalf("unexpected diagnostic: %q", got)
	}
}
