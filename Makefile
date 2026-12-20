# SDK examples for credential-vault plugins.
#
#   make          builds every starter and recipe into dist/
#   make test     builds everything and runs the tests
#   make repro    builds the Go and Rust dists twice and checks digests
#   make clean    removes build output
#
# REWRITE is the credential-vault rewrite checkout, relative to this folder.
# Tests load spec/, core/wasmhost and core/engine from that tree.
# tests/go.mod replace uses the same checkout: from tests/ the default is
# ../../credential-vault-rewrite.
#
# ROOT is the real path of this folder (pwd -P). A symlink cwd would
# otherwise make Go resolve the relative replace from the logical path.

REWRITE ?= ../credential-vault-rewrite
ROOT := $(shell pwd -P)
STARTERS := go rust typescript
RECIPES := ask-host tcp-tls unix tabs table store add-tool integrate-board integrate-feed
REWRITE_ABS := $(shell python3 -c 'import os,sys; root,rewrite=sys.argv[1],sys.argv[2]; path=rewrite if os.path.isabs(rewrite) else os.path.join(root,rewrite); print(os.path.realpath(path))' '$(ROOT)' '$(REWRITE)')
REWRITE_FROM_TESTS := $(shell python3 -c 'import os.path,sys; print(os.path.relpath(sys.argv[1], sys.argv[2]))' '$(REWRITE_ABS)' '$(ROOT)/tests')

.PHONY: all dist test repro clean tools

all: dist

tools:
	./tools-fetch.sh

dist: tools
	$(MAKE) -C go dist
	$(MAKE) -C rust dist
	$(MAKE) -C typescript dist
	@for r in $(RECIPES); do $(MAKE) -C recipes/$$r dist || exit 1; done

repro:
	@tmpdir=$$(mktemp -d); \
	$(MAKE) -C go dist && cp go/dist/SHA256SUMS $$tmpdir/go-1 && \
	$(MAKE) -C go dist && cmp go/dist/SHA256SUMS $$tmpdir/go-1 && \
	$(MAKE) -C rust dist && cp rust/dist/SHA256SUMS $$tmpdir/rust-1 && \
	$(MAKE) -C rust dist && cmp rust/dist/SHA256SUMS $$tmpdir/rust-1 && \
	rm -rf $$tmpdir && \
	echo "go and rust dist digests match across two builds"

test: dist repro
	@test -d "$(REWRITE_ABS)/spec/manifest" || { echo "REWRITE=$(REWRITE) is not a credential-vault rewrite checkout" >&2; exit 1; }
	cd "$(ROOT)/tests" && go mod edit -replace github.com/dlebee/credential-vault=$(REWRITE_FROM_TESTS)
	cd "$(ROOT)/tests" && REWRITE=$(REWRITE_ABS) go test -tags fakes -count=1 -timeout 9m ./...

clean:
	$(MAKE) -C go clean
	$(MAKE) -C rust clean
	$(MAKE) -C typescript clean
	@for r in $(RECIPES); do $(MAKE) -C recipes/$$r clean; done
	rm -rf tools typescript/tools typescript/node_modules typescript/build
