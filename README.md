# irestore

CLI and desktop utility for recovering, updating, and wiping iOS devices on Windows.

`irestore` calls Apple's `MobileDevice.dll` (`AMRestorableDevice*`) directly. It lists devices in Recovery, DFU, or normal mode, fetches and SHA-256 verifies signed IPSWs, exits recovery mode, and runs Erase or Update restores.

## Design

- MIT licensed.
- Makes network requests only on `setup`, `ipsw`, `--ipsw latest`, and `Verify`.
- Bundles no Apple binaries, drivers, or firmware.
- Checks Authenticode signatures on installers and drivers before running them, and checks SHA-256 on downloaded IPSWs.
- The CLI (`irestore.exe`) uses only the Go standard library.

## Quick Start (Windows 10/11 x64)

### 1. Check prerequisites

```powershell
irestore.exe doctor
```

If `MobileDevice.dll` or the Apple USB driver is missing, run the prerequisite installer (preview first with `--dry-run`):

```powershell
irestore.exe setup --dry-run
irestore.exe setup
```

`setup` downloads `iTunes64Setup.exe` from Apple, checks its Authenticode signature, extracts and installs `AppleMobileDeviceSupport64.msi`, and installs the signed Apple USB driver from Microsoft Update Catalog if missing.

### 2. List devices and download a signed IPSW

```powershell
irestore.exe list
irestore.exe ipsw signed
irestore.exe ipsw download
```

### 3. Restore, Update, or Exit Recovery

Dry-run first to check hardware (`ChipID`/`BoardID`) against `BuildManifest.plist`:

```powershell
irestore.exe erase --ipsw auto --dry-run
irestore.exe erase --ipsw auto
```

Other restore operations:

```powershell
irestore.exe update --ipsw auto
irestore.exe exit-recovery
irestore.exe erase --ipsw latest --yes
```

Restore logs go to `%LOCALAPPDATA%\irestore\logs\`.

## Desktop GUI

`irestore-gui.exe` wraps the same Go core in a Wails v2 desktop window using Windows' Edge WebView2 runtime:

- Restore: device detection, Exit Recovery, Erase vs Update, local or latest signed IPSW selection, hardware identity match badge, confirmation prompt, and live log stream.
- IPSWs: inspect local cache, verify SHA-256 and Apple signing status, and download signed IPSWs.
- Doctor & Setup: prerequisite checks and guided installation.

## CLI Reference

```text
irestore list [--wait 2s] [--json] [--amds-dir <dir>]
irestore doctor [--json] [--amds-dir <dir>]
irestore setup [--dry-run] [--amds-only] [--driver-only] [--json]
irestore ipsw list [--json]
irestore ipsw signed [--model <id>] [--json] [--amds-dir <dir>] [--wait 2s]
irestore ipsw download [--model <id>] [--build <buildid>] [--out <dir>] [--amds-dir <dir>] [--wait 2s]
irestore ipsw verify <path.ipsw>
irestore erase --ipsw <path|auto|latest> [--ecid <hex>] [--serial <sn>] [--extract-dir <dir>] [--keep-extracted] [--log <file>] [--verbose] [--dry-run] [--yes|-y] [--force] [--amds-dir <dir>] [--wait 2s]
irestore update --ipsw <path|auto|latest> [--ecid <hex>] [--serial <sn>] [--extract-dir <dir>] [--keep-extracted] [--log <file>] [--verbose] [--dry-run] [--yes|-y] [--force] [--amds-dir <dir>] [--wait 2s]
irestore exit-recovery [--ecid <hex>] [--serial <sn>] [--amds-dir <dir>] [--wait 2s]
irestore version
```

## Platform Status

- Windows (`amd64`): Supported via Apple Mobile Device Support (`MobileDevice.dll`).
- Linux (`v1.1` planned): `ipsw` commands (`list`, `signed`, `download`, `verify`) work natively; USB restore via `libimobiledevice`/`idevicerestore` (`internal/backend`) isn't implemented yet.

## Building from Source

Requires Go 1.26+ and Node.js 22+ (for GUI frontend assets):

```bash
make test
make build
```

Cross-compiles from Linux, macOS, or Windows (`CGO_ENABLED=0`).

## Disclaimer

Apple, iPhone, iPad, iOS, and iTunes are trademarks of Apple Inc. This project isn't affiliated with or endorsed by Apple Inc.
