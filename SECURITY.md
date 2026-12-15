# Security Policy

## Network Endpoints

`irestore` sends no telemetry and contacts external servers only when you invoke these commands:

| Command / Action | Endpoint | Purpose |
|---|---|---|
| `setup` | `https://www.apple.com/itunes/download/win64` (`secure-appldnld.apple.com`) | `iTunes64Setup.exe` archive containing `AppleMobileDeviceSupport64.msi` |
| `setup` | `https://www.catalog.update.microsoft.com` (`catalog.s.download.windowsupdate.com`) | Microsoft Update Catalog Apple USB driver `.cab` |
| `ipsw signed`, `ipsw download`, `ipsw verify` | `https://api.ipsw.me/v4` | Hardware model lookup, Apple signing status, and IPSW metadata/hashes |
| `ipsw download`, `erase/update --ipsw latest` | `https://updates.cdn-apple.com` (from IPSW metadata) | IPSW firmware images |
| `erase` / `update` (during restore inside `MobileDevice.dll`) | `https://gs.apple.com` | Apple TSS personalization ticket (SHSH) signing |

## Verification

1. `iTunes64Setup.exe` and extracted `AppleMobileDeviceSupport64.msi` must pass `Get-AuthenticodeSignature` with status `0` and signer subject containing `CN=Apple Inc.` before execution.
2. Driver `.cab` files from Microsoft Update Catalog must pass `Get-AuthenticodeSignature` with a Microsoft Hardware Compatibility, Microsoft, or Apple signer before `expand` and `pnputil`.
3. IPSW downloads stream to a `.part` file and must pass SHA-256 (or SHA-1 fallback) before replacing the target `.ipsw`. Corrupted partial files are deleted.
4. Unsigned Windows binaries (including `irestore-gui.exe`, which embeds Wails' `WebView2Loader.dll` loader) can trigger SmartScreen or endpoint AV alerts until signed. Check release hashes against `SHA256SUMS.txt` or build locally with `make build`.

## Reporting a Vulnerability

Report security issues through GitHub Security Advisories rather than opening a public issue.
