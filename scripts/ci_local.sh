#!/usr/bin/env bash
set -euo pipefail

echo "=== [1/4] Local Formatting & Zero-Dep Gate ==="
unfmt="$(gofmt -l .)"
if [ -n "$unfmt" ]; then
  echo "ERROR: unformatted Go files (run 'gofmt -w .'):"
  echo "$unfmt"
  exit 1
fi
if grep -Eq "^[[:space:]]*require([[:space:]]|\()" go.mod; then
  echo "ERROR: external third-party dependency detected in go.mod!"
  exit 1
fi
echo "PASS: gofmt clean & 0 external dependencies"

echo "=== [2/4] Full Verify-All (vet, -race, coverage ratchet, deadcode, gate, doctor, nervous, 3-lang .xyz + tamper) ==="
make verify-all

echo "=== [3/4] 4-Platform Cross-Compile Check (Linux + Windows + macOS + WASM, \$0 local) ==="
GOOS=linux   GOARCH=amd64 go build -o /dev/null ./cmd/xyz-hyper
GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/xyz-hyper
GOOS=darwin  GOARCH=arm64 go build -o /dev/null ./cmd/xyz-hyper
GOOS=js      GOARCH=wasm  go build -o /dev/null ./kernel
echo "PASS: 4-platform cross-compile (linux/amd64, windows/amd64, darwin/arm64, js/wasm)"

echo "=== [4/4] Quick Security Fuzz Smoke (1s x 3 targets, skip duplicate unit tests) ==="
go test -run='^$' -fuzz=FuzzSanitizeCapsulePath -fuzztime=1s ./kernel >/dev/null
go test -run='^$' -fuzz=FuzzVerifyAndGunzipCapsule -fuzztime=1s ./kernel >/dev/null
go test -run='^$' -fuzz=FuzzExecuteXYZLang -fuzztime=1s ./kernel >/dev/null
echo "LOCAL CI PASS: 100% self-certified locally with 0 GitHub Actions minutes consumed!"
