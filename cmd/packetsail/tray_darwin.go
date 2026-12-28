package main

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit
#include <AppKit/AppKit.h>
#include <stdlib.h>

static void show_tray_message(const char *message) {
    @autoreleasepool {
        NSString *text = [NSString stringWithUTF8String:message];

        void (^showAlert)(void) = ^{
            [NSApplication sharedApplication];

            NSAlert *alert = [[NSAlert alloc] init];
            alert.messageText = @"PacketSail";
            alert.informativeText = text;
            [alert addButtonWithTitle:@"OK"];

            [NSApp activateIgnoringOtherApps:YES];
            [alert runModal];
        };

        // AppKit UI must run on the main thread.
        if ([NSThread isMainThread]) {
            showAlert();
        } else {
            dispatch_async(dispatch_get_main_queue(), showAlert);
        }
    }
}
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/unix"
)

const trayStartupMessage = "PacketSail is open in the menu bar at the top of the screen.\n\nSelect Start from the PacketSail menu to enable it."

const trayDuplicateMessage = "PacketSail is already open. Check the menu bar."

func acquireTrayInstance() (func(), error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return nil, err
	}

	dir := filepath.Join(cache, "io.github.badukucuk.packetsail")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}

	file, err := os.OpenFile(
		filepath.Join(dir, "tray.lock"),
		os.O_CREATE|os.O_RDWR,
		0600,
	)
	if err != nil {
		return nil, err
	}

	// Acquire the lock without waiting for another tray process to exit.
	if err := unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, unix.EWOULDBLOCK) {
			return nil, errTrayAlreadyRunning
		}
		return nil, fmt.Errorf("lock tray instance: %w", err)
	}

	// Closing the file releases the lock. Keep the lock file itself.
	return func() {
		file.Close()
	}, nil
}

func showTrayMessage(message string) {
	text := C.CString(message)
	defer C.free(unsafe.Pointer(text))

	C.show_tray_message(text)
}
