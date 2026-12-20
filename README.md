# credential-vault SDK examples

Starter plugins and short recipes for [credential-vault](https://github.com/dlebee/credential-vault).
A plugin is a manifest (`cvplugin.yaml`), a sandboxed `plugin.wasm` that
draws its screens with the frozen component set, and one or more daemons
that run inside a Touch ID-gated Linux vault.

This folder is the public examples tree. The rewrite that implements the
app, the protocol, and the host lives in a sibling checkout. Tests import
that checkout. They do not start the macOS app.

## Layout

```
go/                 starter plugin.wasm in Go (Extism go-pdk)
rust/               starter plugin.wasm in Rust (extism-pdk)
typescript/         starter plugin.wasm in TypeScript (@extism/js-pdk)
recipes/            one focused Go example per host feature
template/           script that copies a starter and renames it
tests/              manifest, dist, wasmhost, and engine checks
tools-fetch.sh      wrapper around typescript/tools-fetch.sh
Makefile            build, test, clean
```

Each starter is a complete plugin: manifest, wasm source, Go daemon
`noted` for linux arm64 and amd64, and a Makefile that writes a
release-style `dist/` (manifest with real digests, assets, `SHA256SUMS`).
The three starters show the same tab so you can compare languages:

- a `status` line
- a form
- a button that calls the daemon over control and shows a busy view until
  the daemon's `notify` arrives
- an `askSecret` token that goes only to the daemon's secret channel
- a per-vault export plus a shared export built by `merge`
- a static network rule `example.com:443`
- one optional tool

Recipes, each in its own folder:

| Folder | What it shows |
|---|---|
| `recipes/ask-host` | dynamic network rule with `askHost` |
| `recipes/tcp-tls` | TCP channel with TLS client certificates |
| `recipes/unix` | unix channel |
| `recipes/tabs` | tabs in the component set |
| `recipes/table` | table with select many and a `needs:` button |
| `recipes/store` | `store` for small plugin state |
| `recipes/add-tool` | `addTool` for an optional tool |

## Build and test

You need Go (wasip1/wasm), and for the Rust starter the
`wasm32-unknown-unknown` target. The TypeScript starter downloads
extism-js v1.7.0 and binaryen 132.0.0 on first build.

Place the rewrite checkout next to this folder:

```
credential-vault-rewrite/     # branch rewrite
credential-vault-sdk-examples/
```

`REWRITE` is the one variable that names that checkout. The default is
`../credential-vault-rewrite`. From `tests/`, `go.mod` replaces
`github.com/dlebee/credential-vault` with `../../credential-vault-rewrite`.

```
make          # writes every dist/
make test     # builds everything and runs the tests
make clean
```

`make test` is the command for this repository. It validates every
manifest with `spec/manifest`, checks `dist/` digests and `SHA256SUMS`,
loads each `plugin.wasm` in `core/wasmhost` with a fake host, drives
`start`, every `ui` event and `merge`, validates every returned tree with
`spec/components`, and installs the three starters into `core/engine` on
fakes (`-tags fakes`). The engine flow is unlock, view, the daemon call,
the secret, the export, and lock. The tests assert that the secret never
appears in a view, a log, or an audit entry.

To start a new plugin from a starter:

```
./template/new-plugin.sh --from go --id my-plugin --name "My Plugin" \
    --repo github.com/example/my-plugin --out ../my-plugin
```

`--from` is `go`, `rust`, or `typescript`.

## Decisions

- Starters and recipes use `encoding/json` (or the language equivalent).
  They do not import the app module. Tests do, through `REWRITE`.
- Source manifests keep placeholder asset digests. `make dist` writes the
  real `sha256:` hashes into `dist/cvplugin.yaml`. The release verifier
  refuses a `dist/` manifest that still contains the placeholder, including
  in a comment.
- Go builds use `-trimpath`, `-buildvcs=false` and an empty build id. The
  Rust wasm build remaps `$HOME` so rustc paths do not land in
  `plugin.wasm`.
- Downloads are Go modules, crates.io, npm, and the pinned extism-js
  v1.7.0 release asset, each with an exact version. `typescript/tools-fetch.sh`
  checks the extism-js SHA-256. Cached files live in the gitignored
  `typescript/tools/` folder so a copied TypeScript plugin builds on
  its own.
- `make repro` builds the Go and Rust starters twice and checks that
  `dist/SHA256SUMS` matches.
- The inner `daemon.call` is a complete JSON-RPC request (`jsonrpc`, `id`,
  `method`).
- Optional tools in the starters are sample pins from `example.com`.
  Replace the URL and digest before you ship a real plugin.
- Nothing derived from an `askSecret` value reaches plugin.wasm or its
  view. A fakes build of `noted` (`-tags fakes`) can append received bytes
  to `CV_HELLO_TEST_SECRET_OUT` so tests can see what the daemon got.

## Open issues

- `spec/protocol` has no typed `askSecret` params yet. The starters send a
  well-formed JSON-RPC request; the host accepts it.
- The TypeScript compiler extism-js v1.7.0 prints version `1.6.1`. The
  SHA-256 of the release asset is what the build trusts.
- TypeScript `plugin.wasm` is not reproducible. extism-js v1.7.0
  snapshots QuickJS with Wizer and has no deterministic flag. The
  snapshot includes QuickJS heap state seeded from WASI random and the
  clock, so the Wasm data section changes on every build. Go and Rust
  dists are checked with `make repro`.
- Recipe daemons share one `reciped` program. A recipe that needs a
  channel still copies that folder so each recipe stays self-contained.
