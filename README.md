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
- Native system tray controls on Windows and macOS.

## Usage

Download and extract the archive for your platform from the [Releases](https://github.com/badukucuk/packetsail/releases) page.

### macOS

Open `PacketSail.app` and select Start from the menu bar. Administrator privileges are requested when starting the network services.

### Windows

Open `packetsail.exe`, approve the administrator permission prompt, and select Start from the system tray.

Keep `WinDivert.dll` and `WinDivert64.sys` in the same directory as the executable.

WinDivert may remain loaded after PacketSail exits. If Windows prevents you from deleting or replacing the application files, restart your computer and try again before launching PacketSail.

If security software flags any files, review the detection before proceeding.

### Tray behavior

The tray menu displays the current PacketSail version.

PacketSail allows only one tray instance at a time.

A brief message is displayed when the tray application is launched. Starting or stopping the network services does not display this message.

On Windows, the PacketSail icon may appear in the hidden system tray icons menu. On macOS, the icon appears in the menu bar.

### Command-line mode

PacketSail also supports running without the tray interface using the `--cli` flag.

Use `--version` to display the current PacketSail version.

On Windows, command-line mode requires a console build without the `-H=windowsgui` linker flag.

Press `Ctrl+C` to stop PacketSail in command-line mode.

### Diagnostics and privacy

PacketSail's application diagnostic messages report service operations, error categories and system status codes without including DNS query names, peer connection addresses, user-specific file paths or packet contents. Fixed local listener addresses and ports may appear. PacketSail does not create its own log files or send diagnostic logs to external services. macOS worker diagnostics are sent to the system log. The operating system and external dependencies may maintain their own logs.

## Development

### macOS

Requires Go, Xcode Command Line Tools, and administrator privileges.

    work=$(mktemp -d)
    app="$work/PacketSail.app"

    mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

    CGO_ENABLED=1 go build -o "$app/Contents/MacOS/packetsail" ./cmd/packetsail

    cp packaging/macos/Info.plist "$app/Contents/"
    cp packaging/macos/app-icon.icns "$app/Contents/Resources/"

    open "$app"

### Windows

Requires Windows x64, Go, administrator privileges, and [WinDivert 2.2.2](https://github.com/basil00/WinDivert/releases/tag/v2.2.2).

    New-Item -ItemType Directory -Path "$env:TEMP\PacketSail" -Force
    go build -ldflags="-H=windowsgui" -o "$env:TEMP\PacketSail\packetsail.exe" ./cmd/packetsail

Place the x64 `WinDivert.dll` and `WinDivert64.sys` files in the same directory as `packetsail.exe`.

Run from an elevated PowerShell session:

    & "$env:TEMP\PacketSail\packetsail.exe"

WinDivert may be flagged by security software. Obtain it from the official release page and verify any security alerts before proceeding.

Windows DNS redirection handles unencrypted UDP DNS queries. DNS-over-HTTPS, TCP DNS, and loopback DNS queries are not redirected.

PacketSail clears the Windows DNS client cache once at startup to avoid stale DNS results.

To regenerate the Windows application resources after changing the icon or manifest:

```powershell
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico packaging/windows/app-icon.ico -manifest packaging/windows/app.manifest -o cmd/packetsail/rsrc_windows_amd64.syso
```

### Testing

    go vet ./...
    go build ./...
    go test ./...

GitHub Actions runs these checks on Windows (x64) and macOS (ARM64) for pushes to `main` and pull requests targeting `main`.

Live traffic redirection and tray behavior require manual platform testing.

### Release packages

The Release packages workflow builds Windows AMD64 and macOS ARM64 distribution archives from the selected Git revision. Packaging pull requests and manual branch runs produce commit-based test packages. Pushing a `vX.Y.Z` tag produces versioned packages.

Download the platform artifacts from the workflow run after both jobs succeed. Each contains the distribution archive and its SHA-256 checksum; the Windows artifact also includes the verified WinDivert source archive and its checksum. Review and test the packages before attaching them to a GitHub release. The workflow does not publish releases automatically.

## Dependencies

- [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) — DNS message parsing and encoding (BSD-3-Clause).
- [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) — Platform-specific system API access (BSD-3-Clause).
- [fyne.io/systray](https://github.com/fyne-io/systray) — Native system tray interface (Apache-2.0).
- [WinDivert](https://github.com/basil00/WinDivert) — Windows packet interception (LGPL-3.0).

## License

PacketSail is licensed under the [MIT License](LICENSE).

Binary releases include the applicable third-party license texts. Windows releases bundle WinDivert under the LGPLv3 license, with its corresponding source archive provided alongside the release.

## Project Purpose

PacketSail was developed as an educational and research project to explore network protocols, traffic handling, and platform-specific networking APIs.

Users are responsible for ensuring that their use complies with applicable laws and regulations.
