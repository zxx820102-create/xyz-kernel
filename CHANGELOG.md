# Changelog

All notable changes to `xyz-kernel` are documented here.

## [Unreleased]
### Added & Optimized
- **Conflict-Free Sync & Cached BM25 Recall (`cmd/xyz-memory/`)**: Switched multi-volume naming to immutable `vol-<UTC>-<hash>.xyze` chunks for conflict-free iCloud/Syncthing/Dropbox sync, added in-process file-fingerprint vault caching with incremental reload and BM25 bilingual ranking, and enabled zero-flag `xyz-memory mcp` (defaulting to `start`'s vault) with configurable `limit` and O(1) `xyz_memory_stats`.
- **Security, Fuzzing & Release Hardening**: Added Studio HTTP security headers (`CSP`, `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Cache-Control: no-store`), dismissible key-backup reminder in Studio UI, 3 new fuzz targets for `cmd/xyz-memory` (`FuzzParseDirectInput`, `FuzzRecoverKey2Of3`, `FuzzHandleMCPRequest`), `linux/arm64` & `windows/arm64` release artifacts, `scripts/install.sh` SHA-256 verified installer, and `make bench` performance benchmark target.
- **ADR 0005 Cosmic Chain `.xyz` v2.0 Capsule Bridge (`cmd/xyz-hyper/chain_capsule.go`)**: Added `xyz-hyper chain pack <src.tsv> --out <cosmos.xyz>` and `xyz-hyper chain verify <cosmos.xyz>` plus transparent `.xyz` v2.0 capsule input across all `chain` query commands (`reach`, `gaps`, `cuts`, `frontier`, `spectrum`, `path`, `dag`, `human-reach`), enforcing fail-closed outer SHA-256, Merkle root, strict 3-entry (`edges.tsv`/`nodes.tsv`/`manifest.json`), and byte-for-byte dual-table rebuild verification.
- **Dual-Ark MCP, Bilingual Global Studio, Zero-Terminal Cartridge Forge & 2-of-3 Key Wizard (`cmd/xyz-memory/`, `examples/cartridges/`)**: `xyz-memory mcp` supports `--cosmos <cosmos.xyz>` and auto-discovers read-only ADR 0005 causal cartridges (`cosmos.xyz` + `capsules/*.xyz`) to expose fail-closed verified `xyz_cosmos_reach` and `xyz_cosmos_path` (with optional `capsule` selector) alongside private `.xyze` memory; Studio adds auto-detecting **EN / 中文** bilingual UI, 1-click browser-native fail-closed `.xyz` cartridge hot-plug (`POST /api/cosmos/install`), zero-terminal browser `.xyz` cartridge forging & export (`POST /api/cosmos/pack`), browser 2-of-3 GF(256) key backup & dry-run recovery verification (`POST /api/key/split`, `POST /api/key/verify-recovery`), and 1-click globally redacted falsifiable `FailedLesson` negative-knowledge distillation (`POST /api/failed-lesson`, redacting emails, Unix/Windows paths, domestic/international phones, and API secrets); added `examples/cartridges/systems-engineering.tsv` multi-discipline sample cartridge; `xyz-memory start` auto-opens Studio (`--no-open` opt-out); locked 8 new regression suites into `scripts/regressions.json` (74 permanent regressions).
- **4-Ring Hourglass Poset × Intra-Ring E8 Architecture Guard & Enterprise Ed25519 Signer Allowlist (`cmd/xyz-hyper/ring_guard.go`, `cmd/xyz-memory/signer_policy.go`, `docs/ARCHITECTURE.md`)**: Codified the empirically derived 4-Ring Graded-DAG architecture, wired a zero-dependency Go AST Ring Guard + `cmd/xyz-memory` complexity scan directly into `xyz-hyper doctor --all` and `xyz-hyper gate` (refactoring `cmd/xyz-memory/main.go` and `studio.go` to 0 doctor findings), and added fail-closed Ed25519 trusted-signer allowlisting (`trusted_signers.txt` / `XYZ_TRUSTED_SIGNERS`) for enterprise & peer-reviewed `.xyz` causal cartridges (75th & 76th permanent regressions).
- **Modular Kernel Architecture**: Extracted standalone zero-dependency `kernel/gf256` subpackage (Cauchy Reed-Solomon erasure coding) with thin backwards-compatible wrappers in `kernel/reed_solomon_gf256.go`.

## [1.0.0-alpha.3] - 2026-12-19
### Added & Fixed
- **Day-1 UX & Release Gate (`DAY1-1219`)**: 1-word `xyz-memory start`, 2-of-3 GF(256) offline key recovery (`key-split` / `key-recover`), direct ChatGPT/Claude `conversations.json` drag-and-drop parsing, standalone `kernel/trispiral` subpackage, release gate executing README commands against built binaries, and automatic pre-release marking for hyphenated tags.

## [1.0.0-alpha.2] - 2026-12-17
### Added
- **Local Sovereign Memory Studio & Auto Multi-Volume `.xyze` Vaults** (`cmd/xyz-memory/`): Loopback-only (`127.0.0.1`) visual web UI with random HttpOnly session cookies, drag-and-drop import, automatic multi-volume AES-256-GCM sharding (`vol-0001.xyze`, ...), cross-volume search, folder batch import (`import-folder`), 1-click sanitized Markdown handoff excerpts, and 1-click privacy-stripped Wisdom Capsules (`POST /api/wisdom-capsule`).
- **Zero-Dependency Read-Only MCP Stdio Server** (`cmd/xyz-memory/mcp.go`): Plug local encrypted `.xyze` memory directly into Claude Desktop, Cursor, Antigravity, Codex, Windsurf, and any MCP client (`xyz_memory_stats` + `xyz_memory_search`).
- **5-Source Cross-AI Memory Migration Converters** (`scripts/memory/`): Pure Python stdlib converters for ChatGPT, Claude, Codex, Claude Code, and plain text with source-preserving deduplication.
- **Small / Medium / Large XYZ Tri-Spiral Evolution Router** (`kernel/tri_spiral.go`): Privacy-gated, falsifiable wisdom promotion across personal, guild, and universal core tiers with preserved `FailedLessons`.
- **Tamper-Proof Evidence Circuit & Family Oral-History Acceptance Drill** (`scripts/evidence_gate.py`, `scripts/regressions.json`, `scripts/family_handoff.sh`): Enforces mandatory regression execution and source-tree digest stability.
- **Live Limit-Cone Compass & Noise-Filtered Git Hotspot Analyzer** (`kernel/limit_cone_live.go`, `cmd/xyz-hyper/hotspot_git.go`): Live micro-kernel hardware readings plus noise-filtered complexity x churn, temporal coupling, and change amplification analysis.
- **Bilingual Global Front Door & Multi-OS Release Packaging**: Full `README.md` + `README.zh-CN.md`, updated `llms.txt`, GitHub Discussions, Tri-Spiral issue labels, and multi-OS prebuilt `xyz-memory` + `xyz-hyper` release artifacts.

### Fixed & Hardened
- **Independent Multi-Agent Audit Fixes**: Web Crypto Ed25519 signature + gunzip-bomb verification (`verifiers/web/xyz-browser-verifier.html`), in-memory private capsule assembly, stale public wish cache invalidation, concurrent HTTP state races, duplicate evidence self-promotion prevention, durable runtime external receipt idempotency, frozen-ancestor CoW conflict detection, private wish withdrawal after cold restart, CRDT concurrent care offers, exact integer-unit bounty splitting, durable-first WAL publish with mid-log corruption detection, auto-resizing `NanoIndex`, JEPA frozen-baseline drift guardrails, and native Windows ACL / coarse-clock / `listVaultVolumes` fixes (all 3 OSes green on GitHub Actions).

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
