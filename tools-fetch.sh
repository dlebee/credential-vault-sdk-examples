#!/bin/sh
# Fetch the TypeScript plugin tools. The starter keeps the real script
# and its tools/ folder so a copied plugin can build on its own.
set -eu
ROOT=$(CDPATH= cd -- "$(dirname "$0")" && pwd)
exec "$ROOT/typescript/tools-fetch.sh"
