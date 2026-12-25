package main

import (
	"context"
	"log"
	"net"
	"os"
	"os/signal"

	"github.com/badukucuk/packetsail/internal/tlsrelay"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	// Listen only on the local machine.
	listener, err := net.Listen("tcp4", "127.0.0.1:9878")
	if err != nil {
		log.Fatal(err)
	}

	log.Printf("PacketSail listening on %s", listener.Addr())

	if err := tlsrelay.Serve(ctx, listener); err != nil {
		log.Fatal(err)
	}
}
