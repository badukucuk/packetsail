package main

import (
	"context"
	"fmt"
	"log"
	"net"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"github.com/badukucuk/packetsail/internal/splitdns"
	"github.com/badukucuk/packetsail/internal/tlsrelay"
)

func run(ctx context.Context, onReady func()) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	const dnsPort = 9853

	// HTTPS clients connect to port 443 by default.
	listener, err := net.Listen("tcp4", "127.0.0.1:443")
	if err != nil {
		return diagnostic.Wrap("start TLS relay", err)
	}
	defer listener.Close()

	dnsConn, err := net.ListenPacket(
		"udp4",
		fmt.Sprintf("127.0.0.1:%d", dnsPort),
	)
	if err != nil {
		return diagnostic.Wrap("start DNS server", err)
	}
	defer dnsConn.Close()

	// Register DNS only after both sockets have been opened successfully.
	unregister, err := splitdns.Register(dnsPort)
	if err != nil {
		return err
	}
	defer unregister()

	log.Printf("TLS relay listening on %s", listener.Addr())
	log.Printf("DNS server listening on %s", dnsConn.LocalAddr())

	results := make(chan error, 2)

	go func() {
		results <- tlsrelay.Serve(ctx, listener)
	}()

	go func() {
		results <- splitdns.Serve(ctx, dnsConn)
	}()

	onReady()

	// Stop both services if either service exits.
	firstErr := <-results
	cancel()
	secondErr := <-results

	if firstErr != nil {
		return firstErr
	}

	return secondErr
}
