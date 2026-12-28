// Package diagnostic formats application errors without exposing raw error text.
package diagnostic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os/exec"
	"syscall"
)

// messageError keeps the original cause for error inspection, but exposes only
// a message that was explicitly constructed for display.
type messageError struct {
	message string
	cause   error
}

func (e *messageError) Error() string { return e.message }
func (e *messageError) Unwrap() error { return e.cause }

// New creates a display-safe error. Use fixed text or controlled numeric values,
// never connection addresses, paths, user input or raw error messages.
func New(message string) error {
	return &messageError{message: message}
}

// Wrap describes a fixed operation and a safe category while retaining the cause.
func Wrap(operation string, err error) error {
	if err == nil {
		return nil
	}

	return &messageError{
		message: operation + ": " + Message(err),
		cause:   err,
	}
}

// Message returns an explicitly approved message or a safe error category.
// Unknown errors must not fall back to err.Error().
func Message(err error) string {
	if err == nil {
		return ""
	}

	var safe *messageError
	if errors.As(err, &safe) {
		return safe.message
	}

	switch {
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timed out"
	case errors.Is(err, fs.ErrPermission):
		return "permission denied"
	case errors.Is(err, fs.ErrNotExist):
		return "not found"
	case errors.Is(err, syscall.EADDRINUSE):
		return "address already in use"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "connection refused"
	case errors.Is(err, syscall.ECONNRESET):
		return "connection reset"
	case errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.Is(err, net.ErrClosed):
		return "connection closed"
	case errors.Is(err, io.ErrShortWrite):
		return "incomplete write"
	}

	var networkError net.Error
	if errors.As(err, &networkError) && networkError.Timeout() {
		return "timed out"
	}

	var exitError *exec.ExitError
	if errors.As(err, &exitError) {
		if exitError.ProcessState != nil {
			return fmt.Sprintf("process exited (code %d)", exitError.ExitCode())
		}
		return "process failed"
	}

	var errno syscall.Errno
	if errors.As(err, &errno) {
		return fmt.Sprintf("system error %d", uint64(errno))
	}

	return "unexpected error"
}
