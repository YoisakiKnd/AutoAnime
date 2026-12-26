GO ?= go
export CGO_ENABLED := 0
export GOWORK := off
export GOAMD64 := v1
export GOARM64 := v8.0

BUILD = $(GO) build -mod=readonly -trimpath -buildvcs=false -ldflags='-s -w -buildid='
WEB := internal/web/dist
LINUX := autoanime-linux-amd64 autoanime-linux-arm64
MACOS := autoanime-client-darwin-amd64 autoanime-client-darwin-arm64

.PHONY: release web linux-amd64 linux-arm64 macos macos-amd64 macos-arm64 test clean

release: linux-amd64 linux-arm64
	cd dist && (if command -v sha256sum >/dev/null; then sha256sum $(LINUX); else shasum -a 256 $(LINUX); fi) > SHA256SUMS

# Stage outside the embed tree, including when both server builds run in parallel.
web:
	mkdir -p $(WEB)
	@set -eu; \
	tmp=$$(mktemp -d internal/web/.build-XXXXXXXX); \
	trap 'rm -rf "$$tmp"' EXIT; \
	GOOS=js GOARCH=wasm $(BUILD) -tags mygo_noinspector -o "$$tmp/app.wasm" ./cmd/client; \
	$(GO) run -mod=readonly ./scripts/gzip.go < "$$tmp/app.wasm" > "$$tmp/app.wasm.gz"; \
	cp "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/wasm_exec.js"; \
	mv "$$tmp/app.wasm.gz" "$$tmp/wasm_exec.js" $(WEB)/

linux-amd64 linux-arm64: linux-%: web
	GOOS=linux GOARCH=$* $(BUILD) -o dist/autoanime-linux-$* ./cmd/server

macos: macos-amd64 macos-arm64

macos-amd64 macos-arm64: macos-%:
	GOOS=darwin GOARCH=$* $(BUILD) -tags mygo_noinspector -o dist/autoanime-client-darwin-$* ./cmd/client

test:
	$(GO) test -mod=readonly ./...

clean:
	rm -f $(WEB)/app.wasm.gz $(WEB)/wasm_exec.js
	rm -f $(addprefix dist/,$(LINUX) $(MACOS) SHA256SUMS)
