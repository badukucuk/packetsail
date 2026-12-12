package httpproxy

import (
	"bufio"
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

// ListenAndServe starts a local HTTP proxy server.
func ListenAndServe(address string, resolver *dns.Resolver) error {
	const maxConcurrentRequests = 64

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handleRequest(w, r, resolver)
	})

	server := &http.Server{
		Addr:              address,
		Handler:           limitConcurrentRequests(handler, maxConcurrentRequests),
		ReadHeaderTimeout: 10 * time.Second,
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}

	log.Printf("HTTP proxy listening on %s", listener.Addr())

	return server.Serve(listener)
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
