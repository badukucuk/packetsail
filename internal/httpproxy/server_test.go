package httpproxy

import (
	"bufio"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

type hijackableRecorder struct {
	*httptest.ResponseRecorder
}

func (r *hijackableRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, http.ErrNotSupported
}

func TestHandleRequest(t *testing.T) {
	tests := []struct {
		name   string
		method string
		host   string
		want   int
	}{
		{"unsupported method", http.MethodGet, "example.com", 405},
		{"missing port", http.MethodConnect, "example.com", 400},
		{"empty host", http.MethodConnect, ":443", 400},
		{"empty port", http.MethodConnect, "example.com:", 400},
		{"empty destination", http.MethodConnect, "", 400},
		{"invalid port", http.MethodConnect, "example.com:abc", 400},
		{"negative port", http.MethodConnect, "example.com:-1", 400},
		{"signed port", http.MethodConnect, "example.com:+443", 400},
		{"zero port", http.MethodConnect, "example.com:0", 400},
		{"out of range port", http.MethodConnect, "example.com:65536", 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, "/", nil)
			request.Host = tt.host

			response := httptest.NewRecorder()

			handleRequest(response, request, nil)

			if response.Code != tt.want {
				t.Errorf("status = %d, want %d", response.Code, tt.want)
			}
		})
	}
}

func TestHandleRequestCanceledContext(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	request := httptest.NewRequest(http.MethodConnect, "/", nil)
	request.Host = listener.Addr().String()
	request = request.WithContext(ctx)

	response := &hijackableRecorder{
		ResponseRecorder: httptest.NewRecorder(),
	}

	handleRequest(response, request, nil)

	if response.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want %d",
			response.Code, http.StatusBadGateway)
	}
}

func TestWriteConnectionResponseTimeout(t *testing.T) {
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()

	writer := bufio.NewWriter(client)
	done := make(chan error, 1)

	go func() {
		done <- writeConnectionResponse(
			client,
			writer,
			20*time.Millisecond,
		)
	}()

	select {
	case err := <-done:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("expected deadline error, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("write did not complete")
	}
}

func TestWriteConnectionResponse(t *testing.T) {
	client, peer := net.Pipe()
	defer client.Close()
	defer peer.Close()

	if err := peer.SetReadDeadline(
		time.Now().Add(5 * time.Second),
	); err != nil {
		t.Fatal(err)
	}

	const want = "HTTP/1.1 200 Connection Established\r\n\r\n"

	writer := bufio.NewWriter(client)
	done := make(chan error, 1)

	go func() {
		done <- writeConnectionResponse(
			client,
			writer,
			5*time.Second,
		)
	}()

	data := make([]byte, len(want))

	if _, err := io.ReadFull(peer, data); err != nil {
		t.Fatal(err)
	}

	if string(data) != want {
		t.Fatalf("response = %q, want %q", data, want)
	}

	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("write did not complete")
	}
}

func TestRelayHalfClose(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	client, err := net.DialTimeout("tcp4", listener.Addr().String(), 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	server, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	deadline := time.Now().Add(5 * time.Second)

	if err := client.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}

	if err := server.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}

	relay(client, strings.NewReader("request"), server)

	request, err := io.ReadAll(server)
	if err != nil {
		t.Fatal(err)
	}

	if string(request) != "request" {
		t.Fatalf("request = %q, want %q", request, "request")
	}

	if _, err := server.Write([]byte("response")); err != nil {
		t.Fatal(err)
	}

	response := make([]byte, len("response"))

	if _, err := io.ReadFull(client, response); err != nil {
		t.Fatal(err)
	}

	if string(response) != "response" {
		t.Fatalf("response = %q, want %q", response, "response")
	}
}

func TestRelayClosesConnectionsOnError(t *testing.T) {
	dst, dstRemote := net.Pipe()
	defer dst.Close()
	defer dstRemote.Close()

	peer, peerRemote := net.Pipe()
	defer peer.Close()
	defer peerRemote.Close()

	connections := []struct {
		name string
		conn net.Conn
	}{
		{"destination", dstRemote},
		{"peer", peerRemote},
	}

	for _, tt := range connections {
		if err := tt.conn.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
			t.Fatal(err)
		}
	}

	reader := iotest.ErrReader(errors.New("read failed"))

	relay(dst, reader, peer)

	for _, tt := range connections {
		t.Run(tt.name, func(t *testing.T) {
			buffer := make([]byte, 1)

			if _, err := tt.conn.Read(buffer); !errors.Is(err, io.EOF) {
				t.Fatalf("expected EOF, got %v", err)
			}
		})
	}
}

func TestLimitConcurrentRequests(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{}, 1)

	t.Cleanup(func() {
		close(release)
	})

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hold" {
			close(started)
			<-release
		}

		w.WriteHeader(http.StatusNoContent)
	})

	limited := limitConcurrentRequests(handler, 1)

	sendRequest := func(path string) <-chan int {
		done := make(chan int, 1)

		go func() {
			request := httptest.NewRequest(http.MethodGet, path, nil)
			response := httptest.NewRecorder()

			limited.ServeHTTP(response, request)

			done <- response.Code
		}()

		return done
	}

	expectStatus := func(done <-chan int, want int) {
		t.Helper()

		select {
		case status := <-done:
			if status != want {
				t.Fatalf("status = %d, want %d", status, want)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("request did not complete")
		}
	}

	first := sendRequest("/hold")

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("handler did not start")
	}

	expectStatus(sendRequest("/"), http.StatusServiceUnavailable)

	release <- struct{}{}

	expectStatus(first, http.StatusNoContent)
	expectStatus(sendRequest("/"), http.StatusNoContent)
}
