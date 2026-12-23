#!/usr/bin/env bash
# Build the `squad` binary of one kit release, for every server the kit supports (#59).
#   scripts/release-build.sh <vX.Y.Z> <out-dir>
# Writes into <out-dir> one archive per platform, squad_<vX.Y.Z>_<os>_<arch>.tar.gz (the binary
# `squad` alone, built with CGO off and the version embedded: `squad version` prints it), and
# SHA256SUMS, the sha256 of each archive in `sha256sum` format. install/squad-binary.sh fetches
# them from the GitHub Release of the tag. Needs go; run by .github/workflows/release.yml.
set -euo pipefail
PLATFORMS="linux/amd64 linux/arm64 darwin/amd64 darwin/arm64"
version="${1:-}"; out="${2:-}"
[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] && [ -n "$out" ] \
  || { echo "usage: release-build.sh vX.Y.Z <out-dir>" >&2; exit 1; }
KIT="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$out"; out="$(cd "$out" && pwd)"
work="$(mktemp -d)"; trap 'rm -rf "$work"' EXIT
for p in $PLATFORMS; do
  os="${p%/*}"; arch="${p#*/}"; name="squad_${version}_${os}_${arch}"
  mkdir -p "$work/$name"
  (cd "$KIT" && CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath \
    -ldflags "-s -w -X main.version=$version" -o "$work/$name/squad" ./cmd/squad)
  # The same bytes for the same binary: fixed owner, mode and date, no name or date in the gzip.
  tar --owner=0 --group=0 --numeric-owner --mode=0755 --mtime='2000-01-01 00:00:00Z' \
    -C "$work/$name" -cf - squad | gzip -n -9 > "$out/$name.tar.gz"
done
(cd "$out" && sha256sum squad_"${version}"_*.tar.gz > SHA256SUMS)
cat "$out/SHA256SUMS"
