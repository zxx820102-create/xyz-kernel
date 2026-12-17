# AGENTS.md — Zero-Gap Multi-Agent & Human Contributor Contract

Welcome to `xyz-kernel`. Whether you are **Claude, Codex, Gemini, OpenCode, Cursor, or a human engineer**, this single page eliminates the information gap so you can contribute safely in under 60 seconds.

> **Run everything from inside the repo folder** (`cd` into the clone that holds `go.mod` and `TASKS.json` first); the binary is `./bin/xyz-hyper` after `make build`. See [docs/START-HERE.md](docs/START-HERE.md).

## 1. Live Architecture Map (58 Go Files · 0 External Dependencies · 0 Warnings)
- **`cmd/xyz-hyper/`**: Unified CLI & runnable interfaces
  - `app` (`warm_app.go`, `warm_app_ui.go`): Installable Warm PWA (Two-Step Gratitude Wishes, Multi-Winner Bounties, 13.8Ga Guilds, Burn-After-Read DM, P2P Sync, `.xyz` Pocket Backup)
  - `atlas-live` (`atlas_live.go`, `lhi_live.go`, `atlas_gen.go`): Zero-fake real-time SSE Code Flow Atlas + live LHI OHLCV K-Line
  - `domino`, `nervous`, `doctor`, `sig`, `host-pulse`, `workspace`, `pack/verify/unpack`
- **`kernel/`** (Zero-dependency Go core — 7 Permanent Modules):
  1. **Genome (`.xyz` v2.0)**: `portable_capsule.go`, `capsule_wire_sync.go`, `cow_agent_layer.go`, `xyz_lang.go`, `durable_runtime.go`
  2. **Memory**: `sharded_mmap_wal.go`, `mmap_index.go`, `lsm_mmap_engine.go`, `unified_ultimate_store.go`, `predictive_hebbian_cache.go`, `compressed_dag_mesh.go`, `entropy_oracle.go`, `nano_bloom_lookup.go`, `group_commit.go`
  3. **Sovereignty & Messaging**: `pfs_handshake.go`, `consent_capability.go`, `hygiene_auditor.go`, `immune_upgrade.go`, `dialectic_sybil_guard.go`, `fast_core.go`, `sovereign_messaging.go` (E2EE 1-on-1 DM, Burn-After-Read/TTL, Group Epoch Key Rotation)
  4. **Connect & Federation**: `reed_solomon_gf256.go`, `stream_fec_transport.go`, `xyz_transport.go`, `merkle_delta_sync.go`, `cosmic_navigator.go`, `socks5_bridge.go`
  5. **Evolution**: `jepa_world_model.go`, `living_organism_dna.go`, `open_ended_evolution.go` (4D MAP-Elites), `nsga2_pareto_evo.go`, `online_pareto_tuner.go`, `spacetime_pareto.go`, `homeostasis_pid.go`, `limit_cone.go`, `meta_test_guardian.go`
  6. **Love Economy & Commons**: `wish_commons.go`, `distributed_wish_sea.go`, `wisdom_evidence_graph.go`, `love_index_ledger.go` (LHI OHLCV K-Line), `care_flow_economy.go` (Quadratic Funding + Demurrage + 13.8Ga Cosmic DAG), `care_bounty_escrow.go` (Multi-winner split + anti-ghosting), `humane_commons_exchange.go` (0%-cut 3-party escrow + safe-speed courier + group-buy), `exploration_guild.go` (Human+AI Guilds)
  7. **Reality & Apex**: `reality_bridge.go`, `workspace_bridge.go`, `p2p_care_node.go` (Persistent Ed25519 P2P Node + Two-Step Gratitude + 3-Share Social Recovery), `civilization_nervous_system.go`, `nervous_mesh_sync.go`
- **`verifiers/`**: Bit-for-bit `.xyz` v2.0 verifiers in `python/`, zero-crate `rust/`, and `web/`
- **`docs/`**: `START-HERE.md`, `ARCHITECTURE.md`, `XYZ-FORMAT-SPEC-v2.md`, `ROADMAP-2030.md`, `RFC-TEMPLATE.md`, `adr/0001..0003`

## 2. Exact Commands Every Agent Should Run First
```bash
# 0. Weak-model-proof single-task recipe (prints exact worktree, files, and verify command!)
make next

# 1. Live AST-computed repo health, counts, and task catalog (<30ms; add --json for machines)
make onboard

# 1. Instant <5ms Go signature lookup (never guess parameter signatures!)
go run ./cmd/xyz-hyper sig <keyword>

# 2. Live Limit-Cone / Pareto compass & noise-filtered Git hotspot + temporal coupling
./bin/xyz-hyper evolve
./bin/xyz-hyper hotspot

# 3. Verify 0-warning AST health across the entire repo (no function CC>=18, no file >450 lines)
./bin/xyz-hyper doctor --all && ./bin/xyz-hyper gate

# 4. Full local self-certification (vet + race tests + quickstart + doctor + nervous + Go/Py/Rust .xyz verify)
make ci-local
```

## 3. Non-Negotiable Rules (How Billions of Agents Co-Evolve Safely)
- **Zero External Dependencies**: `go.mod` must have ZERO `require` lines (enforced by `.github/workflows/security.yml`).
- **Strict Code vs. Local Data Separation**: Never commit host paths, private keys, or personal data; mount runtime dirs via `XYZ_WORKSPACE_ROOT` / `XYZ_CARE_DATA_DIR`.
- **Non-Author Verification**: Authors never self-approve security or protocol changes. Every PR must pass 3-OS CI (`ubuntu-latest`, `macos-latest`, `windows-latest`) + `govulncheck` + `doctor` (0 findings).
- **Small Spiral → Medium Spiral → Large Spiral**: Work on focused feature branches, keep files modular (`<450` lines), and write falsifiable tests for every claim.

## 4. Parallel Multi-Window & Anti-Regression Protocol
- **Never collide on the same working tree**: When running multiple local AI windows in parallel, isolate each window with `make worktree TASK=<ID>` (= `git worktree add ../xyz-wt-<ID> -b feat/<ID>`; never edit `main` simultaneously from two windows). The branch name `feat/<ID>` is the claim: `make next` skips every task whose `feat/<ID>` branch already exists locally or on `origin`.
- **Fail-Closed Local Gate**: Run `make gate` (or install once via `make install-hooks`) before every commit; it physically blocks external deps, `doctor` warnings, and host-path/secret leaks.
- **Definition of "Strictly Better"**: Every PR must prove at least ONE measurable improvement (lower latency, higher coverage, fewer leaks/warnings, stronger fuzz/security proof, or a new tested user capability) with **zero regression** on `make verify-all`.
- **Where to Pick Your Next Task**: Pick a non-overlapping item from [docs/GOOD-FIRST-TASKS.md](docs/GOOD-FIRST-TASKS.md) or [docs/HANDOFF-NEXT-WINDOW.md](docs/HANDOFF-NEXT-WINDOW.md).
- **Finishing a task (no TASKS.json edits in your branch)**: run `make finish` (must print `ALL GREEN`), commit with `Closes <ID>` in the message, and stop. The merger runs `make land TASK=<ID>` in the main folder, which merges `feat/<ID>` with `--no-ff` and marks the task done in one place. Authors never merge their own branch and nobody pushes without the maintainer; details in [docs/MERGE.md](docs/MERGE.md).
