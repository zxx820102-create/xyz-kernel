# ADR-0003: Beyond Blockchain — CALM-Guided Hybrid Sovereign Consensus

- **Status**: Superseded（未落地，已由 P2PCareNode 取代 — 见文末注）
- **Date**: 2026-12-15

## Context
Bitcoin proved decentralized double-spend prevention without a central bank, but global linear blockchains face three fundamental physical ceilings for civilization-scale (8.3B humans + trillions of agents) workloads:
1. **Global Total Order Bottleneck**: Forcing every unrelated event on Earth through one serial chain caps throughput at ~7–1,000 TPS.
2. **Energy Waste / Plutocracy**: PoW wastes country-scale electricity; PoS concentrates governance in capital holders.
3. **Permanent Ledger Bloat**: Replicating everyone's global history forever prevents lightweight edge devices and cryptographic forgetting.

## Decision
Apply the **CALM Theorem (Consistency As Logical Monotonicity)** in `kernel/sovereign_consensus.go`:
- **99.9% Monotonic Activity** (knowledge, wishes, memory, code branches): Runs on **Agent-Centric Ed25519 Source Chains** + **Commutative CRDT `SpiralState`** with **ZERO global consensus**, offline-first, scaling horizontally across planets.
- **0.1% Scarce Non-Commutative Activity** (double-spend prevention, unique resource locks, irreversible safety freezes): Uses **Local `2f+1` Ed25519 BFT Witness Quorums** (millisecond deterministic finality, zero mining waste, zero token plutocracy) backed by **Cryptographic Equivocation Fraud Proofs** (`DetectEquivocation`) that instantaneously prove and eject any double-signing Byzantine witness.

## Consequences
- Sub-millisecond deterministic finality for scarce state transitions without Proof-of-Work waste.
- Unlimited horizontal parallelism for collaborative human and AI activity.

未落地，已由 P2PCareNode 取代（2026-12-15 DEAD4：SpiralState、BFT 见证与等价证明的代码已退役；原文不改）。
