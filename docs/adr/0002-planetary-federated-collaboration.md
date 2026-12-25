# ADR-0002: Planetary Federated Merkle Collaboration Mesh

- **Status**: Superseded（未落地，已退役 — 见文末注）
- **Date**: 2026-12-15

## Context
A single centralized Git branch (`main`) physically bottlenecks once thousands of concurrent contributors push per minute. Scaling to millions or billions of humans and AI agents requires removing the global serial merge lock while preserving cryptographic integrity and non-author verification.

## Decision
Adopt a **Hierarchical Federated Merkle Merge Architecture** (implemented in `kernel/federated_merge_mesh.go`):
1. **Local Shard Cells**: Contributors commit into independent domain/regional shard cells (`O(1)` local contention, zero global lock).
2. **Non-Author & Conflict Gates at Every Cell**: Self-approved patches (`AgentID == VerifierID`) and conflicting overwrites are rejected fail-closed before leaving the cell.
3. **Logarithmic Fan-In (`O(log N)`)**: Verified cell Merkle roots fold hierarchically (Cell → Domain → Region → Global Root). Four levels with fanout 1,000 span $1000^4 = 10^{12}$ contributors while no single maintainer or node ever coordinates more than 1,000 direct peers.
4. **GitHub as a Sovereign Federation Node**: GitHub serves as a high-trust public/private federation hub running 3-OS CI, security fuzzing, and `.xyz` v2.0 releases — not a single point of failure.

## Consequences
- Any two federated hubs can synchronize verified state via `.xyz` v2.0 Merkle delta sync over TCP/UDP even during network partitions.
- Merge throughput scales horizontally with the number of shard cells.

未落地，已退役（2026-12-15 DEAD4：上文写的 `kernel/federated_merge_mesh.go`（含 SpiralState）已退役，本仓里没有这个文件，历史里也查不到；原文不改）。
