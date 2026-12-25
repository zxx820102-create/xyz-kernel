# XYZ Sovereign Living Kernel — 2026–2030 Evolution Roadmap

A grounded, falsifiable, multi-year engineering roadmap toward a universal, love-centered human + AI civilization substrate.

> **先说明**：这一页写的是长期想法，不是已发布的功能，也不是承诺；哪些做成了，以 [README](../README.zh-CN.md)、[CHANGELOG.md](../CHANGELOG.md) 和各自的测试为准。下面「第 1 阶段」里标 Completed 的，指的是代码已经合进仓库，不表示都已经有现成程序或经过外部审计。
> This page holds longer-term ideas, not shipped features and not promises. What exists is whatever the README, the CHANGELOG and the tests say; "Completed" under Phase 1 means the code is merged, not that every part is in a ready-made program or has been externally audited.

> **每一级凭什么算到了**：见 [LADDER.md](LADDER.md)。那一页是眼下的先后次序；这一页是更早写的功能设想，留作参考。
> For what counts as reaching each stage, see [LADDER.md](LADDER.md); this page is an older list of feature ideas.

## Phase 1 (2026 Q4 — Completed: `v0.1.0` → `v1.0.0-alpha.3` Public Open-Source)
- **Local Sovereign Memory (`xyz-memory`)**: Zero-flag `start` & `mcp`, auto multi-volume AES-256-GCM `.xyze` vaults with conflict-free sync naming, in-process cached BM25 bilingual recall, 2-of-3 GF(256) offline key recovery, and direct ChatGPT/Claude import.
- **Zero-Dependency Universal Core**: Pure Go stdlib (`kernel/` + standalone `kernel/trispiral`, `kernel/gf256`, `kernel/chain`, `kernel/healing`) + zero-crate Rust + Python 3 + Browser JS `.xyz` v2.0 container parity.
- **Nanosecond Storage & Security**: 16-shard WAL + zero-copy `mmap`, Predictive Hebbian Cache, AES-256-GCM Golden Encryption Boundary, X25519 PFS, Ed25519 UCAN, GF(256) RS FEC.
- **Planetary Collaboration & Love Economy**: Commutative CRDT Spiral Merge, Calibrated Love & Healing Index (LHI) K-Line, Quadratic Care Flow, Multi-Winner Bounty Escrow, 0%-Cut Humane Commons Exchange, E2EE Burn-After-Read/TTL Messaging, and Human+AI Exploration Guilds.
- **Engineering Discipline**: 3-OS real-machine CI (Ubuntu/macOS/Windows), 6 security fuzz targets, `govulncheck`, `doctor` 0-warning gate, `make evidence`, `make bench`, and automated multi-platform releases.

## Phase 2 (2027 — Real Global P2P Overlay & Warm Native Apps)
- NAT-traversing P2P transport (QUIC/UDP hole-punching + community relays) connecting real phones, laptops, and home servers across the internet.
- Warm, calm native & web clients (macOS, Windows, Linux, iOS, Android, HarmonyOS/Web) unifying Wishes, Mutual Aid, 1-on-1/Group E2EE Chat, and Exploration Guilds with zero developer jargon.
- External security audit, optional OS keychain key-wrapping, and `v1.0.0` stable release once real multi-node soak tests pass.

## Phase 3 (2028 — Real-World Mutual-Aid Commons & 13.8Ga Knowledge Graph)
- Community timebanks, neighborhood zero-fee local exchanges, and open-source Quadratic Funding matching pools operating in real cities.
- Millions of humans + AI copilots collaboratively mapping verifiable, falsifiable 13.8-billion-year cosmic knowledge across all disciplines.

## Phase 4 (2029–2030 — Embodied Hardware, Edge Devices & Interstellar Resilience)
- Lightweight `.xyz` v2.0 adapters for embodied robotics (ROS2 / LeRobot), edge medical/environmental sensors, and offline-first delay-tolerant hardware.
- Multi-tier planetary and deep-space CRDT federation operating seamlessly across minutes-to-hours light-speed delays.

