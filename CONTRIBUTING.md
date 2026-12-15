# Contributing

Contributions are welcome, especially around additional `MobileDevice.dll` edge-case handling and the upcoming Linux `idevicerestore` backend (`internal/backend`).

## Development Setup

- Go 1.26+
- Node.js 22+ and npm (only needed when editing `gui/frontend/`)

## Running Checks

```bash
go test -count=1 ./...
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./...
cd gui/frontend && npm ci && npm run build
cd ../ && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
```

## Guidelines

- Keep `internal/ipsw` and `internal/backend` cross-platform; isolate Windows-specific syscalls behind `//go:build windows` files.
- Never bundle proprietary binaries, DLLs, or firmware images in commits.
- Keep unit tests deterministic using `httptest.NewServer` or synthetic binary fixtures instead of live network calls.
