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

func TestListenAndServeCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if err := ListenAndServe(ctx, "invalid-address", nil); err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
}

func TestListenAndServeListenError(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	err = ListenAndServe(
		context.Background(),
		listener.Addr().String(),
		nil,
	)

	if err == nil {
		t.Fatal("expected listen error")
	}

	var opErr *net.OpError
	if !errors.As(err, &opErr) || opErr.Op != "listen" {
		t.Fatalf("expected listen operation error, got %v", err)
	}
}

func TestServeListenerError(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()

	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}

	err = serve(context.Background(), listener, http.NotFoundHandler(), 5*time.Second)

	if !errors.Is(err, net.ErrClosed) {
		t.Fatalf("expected closed listener error, got %v", err)
	}
}

func TestServeClosesActiveTunnels(t *testing.T) {
	tests := []struct {
		name          string
		listenerError bool
	}{
		{"context cancellation", false},
		{"listener error", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			upstreamListener, err := net.ListenTCP("tcp4", &net.TCPAddr{
				IP: net.IPv4(127, 0, 0, 1),
			})
			if err != nil {
				t.Fatal(err)
			}
			defer upstreamListener.Close()

			proxyListener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer proxyListener.Close()

			ctx, cancel := context.WithCancel(context.Background())

			done := make(chan struct{})
			var serveErr error

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handleRequest(w, r, nil)
			})

			go func() {
				defer close(done)
				serveErr = serve(ctx, proxyListener, handler, 5*time.Second)
			}()

			t.Cleanup(func() {
				cancel()

				select {
				case <-done:
				case <-time.After(7 * time.Second):
					t.Error("proxy did not stop during cleanup")
				}
			})

			const tunnelCount = 2

			type tunnel struct {
				client   net.Conn
				upstream net.Conn
			}

			tunnels := make([]tunnel, 0, tunnelCount)

			for i := 0; i < tunnelCount; i++ {
				client, err := net.DialTimeout(
					"tcp4",
					proxyListener.Addr().String(),
					5*time.Second,
				)
				if err != nil {
					t.Fatal(err)
				}
				defer client.Close()

				if err := client.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
					t.Fatal(err)
				}

				destination := upstreamListener.Addr().String()

				request := "CONNECT " + destination + " HTTP/1.1\r\n" + "Host: " + destination + "\r\n\r\n"

				if _, err := io.WriteString(client, request); err != nil {
					t.Fatal(err)
				}

				const want = "HTTP/1.1 200 Connection Established\r\n\r\n"

				response := make([]byte, len(want))

				if _, err := io.ReadFull(client, response); err != nil {
					t.Fatal(err)
				}

				if string(response) != want {
					t.Fatalf("response = %q, want %q", response, want)
				}

				if err := upstreamListener.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
					t.Fatal(err)
				}

				upstream, err := upstreamListener.Accept()
				if err != nil {
					t.Fatal(err)
				}
				defer upstream.Close()

				if err := upstream.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
					t.Fatal(err)
				}

				// Verify that each tunnel is active before shutdown.
				if _, err := io.WriteString(upstream, "x"); err != nil {
					t.Fatal(err)
				}

				data := make([]byte, 1)

				if _, err := io.ReadFull(client, data); err != nil {
					t.Fatal(err)
				}

				if string(data) != "x" {
					t.Fatalf("received = %q, want %q", data, "x")
				}

				tunnels = append(tunnels, tunnel{
					client:   client,
					upstream: upstream,
				})
			}

			if tt.listenerError {
				if err := proxyListener.Close(); err != nil {
					t.Fatal(err)
				}
			} else {
				cancel()
				cancel()
			}

			select {
			case <-done:
			case <-time.After(7 * time.Second):
				t.Fatal("proxy did not stop")
			}

			if tt.listenerError {
				if !errors.Is(serveErr, net.ErrClosed) {
					t.Fatalf("expected closed listener error, got %v", serveErr)
				}

				if errors.Is(serveErr, context.DeadlineExceeded) {
					t.Fatalf("unexpected shutdown timeout: %v", serveErr)
				}

				if ctx.Err() != nil {
					t.Fatal("application context was unexpectedly canceled")
				}
			} else if serveErr != nil {
				t.Fatalf("unexpected shutdown error: %v", serveErr)
			}

			for i, tunnel := range tunnels {
				connections := []struct {
					name string
					conn net.Conn
				}{
					{"client", tunnel.client},
					{"upstream", tunnel.upstream},
				}

				for _, connection := range connections {
					if err := connection.conn.SetReadDeadline(
						time.Now().Add(2 * time.Second),
					); err != nil {
						t.Fatal(err)
					}

					buffer := make([]byte, 1)

					if _, err := connection.conn.Read(buffer); !errors.Is(err, io.EOF) {
						t.Fatalf(
							"tunnel %d %s: expected EOF, got %v",
							i+1,
							connection.name,
							err,
						)
					}
				}
			}

			conn, err := net.DialTimeout(
				"tcp4",
				proxyListener.Addr().String(),
				time.Second,
			)
			if err == nil {
				conn.Close()
				t.Fatal("proxy accepted a connection after shutdown")
			}
		})
	}
}

