package tlsrelay

import (
	"bytes"
	"context"
	"io"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/badukucuk/packetsail/internal/diagnostic"
	"github.com/badukucuk/packetsail/internal/doh"
	"github.com/badukucuk/packetsail/internal/tls"
)

// Serve accepts local TCP connections until the context is canceled.
func Serve(ctx context.Context, listener net.Listener) error {
	ctx, cancel := context.WithCancel(ctx)

	var workers sync.WaitGroup

	stop := context.AfterFunc(ctx, func() {
		listener.Close()
	})

	defer func() {
		cancel()
		listener.Close()
		stop()
		workers.Wait()
	}()

	resolver := doh.NewResolver()

	for {
		client, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return diagnostic.Wrap("accept relay connection", err)
		}

		workers.Go(func() {
			if err := handleConnection(ctx, client, resolver); err != nil &&
				ctx.Err() == nil {
				log.Printf("relay: %s", diagnostic.Message(err))
			}
		})
	}
}

func handleConnection(
	ctx context.Context,
	client net.Conn,
	resolver *doh.Resolver,
) error {
	defer client.Close()

	stopClient := context.AfterFunc(ctx, func() {
		client.Close()
	})
	defer stopClient()

	// Limit the time spent waiting for the initial ClientHello.
	if err := client.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return diagnostic.Wrap("set ClientHello read deadline", err)
	}

	name, records, err := tls.ReadSplitClientHello(client)
	if err != nil {
		return diagnostic.Wrap("read ClientHello", err)
	}

	if err := client.SetReadDeadline(time.Time{}); err != nil {
		return diagnostic.Wrap("clear ClientHello read deadline", err)
	}

	name = strings.ToLower(name)

	if !isAllowedHost(name) {
		return diagnostic.New("unsupported hostname")
	}

	upstream, err := dialUpstream(ctx, resolver, name)
	if err != nil {
		return err
	}
	defer upstream.Close()

	stopUpstream := context.AfterFunc(ctx, func() {
		upstream.Close()
	})
	defer stopUpstream()

	// Limit the time spent forwarding the initial ClientHello.
	if err := upstream.SetWriteDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return diagnostic.Wrap("set upstream write deadline", err)
	}

	// Join the fragmented TLS records into a single byte stream.
	fragmented := bytes.Join(records, nil)

	// Split TCP writes after the first two bytes of the TLS header.
	for _, chunk := range [][]byte{fragmented[:2], fragmented[2:]} {
		n, err := upstream.Write(chunk)
		if err != nil {
			return diagnostic.Wrap("write ClientHello", err)
		}
		if n != len(chunk) {
			return diagnostic.Wrap("write ClientHello", io.ErrShortWrite)
		}
	}

	if err := upstream.SetWriteDeadline(time.Time{}); err != nil {
		return diagnostic.Wrap("clear upstream write deadline", err)
	}

	return diagnostic.Wrap("forward TLS traffic", forward(client, upstream))
}

// isAllowedHost restricts the relay to Discord-related domains.
func isAllowedHost(name string) bool {
	domains := []string{
		"discord.com",
		"discord.gg",
		"discord.media",
		"discordapp.com",
		"discordapp.net",
		"discordcdn.com",
		"discordapp.gg",
	}

	for _, domain := range domains {
		if name == domain || strings.HasSuffix(name, "."+domain) {
			return true
		}
	}

	return false
}

func dialUpstream(
	ctx context.Context,
	resolver *doh.Resolver,
	name string,
) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	dialer := net.Dialer{
		Timeout: 5 * time.Second,
	}

	var lastErr error

	// Prefer IPv4 and fall back to IPv6 when necessary.
	for _, recordType := range []int{doh.TypeA, doh.TypeAAAA} {
		addresses, err := resolver.Lookup(ctx, name, recordType)
		if err != nil {
			lastErr = diagnostic.Wrap("resolve upstream", err)
			continue
		}

		for _, address := range addresses {
			target := net.JoinHostPort(address.String(), "443")

			conn, err := dialer.DialContext(ctx, "tcp", target)
			if err == nil {
				return conn, nil
			}

			lastErr = diagnostic.Wrap("connect upstream", err)
		}
	}

	if lastErr != nil {
		return nil, lastErr
	}

	return nil, diagnostic.New("no upstream IP addresses found")
}

// forward copies encrypted traffic in both directions.
func forward(client, upstream net.Conn) error {
	results := make(chan error, 2)

	go func() {
		results <- copyStream(upstream, client)
	}()

	go func() {
		results <- copyStream(client, upstream)
	}()

	firstErr := <-results

	if firstErr != nil {
		client.Close()
		upstream.Close()
	}

	secondErr := <-results

	if firstErr != nil {
		return firstErr
	}

	return secondErr
}

func copyStream(dst, src net.Conn) error {
	if _, err := io.Copy(dst, src); err != nil {
		return err
	}

	// Preserve TCP half-close behavior when one direction reaches EOF.
	if tcp, ok := dst.(*net.TCPConn); ok {
		return tcp.CloseWrite()
	}

	return nil
}
