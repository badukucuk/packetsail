# PacketSail

[![CI](https://github.com/badukucuk/packetsail/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/badukucuk/packetsail/actions/workflows/ci.yml)

PacketSail is an open-source DPI circumvention tool written in Go, currently under active development.

## Features

- Local HTTP CONNECT proxy
- Bidirectional TCP tunneling
- TCP half-close support
- DNS over HTTPS (DoH) with IPv4 resolution
- TLS ClientHello fragmentation
- Graceful shutdown with active connection cleanup

## Platform Support

PacketSail has been tested on the following platforms:

- macOS (ARM64)
- Windows 11 (AMD64)

Continuous integration verifies builds, tests, static analysis, and race detection on macOS 15 (ARM64) and Windows Server 2025 (AMD64).

## Security and Resource Management

- Loopback-only proxy access
- Privacy-conscious logging
- CONNECT destination validation
- Bounded DNS response processing and validation
- Concurrent request limiting
- Connection establishment and initial I/O timeouts

## Shutdown Behavior

On macOS, PacketSail initiates a controlled shutdown when it receives SIGINT or SIGTERM. On Windows, pressing Ctrl+C initiates a controlled shutdown.

- New proxy requests are no longer admitted once shutdown is initiated.
- Active DNS lookups and connection attempts are canceled.
- Active CONNECT tunnels are closed.
- The HTTP server and active handlers share a five-second shutdown budget.

Active network transfers may be interrupted during shutdown. Forced process termination may bypass application-level cleanup.

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) for details.
