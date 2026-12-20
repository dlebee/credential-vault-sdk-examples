# Starter plugin (TypeScript)

A complete plugin you can copy. `plugin.wasm` is TypeScript, bundled with
esbuild 0.25.12 and compiled with extism-js v1.7.0. The daemon `noted` is
the same Go daemon as the Go starter.

The same plugin exists in [`../go`](../go) and [`../rust`](../rust).

## Layout

```
typescript/
├── cvplugin.yaml
├── Makefile
├── package.json      exact npm versions
├── package-lock.json
├── src/index.ts      plugin.wasm source
├── src/index.d.ts    Extism exports and the cv host function
├── noted/            daemon (Go, linux)
└── dist/             build output
```

## Build

```
cd typescript
make
```

`make` runs `./tools-fetch.sh`, which downloads:

- extism-js v1.7.0 from the official `github.com/extism/js-pdk` release,
  checked against the SHA-256 published with that release
- binaryen 132.0.0 from npm, which provides `wasm-merge` (extism-js will
  not run without it)

Downloads are cached under the gitignored `tools/` folder in this
starter, so a plugin copied from it builds on its own. npm packages
(`@extism/js-pdk` 1.1.1, esbuild 0.25.12, typescript 5.8.3) install
from registry.npmjs.org.

The v1.7.0 extism-js binary prints version `1.6.1`. The checksum is what
the build trusts.

## What it does

Same tab and daemon protocol as the Go starter: status, form, busy check
until `checkDone`, `askSecret` onto the `secret` channel, per-vault export
plus `merge`, static rule `example.com:443`, optional tool `helper`.

## Decisions

- npm versions are exact and `package-lock.json` is committed.
- `plugin.wasm` does not import the app module.
- The daemon is Go so the three starters share one vault program.

## Open issues

- extism-js snapshots QuickJS with Wizer, so each wasm build takes several
  seconds even when the TypeScript has not changed.
- `plugin.wasm` is not reproducible. Two `make dist` runs write the same
  `build/index.js` and a different `dist/plugin.wasm`. Only the Wasm data
  section changes. extism-js v1.7.0 has no deterministic flag: Wizer
  snapshots the QuickJS heap after initialization, and that heap includes
  state seeded from WASI random and the clock.
