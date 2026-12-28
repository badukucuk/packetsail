package diagnostic

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/url"
	"syscall"
	"testing"
)

func TestMessage(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want string
	}{
		{"unknown", errors.New("secret.example 192.0.2.1 /Users/private"), "unexpected error"},
		{"url", &url.Error{Op: "Get", URL: "https://dns.example/resolve?name=private.example", Err: context.DeadlineExceeded}, "timed out"},
		{"path", &fs.PathError{Op: "open", Path: "/Users/private/file", Err: fs.ErrPermission}, "permission denied"},
		{"connection", &net.OpError{Op: "dial", Net: "tcp", Addr: &net.TCPAddr{IP: net.ParseIP("192.0.2.1"), Port: 443}, Err: syscall.ECONNREFUSED}, "connection refused"},
		{"unknown system", syscall.Errno(12345), "system error 12345"},
		{"wrapped safe", fmt.Errorf("private.example: %w", New("invalid ClientHello")), "invalid ClientHello"},
		{"closed", io.ErrUnexpectedEOF, "connection closed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Message(tt.err); got != tt.want {
				t.Fatalf("Message() = %q; want %q", got, tt.want)
			}
		})
	}
}

func TestWrap(t *testing.T) {
	cause := &fs.PathError{Op: "open", Path: "/Users/private/file", Err: fs.ErrNotExist}
	err := Wrap("load driver", cause)

	if got := err.Error(); got != "load driver: not found" {
		t.Fatalf("unexpected diagnostic: %q", got)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("original cause was not preserved")
	}
	if Wrap("load driver", nil) != nil {
		t.Fatal("a nil error must remain nil")
	}
}
