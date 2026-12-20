#!/bin/sh
# Download the pinned TypeScript plugin tools into tools/ next to this
# script. A plugin copied from the TypeScript starter keeps this file
# and its own tools/ folder, so it builds without the examples tree.
#
# extism-js comes from the official js-pdk GitHub release and is checked
# against the SHA-256 published with that release. npm packages come from
# registry.npmjs.org at exact versions.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
TOOLS="$ROOT/tools"
mkdir -p "$TOOLS"

os=$(uname -s | tr '[:upper:]' '[:lower:]')
arch=$(uname -m)
case "$arch" in
  arm64|aarch64) arch=aarch64 ;;
  x86_64|amd64) arch=x86_64 ;;
  *) echo "unsupported architecture $arch" >&2; exit 1 ;;
esac
case "$os" in
  darwin) os=macos ;;
  linux) os=linux ;;
  *) echo "unsupported OS $os" >&2; exit 1 ;;
esac

asset="extism-js-${arch}-${os}-v1.7.0.gz"
case "$asset" in
  extism-js-aarch64-macos-v1.7.0.gz) want=12c01c2bb2240a6a05a4f8babe680c793c397d84e6a1497a7ca1312e78a475c3 ;;
  extism-js-x86_64-macos-v1.7.0.gz) want=cce4a756eceb34b5aaac5ea864607d6c8b0610535e2c1b0c05a96bdbda69c7bb ;;
  extism-js-aarch64-linux-v1.7.0.gz) want=025f4050b199d68413c159bde1187271ae270021a9f7171e7beb509922821f2a ;;
  extism-js-x86_64-linux-v1.7.0.gz) want=63b72da2f5e88655522dc21477de549f238a2f40546a69ce4e0fce7e78654035 ;;
  *) echo "no pinned checksum for $asset" >&2; exit 1 ;;
esac

gz="$TOOLS/$asset"
if [ ! -f "$gz" ]; then
  curl -fsSL -o "$gz" "https://github.com/extism/js-pdk/releases/download/v1.7.0/$asset"
fi
got=$(shasum -a 256 "$gz" | awk '{print $1}')
if [ "$got" != "$want" ]; then
  echo "SHA-256 mismatch for $asset: got $got want $want" >&2
  rm -f "$gz"
  exit 1
fi
if [ ! -x "$TOOLS/extism-js" ]; then
  gzip -dc "$gz" > "$TOOLS/extism-js"
  chmod 755 "$TOOLS/extism-js"
fi

# binaryen from npm provides wasm-merge, which extism-js requires.
# esbuild is installed in the TypeScript starter; this folder only holds
# the shared compiler bits.
if [ ! -x "$TOOLS/npm/node_modules/.bin/wasm-merge" ]; then
  mkdir -p "$TOOLS/npm"
  cd "$TOOLS/npm"
  npm install --ignore-scripts --no-fund --no-audit --save-exact binaryen@132.0.0
fi