## 愿景笔记（从 README 挪来 · 想法，不是承诺）· Vision notes moved from the README (ideas, not promises)

### 三圈演进 · Three spirals
- **第一圈 · 个人记忆（今天可用）**：每个人用 `xyz-memory start` 与 `mcp` 把跨平台 AI 记忆加密带回自己电脑，说一次就不用再重复。
- **第二圈 · 领域小组与互助（正在做）**：家庭、医院、学校、科研组与开源社区通过 GitHub Discussions 和 PR 交换脱敏的**经验胶囊**（问题 + 方法 + 证伪反例），一起做各平台适配器和好用的工具。
- **第三圈 · 公共底座（长期想法）**：每发现一个真实问题就写进自动化回归检查，每验证一项真实改进就向下共享给更多的系统和模型。能不能做到，要看真有人用、真有人核。
- **Spiral 1 — personal memory (today)**: keep your cross-AI memory encrypted on your own device (`xyz-memory start` + `mcp`).
- **Spiral 2 — domain groups and mutual aid (in progress)**: families, clinics, schools, research groups and open-source communities exchange privacy-stripped **wisdom capsules** (problem + method + falsifier) and build adapters through GitHub Discussions and PRs.
- **Spiral 3 — shared base (long-term idea)**: a mistake caught once is written into an automated regression check, and a verified improvement is shared back down to more systems and models. Whether this works depends on real people using and checking it.

### 小 / 中 / 大 XYZ 三层 · Small / Medium / Large layers
借鉴 Linux 内核分层维护树、Rust RFC 与 Kubernetes SIG 的做法：让每个人在自己的节点上自由改，同时尽量不弄坏共用的主干。
Inspired by Linux maintainer trees, Rust RFCs and Kubernetes SIGs: let people change their own node freely while trying not to break the shared core.

```mermaid
flowchart LR
  S["Small XYZ · Personal Node\nLocal encrypted .xyze · Custom workflows"]
  M["Medium XYZ · Domain / Team Guild\nGitHub Discussions / PRs · Sanitized Wisdom + Non-Author Review"]
  L["Large XYZ · Shared Core\nmain branch · make evidence + 3-OS CI + Controlled A/B"]
  S -->|"Distill sanitized Wisdom Capsule\n(privacy gate + falsifier)"| M
  M -->|"Independent review + real A/B gain\n(rejected ideas saved as FailedLessons)"| L
  L -->|"Downward absorption\n(does not overwrite local customization)"| S
```

| 层级 · Layer | 谁在参与 · Who | 在 GitHub 怎么协作 · How | 怎么互助 · Mutual help |
| :--- | :--- | :--- | :--- |
| **小 XYZ（个人）** | 普通人、独立开发者、任何本地 AI 窗口 | 用 `xyz-memory start` / `mcp` 在本机用；按需 Fork 自己的定制版 | 改坏只影响自己；遇到好方法，勾选后提炼脱敏经验胶囊 |
| **中 XYZ（领域 / 小组）** | 家庭、科研组、开源社区、各行业适配器团队 | 在 GitHub Discussions 讨论，用 `medium-xyz` / `memory-adapter` / `ai-agent-ready` 标签领任务提 PR | 帮个人把零散想法整理成带反例、可复现的模块，并互相复核 |
| **大 XYZ（公共底座）** | 维护者与跨模型的独立复核者 | 合并 `main` 要过 `make evidence`、0 外部依赖、0 泄露、0 告警与三系统 CI | 尽量保持简单稳定，让小 / 中 XYZ 能互通、能继承最新成果 |

Small = individuals and any local AI window; Medium = teams, research groups, domain adapters (discuss on GitHub Discussions, pick up tasks by label, review each other); Large = the shared `main` branch, merged only when `make evidence`, zero external dependencies, zero leaks, zero doctor findings and 3-OS CI are all green.
