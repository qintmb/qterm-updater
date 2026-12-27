#!/usr/bin/env sh
set -eu

REPO="qintmb/qterm-updater"
BINARY="qterm-updater"
VERSION="${VERSION:-latest}"
PREFIX="${PREFIX:-$HOME/.local}"
INSTALL_DIR="${INSTALL_DIR:-$PREFIX/bin}"

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$os" in
  darwin|linux) ;;
  *)
    echo "Unsupported OS: $os (supported: darwin, linux)" >&2
    exit 1
    ;;
esac

arch="$(uname -m)"
case "$arch" in
  x86_64|amd64) arch="amd64" ;;
  arm64|aarch64) arch="arm64" ;;
  *)
    echo "Unsupported architecture: $arch (supported: amd64, arm64)" >&2
    exit 1
    ;;
esac

need_cmd() {
  if ! command -v "$1" >/dev/null 2>&1; then
    echo "Missing required command: $1" >&2
    exit 1
  fi
}

need_cmd curl
need_cmd tar

if [ "$VERSION" = "latest" ]; then
  tag="$(curl -fsSL -H "Accept: application/vnd.github+json" \
    "https://api.github.com/repos/$REPO/releases/latest" \
    | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
  if [ -z "$tag" ]; then
    echo "Failed to resolve latest release tag from GitHub." >&2
    exit 1
  fi
else
  tag="$VERSION"
fi

asset="${BINARY}_${os}_${arch}.tar.gz"
base_url="https://github.com/$REPO/releases/download/$tag"

tmpdir="$(mktemp -d)"
trap 'rm -rf "$tmpdir"' EXIT

echo "Downloading $BINARY $tag ($os/$arch)..."
curl -fsSL "$base_url/$asset" -o "$tmpdir/$asset"

if curl -fsSL "$base_url/checksums.txt" -o "$tmpdir/checksums.txt" 2>/dev/null; then
  expected="$(awk -v file="$asset" '$2 == file || $2 == ("*" file) { print $1; exit }' "$tmpdir/checksums.txt")"
  if [ -n "$expected" ]; then
    if command -v sha256sum >/dev/null 2>&1; then
      actual="$(sha256sum "$tmpdir/$asset" | awk '{print $1}')"
    elif command -v shasum >/dev/null 2>&1; then
      actual="$(shasum -a 256 "$tmpdir/$asset" | awk '{print $1}')"
    else
      actual=""
    fi
    if [ -n "$actual" ] && [ "$actual" != "$expected" ]; then
      echo "Checksum verification failed for $asset" >&2
      exit 1
    fi
  fi
fi

tar -xzf "$tmpdir/$asset" -C "$tmpdir"
if [ ! -f "$tmpdir/$BINARY" ]; then
  echo "Binary $BINARY not found in $asset" >&2
  exit 1
fi

mkdir -p "$INSTALL_DIR"
install -m 0755 "$tmpdir/$BINARY" "$INSTALL_DIR/$BINARY"
echo "Installed $BINARY $tag to $INSTALL_DIR/$BINARY"

case ":${PATH:-}:" in
  *":$INSTALL_DIR:"*) ;;
  *)
    echo "Add $INSTALL_DIR to your PATH:"
    echo "  export PATH=\"$INSTALL_DIR:\$PATH\""
    ;;
esac
