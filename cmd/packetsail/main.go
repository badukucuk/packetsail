package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	cli := flag.Bool("cli", false, "Run in command-line mode")
	workerSocket := flag.String("worker-socket", "", "Internal worker socket")
	workerUID := flag.Int("worker-uid", 0, "Internal worker user ID")
	flag.Parse()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	if *workerSocket != "" {
		if err := runPrivilegedWorker(ctx, *workerSocket, *workerUID); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	var err error

	if *cli {
		err = run(ctx, func() {})
	} else {
		err = runTray(ctx)
	}

	if err != nil {
		log.Fatal(err)
	}
}