func TestServeWaitsForActiveHandlers(t *testing.T) {
	tests := []struct {
		name        string
		hijack      bool
		timeout     time.Duration
		wantTimeout bool
	}{
		{
			name:    "hijacked handler completes",
			hijack:  true,
			timeout: 5 * time.Second,
		},
		{
			name:        "hijacked handler timeout",
			hijack:      true,
			timeout:     time.Second,
			wantTimeout: true,
		},
		{
			name:        "HTTP handler timeout",
			timeout:     time.Second,
			wantTimeout: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()

			ctx, cancel := context.WithCancel(context.Background())

			started := make(chan error, 1)
			canceled := make(chan struct{})
			release := make(chan struct{}, 1)
			finished := make(chan struct{})

			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(finished)

				if tt.hijack {
					conn, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						started <- err
						return
					}
					defer conn.Close()
				}

				started <- nil

				<-r.Context().Done()
				close(canceled)

				<-release
			})

			done := make(chan struct{})
			var serveErr error
			handlerStarted := false

			go func() {
				defer close(done)
				serveErr = serve(ctx, listener, handler, tt.timeout)
			}()

			t.Cleanup(func() {
				cancel()
				close(release)

				select {
				case <-done:
				case <-time.After(7 * time.Second):
					t.Error("proxy did not stop during cleanup")
				}

				if handlerStarted {
					select {
					case <-finished:
					case <-time.After(2 * time.Second):
						t.Error("handler did not finish during cleanup")
					}
				}
			})

			client, err := net.DialTimeout(
				"tcp4",
				listener.Addr().String(),
				5*time.Second,
			)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()

			if err := client.SetWriteDeadline(
				time.Now().Add(5 * time.Second),
			); err != nil {
				t.Fatal(err)
			}

			const request = "GET / HTTP/1.1\r\nHost: localhost\r\n\r\n"

			if _, err := io.WriteString(client, request); err != nil {
				t.Fatal(err)
			}

			select {
			case err := <-started:
				if err != nil {
					t.Fatal(err)
				}
				handlerStarted = true
			case <-time.After(5 * time.Second):
				t.Fatal("handler did not start")
			}

			cancel()

			select {
			case <-canceled:
			case <-time.After(5 * time.Second):
				t.Fatal("handler context was not canceled")
			}

			if !tt.wantTimeout {
				select {
				case <-done:
					t.Fatal("server returned before handler completion")
				case <-time.After(50 * time.Millisecond):
				}

				release <- struct{}{}
			}

			select {
			case <-done:
			case <-time.After(7 * time.Second):
				t.Fatal("server did not stop")
			}

			if tt.wantTimeout {
				if !errors.Is(serveErr, context.DeadlineExceeded) {
					t.Fatalf("expected deadline error, got %v", serveErr)
				}

				if tt.hijack && !strings.Contains(serveErr.Error(), "waiting for active handlers") {
					t.Fatalf("expected handler wait error, got %v", serveErr)
				}

				select {
				case <-finished:
					t.Fatal("handler finished before release")
				default:
				}

				if !tt.hijack {
					if err := client.SetReadDeadline(time.Now().Add(2 * time.Second)); err != nil {
						t.Fatal(err)
					}

					buffer := make([]byte, 1)

					if _, err := client.Read(buffer); !errors.Is(err, io.EOF) {
						t.Fatalf("expected closed connection, got %v", err)
					}
				}

				return
			}

			if serveErr != nil {
				t.Fatalf("unexpected shutdown error: %v", serveErr)
			}

			select {
			case <-finished:
			default:
				t.Fatal("server returned before handler completion")
			}
		})
	}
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
