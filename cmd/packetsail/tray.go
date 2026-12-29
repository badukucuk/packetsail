//go:build darwin || (windows && amd64)

package main

import (
	"context"
	_ "embed"
	"errors"
	"log"
	"sync"

	"fyne.io/systray"
	"github.com/badukucuk/packetsail/internal/diagnostic"
)

//go:embed assets/tray.png
var trayTemplate []byte

//go:embed assets/tray.ico
var trayIcon []byte

var errTrayAlreadyRunning = errors.New("tray instance already running")

func runTray(ctx context.Context) error {
	release, err := acquireTrayInstance()
	if errors.Is(err, errTrayAlreadyRunning) {
		showTrayMessage(trayDuplicateMessage)
		return nil
	}
	if err != nil {
		return diagnostic.Wrap("lock tray instance", err)
	}
	defer release()

	ctx, cancel := context.WithCancel(ctx)

	var mu sync.Mutex
	var workers sync.WaitGroup

	shutdown := func() {
		// Prevent new workers from starting during shutdown.
		mu.Lock()
		cancel()
		mu.Unlock()

		workers.Wait()
	}

	defer shutdown()

	systray.Run(func() {
		systray.SetTemplateIcon(trayTemplate, trayIcon)
		systray.SetTooltip("PacketSail")

		versionItem := systray.AddMenuItem("PacketSail "+version, "")
		versionItem.Disable()

		status := systray.AddMenuItem("Stopped", "")
		status.Disable()

		systray.AddSeparator()

		startItem := systray.AddMenuItem("Start", "Start PacketSail")
		stopItem := systray.AddMenuItem("Stop", "Stop PacketSail")
		stopItem.Disable()

		systray.AddSeparator()

		quitItem := systray.AddMenuItem("Quit", "Exit PacketSail")

		go func() {
			var ready <-chan struct{}
			var result <-chan error
			var stopWorker context.CancelFunc

			for {
				select {
				case <-startItem.ClickedCh:
					if result != nil {
						continue
					}

					mu.Lock()
					if ctx.Err() != nil {
						mu.Unlock()
						systray.Quit()
						return
					}

					workerCtx, workerCancel := context.WithCancel(ctx)
					stopWorker = workerCancel

					started := make(chan struct{})
					finished := make(chan error, 1)

					ready = started
					result = finished

					workers.Go(func() {
						finished <- runTrayWorker(workerCtx, func() {
							close(started)
						})
					})

					mu.Unlock()

					status.SetTitle("Starting")
					startItem.Disable()

				case <-ready:
					ready = nil

					status.SetTitle("Running")
					stopItem.Enable()

				case <-stopItem.ClickedCh:
					if stopWorker != nil {
						stopWorker()

						status.SetTitle("Stopping")
						stopItem.Disable()
					}

				case err := <-result:
					stopWorker()
					stopWorker = nil
					ready = nil
					result = nil

					if err != nil {
						message := diagnostic.Message(err)
						log.Printf("PacketSail: %s", message)
						status.SetTitle("Error: " + message)
					} else {
						status.SetTitle("Stopped")
					}

					stopItem.Disable()
					startItem.Enable()

				case <-quitItem.ClickedCh:
					systray.Quit()
					return

				case <-ctx.Done():
					systray.Quit()
					return
				}
			}
		}()

		go showTrayMessage(trayStartupMessage)
	}, shutdown)

	return nil
}
