package main

import (
	"context"
	"io"
	"log"
	"log/syslog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"golang.org/x/sys/unix"
)

const authorizationScript = `
on run argv
	set executablePath to quoted form of (item 1 of argv)
	set socketPath to quoted form of (item 2 of argv)
	set userID to quoted form of (item 3 of argv)

	do shell script (executablePath & " --worker-socket " & socketPath & " --worker-uid " & userID) with administrator privileges
end run
`

// runTrayWorker starts the network services with administrator privileges.
func runTrayWorker(ctx context.Context, onReady func()) error {
	if os.Geteuid() == 0 {
		return run(ctx, onReady)
	}

	exe, err := os.Executable()
	if err != nil {
		return diagnostic.Wrap("locate executable", err)
	}

	// Use a private directory and a short Unix socket path.
	dir, err := os.MkdirTemp("/tmp", "packetsail-")
	if err != nil {
		return diagnostic.Wrap("create worker directory", err)
	}
	defer os.RemoveAll(dir)

	socket := filepath.Join(dir, "worker.sock")

	listener, err := net.ListenUnix("unix", &net.UnixAddr{
		Name: socket,
		Net:  "unix",
	})
	if err != nil {
		return diagnostic.Wrap("listen for worker", err)
	}
	defer listener.Close()

	commandCtx, cancelCommand := context.WithCancel(context.Background())

	cmd := exec.CommandContext(
		commandCtx,
		"/usr/bin/osascript",
		"-e", authorizationScript,
		exe,
		socket,
		strconv.Itoa(os.Geteuid()),
	)

	// Leave stdout and stderr unset; osascript output may contain local paths or arguments.
	cmd.WaitDelay = 5 * time.Second

	if err := cmd.Start(); err != nil {
		cancelCommand()
		return diagnostic.Wrap("start authorization", err)
	}

	finished := make(chan struct{})
	var commandErr error

	go func() {
		commandErr = cmd.Wait()
		close(finished)
		listener.Close()
	}()

	defer func() {
		cancelCommand()
		<-finished
	}()

	stopAccept := context.AfterFunc(ctx, func() {
		listener.Close()
	})

	conn, err := listener.AcceptUnix()
	stopAccept()
	listener.Close()

	if err != nil {
		select {
		case <-finished:
		default:
			cancelCommand()
			<-finished
		}

		if ctx.Err() != nil {
			return nil
		}

		if commandErr != nil {
			return diagnostic.Wrap("authorize or start worker", commandErr)
		}

		return diagnostic.Wrap("accept worker connection", err)
	}
	defer conn.Close()

	// Accept connections only from an elevated worker.
	uid, err := peerUID(conn)
	if err != nil {
		return diagnostic.Wrap("verify socket peer", err)
	}
	if uid != 0 {
		return diagnostic.New("worker is not running as root")
	}

	// Signal shutdown without closing the receive side of the socket.
	stopWorker := context.AfterFunc(ctx, func() {
		conn.CloseWrite()
	})
	defer stopWorker()

	var ready [1]byte

	_, err = io.ReadFull(conn, ready[:])
	started := err == nil && ready[0] == 1

	if started {
		if ctx.Err() == nil {
			onReady()
		}

		// Wait until the worker finishes cleaning up.
		_, _ = io.Copy(io.Discard, conn)
	}

	conn.Close()
	<-finished

	if ctx.Err() != nil {
		return nil
	}

	if commandErr != nil {
		return diagnostic.Wrap("worker", commandErr)
	}

	if !started {
		return diagnostic.New("worker exited before startup completed")
	}

	return nil
}

// runPrivilegedWorker serves until the tray connection closes.
func runPrivilegedWorker(
	ctx context.Context,
	socket string,
	userID int,
) error {
	if os.Geteuid() != 0 || userID <= 0 {
		return diagnostic.New("invalid worker privileges")
	}

	connection, err := net.DialTimeout(
		"unix",
		socket,
		5*time.Second,
	)
	if err != nil {
		return diagnostic.Wrap("connect to tray", err)
	}

	conn := connection.(*net.UnixConn)
	defer conn.Close()

	uid, err := peerUID(conn)
	if err != nil {
		return diagnostic.Wrap("verify socket peer", err)
	}
	if uid != uint32(userID) {
		return diagnostic.New("invalid tray user")
	}

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	// Stop automatically if the tray exits or disconnects.
	go func() {
		var data [1]byte
		_, _ = conn.Read(data[:])
		cancel()
	}()

	// Avoid accumulating service logs in AppleScript's output.
	writer, err := syslog.New(syslog.LOG_INFO, "PacketSail")
	if err == nil {
		defer writer.Close()
		log.SetOutput(writer)
	} else {
		log.SetOutput(io.Discard)
	}

	err = run(ctx, func() {
		if _, err := conn.Write([]byte{1}); err != nil {
			cancel()
		}
	})
	if err != nil {
		log.Print(diagnostic.Message(err))
	}
	return err
}

// peerUID returns the authenticated Unix socket peer's user ID.
func peerUID(conn *net.UnixConn) (uint32, error) {
	raw, err := conn.SyscallConn()
	if err != nil {
		return 0, err
	}

	var credentials *unix.Xucred
	var socketErr error

	err = raw.Control(func(fd uintptr) {
		credentials, socketErr = unix.GetsockoptXucred(
			int(fd),
			unix.SOL_LOCAL,
			unix.LOCAL_PEERCRED,
		)
	})

	if err != nil {
		return 0, err
	}
	if socketErr != nil {
		return 0, socketErr
	}

	return credentials.Uid, nil
}
