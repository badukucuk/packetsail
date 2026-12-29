<p align="center">
  <img src="docs/assets/logo.png" alt="PacketSail logo" width="128">
</p>

<h1 align="center">PacketSail</h1>

<p align="center">
  Lightweight, open-source Discord connectivity for Windows and macOS.
</p>

<p align="center">
  <a href="https://github.com/badukucuk/packetsail/releases/latest">
    <img src="https://img.shields.io/github/v/release/badukucuk/packetsail?style=flat-square&color=0891b2" alt="Latest release">
  </a>
  <a href="https://github.com/badukucuk/packetsail/actions/workflows/ci.yml">
    <img src="https://github.com/badukucuk/packetsail/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI">
  </a>
  <a href="go.mod">
    <img src="https://img.shields.io/badge/Go-00ADD8?style=flat-square&logo=go&logoColor=white" alt="Go">
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/License-MIT-22c55e?style=flat-square" alt="License">
  </a>
</p>

<p align="center">
  <img src="https://img.shields.io/badge/macOS-Apple%20silicon-111827?style=flat-square&logo=apple&logoColor=white" alt="macOS Apple silicon">
  <img src="https://img.shields.io/badge/Windows%2011-x64-0078D4?style=flat-square" alt="Windows 11 x64">
</p>

<p align="center">
  <a href="https://github.com/badukucuk/packetsail/releases/latest">
    <img src="https://img.shields.io/badge/Download-Latest%20Release-0891b2?style=for-the-badge" alt="Download latest release">
  </a>
</p>

## Overview

PacketSail provides Discord connectivity through local network services without relying on an external VPN or proxy server.

It uses temporary, platform-specific network routing without permanently modifying system DNS or proxy settings.

PacketSail has no user accounts, analytics, telemetry, or user tracking.

## Before You Start

> [!WARNING]
> - **macOS:** PacketSail is ad-hoc signed but not notarized. Gatekeeper may display a warning that Apple could not verify whether the application is free of malware.
> - **Windows:** Security software may flag or quarantine WinDivert components.
>
> - Review any security warnings before proceeding.

> [!IMPORTANT]
> - On Windows, keep `WinDivert.dll` and `WinDivert64.sys` in the same directory as `packetsail.exe`.
>
> - WinDivert may remain loaded after PacketSail exits. If application files cannot be deleted or replaced, restart Windows and try again before launching PacketSail.

## Getting Started

PacketSail is in early development and has been tested on the following platforms:

| Platform | Architecture | Application |
|---|---|---|
| macOS | Apple silicon (ARM64) | `PacketSail.app` |
| Windows 11 | x64 (AMD64) | `packetsail.exe` |

