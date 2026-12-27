# PacketSail

PacketSail is an open-source network tool designed to provide lightweight Discord connectivity on Windows and macOS.

## Status

PacketSail is in early development and has been tested on:

- macOS (Apple silicon).
- Windows 11 (x64).

## Features

- DNS-over-HTTPS resolution using Google Public DNS.
- IPv4 and IPv6 address resolution.
- TLS ClientHello parsing and SNI extraction.
- TLS handshake record and TCP write splitting.
- Local TLS relay for Discord traffic.
- Temporary domain-specific DNS routing on macOS.
- WinDivert-based DNS redirection on Windows.

## Usage

Download and extract the archive for your platform from the [Releases](https://github.com/badukucuk/packetsail/releases) page.

Press `Ctrl+C` to stop PacketSail.

### macOS

Open a terminal in the extracted directory and run:

    sudo ./packetsail

### Windows

Open an elevated PowerShell session in the extracted directory and run:

    .\packetsail.exe

Keep `WinDivert.dll` and `WinDivert64.sys` in the same directory as the executable.

WinDivert may remain loaded after PacketSail exits. If Windows prevents you from deleting or replacing the application files, restart your computer and try again before launching PacketSail.

If security software flags any files, review the detection before proceeding.

## Development

### macOS

Requires Go, Xcode Command Line Tools, and administrator privileges.

    go build -o "$TMPDIR/packetsail" ./cmd/packetsail
    sudo "$TMPDIR/packetsail"

### Windows

Requires Windows x64, Go, administrator privileges, and [WinDivert 2.2.2](https://github.com/basil00/WinDivert/releases/tag/v2.2.2).

    New-Item -ItemType Directory -Path "$env:TEMP\PacketSail" -Force
    go build -o "$env:TEMP\PacketSail\packetsail.exe" ./cmd/packetsail

Place the x64 `WinDivert.dll` and `WinDivert64.sys` files in the same directory as `packetsail.exe`.

Run from an elevated PowerShell session:

    & "$env:TEMP\PacketSail\packetsail.exe"

WinDivert may be flagged by security software. Obtain it from the official release page and verify any security alerts before proceeding.

Windows DNS redirection handles unencrypted UDP DNS queries. DNS-over-HTTPS, TCP DNS, and loopback DNS queries are not redirected.

PacketSail clears the Windows DNS client cache once at startup to avoid stale DNS results.

### Testing

    go vet ./...
    go build ./...
    go test ./...

GitHub Actions runs these checks on Windows (x64) and macOS (ARM64) for pushes to `main` and pull requests targeting `main`.

Live traffic redirection requires manual platform testing.

## Dependencies

- [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) — DNS message parsing and encoding (BSD-3-Clause).
- [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) — Windows API access (BSD-3-Clause).
- [WinDivert](https://github.com/basil00/WinDivert) — Windows packet interception (LGPL-3.0).

## License

PacketSail is licensed under the [MIT License](LICENSE).

Binary releases include the applicable third-party license texts. Windows releases bundle WinDivert under the LGPLv3 license, with its corresponding source archive provided alongside the release.

## Project Purpose

PacketSail was developed as an educational and research project to explore network protocols, traffic handling, and platform-specific networking APIs.

Users are responsible for ensuring that their use complies with applicable laws and regulations.
