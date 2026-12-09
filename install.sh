#!/usr/bin/env sh
set -eu

LOCAL_ROOT=""
if [ -n "${0:-}" ] && [ -f "$0" ]; then
  CANDIDATE=$(CDPATH='' cd -- "$(dirname -- "$0")" && pwd)
  if [ -f "$CANDIDATE/go.mod" ] && [ -d "$CANDIDATE/cmd/agy-composer" ]; then
    LOCAL_ROOT="$CANDIDATE"
  fi
fi

if [ -n "$LOCAL_ROOT" ]; then
  BIN="$LOCAL_ROOT/bin/agy-composer"


  if [ ! -x "$BIN" ]; then
    GO_BIN=$(command -v go || true)
    if [ -z "$GO_BIN" ] && [ -x "$HOME/.local/go/bin/go" ]; then
      GO_BIN="$HOME/.local/go/bin/go"
    fi
    if [ -n "$GO_BIN" ]; then
      echo "Building agy-composer Go binary..."
      (cd "$LOCAL_ROOT" && "$GO_BIN" build -trimpath -ldflags="-s -w" -o "$BIN" ./cmd/agy-composer)
    else
      echo "Error: bin/agy-composer not found and 'go' is not installed." >&2
      exit 1
    fi
  fi

  exec "$BIN" install "$@"
fi

case "$(uname -s)" in
  Linux)  OS="linux" ;;
  Darwin) OS="darwin" ;;
  *)
    echo "Error: unsupported OS $(uname -s) (expected Linux or macOS; on Windows use install.ps1)." >&2
    exit 1
    ;;
esac

case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  *)
    echo "Error: unsupported architecture $(uname -m) (expected amd64 or arm64)." >&2
    exit 1
    ;;
esac

REPO="${AGY_COMPOSER_REPO:-ngochung04/agy-tools}"
ASSET="agy-composer-$OS-$ARCH"
if [ -n "${AGY_COMPOSER_VERSION:-}" ]; then
  URL="https://github.com/$REPO/releases/download/$AGY_COMPOSER_VERSION/$ASSET"
else
  URL="https://github.com/$REPO/releases/latest/download/$ASSET"
fi

TMP_DIR=$(mktemp -d)
trap 'rm -rf "$TMP_DIR"' EXIT INT TERM
TMP_BIN="$TMP_DIR/$ASSET"

echo "Downloading $ASSET from $URL..."
if command -v curl >/dev/null 2>&1; then
  curl -fsSL "$URL" -o "$TMP_BIN"
elif command -v wget >/dev/null 2>&1; then
  wget -qO "$TMP_BIN" "$URL"
else
  echo "Error: 'curl' or 'wget' is required to download agy-composer." >&2
  exit 1
fi

chmod +x "$TMP_BIN"
if [ "$OS" = "darwin" ] && command -v xattr >/dev/null 2>&1; then
  xattr -d com.apple.quarantine "$TMP_BIN" 2>/dev/null || true
fi
"$TMP_BIN" install "$@"

case ":${PATH:-}:" in
  *":$HOME/.local/bin:"*) ;;
  *) echo "Note: add \$HOME/.local/bin to your PATH to run the 'agy-composer' CLI." ;;
esac
