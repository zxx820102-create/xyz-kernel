#!/usr/bin/env bash
# Dead-code ratchet (TT-12): the set of functions no entry point can reach may only shrink.
#
#   scripts/deadcode_check.sh                         run the pinned deadcode and compare with deadcode.baseline
#   scripts/deadcode_check.sh --compare CUR [BASE]    compare an existing deadcode output file (offline; used by tests)
#   scripts/deadcode_check.sh --print                 print the normalized current set (for a human merger to commit)
#
# Lines are normalized to "file: unreachable func: Name" (line:column dropped) so that
# unrelated edits that only move code never trip the gate. Exit 1 only when a function is
# unreachable now that is not in the baseline. If the pinned tool cannot be fetched because
# the Go proxy / network is unavailable, print SKIP and exit 0 so an offline land is not stuck.
#
# This script never edits deadcode.baseline and never deletes code. Which unreachable
# functions get wired in and which get retired is the owner's call.
set -uo pipefail
export LC_ALL=C

DEADCODE_VERSION="v0.54.0"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
root="$(cd "$here/.." && pwd)"
baseline_default="$root/deadcode.baseline"

normalize() { sed -E 's#\\#/#g; s#:[0-9]+:[0-9]+:#:#' | sort; }

compare() { # $1 = normalized current, $2 = baseline file
  local cur="$1" base="$2"
  if [ ! -f "$base" ]; then echo "DEADCODE FAIL: baseline file $base is missing"; return 1; fi
  local sorted_base; sorted_base="$(mktemp)"
  sort "$base" > "$sorted_base"
  local added fixed
  added="$(comm -13 "$sorted_base" "$cur")"
  fixed="$(comm -23 "$sorted_base" "$cur")"
  local n_cur n_base
  n_cur="$(wc -l < "$cur" | tr -d ' ')"; n_base="$(wc -l < "$sorted_base" | tr -d ' ')"
  if [ -n "$added" ]; then
    echo "DEADCODE FAIL: $(printf '%s\n' "$added" | wc -l | tr -d ' ') function(s) are unreachable from every entry point and not in deadcode.baseline (now $n_cur, baseline $n_base):"
    printf '%s\n' "$added" | sed 's/^/  + /'
    echo "  wire them into a real entry point (or delete them). Growing the baseline is changing the ruler: the owner decides."
    return 1
  fi
  echo "DEADCODE RATCHET PASS: $n_cur unreachable now, baseline $n_base, no new ones"
  if [ -n "$fixed" ]; then
    echo "  $(printf '%s\n' "$fixed" | wc -l | tr -d ' ') baseline line(s) are reachable now; a merger can shrink deadcode.baseline by removing:"
    printf '%s\n' "$fixed" | sed 's/^/  - /'
  fi
  return 0
}

if [ "${1:-}" = "--compare" ]; then
  [ $# -ge 2 ] || { echo "usage: $0 --compare CURRENT_OUTPUT [BASELINE]" >&2; exit 2; }
  tmp="$(mktemp)"; normalize < "$2" > "$tmp"
  compare "$tmp" "${3:-$baseline_default}"; exit $?
fi

cd "$root" || exit 2
command -v go >/dev/null 2>&1 || { echo "DEADCODE SKIP: go not found"; exit 0; }
out="$(mktemp)"; err="$(mktemp)"
# The pinned deadcode needs a newer Go than the module's CI toolchain (CI sets GOTOOLCHAIN=local);
# let the go command fetch the toolchain the tool asks for. Needs the same proxy, so SKIP rules below still apply.
export GOTOOLCHAIN="${DEADCODE_GOTOOLCHAIN:-auto}"
if ! go run "golang.org/x/tools/cmd/deadcode@${DEADCODE_VERSION}" ./... > "$out" 2> "$err"; then
  if grep -Eiq 'dial tcp|no such host|lookup |connection refused|connection reset|i/o timeout|timeout|GOPROXY|proxyconnect|TLS handshake|network is unreachable|Temporary failure|unrecognized import path|server misbehaving' "$err"; then
    echo "DEADCODE SKIP: cannot fetch golang.org/x/tools/cmd/deadcode@${DEADCODE_VERSION} (Go proxy unavailable): $(grep -Eim1 'dial tcp|no such host|lookup |connection|timeout|GOPROXY|proxy|TLS|unreachable|unrecognized' "$err")"
    exit 0
  fi
  echo "DEADCODE FAIL: deadcode itself failed:"; cat "$err"; exit 1
fi
cur="$(mktemp)"; normalize < "$out" > "$cur"
if [ "${1:-}" = "--print" ]; then cat "$cur"; exit 0; fi
compare "$cur" "$baseline_default"
