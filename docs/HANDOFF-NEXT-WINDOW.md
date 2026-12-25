# Next-Window Self-Verifying Handoff (`xyz-kernel`)

> **Rule**: Do NOT trust prose claims blindly — run Step 1 first to verify live ground truth in `<15s`.

## 1. Instant Ground-Truth Verification (Run First)
```bash
git status -sb && git log -n 5 --oneline
make verify-all
./bin/xyz-hyper doctor
./bin/xyz-hyper holo
```
Expected live invariants:
- `go.mod` has **0** external dependencies.
- `make verify-all` passes `go vet`, `-race` tests, `examples/quickstart`, `doctor` (**0 finding(s)**), `nervous` live pulse, and `.xyz` v2.0 **Go == Python 3 == Pure Zero-GC Rust** parity.
- `HOLO-CAUSAL-GRAPH.md` shows **0 functional orphan islands** (only 3 leaves: apex + 2 OS `mmap_os_*.go` adapters).

## 2. Current Milestone State (`v1.0.0-alpha.6` + public `main`)
- **Repository layout**: Clean zero-dependency Go layout (`cmd/xyz-memory/`, `cmd/xyz-hyper/`, `kernel/` + standalone `kernel/{trispiral,gf256,chain,healing}/`, `verifiers/{python,rust,web}/`, `docs/`, `scripts/install.sh`, `.github/workflows/{ci,security,release}.yml`).
- **Releases live (public repo)**: `v0.1.0` → `v0.3.0`, `v1.0.0-alpha.1` → `v1.0.0-alpha.6`, except `v1.0.0-alpha.4`, which is a tag without ready-made programs (multi-OS binaries incl. `linux/arm64` & `windows/arm64` + `.xyz` capsule + `SHA256SUMS.txt` + README-command release gate).
- **CI gates**: 3-OS real-machine CI (`ubuntu-latest`, `macos-latest`, `windows-latest`) + 6 native Go security fuzzers (`kernel` + `cmd/xyz-memory`) + `govulncheck` + 0-external-dep gate + `doctor` 0-warning gate + `make evidence` + `make bench`.
- **Flagship Product (`xyz-memory`)**:
  - Zero-flag `xyz-memory start` & zero-flag `xyz-memory mcp`, 2-of-3 GF(256) offline key recovery (`key-split`/`key-recover`), direct ChatGPT/Claude JSON drag-and-drop, conflict-free immutable volume naming (`vol-<UTC>-<hash>.xyze` for iCloud/Syncthing sync), in-process fingerprint-invalidated vault cache + BM25 bilingual recall, and Studio HTTP security headers.
- **Core engines implemented & tested**:
  - Universal `.xyz` v2.0 (4-language parity, RFC 9162 Merkle, Ed25519, Zip-Slip fuzz-tested) + ADR 0005 13.8Ga cosmic chain capsule bridge (`xyz-hyper chain pack` / `verify` / transparent `.xyz` offline queries)
  - Nanosecond storage (16-shard WAL + zero-copy `mmap`, Predictive Hebbian Cache, Write-Native Compression, AES-256-GCM Golden Encryption Boundary)
  - Security & Transport (X25519 PFS, Ed25519 UCAN + cascading revocation, GF(256) Cauchy RS FEC, 2-node live TCP Merkle delta sync)
  - Evolution & Intelligence (JEPA latent world model, DNA double-helix XY×XX + epigenetics, 12D NSGA-II)
  - Planetary Love & Collaboration Layer (LHI OHLCV K-Line, Quadratic Care Flow + 13.8Ga Cosmic DAG, Multi-Winner Care Bounty Escrow, 0%-Cut Humane Commons Exchange, E2EE Burn-After-Read/TTL Messaging, Human+AI Exploration Guilds, Recursive Billion Whys Tree, Persistent P2P Care Node + 3-Share Social Recovery, Installable 4-Tab Warm PWA).

## 3. Real Remaining Gaps for 8.3B-Scale Real-World Adoption (Prioritized Next Queue)
1. **Cross-NAT / Real Internet P2P Relay**: `P2PCareNode` currently syncs over direct HTTP/TCP (LAN/VPS); add NAT traversal / lightweight encrypted relay + peer discovery so two phones on different mobile networks sync seamlessly.
2. **Real-World Deployment & Mobile Soak Test**: Deploy the 6MB `xyz-hyper-linux-amd64` binary from `v0.3.0` onto an HTTPS VPS so real users on iPhone/Android can test Wishes, Two-Step Gratitude, Bounties, Guilds, and Burn-After-Read DM across the public internet.
3. **Human UX Polish & Abuse Hardening**: Add rate-limiting, gentle crisis-safety responder (only on explicit crisis text), humane moderation/blocklists per local node (so every user controls their own peace without a central censor), and push `cmd/xyz-hyper` coverage from `32.7%` toward `70%+`.
4. **Wire `HumaneCommonsExchange` & `RecursiveWhyTree` into Warm PWA**: Expose neighborhood group-buy / 0%-fee exchange and recursive "Why?" threads directly in `warm_app.go` with disk persistence.
5. **External Security Audit & `v1.0.0` Stable Promotion**: Complete independent security audit, OS keychain/passphrase key-wrapping option, and real multi-node soak tests before promoting `v1.0.0-alpha.*` to stable `v1.0.0`.

## 4. Fast Agent Tools
- `./bin/xyz-hyper sig <keyword>` — `<5ms` exact Go signature & line-number lookup across `kernel/`.
- `./bin/xyz-hyper doctor` — AST complexity (`CC<18`) & file-size (`<=450 lines`) gate.
- `AGENTS.md` — Complete architecture map & contributor contract (live file counts: `make onboard`).
