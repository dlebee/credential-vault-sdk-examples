# Starter plugin (Go)

A complete plugin you can copy. `plugin.wasm` is Go, built with the Extism
kit `github.com/extism/go-pdk` v1.1.3. The daemon `noted` is Go, built for
linux arm64 and linux amd64.

The same plugin exists in [`../rust`](../rust) and [`../typescript`](../typescript)
so you can compare the three languages. The tab, the daemon protocol, and
the manifest crossings are the same.

## Layout

```
go/
├── cvplugin.yaml     source manifest; asset digests are placeholders
├── Makefile          writes dist/ the way a GitHub release is laid out
├── wasm/             plugin.wasm (Go, wasip1, Extism ABI)
├── noted/            daemon (linux in the vault)
└── dist/             build output
    ├── cvplugin.yaml manifest with real sha256 digests
    ├── plugin.wasm
    ├── noted-linux-arm64
    ├── noted-linux-amd64
    └── SHA256SUMS
```

## Build

```
cd go
make
```

`make` writes `dist/` with `-trimpath`, `-buildvcs=false` and an empty
build id. The same inputs produce the same bytes. `SHA256SUMS` lists every
other file in `dist/`.

## What it does

`start` remembers the vault and asks `noted` for `status`.

The tab shows:

- a `status` line
- a form with one text field, **Save note**, which calls the daemon `setNote`
- **Check the daemon**, which returns a busy view at once; `noted` notifies
  `checkDone` when the check finishes, and the app redraws the tab
- **Save a token**, which calls `askSecret`; the typed bytes go only to the
  daemon's `secret` channel; the view shows `delivered` or `cancelled`
- **Export notes**, which writes `notes/<vault>.txt`; `merge` rebuilds
  `notes/all.txt`
- **Add helper**, which calls `addTool` for the optional tool `helper`

The static rule `example.com:443` is the only host this vault may reach.

`noted` reads `CV_VAULT`, `CV_CONTROL_SOCKET`, `CV_CHANNEL_SECRET_SOCKET`
and `CV_DATA_DIR`. Control is newline-delimited JSON-RPC 2.0. The secret
channel protocol is a 4-byte big-endian length, then that many bytes; the
daemon writes `ok\n` and closes. A fakes build (`-tags fakes`) appends
received askSecret bytes to the file named by `CV_HELLO_TEST_SECRET_OUT`.
A normal build has no such path.

## Walkthrough for a first-time author

1. Read `cvplugin.yaml`. The fields that need approval are `channels`,
   `networkRules` and `exports`. Everything else is identity and files.
2. Read `wasm/main.go`. Each exported function is one protocol method.
   Host calls go through `cv` as JSON-RPC.
3. Read `noted/server.go`. The daemon listens on the control socket and
   on the secret channel. Slow work returns at once and notifies later.
4. Run `make` and look at `dist/`. That folder is what the app installs.

## Decisions

- The source manifest keeps the placeholder digest `sha256:…`. The build
  writes real digests into `dist/cvplugin.yaml`.
- `plugin.wasm` uses `encoding/json` only. It does not import the app module.
- The inner `daemon.call` is a complete request (`jsonrpc`, `id`, `method`).
- The optional tool is an exact pin from `example.com`. Replace the URL and
  digest before you ship a real plugin.
- Nothing derived from an `askSecret` value reaches plugin.wasm or its view.

## Open issues

- The curl-style quoting of export paths is left to a later plugin that
  actually writes a command line.
- The optional tool pin is a sample. A real plugin should pin a file whose
  digest you have checked.
