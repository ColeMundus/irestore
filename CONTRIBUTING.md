# Contributing

## Development Setup

- Go 1.26+
- Node.js 22+ and npm (only for `gui/frontend/`)

## Running Checks

```bash
go test -count=1 ./...
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./...
cd gui/frontend && npm ci && npm run build
cd ../ && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...
```

## Guidelines

- Keep `internal/ipsw` and `internal/backend` cross-platform; put Windows syscalls behind `//go:build windows`.
- Don't commit proprietary binaries, DLLs, or firmware images.
- Use `httptest.NewServer` or synthetic binary fixtures in unit tests instead of live network calls.
