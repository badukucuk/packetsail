package splitdns

import (
	"io"
	"os"
	"path/filepath"
	"unsafe"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"golang.org/x/sys/windows"
)

// divertAddress matches the WinDivert 2.2 WINDIVERT_ADDRESS layout.
type divertAddress struct {
	timestamp int64
	flags     uint32
	reserved  uint32
	data      [64]byte
}

type winDivert struct {
	handle   windows.Handle
	recv     *windows.LazyProc
	send     *windows.LazyProc
	checksum *windows.LazyProc
	shutdown *windows.LazyProc
	release  *windows.LazyProc
}

func openWinDivert() (*winDivert, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, diagnostic.Wrap("locate executable", err)
	}

	// Load WinDivert from the application directory.
	dll := windows.NewLazyDLL(
		filepath.Join(filepath.Dir(exe), "WinDivert.dll"),
	)

	open := dll.NewProc("WinDivertOpen")

	d := &winDivert{
		recv:     dll.NewProc("WinDivertRecv"),
		send:     dll.NewProc("WinDivertSend"),
		checksum: dll.NewProc("WinDivertHelperCalcChecksums"),
		shutdown: dll.NewProc("WinDivertShutdown"),
		release:  dll.NewProc("WinDivertClose"),
	}

	// Resolve all required functions before opening the handle.
	for _, proc := range []*windows.LazyProc{
		open, d.recv, d.send, d.checksum, d.shutdown, d.release,
	} {
		if err := proc.Find(); err != nil {
			return nil, diagnostic.Wrap("load WinDivert", err)
		}
	}

	// Capture outbound, non-loopback UDP DNS queries.
	filter, err := windows.BytePtrFromString(
		"outbound and !loopback and udp.DstPort == 53",
	)
	if err != nil {
		return nil, diagnostic.Wrap("prepare WinDivert filter", err)
	}

	handle, _, err := open.Call(
		uintptr(unsafe.Pointer(filter)),
		0, // Network layer
		0, // Priority
		0, // Flags
	)

	if windows.Handle(handle) == windows.InvalidHandle {
		return nil, diagnostic.Wrap("open WinDivert", err)
	}

	d.handle = windows.Handle(handle)

	return d, nil
}

func (d *winDivert) receive(
	packet []byte,
	address *divertAddress,
) (int, error) {
	var received uint32

	ok, _, err := d.recv.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&packet[0])),
		uintptr(len(packet)),
		uintptr(unsafe.Pointer(&received)),
		uintptr(unsafe.Pointer(address)),
	)

	if ok == 0 {
		return 0, err
	}

	return int(received), nil
}

func (d *winDivert) sendPacket(
	packet []byte,
	address *divertAddress,
) error {
	var sent uint32

	ok, _, err := d.send.Call(
		uintptr(d.handle),
		uintptr(unsafe.Pointer(&packet[0])),
		uintptr(len(packet)),
		uintptr(unsafe.Pointer(&sent)),
		uintptr(unsafe.Pointer(address)),
	)

	if ok == 0 {
		return err
	}

	if int(sent) != len(packet) {
		return io.ErrShortWrite
	}

	return nil
}

func (d *winDivert) calculateChecksums(
	packet []byte,
	address *divertAddress,
) error {
	ok, _, err := d.checksum.Call(
		uintptr(unsafe.Pointer(&packet[0])),
		uintptr(len(packet)),
		uintptr(unsafe.Pointer(address)),
		0,
	)

	if ok == 0 {
		return err
	}

	return nil
}

func (d *winDivert) shutdownReceive() error {
	ok, _, err := d.shutdown.Call(
		uintptr(d.handle),
		1, // WINDIVERT_SHUTDOWN_RECV
	)

	if ok == 0 {
		return err
	}

	return nil
}

func (d *winDivert) close() error {
	ok, _, err := d.release.Call(uintptr(d.handle))

	if ok == 0 {
		return err
	}

	return nil
}
