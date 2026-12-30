#!/usr/bin/env bash
# Build libghostty-vt 1.1.0 into .deps/ghostty-vt.
# Requires Zig 0.17.x on PATH. See README.md.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
VERSION="1.1.0"
PREFIX="${GHOSTTY_VT_PREFIX:-$ROOT/.deps/ghostty-vt}"
TARBALL="libghostty-vt-${VERSION}.tar.gz"
URL="https://release.files.ghostty.org/libghostty-vt/${VERSION}/${TARBALL}"
SHA256="e6bc7f1299b57c74c61fbf8d8a05cc102974d0a848731dae568bb7a362eee570"

if [[ -f "$PREFIX/lib/libghostty-vt.a" && -f "$PREFIX/include/ghostty/vt.h" ]]; then
  echo "libghostty-vt ${VERSION} already installed at $PREFIX"
  exit 0
fi

if ! command -v zig >/dev/null 2>&1; then
  echo "zig 0.17 is required to build libghostty-vt. Install Zig 0.17.x and retry." >&2
  exit 1
fi

ZIG_VER="$(zig version)"
case "$ZIG_VER" in
  0.17.*) ;;
  *)
    echo "libghostty-vt ${VERSION} needs Zig 0.17.x, found ${ZIG_VER}" >&2
    exit 1
    ;;
esac

WORKDIR="$(mktemp -d)"
trap 'rm -rf "$WORKDIR"' EXIT

echo "Downloading ${URL}"
curl -fsSL -o "$WORKDIR/$TARBALL" "$URL"
if command -v sha256sum >/dev/null 2>&1; then
  echo "${SHA256}  $WORKDIR/$TARBALL" | sha256sum -c -
elif command -v shasum >/dev/null 2>&1; then
  echo "${SHA256}  $WORKDIR/$TARBALL" | shasum -a 256 -c -
else
  echo "sha256sum or shasum is required to verify the libghostty-vt tarball" >&2
  exit 1
fi

tar -xzf "$WORKDIR/$TARBALL" -C "$WORKDIR"
mkdir -p "$PREFIX"
(
  cd "$WORKDIR/libghostty-vt-${VERSION}"
  zig build -Doptimize=ReleaseFast --prefix "$PREFIX"
)

echo "Installed libghostty-vt ${VERSION} to $PREFIX"
