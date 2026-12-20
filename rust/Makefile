# Build a Starter release folder the way a GitHub release is laid out.
#
#   make          writes dist/
#   make clean    removes dist/
#
# The daemon uses -trimpath, -buildvcs=false and an empty build id.
# The wasm crate is built with --locked so Cargo.lock pins every crate.
# RUSTFLAGS remaps $HOME so rustc paths do not land in plugin.wasm.

DIST ?= dist
DISTDIR := $(abspath $(DIST))
GO ?= go
GOFLAGS_BUILD := -trimpath -buildvcs=false -ldflags=-buildid=
WASM_DIR := wasm
WASM_OUT := $(WASM_DIR)/target/wasm32-unknown-unknown/release/starter_rust.wasm

.PHONY: all dist clean

all: dist

dist:
	rm -rf "$(DISTDIR)"
	mkdir -p "$(DISTDIR)"
	cd $(WASM_DIR) && CARGO_INCREMENTAL=0 RUSTFLAGS="--remap-path-prefix=$(HOME)=/remap" cargo build --release --locked --target wasm32-unknown-unknown
	cp "$(WASM_OUT)" "$(DISTDIR)/plugin.wasm"
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 $(GO) build $(GOFLAGS_BUILD) -o "$(DISTDIR)/noted-linux-arm64" ./noted
	GOOS=linux GOARCH=amd64 CGO_ENABLED=0 $(GO) build $(GOFLAGS_BUILD) -o "$(DISTDIR)/noted-linux-amd64" ./noted
	@wasm=$$(shasum -a 256 "$(DISTDIR)/plugin.wasm" | awk '{print $$1}'); \
	arm=$$(shasum -a 256 "$(DISTDIR)/noted-linux-arm64" | awk '{print $$1}'); \
	amd=$$(shasum -a 256 "$(DISTDIR)/noted-linux-amd64" | awk '{print $$1}'); \
	sed -e "s|plugin.wasm: \"sha256:…\"|plugin.wasm: \"sha256:$$wasm\"|" \
	    -e "s|noted-linux-arm64: \"sha256:…\"|noted-linux-arm64: \"sha256:$$arm\"|" \
	    -e "s|noted-linux-amd64: \"sha256:…\"|noted-linux-amd64: \"sha256:$$amd\"|" \
	    cvplugin.yaml > "$(DISTDIR)/cvplugin.yaml"
	cd "$(DISTDIR)" && shasum -a 256 cvplugin.yaml plugin.wasm noted-linux-arm64 noted-linux-amd64 > SHA256SUMS

clean:
	rm -rf "$(DISTDIR)" "$(WASM_DIR)/target"
