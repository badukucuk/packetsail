package main

import (
	"context"
	"log"
	"net"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"github.com/badukucuk/packetsail/internal/splitdns"
	"github.com/badukucuk/packetsail/internal/tlsrelay"
)

func run(ctx context.Context, onReady func()) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	listener, err := net.Listen("tcp4", "127.0.0.1:443")
	if err != nil {
		return diagnostic.Wrap("start TLS relay", err)
	}
	defer listener.Close()

	log.Printf("TLS relay listening on %s", listener.Addr())

	results := make(chan error, 2)

	go func() {
		results <- tlsrelay.Serve(ctx, listener)
	}()

	go func() {
		results <- splitdns.ServeWinDivert(ctx, onReady)
	}()

	// Stop both services if either service exits.
	firstErr := <-results
	cancel()
	secondErr := <-results

	if firstErr != nil {
		return firstErr
	}

	return secondErr
}
