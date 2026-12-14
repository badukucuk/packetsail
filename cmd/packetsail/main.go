package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/badukucuk/packetsail/internal/dns"
	"github.com/badukucuk/packetsail/internal/httpproxy"
)

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)

	signalCleanupDone := make(chan struct{})

	stopRestore := context.AfterFunc(ctx, func() {
		defer close(signalCleanupDone)
		stop()
	})

	defer func() {
		if stopRestore() {
			stop()
			return
		}

		<-signalCleanupDone
	}()

	resolver := dns.NewResolver("https://dns.google/resolve")

	return httpproxy.ListenAndServe(ctx, "127.0.0.1:9877", resolver)
}
