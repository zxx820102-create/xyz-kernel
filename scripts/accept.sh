#!/bin/bash
# Run at repository root with history available (including the pre-TT-03 tree).
set -euo pipefail
base=dbdd79b90b7fce87ce39e8b21e63b1827c77c773
mkdir -p bin
tmp=$(mktemp -d bin/accept.XXXXXX)
git archive "$base" | tar -x -C "$tmp"
cp cmd/xyz-hyper/accept_replay_test.go "$tmp/cmd/xyz-hyper/"
# The original serveGuarded used http.ListenAndServe with guardWithToken.
# Supply that same HTTP stack with the fixture listener instead of binding TCP.
cat > "$tmp/cmd/xyz-hyper/replay_adapter_test.go" <<'GO'
package main

import (
 "net"
 "net/http"
)

func newGuardedServer(l net.Listener, _ string, h http.Handler, token string, n int) (*http.Server, net.Listener) {
 if n != 0 { panic("unexpected baseline cap") }
 return &http.Server{Handler:guardWithToken(h, token)}, l
}
GO
go version
echo "baseline=$base candidate=$(git rev-parse HEAD)"
(cd "$tmp" && go test -tags=acceptbench -c -o ../accept-base ./cmd/xyz-hyper)
go test -tags=acceptbench -c -o bin/accept-new ./cmd/xyz-hyper
python3 -B scripts/accept.py
