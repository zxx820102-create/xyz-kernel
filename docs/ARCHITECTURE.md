# Architecture Overview — 4-Ring Hourglass Poset

`xyz-kernel` is structured as a zero-dependency, cross-platform Go systems kernel strictly separated from host-local data. Its package graph follows a **4-Ring Hourglass Poset (Graded DAG)** checked by `xyz-hyper doctor --all`.

```text
xyz-kernel/
├── cmd/xyz-memory/    # Local Dual-Ark tool (private .xyze || public .xyz cartridges, MCP, bilingual Studio)
├── cmd/xyz-hyper/     # Protocol CLI, self-doctor + Hourglass Ring Guard, gate checks, live SSE atlas
├── kernel/            # Graded-DAG rings: Ring 0 (gf256, capsule) -> Ring 1 (chain) -> Ring 2 (trispiral, healing) -> Ring 3 hub
├── examples/          # Quickstart & sample causal cartridges (e.g., systems-engineering.tsv)
├── verifiers/         # Independent cross-language .xyz v2.0 verifiers (Python 3, zero-crate Rust, Web JS)
├── docs/              # Formal container specification (XYZ-FORMAT-SPEC-v2.md), ADRs & architecture docs
└── .github/           # 3-OS CI (Ubuntu/macOS/Windows), Fuzzing, CodeQL security scan, 4-OS Release
```

## Four Architecture Invariants (Checked by `xyz-hyper doctor --all`)
1. **Graded DAG (Zero Cycles)**: `Ring k` may only import `Ring < k`; `Ring 0` has zero internal imports (`out_deg = 0`).
2. **Narrow Waist (Min-Cut)**: `cmd/xyz-memory` is restricted to the Hourglass Narrow Waist (`kernel` 5-file cut, Ring 0, Ring 1) and may never import `cmd/xyz-hyper`, Ring 2, or Ring 3.
3. **Churn Isolation**: Stable binary formats and cryptographic verification (Ring 0) are isolated from experimental evolution modules (Ring 3).
4. **Intra-Ring Hygiene**: Zero external dependencies (`go.mod`), files `<= 450` lines, cyclomatic complexity `CC < 18`, and coverage ratcheted per package (`coverage.baseline`).

## The Four Concentric Hourglass Rings
- **Ring 0 — Stable Container & Coding Waist (`out_deg = 0`, WASI/WASM portable)**: `kernel/gf256` (Cauchy Reed-Solomon), `kernel/capsule` (universal `.xyz` v2.0 container, n-ary single-layer root borrowing RFC 9162 `0x00`/`0x01` domain-separation prefixes rather than binary MTH, Ed25519 provenance & non-author multi-reviewer `CoSignature`), plus the narrow OS ACL boundary (`cow_agent_layer.go`, `atomicfile.go`, `winacl.go`).
- **Ring 1 — Deterministic Storage & Causal Rulers (`-> Ring 0`, WASI/WASM portable)**: `kernel/chain` (causal DAGs, ADR 0005 cartridges) and local storage/indexing (`sharded_mmap_wal.go`, `mmap_index.go`, `unified_ultimate_store.go`, `nano_bloom_lookup.go`).
- **Ring 2 — Collaboration & Commons (`-> Ring 0..1`)**: `kernel/trispiral` (privacy-gated Small→Medium→Large promotion & `FailedLessons`), `kernel/healing` (`ZG1` care & mutual aid), CALM/CRDT sync, and UCAN capabilities.
- **Ring 3 — Experimental Evolution Modules (`-> Ring 0..2`)**: `limit_cone.go`, `jepa_world_model.go`, `nsga2_pareto_evo.go`, `open_ended_evolution.go`, `living_organism_dna.go`, and `civilization_nervous_system.go` — isolated from inner-ring stability.

## Strict Code vs. Local Data Separation
Host-local truth ledgers, private `.xyze` vaults, and receipts are **never** stored inside this repository. Mount any local directory at runtime via `XYZ_WORKSPACE_ROOT` / `XYZ_RECEIPTS_ROOT` or `xyz-hyper host-pulse <truthDir> <receiptsDir>`.
