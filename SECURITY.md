# Security Policy

## Network Endpoints

`irestore` sends no telemetry and contacts external servers only when explicitly requested:

| Command / Action | Endpoint | Purpose |
|---|---|---|
| `setup` | `https://www.apple.com/itunes/download/win64` (`secure-appldnld.apple.com`) | Official `iTunes64Setup.exe` archive containing `AppleMobileDeviceSupport64.msi` |
| `setup` | `https://www.catalog.update.microsoft.com` (`catalog.s.download.windowsupdate.com`) | Microsoft Update Catalog signed Apple USB driver `.cab` |
| `ipsw signed`, `ipsw download`, `ipsw verify` | `https://api.ipsw.me/v4` | Hardware model lookup, Apple signing status, and official IPSW metadata/hashes |
| `ipsw download`, `erase/update --ipsw latest` | `https://updates.cdn-apple.com` (from IPSW metadata) | Official IPSW firmware images |
| `erase` / `update` (during restore inside `MobileDevice.dll`) | `https://gs.apple.com` | Apple TSS personalization ticket (SHSH) signing |

## Verification Guarantees

1. `iTunes64Setup.exe` and extracted `AppleMobileDeviceSupport64.msi` must pass `Get-AuthenticodeSignature` with valid status (`0`) and signer subject containing `CN=Apple Inc.` before execution.
2. Driver `.cab` files from Microsoft Update Catalog must pass `Get-AuthenticodeSignature` with a Microsoft Hardware Compatibility / Microsoft / Apple signer before `expand` and `pnputil`.
3. IPSW downloads are streamed to a `.part` file and verified against SHA-256 (or SHA-1 fallback) before replacing the target `.ipsw`. Corrupted partial downloads are deleted automatically.
4. Unsigned Windows binaries (notably `irestore-gui.exe`, which embeds Wails' `WebView2Loader.dll` loader) may trigger SmartScreen or endpoint AV heuristics until code-signed. Verify release checksums against `SHA256SUMS.txt` or build locally from source with `make build`.

## Reporting a Vulnerability

Please report security issues privately through GitHub Security Advisories rather than opening a public issue with exploit details.
