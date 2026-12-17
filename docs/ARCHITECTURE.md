# Architecture Overview

`xyz-kernel` is structured as a zero-dependency, cross-platform Go systems kernel strictly separated from host-local data.

```text
xyz-kernel/
├── cmd/xyz-hyper/     # CLI entrypoint, self-doctor, AST sig lookup, live SSE atlas, 8-gate domino
├── kernel/            # Core Go package uniting 7 permanent modules under CivilizationNervousSystem
├── verifiers/         # Independent cross-language .xyz v2.0 verifiers (Python 3, zero-crate Rust, Web JS)
├── docs/              # Formal container specification (XYZ-FORMAT-SPEC-v2.md) & architecture docs
└── .github/           # 3-OS CI (Ubuntu/macOS/Windows), Fuzzing, CodeQL security scan, 4-OS Release
```

## Seven Permanent Kernel Modules
1. **Genome (`.xyz` v2.0)**: `portable_capsule.go`, `capsule_wire_sync.go`, `cow_agent_layer.go`, `xyz_lang.go`, `durable_runtime.go`
2. **Memory (Nanosecond Storage)**: `sharded_mmap_wal.go`, `mmap_index.go`, `lsm_mmap_engine.go`, `unified_ultimate_store.go`, `predictive_hebbian_cache.go`, `compressed_dag_mesh.go`, `entropy_oracle.go`, `nano_bloom_lookup.go`, `group_commit.go`
3. **Sovereignty (Crypto & Immune)**: `pfs_handshake.go`, `consent_capability.go`, `hygiene_auditor.go`, `immune_upgrade.go`, `dialectic_sybil_guard.go`, `fast_core.go`
4. **Connect (Protocols & Routing)**: `reed_solomon_gf256.go`, `stream_fec_transport.go`, `xyz_transport.go`, `merkle_delta_sync.go`, `cosmic_navigator.go`, `uds_bus.go`, `socks5_bridge.go`
5. **Evolution (Brain & DNA)**: `jepa_world_model.go`, `living_organism_dna.go`, `open_ended_evolution.go`, `nsga2_pareto_evo.go`, `online_pareto_tuner.go`, `spacetime_pareto.go`, `homeostasis_pid.go`, `limit_cone.go`, `meta_test_guardian.go`
6. **Commons (Voluntary Wish Sea)**: `wish_commons.go`, `distributed_wish_sea.go`, `wisdom_evidence_graph.go`
7. **Reality & Apex**: `reality_bridge.go`, `workspace_bridge.go`, `civilization_nervous_system.go`, `nervous_mesh_sync.go`

## Strict Code vs. Local Data Separation
Host-local truth ledgers and receipts are **never** stored inside this repository. Mount any local directory at runtime via `XYZ_WORKSPACE_ROOT` / `XYZ_RECEIPTS_ROOT` or `xyz-hyper host-pulse <truthDir> <receiptsDir>`.
