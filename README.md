# XYZ Kernel (`xyz-kernel`) — Local-First Sovereign AI Memory & Co-Evolution

**English** | [简体中文](README.zh-CN.md)

**Own your memory across ChatGPT, Claude, DeepSeek, Kimi, Qwen, Doubao, GLM, Gemini, Grok, Perplexity, Cursor, Windsurf, Zed, Cline, OpenCode, Codex, Claude Code, Antigravity, Muse, and local notes — encrypted locally with zero external Go dependencies, verifiable across Go / Python / Zero-Crate Rust / Browser Web Crypto, and built so humans and AI agents can safely co-evolve.**

> **中文简介**：属于每个人的**本地加密 AI 主权记忆与共同进化内核**（零第三方依赖 · 跨 macOS / Linux / Windows / WebAssembly · 离线可用）。把散落在不同 AI 平台和设备里的对话与笔记加密留在自己电脑，随时跨卷检索、勾选脱敏摘录交给新窗口或新模型——即使未来任何公司消失，你的记忆与创造依然属于你。

[![CI](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml)
[![Security](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

---

## Why XYZ Exists

Your most valuable thoughts, decisions, and work are currently fragmented across ChatGPT, Claude, Codex, local coding agents, and scattered files. Switch apps, switch models, or lose an account, and your continuity breaks.

`xyz-kernel` provides an open, zero-dependency foundation for seven concrete guarantees:
- **Remember & Find (`xyz-memory`)**: Migrate exports from ChatGPT, Claude, Claude Code, Codex, and plain Markdown into AES-256-GCM encrypted, automatically multi-volume sharded `.xyze` vaults (`vol-0001.xyze`, ...) with cross-volume search and source-preserving deduplication.
- **Verify Anywhere (`.xyz` v2.0)**: Bit-for-bit portable signed capsules verified identically by four independent implementations (Go, Python, zero-crate Rust, and Browser Web Crypto).
- **Stay in Control**: Loopback-only local Studio (`127.0.0.1`), HttpOnly session cookies, per-owner revocation, and selective sanitized Markdown handoff/wisdom capsules (auto-redacting emails, local paths, and phone numbers).
- **Co-Evolve Without Breaking (`Small / Medium / Large XYZ`)**: Personal nodes evolve freely locally, share only privacy-stripped falsifiable wisdom capsules upward, and require non-author verification, controlled A/B checks, and our tamper-proof regression circuit (`make evidence`) before entering the shared core.

- **Why `.xyz` vs `.xyze`?** Both share the **exact same `.xyz` capsule format** underneath. `.xyze` (`E` = Encrypted) wraps it in AES-256-GCM and uses a distinct extension as a **visual safety guardrail**, so you never accidentally share a private encrypted memory file (`.xyze`) thinking it is a public verifiable capsule (`.xyz`).

---

## Small / Medium / Large XYZ Tri-Spiral & Global GitHub Collaboration

Inspired by Linux maintainer trees, Rust RFCs, and Kubernetes SIGs, XYZ lets billions of individuals evolve freely without ever breaking the shared core:

```mermaid
flowchart LR
  S["Small XYZ · Personal Node\nLocal encrypted .xyze · Custom workflows"]
  M["Medium XYZ · Domain / Team Guild\nGitHub Discussions / PRs · Sanitized Wisdom + Non-Author Review"]
  L["Large XYZ · Universal Core\nmain branch · make evidence + 3-OS CI + Controlled A/B"]
  S -->|"Distill sanitized Wisdom Capsule\n(privacy gate + falsifier)"| M
  M -->|"Independent review + real A/B gain\n(rejected ideas saved as FailedLessons)"| L
  L -->|"Peaceful downward absorption\n(never overwrites local customization)"| S
```

Join via GitHub **Discussions** or filter Issues by `good first issue`, `small-xyz`, `medium-xyz`, `large-xyz`, `memory-adapter`, and `ai-agent-ready`.

---

## Quickstart: Local Sovereign Memory Studio

Run all commands from inside the cloned `xyz-kernel` directory (the folder containing `go.mod`).

```bash
# 1. Build the zero-dependency personal memory tool (pure Go stdlib)
go build -o bin/xyz-memory ./cmd/xyz-memory

# 2. Create a local 32-byte encryption key (kept outside this repo!)
./bin/xyz-memory init-key --key ~/xyz-demo.key

# 3. Launch the loopback-only Local Sovereign Memory Studio
./bin/xyz-memory studio --key ~/xyz-demo.key --dir ~/xyz-demo-vault
```

Open the printed `http://127.0.0.1:.../ ?token=...` link in your browser to drag-and-drop `.md`, `.txt`, `.jsonl`, or `xyz.memory.v1` files, search across encrypted volumes, and copy sanitized handoff excerpts or wisdom capsules for any new AI window.

For batch folder import or structured ChatGPT/Claude ZIP exports:
```bash
# Batch-import a local folder of notes or JSONL sessions into auto-sharded encrypted volumes
./bin/xyz-memory import-folder --key ~/xyz-demo.key --dir ~/xyz-demo-vault --from /path/to/notes --source text

# Preview & pipe official ChatGPT/Claude/Codex/Claude-Code exports (see scripts/memory/README.md)
python3 -I -S scripts/memory/memory_import.py --source chatgpt /path/to/export.zip
```

### Connect to Any AI App (Claude, Cursor, Antigravity, Codex, Windsurf, Zed, Cline, DeepSeek, Kimi, Qwen, Grok, Muse)
- **Local MCP Clients** (Claude Desktop, Cursor, Antigravity, Codex, Windsurf, Zed, Cline, Roo Code, OpenCode): run `xyz-memory` as a read-only local MCP stdio server so your AI can search your encrypted `.xyze` vaults locally without uploading raw history:
```json
{
  "mcpServers": {
    "xyz-memory": {
      "command": "/path/to/xyz-kernel/bin/xyz-memory",
      "args": ["mcp", "--key", "/private/path/owner.key", "--dir", "/private/path/vault"]
    }
  }
}
```
- **Web & Mobile AI Clients** (ChatGPT, DeepSeek, Kimi, Qwen, Doubao, GLM, Gemini, Grok, Claude Web, Perplexity, Muse): open `xyz-memory studio`, select the exact memories you want to share, and click **Copy Sanitized Excerpt / Wisdom Capsule** to paste only what you approve.
- **AI Crawler Index**: see [llms.txt](llms.txt) and [AGENTS.md](AGENTS.md).

---

## Full Kernel & Verification CLI (`xyz-hyper`)

```bash
# Build the unified kernel CLI
make build

# Run the tamper-proof mandatory regression & 5-source memory evidence circuit
make evidence

# Run the family oral-history "leave XYZ and keep your data" acceptance drill
bash scripts/family_handoff.sh

# Run full local self-certification (vet, -race, coverage ratchet, 0 deadcode, 0 doctor findings, 4-lang verify, 4-OS build, fuzz)
make ci-local

# Launch the Warm Mutual-Aid PWA (/ and minimalist /sanctuary) using the printed local token link
./bin/xyz-hyper app

# Inspect live hardware Limit-Cone compass & noise-filtered Git complexity hotspots
./bin/xyz-hyper evolve
./bin/xyz-hyper hotspot
```

> Security note: For `studio`, `app`, `atlas-live`, and `heal`, always open the `/?token=...` link printed by that local service. Bare addresses return `401`/`403` until signed in. See [docs/LOCAL-APP-SECURITY.md](docs/LOCAL-APP-SECURITY.md).

---

## Repository Layout

```text
xyz-kernel/
├── cmd/xyz-memory/    # Local Sovereign Memory Studio, auto multi-volume .xyze vaults, wisdom distiller
├── cmd/xyz-hyper/     # Unified kernel CLI: app, heal, evolve, hotspot, doctor, gate, pack/verify, git-seal
├── kernel/            # Zero-dependency Go core (storage, .xyz v2.0, consent, P2P CRDT offers, tri-spiral, JEPA)
├── verifiers/         # Independent .xyz v2.0 verifiers: Python, zero-crate Rust, Browser Web Crypto
├── scripts/memory/    # Stdlib Python converters for ChatGPT, Claude, Codex, Claude Code & plain text
├── scripts/           # Evidence circuit (evidence_gate.py, regressions.json), local CI, family handoff drill
├── docs/              # Specs & guides (START-HERE.md, ARCHITECTURE.md, XYZ-FORMAT-SPEC-v2.md, EVIDENCE-CIRCUIT.md)
└── .github/workflows/ # Native Ubuntu, macOS & Windows CI, govulncheck, fuzzing, gated releases
```

---

## Honest Status: What Works Today vs. Experimental

| Area | Verified Today | Current Boundary / Experimental |
| :--- | :--- | :--- |
| **Encrypted Local Memory (`.xyze`)** | Auto multi-volume sharding, AES-256-GCM at rest, cross-volume search, 5-source provenance dedup, loopback Studio UI | Keyword search only (local semantic search planned); large ZIP exports use `scripts/memory/memory_import.py` |
| **Portable `.xyz` v2.0 Capsules** | Bit-for-bit verified across Go, Python, zero-crate Rust, and Browser Web Crypto + Ed25519 signatures | External trust/PKI key distribution is left to the user or team |
| **Multi-Agent & P2P Safety** | Frozen-ancestor CoW conflict detection, durable ledger idempotency, CRDT concurrent care offers, integer-unit escrow | Large-scale WAN federation & real-human pilot trials still ahead |
| **Self-Evolution (`JEPA`, `ControlledAB`, `Tri-Spiral`)** | Online transition updates, frozen-baseline drift checks, honest A/B rejection when slower, privacy-gated wisdom promotion | Offline/synthetic workloads only; local benchmarks never auto-deploy |

---

## Contributing (Humans & AI Agents)

Every human engineer and every AI agent (Claude, ChatGPT, Codex, Gemini, Cursor, OpenCode) follows the exact same verifiable contract:
- Start with [AGENTS.md](AGENTS.md), [docs/START-HERE.md](docs/START-HERE.md), and [CONTRIBUTING.md](CONTRIBUTING.md).
- Keep `go.mod` at **zero external dependencies**, `doctor --all` at **0 findings**, `deadcode` at **0 unreachable**, and **0 private leaks**.
- Read [docs/EVIDENCE-CIRCUIT.md](docs/EVIDENCE-CIRCUIT.md), [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), [docs/XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md), and [SECURITY.md](SECURITY.md).
