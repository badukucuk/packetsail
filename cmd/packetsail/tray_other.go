//go:build !darwin && !(windows && amd64)

package main

import (
	"context"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

func runTray(ctx context.Context) error {
	return diagnostic.New("tray mode is not supported on this platform")
}
