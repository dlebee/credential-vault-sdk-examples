# Build a Starter release folder the way a GitHub release is laid out.
#
#   make          writes dist/
#   make clean    removes dist/ and the TypeScript build folder
#
# plugin.wasm is TypeScript → esbuild → extism-js v1.7.0. The compiler
# and wasm-merge (binaryen from npm) live in ./tools, which is gitignored.
# tools-fetch.sh sits in this folder so a copied plugin builds on its own.

DIST ?= dist
DISTDIR := $(abspath $(DIST))
ROOT := $(abspath .)
TOOLS := $(ROOT)/tools
GO ?= go
GOFLAGS_BUILD := -trimpath -buildvcs=false -ldflags=-buildid=
PATH_TOOLS := $(TOOLS):$(TOOLS)/npm/node_modules/.bin:$(abspath node_modules)/.bin:$(PATH)

.PHONY: all dist clean tools npm

all: dist

tools:
	$(ROOT)/tools-fetch.sh

npm: tools
	npm ci --ignore-scripts --no-fund --no-audit

dist: npm
	rm -rf "$(DISTDIR)" build
	mkdir -p "$(DISTDIR)" build
	./node_modules/.bin/esbuild src/index.ts --bundle --format=cjs --target=es2020 --outfile=build/index.js --platform=neutral
	PATH="$(PATH_TOOLS)" "$(TOOLS)/extism-js" build/index.js -i src/index.d.ts -o "$(DISTDIR)/plugin.wasm"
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
	rm -rf "$(DISTDIR)" build
