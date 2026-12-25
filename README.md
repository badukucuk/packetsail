# PacketSail

PacketSail is an open-source network tool designed to provide lightweight Discord connectivity on Windows and macOS.

## Status

PacketSail is in early development.

## Features

- DNS-over-HTTPS resolution using Google Public DNS.
- IPv4 and IPv6 address resolution.
- TLS ClientHello parsing and SNI extraction.
- TLS handshake record splitting.
- Local TLS relay for Discord traffic.

## Development

Run the local TLS relay with:

    go run ./cmd/packetsail

The relay listens on `127.0.0.1:9878`.
Automatic traffic redirection is not implemented yet.

Run the tests with:

    go test ./...
