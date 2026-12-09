#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SPEC="${1:?usage: new-vertical.sh specs/foo.yaml [out-dir]}"
OUT="${2:-$ROOT/output/$(basename "$SPEC" .yaml)}"
python3 "$ROOT/generator/generate.py" "$SPEC" -o "$OUT"
echo "OK -> $OUT"
echo "cd $OUT && go run ./cmd/server"
