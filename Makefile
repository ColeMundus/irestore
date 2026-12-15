VERSION ?= 0.1.0
COMMIT  ?= $(shell git rev-parse --short HEAD 2>/dev/null || echo dev)
DATE    ?= $(shell date -u +%Y-%m-%dT%H:%M:%SZ)
LDFLAGS := -s -w -X github.com/colemundus/irestore/internal/version.Version=$(VERSION) -X github.com/colemundus/irestore/internal/version.Commit=$(COMMIT) -X github.com/colemundus/irestore/internal/version.Date=$(DATE)

.PHONY: test build-cli build-gui build checksums clean

test:
	go test -count=1 ./...
	go vet ./...
	GOOS=windows GOARCH=amd64 go vet ./...
	cd gui && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...

build-cli:
	mkdir -p dist
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "$(LDFLAGS)" -o dist/irestore.exe ./cmd/irestore

build-gui:
	mkdir -p dist
	cd gui/frontend && npm ci && npm run build
	cd gui && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags desktop,production -ldflags "-H windowsgui $(LDFLAGS)" -o ../dist/irestore-gui.exe .

build: build-cli build-gui checksums

checksums:
	cd dist && sha256sum irestore.exe irestore-gui.exe > SHA256SUMS.txt

clean:
	rm -rf dist gui/frontend/dist
