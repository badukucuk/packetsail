# PacketSail

PacketSail is an open-source DPI circumvention tool written in Go, currently under active development.

## Features

- Local HTTP CONNECT proxy
- Bidirectional TCP tunneling
- TCP half-close support
- DNS over HTTPS (DoH) with IPv4 resolution
- TLS ClientHello fragmentation

## Security and Resource Management

- Loopback-only proxy access
- Privacy-conscious logging
- CONNECT destination validation
- Bounded DNS response processing and validation
- Concurrent request limiting
- Connection establishment and initial I/O timeouts

## License

Licensed under the Apache License, Version 2.0. See [LICENSE](LICENSE) for details.
