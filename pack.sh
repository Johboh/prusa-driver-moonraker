#!/usr/bin/env bash
set -euo pipefail

# Builds the Moonraker driver module release directory under dist/moonraker
# with module.yaml, moonraker_<GOOS>_<GOARCH>, and checksums.txt.

REPO_DIR="$(cd "$(dirname "$0")" && pwd)"
REPOS_PARENT="$(cd "$REPO_DIR/.." && pwd)"
GOOS="${GOOS:-linux}"
GOARCH="${GOARCH:-amd64}"
GO_IMAGE="${GO_IMAGE:-golang:1.27.5-trixie}"
OUT_DIR="$REPO_DIR/dist/moonraker"
BIN_NAME="moonraker_${GOOS}_${GOARCH}"

rm -rf "$OUT_DIR"
mkdir -p "$OUT_DIR"

if command -v go >/dev/null 2>&1; then
  (
    cd "$REPO_DIR"
    CGO_ENABLED=0 GOOS="$GOOS" GOARCH="$GOARCH" \
      go build -trimpath -o "$OUT_DIR/$BIN_NAME" ./cmd/moonraker-driver
  )
else
  docker run --rm \
    -u "$(id -u):$(id -g)" \
    -e HOME=/tmp \
    -e GOCACHE=/tmp/go-build \
    -e GOMODCACHE=/tmp/go-mod \
    -e CGO_ENABLED=0 \
    -e GOOS="$GOOS" \
    -e GOARCH="$GOARCH" \
    -v "$REPOS_PARENT:/work" \
    -w "/work/$(basename "$REPO_DIR")" \
    "$GO_IMAGE" \
    go build -trimpath -o "dist/moonraker/$BIN_NAME" ./cmd/moonraker-driver
fi

cp "$REPO_DIR/module.yaml" "$OUT_DIR/module.yaml"
chmod +x "$OUT_DIR/$BIN_NAME"

(
  cd "$OUT_DIR"
  find . -type f ! -name checksums.txt ! -name checksums.txt.sig | sed 's|^\./||' | LC_ALL=C sort |
    while IFS= read -r file; do
      sha256sum "$file"
    done > checksums.txt
)

echo "Wrote release to $OUT_DIR:"
cat "$OUT_DIR/checksums.txt"
