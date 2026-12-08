package httpproxy

import (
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
	server := &http.Server{
		Addr: address,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			handleRequest(w, r, resolver)
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	listener, err := net.Listen("tcp", address)
	if err != nil {
		return err
	}

	log.Printf("PacketSail | HTTP proxy listening on %s", listener.Addr())

	return server.Serve(listener)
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

	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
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
			log.Printf("DNS lookup failed: %s: %v", host, err)
			http.Error(w, "DNS lookup failed", http.StatusBadGateway)
			return
		}

		destination = net.JoinHostPort(addresses[0].String(), port)
	}

	upstream, err := net.DialTimeout("tcp", destination, 5*time.Second)
	if err != nil {
		log.Printf("Connection failed: %s: %v", r.Host, err)
		http.Error(w, "Connection failed", http.StatusBadGateway)
		return
	}
	defer upstream.Close()

	client, buffered, err := hijacker.Hijack()
	if err != nil {
		log.Printf("Hijack connection: %v", err)
		return
	}
	defer client.Close()

	if _, err := buffered.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
		return
	}

	if err := buffered.Flush(); err != nil {
		return
	}

	log.Printf("Tunnel established: %s", r.Host)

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
