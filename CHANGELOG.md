# Changelog

All notable changes to `xyz-kernel` are documented here.

## [0.3.0] - 2026-12-15
### Added
- **Persistent P2P Care Node & Warm Human App** (`kernel/p2p_care_node.go`, `cmd/xyz-hyper/warm_app.go`): Disk-persistent Ed25519 identity, 2-node HTTP/TCP CRDT sync, two-step wish-maker-only gratitude confirmation, Timebank mutual-aid credits, 3-share Loved-Ones Social Key Recovery, and a daylight-ivory everyday human app (`xyz-hyper app`).
- **Multi-Winner Collaborative Care Bounty Escrow** (`kernel/care_bounty_escrow.go`): Upfront escrow lock, flexible multi-helper split payouts, expired 100% refund, and anti-ghosting fair settlement.
- **Humane Commons Exchange** (`kernel/humane_commons_exchange.go`): 0% platform commission 3-party escrow (`Requester <-> Maker <-> Courier`), safe-speed courier time floor, and neighborhood group-buy pooling.
- **Sovereign E2EE Messaging & Exploration Guilds** (`kernel/sovereign_messaging.go`, `kernel/exploration_guild.go`): X25519 PFS 1-on-1 DMs with Burn-After-Read & TTL ("月后即焚"), Group Circles with epoch key rotation on member leave, and Human+AI Exploration Guilds with role division & non-author verification.
- **Live LHI K-Line Dock & 2026–2030 Roadmap** (`cmd/xyz-hyper/lhi_live.go`, `docs/ROADMAP-2030.md`).

## [0.2.0] - 2026-12-15
### Added
- **Planetary Federated Collaboration & CRDT Spiral Merge** (`kernel/federated_merge_mesh.go`, `docs/adr/0002-planetary-federated-collaboration.md`): 1,000 parallel agents across 10 lock-free shard cells in ~1.1ms; mathematically proven Commutative, Associative, Idempotent Small→Medium→Large `SpiralState` CRDT with zero silent data loss (`siblings`).
- **Beyond-Blockchain CALM Hybrid Consensus** (`kernel/sovereign_consensus.go`, `docs/adr/0003-beyond-blockchain-calm-consensus.md`): Agent-Centric Ed25519 Source Chains for 99.9% monotonic activity + deterministic `2f+1` Ed25519 BFT Quorum finality (~3.95ms, 0 PoW energy) + cryptographic Equivocation Fraud Proofs.
- **Calibrated Love & Healing Index (LHI) K-Line Ledger** (`kernel/love_index_ledger.go`): Anti-Goodhart co-signed mutual care, honest bidirectional crisis/war shock telemetry, sublinear damping, and OHLCV candlesticks.
- **Quadratic Care Flow Economy & 13.8Ga Cosmic Commons** (`kernel/care_flow_economy.go`): Quadratic Funding matching, Silvio Gesell circulation demurrage, and falsifiable 13.8-billion-year causal knowledge DAG with retroactive non-author verification rewards.
- **OpenSSF & Global Human/AI Collaboration Standards**: `AGENTS.md`, `GOVERNANCE.md`, `docs/START-HERE.md`, `examples/quickstart`, `security.yml` (`govulncheck` + 0-dep gate + `doctor` 0-warning gate).

## [0.1.0] - 2026-12-15
### Added
- **Universal `.xyz` v2.0 Container Format**: 40-byte constant-time pre-gunzip SHA-256 header, 64 MiB gzip-bomb guard, RFC 9162 length-prefixed 2-level Merkle root, Ed25519 provenance, verified bit-for-bit across Go, Python 3, zero-crate Rust, and Browser JS.
- **Nanosecond Storage & Write-Native Compression**: 16-shard parallel WAL + zero-copy `mmap` index, 0-alloc L1 Bloom lookup, Shannon-entropy write-native compression, AES-256-GCM Golden Encryption Boundary, and Predictive Hebbian Memory hot-read cache.
- **Sovereign Security & Transport**: X25519 Ephemeral PFS + HKDF-SHA256 + anti-replay, Ed25519 UCAN attenuating capabilities with cascading revocation, GF(256) Cauchy Reed-Solomon FEC, and 2-node live TCP Merkle delta sync.
- **Living Nervous System & Evolution**: JEPA latent world model (EMA + VICReg anti-collapse), DNA double-helix XY×XX recombination with epigenetic switching, 4D MAP-Elites quality-diversity archive, and 12D NSGA-II Pareto self-tuning.
- **Cross-OS Engineering**: Clean `cmd/` + `kernel/` + `verifiers/` + `docs/` layout, zero external dependencies, 3-OS GitHub Actions CI (Ubuntu, macOS, Windows), native Go security fuzzing, CodeQL static analysis, and automated 4-platform release workflow.
