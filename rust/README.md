# Starter plugin (Rust)

A complete plugin you can copy. `plugin.wasm` is Rust, built with the
Extism kit `extism-pdk` 1.4.1 for `wasm32-unknown-unknown`. The daemon
`noted` is the same Go daemon as the Go starter.

The same plugin exists in [`../go`](../go) and [`../typescript`](../typescript).

## Layout

```
rust/
├── cvplugin.yaml
├── Makefile
├── wasm/             plugin.wasm (Rust, extism-pdk)
│   ├── Cargo.toml    exact crate versions
│   ├── Cargo.lock
│   └── src/lib.rs
├── noted/            daemon (Go, linux)
└── dist/             build output
```

## Build

```
cd rust
make
```

You need the `wasm32-unknown-unknown` target (`rustup target add wasm32-unknown-unknown`).
`make` uses `cargo build --locked` so `Cargo.lock` pins every crate.
`RUSTFLAGS` remaps `$HOME` so rustc paths do not land in `plugin.wasm`.

## What it does

Same tab and daemon protocol as the Go starter: status, form, busy check
until `checkDone`, `askSecret` onto the `secret` channel, per-vault export
plus `merge`, static rule `example.com:443`, optional tool `helper`.

Read `wasm/src/lib.rs` for the Extism Rust shape: `#[plugin_fn]` exports
and `#[host_fn]` for `cv`.

## Decisions

- Crate versions are exact (`=1.4.1`) and `Cargo.lock` is committed.
- `plugin.wasm` does not import the app module.
- The daemon is Go so the three starters share one vault program.

## Open issues

- `--locked` pins the crate graph. Two machines still need the same rustc
  to produce the same `plugin.wasm` bytes.
