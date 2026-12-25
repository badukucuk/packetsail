# PacketSail

PacketSail is an open-source network tool designed to provide lightweight Discord connectivity on Windows and macOS.

## Status

PacketSail is in early development. Automatic traffic redirection is currently implemented on macOS.

## Features

- DNS-over-HTTPS resolution using Google Public DNS.
- IPv4 and IPv6 address resolution.
- TLS ClientHello parsing and SNI extraction.
- TLS handshake record and TCP write splitting.
- Local TLS relay for Discord traffic.
- Temporary domain-specific DNS routing on macOS.

## Development

### macOS

Requires Go, Xcode Command Line Tools, and administrator privileges.

    go build -o "$TMPDIR/packetsail" ./cmd/packetsail
    sudo "$TMPDIR/packetsail"

### Windows

The standalone TLS relay is available. Automatic traffic redirection is not implemented yet.

    go run ./cmd/packetsail

### Testing

    go test ./...

## Dependencies

- [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) — DNS message parsing and encoding (BSD-3-Clause).
