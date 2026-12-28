package main

import (
	"errors"
	"log"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"golang.org/x/sys/windows"
)

const trayStartupMessage = "PacketSail is open in the system tray at the bottom-right of the taskbar.\n\nIf its icon is hidden, open the hidden icons menu. Select Start to enable PacketSail."

const trayDuplicateMessage = "PacketSail is already open. Check the system tray or the hidden icons menu."

func acquireTrayInstance() (func(), error) {
	name, _ := windows.UTF16PtrFromString(
		`Local\io.github.badukucuk.packetsail.tray`,
	)

	// Keep the named mutex alive for the lifetime of the tray process.
	handle, err := windows.CreateMutex(nil, false, name)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(handle)
		return nil, errTrayAlreadyRunning
	}
	if err != nil {
		return nil, err
	}

	return func() {
		windows.CloseHandle(handle)
	}, nil
}

func showTrayMessage(message string) {
	title, _ := windows.UTF16PtrFromString("PacketSail")
	text, err := windows.UTF16PtrFromString(message)
	if err != nil {
		log.Print(diagnostic.Wrap("tray message", err))
		return
	}

	_, err = windows.MessageBox(
		0,
		text,
		title,
		windows.MB_OK|windows.MB_ICONINFORMATION|windows.MB_SETFOREGROUND,
	)
	if err != nil {
		log.Print(diagnostic.Wrap("tray message", err))
	}
}
