package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

func main() {
	flags := flag.NewFlagSet("PacketSail", flag.ContinueOnError)
	flags.SetOutput(io.Discard)

	cli := flags.Bool("cli", false, "Run in command-line mode")
	workerSocket := flags.String("worker-socket", "", "Internal worker socket")
	workerUID := flags.Int("worker-uid", 0, "Internal worker user ID")
	if err := flags.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			flags.SetOutput(os.Stderr)
			flags.Usage()
			return
		}
		log.Println("Invalid command-line arguments. Use --help for usage.")
		os.Exit(2)
	}

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	if *workerSocket != "" {
		if err := runPrivilegedWorker(ctx, *workerSocket, *workerUID); err != nil {
			fmt.Fprintln(os.Stderr, diagnostic.Message(err))
			os.Exit(1)
		}
		return
	}

	var err error

	if *cli {
		log.Println("Starting PacketSail")

		err = run(ctx, func() {
			log.Println("PacketSail is running. Press Ctrl+C to stop.")
		})

		if err == nil {
			log.Println("PacketSail stopped")
		}
	} else {
		err = runTray(ctx)
	}

	if err != nil {
		log.Fatal(diagnostic.Message(err))
	}
}
