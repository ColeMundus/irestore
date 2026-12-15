# irestore

Lightweight open-source CLI and desktop utility for recovering, updating, and wiping iOS devices on Windows without running `iTunes.exe`, with IPSW download/SHA-256 verification and minimal official prerequisite installation.

`irestore` drives Apple's `MobileDevice.dll` (`AMRestorableDevice*`) directly so technicians can inspect devices in Recovery/DFU/Normal mode, verify or fetch signed IPSWs, exit recovery mode, and run clean `Erase` or `Update` restores when the full iTunes desktop application fails to detect devices.

## Guarantees

- **MIT licensed** — readable Go + React/TypeScript source, zero obfuscation.
- **Zero telemetry** — makes network calls only when you explicitly invoke `setup`, `ipsw`, `--ipsw latest`, or `Verify`.
- **Zero bundled Apple binaries** — never redistributes Apple DLLs, MSIs, drivers, or firmware.
- **Verified downloads** — official Apple installers and Windows drivers are Authenticode-checked before execution; IPSWs are SHA-256 verified against Apple/ipsw.me metadata.
- **Small standalone CLI** — `irestore.exe` uses only the Go standard library (~3–4 MB, no WebView2 or Electron runtime required).

## Quick Start (Windows 10/11 x64)

### 1. Check prerequisites

```powershell
irestore.exe doctor
```

If `MobileDevice.dll` or the Apple USB driver is missing, run the built-in prerequisite installer (or preview first with `--dry-run`):

```powershell
irestore.exe setup --dry-run
irestore.exe setup
```

`setup` downloads Apple's official `iTunes64Setup.exe`, verifies Apple's Authenticode signature, extracts and installs **only** `AppleMobileDeviceSupport64.msi` (never `iTunes64.msi`), and installs the signed Apple USB driver from Microsoft Update Catalog if missing.

### 2. List connected devices & fetch signed IPSW

```powershell
irestore.exe list
irestore.exe ipsw signed
irestore.exe ipsw download
```

### 3. Restore, Update, or Exit Recovery

Dry-run first to inspect device hardware (`ChipID`/`BoardID`) against `BuildManifest.plist`:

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

Restore logs are written under `%LOCALAPPDATA%\irestore\logs\`.

## Desktop GUI

`irestore-gui.exe` provides the same Go core in a Wails v2 Material Design 3 desktop window using Windows' built-in Edge WebView2 runtime:

- **Restore**: device detection, Exit Recovery, `Erase & Restore` vs `Update (Keep Data)`, local/latest IPSW selection, hardware identity match badge, explicit confirmation dialog, live progress & log viewer.
- **IPSWs**: inspect local iTunes/`irestore` cache, verify SHA-256 + Apple signing status, download signed IPSWs with live progress.
- **Doctor & Setup**: live prerequisite diagnostics and dry-run/guided installation.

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

- **Windows (`amd64`)**: Full support via Apple Mobile Device Support (`MobileDevice.dll`).
- **Linux (`v1.1` planned)**: `ipsw` commands (`list`, `signed`, `download`, `verify`) run natively today; USB device restore via `libimobiledevice`/`idevicerestore` (`internal/backend`) is stubbed cleanly pending native Linux hardware testing.

## Building from Source

Requires Go 1.26+ and Node.js 22+ (for GUI frontend assets):

```bash
make test
make build
```

Cross-compiles cleanly from Linux/macOS or Windows (`CGO_ENABLED=0`).

## Disclaimer

Apple, iPhone, iPad, iOS, and iTunes are trademarks of Apple Inc. This project is not affiliated with or endorsed by Apple Inc.
