#!/usr/bin/env bash
# Guardian baseline: harness files, formatting, vet, tests, build-time tool tests.
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$ROOT_DIR"

echo "==> Working directory: $PWD"

for f in AGENTS.md feature_list.json progress.md DECISIONS.md docs/VISION.md; do
  if [ -f "$f" ]; then echo "    [ok] $f"; else echo "    [MISSING] $f"; exit 1; fi
done
python3 -m json.tool feature_list.json >/dev/null
echo "    [ok] feature_list.json valid JSON"

if [ -f go.mod ]; then
  command -v go >/dev/null 2>&1 || { echo "    [FAIL] go toolchain not found"; exit 1; }
  echo "==> gofmt"
  unformatted="$(gofmt -l .)"
  if [ -n "$unformatted" ]; then
    echo "    [FAIL] unformatted files:"
    echo "$unformatted"
    exit 1
  fi
  echo "==> go vet ./..."
  go vet ./...
  echo "==> go test ./..."
  go test ./...
else
  echo "    [skip] no Go module yet (init phase)"
fi

if [ -f tools/test_muse.py ]; then
  echo "==> build-time tool tests"
  python3 -m unittest discover -s tools -p 'test_*.py' -q
fi

echo "==> Startup command"
printf '    go run ./cmd/guardian --no-open   (or --fixture docs/fixtures/demo.json for the demo)\n'
echo "==> Baseline OK"
