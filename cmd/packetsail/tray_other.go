//go:build !darwin && !(windows && amd64)

package main

import (
	"context"
	"errors"
)

func runTray(ctx context.Context) error {
	return errors.New("tray mode is not supported on this platform")
}
