package httpproxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/badukucuk/packetsail/internal/dns"
	"github.com/badukucuk/packetsail/internal/tlsfrag"
)

// ListenAndServe runs a local HTTP proxy server until the context is canceled.
func ListenAndServe(ctx context.Context, address string, resolver *dns.Resolver) error {
	const shutdownTimeout = 5 * time.Second

	if ctx.Err() != nil {
		return nil
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handleRequest(w, r, resolver)
	})

	return serve(ctx, listener, handler, shutdownTimeout)
}

func serve(ctx context.Context, listener net.Listener, next http.Handler, shutdownTimeout time.Duration) error {
	const maxConcurrentRequests = 64

	serverCtx, cancelServer := context.WithCancel(ctx)
	defer cancelServer()

	var admissionMu sync.Mutex
	var activeHandlers sync.WaitGroup

	limitedHandler := limitConcurrentRequests(next, maxConcurrentRequests)

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		admissionMu.Lock()

		if serverCtx.Err() != nil {
			admissionMu.Unlock()
			http.Error(w, "Proxy is shutting down", http.StatusServiceUnavailable)
			return
		}

		activeHandlers.Add(1)
		admissionMu.Unlock()

		defer activeHandlers.Done()

		limitedHandler.ServeHTTP(w, r)
	})

	server := &http.Server{
		Addr:              listener.Addr().String(),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context {
			return serverCtx
		},
	}

	log.Printf("HTTP proxy listening on %s", listener.Addr())

	serveDone := make(chan error, 1)

	go func() {
		serveDone <- server.Serve(listener)
	}()

	var serveErr error

	select {
	case serveErr = <-serveDone:
	case <-ctx.Done():
	}

	log.Print("HTTP proxy shutting down")

	shutdownCtx, cancel := context.WithTimeout(
		context.Background(),
		shutdownTimeout,
	)
	defer cancel()

	// Prevent new handler registrations before waiting for active handlers.
	admissionMu.Lock()
	cancelServer()
	admissionMu.Unlock()

	shutdownErr := server.Shutdown(shutdownCtx)
	if shutdownErr != nil {
		shutdownErr = errors.Join(shutdownErr, server.Close())
	}

	if serveErr == nil {
		serveErr = <-serveDone
	}

	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	}

	handlersDone := make(chan struct{})

	go func() {
		activeHandlers.Wait()
		close(handlersDone)
	}()

	select {
	case <-handlersDone:
	case <-shutdownCtx.Done():
		shutdownErr = errors.Join(
			shutdownErr,
			fmt.Errorf("waiting for active handlers: %w", shutdownCtx.Err()),
		)
	}

	return errors.Join(serveErr, shutdownErr)
}

func limitConcurrentRequests(next http.Handler, limit int) http.Handler {
	slots := make(chan struct{}, limit)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case slots <- struct{}{}:
			defer func() {
				<-slots
			}()
		default:
			http.Error(w, "Too many active requests", http.StatusServiceUnavailable)
			return
		}

		next.ServeHTTP(w, r)
	})
}

func handleRequest(w http.ResponseWriter, r *http.Request, resolver *dns.Resolver) {
	if r.Method != http.MethodConnect {
		w.Header().Set("Allow", http.MethodConnect)
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || host == "" || port == "" {
		http.Error(w, "Invalid destination", http.StatusBadRequest)
		return
	}

	portNumber, err := strconv.ParseUint(port, 10, 16)
	if err != nil || portNumber == 0 {
		http.Error(w, "Invalid destination port", http.StatusBadRequest)
		return
	}

	hijacker, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "Hijacking not supported", http.StatusInternalServerError)
		return
	}

	destination := r.Host

	if net.ParseIP(host) == nil {
		addresses, err := resolver.LookupIPv4(r.Context(), host)
		if err != nil {
			log.Print("DNS lookup failed")
			http.Error(w, "DNS lookup failed", http.StatusBadGateway)
			return
		}

		destination = net.JoinHostPort(addresses[0].String(), port)
	}

	dialer := net.Dialer{
		Timeout: 5 * time.Second,
	}

	upstream, err := dialer.DialContext(r.Context(), "tcp", destination)
	if err != nil {
		log.Print("Connection failed")
		http.Error(w, "Connection failed", http.StatusBadGateway)
		return
	}
	defer upstream.Close()

	client, buffered, err := hijacker.Hijack()
	if err != nil {
		log.Print("Connection hijack failed")
		return
	}
	defer client.Close()

	cleanupDone := make(chan struct{})

	stopCleanup := context.AfterFunc(r.Context(), func() {
		defer close(cleanupDone)

		client.Close()
		upstream.Close()
	})

	defer func() {
		if !stopCleanup() {
			<-cleanupDone
		}
	}()

	if err := writeConnectionResponse(client, buffered.Writer, 10*time.Second); err != nil {
		return
	}

	var wg sync.WaitGroup
	wg.Add(1)

	// Process the initial TLS record while preserving buffered client data.
	go func() {
		defer wg.Done()

		if err := client.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
			client.Close()
			upstream.Close()
			return
		}

		err := tlsfrag.ForwardInitialRecord(upstream, buffered.Reader)
		clearErr := client.SetReadDeadline(time.Time{})

		if err != nil || clearErr != nil {
			client.Close()
			upstream.Close()
			return
		}

		relay(upstream, buffered.Reader, client)
	}()

	relay(client, upstream, upstream)

	wg.Wait()
}

func writeConnectionResponse(client net.Conn, writer *bufio.Writer, timeout time.Duration) error {
	if err := client.SetWriteDeadline(time.Now().Add(timeout)); err != nil {
		return err
	}

	if _, err := writer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return err
	}

	if err := writer.Flush(); err != nil {
		return err
	}

	return client.SetWriteDeadline(time.Time{})
}

// relay transfers data without prematurely closing the opposite direction.
func relay(dst net.Conn, src io.Reader, peer net.Conn) {
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		peer.Close()
		return
	}

	if tcp, ok := dst.(*net.TCPConn); ok {
		if err := tcp.CloseWrite(); err == nil {
			return
		}
	}

	dst.Close()
	peer.Close()
}
