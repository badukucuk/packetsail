//go:build !darwin

package main

import (
	"context"

	"github.com/badukucuk/packetsail/internal/diagnostic"
)

func runTrayWorker(ctx context.Context, onReady func()) error {
	return run(ctx, onReady)
}

func runPrivilegedWorker(
	ctx context.Context,
	socket string,
	userID int,
) error {
	return diagnostic.New("privileged worker is not supported on this platform")
}
