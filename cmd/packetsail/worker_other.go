//go:build !darwin

package main

import (
	"context"
	"errors"
)

func runTrayWorker(ctx context.Context, onReady func()) error {
	return run(ctx, onReady)
}

func runPrivilegedWorker(
	ctx context.Context,
	socket string,
	userID int,
) error {
	return errors.New("privileged worker is not supported on this platform")
}