1. Download the appropriate package from the [Releases](https://github.com/badukucuk/packetsail/releases/latest) page.
2. Extract the archive and launch PacketSail.
3. Locate the PacketSail icon and select **Start**.

Administrator privileges are required. Windows requests them when launching the application, while macOS requests them when starting the network services.

On macOS, the icon appears in the menu bar. On Windows, it may appear under the hidden system tray icons.

Select **Stop** to disable network services or **Quit** to exit the application.

If you encounter an issue, report it on the [Issues](https://github.com/badukucuk/packetsail/issues) page.

## Features

- Native system tray and menu bar controls.
- Single-instance application behavior.
- Lightweight, local network services.
- Temporary, domain-specific DNS routing.
- Network cleanup after normal or unexpected termination.
- Privacy-conscious application diagnostics.

## Privacy

PacketSail does not collect user data for analytics or tracking purposes.

Network data is processed in memory as needed to provide connectivity. PacketSail does not persist packet contents or browsing activity.

PacketSail does not create its own log files or send application diagnostics to external services.

Diagnostic messages exclude DNS query names, peer connection addresses, user-specific file paths, and packet contents. Fixed local listener addresses, ports, and system status codes may appear.

macOS worker diagnostics are sent to the system log. Operating systems and external dependencies may maintain their own logs.

DNS resolution uses Google Public DNS over HTTPS. Encrypted TLS traffic is relayed without decrypting its contents.

## Development

<details>
<summary><strong>Technical Overview</strong></summary>

<br>

- DNS-over-HTTPS resolution using Google Public DNS.
- Windows DNS redirection is limited to unencrypted, outbound, non-loopback UDP DNS queries.
- IPv4 and IPv6 address resolution.
- TLS ClientHello parsing and SNI extraction.
- TLS handshake record and TCP write splitting.
- Local TLS relay for Discord traffic.
- Temporary supplemental DNS configuration on macOS.
- WinDivert-based DNS redirection on Windows.
- Windows DNS cache cleanup at startup.
- Single-instance native tray interface.

</details>

<details>
<summary><strong>Build from Source — macOS</strong></summary>

<br>

Requires Go, Xcode Command Line Tools, and administrator privileges.

```bash
work=$(mktemp -d)
app="$work/PacketSail.app"

mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

CGO_ENABLED=1 go build -o "$app/Contents/MacOS/packetsail" ./cmd/packetsail

cp packaging/macos/Info.plist "$app/Contents/"
cp packaging/macos/app-icon.icns "$app/Contents/Resources/"

open "$app"
```

</details>

<details>
<summary><strong>Build from Source — Windows</strong></summary>

<br>

Requires Windows x64, Go, administrator privileges, and [WinDivert 2.2.2](https://github.com/basil00/WinDivert/releases/tag/v2.2.2).

```powershell
New-Item -ItemType Directory -Path "$env:TEMP\PacketSail" -Force

go build -ldflags="-H=windowsgui" -o "$env:TEMP\PacketSail\packetsail.exe" ./cmd/packetsail
```

Place the x64 `WinDivert.dll` and `WinDivert64.sys` files in the same directory as `packetsail.exe`.

Run from an elevated PowerShell session:

```powershell
& "$env:TEMP\PacketSail\packetsail.exe"
```

To regenerate Windows application resources after changing the icon or manifest:

```powershell
go run github.com/akavel/rsrc@v0.10.2 -arch amd64 -ico packaging/windows/app-icon.ico -manifest packaging/windows/app.manifest -o cmd/packetsail/rsrc_windows_amd64.syso
```

</details>

<details>
<summary><strong>Command-Line Mode</strong></summary>

<br>

PacketSail also supports running without the tray interface.

```bash
packetsail --cli
```

Press `Ctrl+C` to stop PacketSail.

The current source supports displaying the application version:

```bash
packetsail --version
```

On Windows, command-line mode requires a console build without the `-H=windowsgui` linker flag.

</details>

<details>
<summary><strong>Testing and CI</strong></summary>

<br>

```bash
go vet ./...
go build ./...
go test ./...
```

GitHub Actions runs these checks on Windows and macOS for pushes to `main` and pull requests targeting `main`.

Live traffic redirection, recovery, and tray behavior require manual platform testing.

</details>

<details>
<summary><strong>Release Packaging</strong></summary>

<br>

The Release packages workflow builds Windows AMD64 and macOS ARM64 distribution archives from the selected Git revision.

- Pull requests affecting packaging and manual branch runs produce commit-based test packages.
- Pushing a `vX.Y.Z` tag produces versioned packages.
- Packages include third-party licenses and SHA-256 checksums.
- Windows artifacts also include the verified WinDivert source archive and its checksum.

Packages must be reviewed and tested before publishing. The workflow does not publish GitHub releases automatically.

</details>

## Dependencies

| Dependency | Purpose | License |
|---|---|---|
| [golang.org/x/net](https://pkg.go.dev/golang.org/x/net) | DNS message handling | BSD-3-Clause |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) | System APIs | BSD-3-Clause |
| [fyne.io/systray](https://github.com/fyne-io/systray) | Native tray interface | Apache-2.0 |
| [WinDivert](https://github.com/basil00/WinDivert) | Windows packet interception | LGPL-3.0 |

## License

PacketSail is licensed under the [MIT License](LICENSE).

Applicable third-party license texts are included in binary releases. The corresponding WinDivert source archive is distributed alongside Windows releases.

## Project Purpose

PacketSail was developed as an educational and research project to explore network protocols, traffic handling, and platform-specific networking APIs.

Users are responsible for ensuring that their use complies with applicable laws and regulations.
