package splitdns

import (
	"context"
	"log"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"golang.org/x/sys/windows"
)

// Outbound flag in the WINDIVERT_ADDRESS structure.
const outboundFlag uint32 = 1 << 17

// ServeWinDivert redirects targeted DNS queries until the context is canceled.
func ServeWinDivert(ctx context.Context, onReady func()) error {
	divert, err := openWinDivert()
	if err != nil {
		return err
	}

	var closeOnce sync.Once

	closeHandle := func() {
		closeOnce.Do(func() {
			if err := divert.close(); err != nil {
				log.Print(diagnostic.Wrap("close WinDivert", err))
			}
		})
	}

	shutdownDone := make(chan struct{})

	stop := context.AfterFunc(ctx, func() {
		defer close(shutdownDone)

		// Stop capturing new packets while allowing queued packets to drain.
		if err := divert.shutdownReceive(); err != nil {
			log.Print(diagnostic.Wrap("shutdown WinDivert", err))
			closeHandle()
		}
	})

	defer func() {
		if !stop() {
			<-shutdownDone
		}

		closeHandle()
	}()

	log.Println("WinDivert DNS redirection enabled")

	// Flush stale DNS entries without blocking packet forwarding.
	flushCtx, cancelFlush := context.WithCancel(ctx)

	var flush sync.WaitGroup

	flush.Go(func() {
		if err := flushDNSCache(flushCtx); err != nil {
			if flushCtx.Err() == nil {
				log.Print(diagnostic.Wrap("flush DNS cache", err))
			}
		} else {
			log.Println("Windows DNS cache cleared")
		}

		// Report readiness after the DNS cache flush attempt completes.
		if flushCtx.Err() == nil {
			onReady()
		}
	})

	defer func() {
		cancelFlush()
		flush.Wait()
	}()

	// Allow enough space for a complete IPv6 packet.
	buffer := make([]byte, 40+65535)

	for {
		var address divertAddress

		n, err := divert.receive(buffer, &address)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return diagnostic.Wrap("receive DNS packet", err)
		}

		packet := buffer[:n]

		if ctx.Err() == nil {
			if reply := buildPacketResponse(packet); reply != nil {
				replyAddress := address

				// Inject DNS replies as inbound packets.
				replyAddress.flags &^= outboundFlag

				err := divert.calculateChecksums(reply, &replyAddress)
				if err == nil {
					err = divert.sendPacket(reply, &replyAddress)
				}

				if err == nil {
					continue
				}

				log.Print(diagnostic.Wrap("DNS redirect", err))
			}
		}

		// Forward unrelated or unhandled queries without modification.
		if err := divert.sendPacket(packet, &address); err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return diagnostic.Wrap("forward DNS packet", err)
		}
	}
}

// flushDNSCache removes stale Windows DNS client cache entries.
func flushDNSCache(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		return err
	}

	cmd := exec.CommandContext(
		ctx,
		filepath.Join(systemDir, "ipconfig.exe"),
		"/flushdns",
	)

	// Prevent ipconfig from opening a console window in tray mode.
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.CREATE_NO_WINDOW,
	}

	return cmd.Run()
}
