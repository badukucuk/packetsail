//go:build !darwin && !(windows && amd64)

package main

import (
	"context"
	"log"
	"net"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"github.com/badukucuk/packetsail/internal/tlsrelay"
)

func run(ctx context.Context, onReady func()) error {
	listener, err := net.Listen("tcp4", "127.0.0.1:9878")
	if err != nil {
		return diagnostic.Wrap("start TLS relay", err)
	}

	log.Printf("PacketSail listening on %s", listener.Addr())

	onReady()

	return tlsrelay.Serve(ctx, listener)
}
