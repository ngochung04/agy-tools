#!/usr/bin/env sh
set -eu

ROOT=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
BIN="$ROOT/bin/agy-composer"

if [ -x "$BIN" ]; then
  exec "$BIN" uninstall "$@"
elif command -v agy-composer >/dev/null 2>&1; then
  exec agy-composer uninstall "$@"
else
  echo "Error: agy-composer binary not found." >&2
  exit 1
fi
