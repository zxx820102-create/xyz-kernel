#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
for bin in go python3 node; do
  command -v "$bin" >/dev/null || { echo "Missing: $bin" >&2; exit 1; }
done
export GOPROXY=off GOTOOLCHAIN=local XYZ_FAMILY_REQUIRED=1
go test -race -count=1 -v -run '^(TestFamilyHistoryHandoff|TestPrivateWishWithdrawWorksAfterRestartWithoutEnteringPublicIndex|TestSanctuaryOwnerContinuity)$' ./kernel ./cmd/xyz-hyper
