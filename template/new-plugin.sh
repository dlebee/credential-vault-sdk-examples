#!/bin/sh
# Start a new plugin from one of the starters.
#
#   ./template/new-plugin.sh --from go --id my-plugin --name "My Plugin" \
#       --repo github.com/example/my-plugin --out ../my-plugin
#
# --from is go, rust, or typescript. The script copies that starter, then
# rewrites the plugin id, display name, repository, and Go module path.
set -eu

ROOT=$(CDPATH= cd -- "$(dirname "$0")/.." && pwd)
FROM=""
ID=""
NAME=""
REPO=""
OUT=""

while [ $# -gt 0 ]; do
  case "$1" in
    --from) FROM=$2; shift 2 ;;
    --id) ID=$2; shift 2 ;;
    --name) NAME=$2; shift 2 ;;
    --repo) REPO=$2; shift 2 ;;
    --out) OUT=$2; shift 2 ;;
    -h|--help)
      sed -n '2,10p' "$0"
      exit 0
      ;;
    *) echo "unknown argument $1" >&2; exit 1 ;;
  esac
done

if [ -z "$FROM" ] || [ -z "$ID" ] || [ -z "$NAME" ] || [ -z "$REPO" ] || [ -z "$OUT" ]; then
  echo "usage: $0 --from go|rust|typescript --id ID --name NAME --repo github.com/owner/repo --out DIR" >&2
  exit 1
fi

case "$FROM" in
  go|rust|typescript) ;;
  *) echo "--from must be go, rust, or typescript" >&2; exit 1 ;;
esac

case "$ID" in
  *[!a-z0-9-]*|-*|*-) echo "id must be a lowercase slug" >&2; exit 1 ;;
esac

SRC="$ROOT/$FROM"
if [ ! -d "$SRC" ]; then
  echo "starter $SRC is missing" >&2
  exit 1
fi
if [ -e "$OUT" ]; then
  echo "$OUT already exists" >&2
  exit 1
fi

mkdir -p "$OUT"
# Copy the starter without build output or downloaded packages.
tar -C "$SRC" --exclude dist --exclude target --exclude node_modules --exclude build --exclude tools -cf - . | tar -C "$OUT" -xf -

OLD_ID="starter-$FROM"
if [ "$FROM" = "typescript" ]; then
  OLD_ID="starter-ts"
fi
OLD_REPO="github.com/example/cv-starter-$FROM"
if [ "$FROM" = "typescript" ]; then
  OLD_REPO="github.com/example/cv-starter-ts"
fi
OLD_MOD="github.com/example/cv-starter-$FROM"
if [ "$FROM" = "typescript" ]; then
  OLD_MOD="github.com/example/cv-starter-ts"
fi
NEW_MOD=$REPO
OLD_CRATE=$(printf '%s' "$OLD_ID" | tr '-' '_')
NEW_CRATE=$(printf '%s' "$ID" | tr '-' '_')

# Rewrite identity in text files. Binary build output was not copied.
# Repository and module paths are replaced before the plugin id, because
# those paths contain the old id.
find "$OUT" -type f \( -name '*.yaml' -o -name '*.go' -o -name '*.md' -o -name 'go.mod' -o -name 'Cargo.toml' -o -name 'Cargo.lock' -o -name 'Makefile' -o -name 'package.json' -o -name '*.rs' -o -name '*.ts' \) | while read -r f; do
  tmp=$(mktemp)
  sed -e "s|$OLD_REPO|$REPO|g" \
      -e "s|$OLD_MOD|$NEW_MOD|g" \
      -e "s|$OLD_CRATE|$NEW_CRATE|g" \
      -e "s|$OLD_ID|$ID|g" \
      -e "s|name: Starter|name: $NAME|" \
      -e "s|\"value\": \"Starter\"|\"value\": \"$NAME\"|" \
      -e "s|{ value: \"Starter\" }|{ value: \"$NAME\" }|" \
      "$f" > "$tmp"
  mv "$tmp" "$f"
done

echo "wrote $OUT from the $FROM starter"
echo "next: cd $OUT && make"
