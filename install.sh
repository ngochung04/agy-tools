#!/usr/bin/env sh
set -eu

ROOT=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
BIN="$ROOT/bin/agy-composer"


if [ ! -x "$BIN" ]; then
  GO_BIN=$(command -v go || true)
  if [ -z "$GO_BIN" ] && [ -x "$HOME/.local/go/bin/go" ]; then
    GO_BIN="$HOME/.local/go/bin/go"
  fi
  if [ -n "$GO_BIN" ]; then
    echo "Building agy-composer Go binary..."
    (cd "$ROOT" && "$GO_BIN" build -trimpath -ldflags="-s -w" -o "$BIN" ./cmd/agy-composer)
  else
    echo "Error: bin/agy-composer not found and 'go' is not installed." >&2
    exit 1
  fi
fi

exec "$BIN" install "$@"
