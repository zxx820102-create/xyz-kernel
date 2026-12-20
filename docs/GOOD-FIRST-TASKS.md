# Good First Tasks — Ready for Humans & AI Agents

Every task below is **self-contained, verifiable, and safe to execute** by any human contributor or any AI coding harness (Claude, Codex, Gemini, OpenCode, Cursor, Copilot).

Before starting any task, run:
```bash
make onboard
```
Before opening a Pull Request, run:
```bash
make verify-all
```
How to claim and finish any task below (same rules for everyone):
1. `make next` shows the next task nobody has claimed; `make worktree TASK=<ID>` claims it (branch `feat/<ID>`).
2. Work only inside `../xyz-wt-<ID>`; run `make finish` until `ALL GREEN`.
3. Commit with `Closes <ID>` in the message. Do not edit `TASKS.json`; the merger marks it done (see [MERGE.md](MERGE.md)).

Remember the three non-negotiable invariants: **zero external third-party dependencies in `go.mod`**, **`make doctor` reports `0 finding(s)`**, and **zero hardcoded host paths or personal data**.

---

## Track A · Starter (15–30 min, Great First PR)

- **A1 · Add CLI unit tests for `sig` and `doctor`**
  - Files: `cmd/xyz-hyper/sig_lookup.go`, `cmd/xyz-hyper/atlas_live.go` (`runCodeSelfDoctor`), new `cmd/xyz-hyper/sig_lookup_test.go`
  - Goal: Increase `cmd/xyz-hyper` test coverage by testing `runSigLookup` and `runCodeSelfDoctor` against temporary synthetic Go files (including one clean file and one intentionally complex `CC>=18` function).
  - Verify: `go test -race -cover ./cmd/xyz-hyper`

- **A2 · Add `.xyz` v2.0 negative test vectors for Python & Rust verifiers**
  - Files: `verifiers/python/verify_xyz_v2.py`, `verifiers/rust/verify_xyz_v2.rs`
  - Goal: Write a small test script that mutates 1 bit of a valid `.xyz` v2.0 file, tests a truncated `<40B` header, and verifies that Go, Python, and Rust all reject with non-zero exit codes.
  - Verify: `make verify-all`

- **A3 · Add `xyz-hyper onboard` JSON schema check in CI**
  - Files: `.github/workflows/ci.yml`, `cmd/xyz-hyper/onboard.go`
  - Goal: Ensure CI runs `./bin/xyz-hyper onboard --json` and asserts `"healthy": true`.
  - Verify: `go run ./cmd/xyz-hyper onboard --json`

---

## Track B · Kernel & Protocol (Medium Spiral)

- **B1 · Local-Sovereign Mute / Block List for `P2PCareNode`**
  - Files: `kernel/p2p_care_node.go`, `kernel/p2p_care_node_test.go`
  - Goal: Allow each user node to locally mute/block spam peer IDs during CRDT sync without any central censor, persisted in the node's local state directory.
  - Verify: `go test -race -run TestP2PCareNode ./kernel`

- **B2 · Wire `HumaneCommonsExchange` (0%-cut neighborhood exchange) into Warm PWA**
  - Files: `cmd/xyz-hyper/warm_app.go`, `cmd/xyz-hyper/warm_app_ui.go`, `cmd/xyz-hyper/warm_app_test.go`
  - Goal: Expose neighborhood group-buy & 0%-cut local exchange endpoints with disk persistence and HTTP E2E tests.
  - Verify: `go test -race -run TestWarmApp ./cmd/xyz-hyper`

- **B3 · Wire `RecursiveWhyTree` ("Billion Whys") into Warm PWA**
  - Files: `cmd/xyz-hyper/warm_app.go`, `cmd/xyz-hyper/warm_app_ui.go`, `cmd/xyz-hyper/warm_app_test.go`
  - Goal: Let humans and AI agents collaboratively ask recursive "Why?" questions with falsifiers and improvement proposals, persisted cleanly to local disk.
  - Verify: `go test -race -run TestWarmApp ./cmd/xyz-hyper`

---

## Track C · Cross-Language Verifiers & Portability

- **C1 · TypeScript / Deno zero-dependency `.xyz` v2.0 verifier**
  - Files: new `verifiers/typescript/verify_xyz_v2.ts`
  - Goal: Implement `docs/XYZ-FORMAT-SPEC-v2.md` using only WebCrypto + `DecompressionStream("gzip")` so browsers, Deno, and Node 22+ can verify `.xyz` v2.0 bit-for-bit identically to Go/Python/Rust.
  - Verify: Matches Go `root_merkle_hex` on `bin/check-v2.xyz`.

- **C2 · Offline PWA verification test for `verifiers/web/xyz-browser-verifier.html`**
  - Files: `verifiers/web/xyz-browser-verifier.html`
  - Goal: Ensure drag-and-drop verification works 100% offline with zero external CDN scripts and clear error reporting on tampered capsules.

---

## Track D · Performance & Benchmark Rigor

- **D1 · Continuous Benchmark Regression Guard** (already done: `make bench` exists in the Makefile)
  - Files: `kernel/*_test.go`, `Makefile`
  - Goal: Add `make bench` running `go test -bench=. -benchmem ./kernel` for hot-path modules (`nano_bloom_lookup.go`, `mmap_index.go`, `reed_solomon_gf256.go`).
  - Verify: `make bench`

- **D2 · Add Fuzz Target for `P2PCareNode` CRDT Sync Payload**
  - Files: `kernel/p2p_care_node_test.go`, `Makefile`
  - Goal: Fuzz untrusted peer JSON/sync payloads so malformed network peers can never panic or corrupt local state.
  - Verify: `go test -fuzz=Fuzz ./kernel`
