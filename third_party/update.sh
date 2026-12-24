#!/usr/bin/env bash
# Replaces a module with a release of its fork and checks the checksum
# (docs/SPEC-thirdparty.md TP-6). Then run the tests.
#
#   third_party/update.sh ghostscript v0.3.0
#   third_party/update.sh libde265 v0.2.0
#   third_party/update.sh libflac v0.1.0
#   third_party/update.sh mpg123 v0.1.0
set -euo pipefail
name="$1" tag="$2"
dir="$(cd "$(dirname "$0")" && pwd)/$name"
[ -d "$dir" ] || { echo "unknown module: $name" >&2; exit 1; }
base="https://github.com/phsc84/wazero-$name/releases/download/$tag"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
for f in "$name.wasm" SHA256SUMS VERSION; do curl -fsSL -o "$tmp/$f" "$base/$f"; done
(cd "$tmp" && sha256sum -c SHA256SUMS)
cp "$tmp/$name.wasm" "$tmp/SHA256SUMS" "$tmp/VERSION" "$dir/"
cat "$dir/VERSION"
echo "Now: go test ./third_party/... ./internal/... and update the licence texts if they changed."
