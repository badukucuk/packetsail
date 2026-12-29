package tlsrelay

import (
	"context"
	"crypto/tls"
	"errors"
	"io"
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

func TestIsAllowedHost(t *testing.T) {
	tests := []struct {
		host    string
		allowed bool
	}{
		{"discord.com", true},
		{"updates.discord.com", true},
		{"gateway.discord.gg", true},
		{"cdn.discordapp.com", true},
		{"example.com", false},
		{"notdiscord.com", false},
		{"discord.com.example.com", false},
		{"", false},
	}

	for _, tt := range tests {
		t.Run(tt.host, func(t *testing.T) {
			if got := isAllowedHost(tt.host); got != tt.allowed {
				t.Fatalf("allowed = %t; want %t", got, tt.allowed)
			}
		})
	}
}

func TestForward(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{
		IP: net.IPv4(127, 0, 0, 1),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	// Create two connected TCP endpoints.
	pair := func() (*net.TCPConn, *net.TCPConn) {
		peer, err := net.DialTCP(
			"tcp4", nil, listener.Addr().(*net.TCPAddr),
		)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { peer.Close() })

		conn, err := listener.AcceptTCP()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { conn.Close() })

		for _, endpoint := range []*net.TCPConn{conn, peer} {
			if err := endpoint.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
		}

		return conn, peer
	}

	client, clientPeer := pair()
	upstream, upstreamPeer := pair()

	done := make(chan error, 1)
	go func() {
		done <- forward(client, upstream)
	}()

	if _, err := clientPeer.Write([]byte("request")); err != nil {
		t.Fatal(err)
	}
	if err := clientPeer.CloseWrite(); err != nil {
		t.Fatal(err)
	}

	data, err := io.ReadAll(upstreamPeer)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "request" {
		t.Fatal("incorrect upstream data")
	}

	// The reverse direction must remain usable after a half-close.
	if _, err := upstreamPeer.Write([]byte("response")); err != nil {
		t.Fatal(err)
	}
	if err := upstreamPeer.CloseWrite(); err != nil {
		t.Fatal(err)
	}

	data, err = io.ReadAll(clientPeer)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "response" {
		t.Fatal("incorrect client data")
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("forwarding did not stop")
	}
}

func TestHandleConnectionCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	server, client := net.Pipe()
	defer server.Close()
	defer client.Close()

	if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() {
		done <- handleConnection(ctx, server, nil)
	}()

	// Send an incomplete TLS record header.
	if _, err := client.Write([]byte{22}); err != nil {
		t.Fatal(err)
	}

	cancel()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected interrupted connection")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("connection did not stop")
	}

	if _, err := client.Read(make([]byte, 1)); err != io.EOF {
		t.Fatalf("expected closed connection, got %v", err)
	}
}

func TestServeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	done := make(chan error, 1)
	go func() {
		done <- Serve(ctx, listener)
	}()

	client, err := net.DialTimeout(
		"tcp4", listener.Addr().String(), 5*time.Second,
	)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("relay server did not stop")
	}

	// The listener must already be closed by Serve.
	if err := listener.Close(); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("expected closed listener, got %v", err)
	}
}
