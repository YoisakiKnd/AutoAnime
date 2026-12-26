GO ?= go
export CGO_ENABLED := 0
export GOWORK := off
export GOAMD64 := v1
export GOARM64 := v8.0

LDFLAGS := -s -w -buildid=
BUILD = $(GO) build -mod=readonly -trimpath -buildvcs=false -ldflags='$(LDFLAGS)'
WEB := internal/web/dist
PLATFORMS := linux-amd64 linux-arm64 darwin-amd64 darwin-arm64 windows-amd64 windows-arm64
SERVERS := $(addprefix server-,$(PLATFORMS))
CLIENTS := $(addprefix client-,$(PLATFORMS))
exe = $(if $(filter windows-%,$(1)),.exe)
BINARIES := $(foreach p,$(PLATFORMS),autoanime-$(p)$(call exe,$(p)) autoanime-client-$(p)$(call exe,$(p)))
NAS := autoanime-linux-amd64 autoanime-linux-arm64
CHECKSUM := $(shell if command -v sha256sum >/dev/null; then echo sha256sum; else echo shasum -a 256; fi)

.PHONY: release servers clients fnos web $(SERVERS) $(CLIENTS) test clean
.PHONY: linux-amd64 linux-arm64 macos macos-amd64 macos-arm64

release: servers clients fnos
	cd dist && $(CHECKSUM) $(BINARIES) AutoAnime-fnOS.zip > SHA256SUMS

servers: $(SERVERS)
clients: $(CLIENTS)

dist:
	mkdir -p dist

# Stage outside the embed tree; all six server builds share one WASM build.
web:
	mkdir -p $(WEB)
	@set -eu; \
	tmp=$$(mktemp -d internal/web/.build-XXXXXXXX); \
	trap 'rm -rf "$$tmp"' EXIT; \
	GOOS=js GOARCH=wasm $(BUILD) -tags mygo_noinspector -o "$$tmp/app.wasm" ./cmd/client; \
	$(GO) run -mod=readonly ./scripts/gzip.go < "$$tmp/app.wasm" > "$$tmp/app.wasm.gz"; \
	cp "$$($(GO) env GOROOT)/lib/wasm/wasm_exec.js" "$$tmp/wasm_exec.js"; \
	mv "$$tmp/app.wasm.gz" "$$tmp/wasm_exec.js" $(WEB)/

# The stem is GOOS-GOARCH. Keep the Windows server a console program.
TARGET = GOOS=$(firstword $(subst -, ,$*)) GOARCH=$(lastword $(subst -, ,$*))
$(SERVERS): server-%: web | dist
	$(TARGET) $(BUILD) -o dist/autoanime-$*$(call exe,$*) ./cmd/server

client-windows-amd64 client-windows-arm64: LDFLAGS += -H=windowsgui
$(CLIENTS): client-%: | dist
	$(TARGET) $(BUILD) -tags mygo_noinspector -o dist/autoanime-client-$*$(call exe,$*) ./cmd/client

# Existing per-platform targets remain usable.
linux-amd64 linux-arm64: linux-%: server-linux-%
macos: macos-amd64 macos-arm64
macos-amd64 macos-arm64: macos-%: client-darwin-%

# Stage an allowlist only. Never archive deploy/.env, local data or stale files.
fnos: linux-amd64 linux-arm64
	@set -eu; \
	tmp=$$(mktemp -d dist/.fnos-XXXXXXXX); \
	trap 'rm -rf "$$tmp"' EXIT; \
	mkdir "$$tmp/dist" "$$tmp/deploy"; \
	cp README.md Dockerfile .dockerignore "$$tmp/"; \
	cp deploy/autoanime.service deploy/compose.yaml deploy/.env.example "$$tmp/deploy/"; \
	cp $(addprefix dist/,$(NAS)) "$$tmp/dist/"; \
	(cd "$$tmp/dist" && $(CHECKSUM) $(NAS) > SHA256SUMS); \
	export TZ=UTC; \
	find "$$tmp" -type f -exec touch -t 198001010000 {} +; \
	(cd "$$tmp" && zip -qXDr AutoAnime-fnOS.zip README.md Dockerfile .dockerignore deploy dist); \
	mv "$$tmp/AutoAnime-fnOS.zip" dist/

test:
	$(GO) test -mod=readonly ./...

clean:
	rm -f $(WEB)/app.wasm.gz $(WEB)/wasm_exec.js
	rm -f $(addprefix dist/,$(BINARIES) AutoAnime-fnOS.zip SHA256SUMS)
