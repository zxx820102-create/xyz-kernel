<div align="center">

# XYZ Kernel (`xyz-kernel`)

### Local-First Sovereign AI Memory & Shared-Future Co-Evolution Core

**English** · [简体中文](README.zh-CN.md) · [Discussions](https://github.com/zxx820102-create/xyz-kernel/discussions) · [Good First Issues](https://github.com/zxx820102-create/xyz-kernel/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) · [llms.txt](llms.txt)

[![CI](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml)
[![Security](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml)
[![Zero Deps](https://img.shields.io/badge/Go_Dependencies-0_External-0e8a16.svg)](go.mod)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

*Own your life's AI memory across every app and model — encrypted locally, verifiable in 4 languages, and built so one person's verified insight helps all of humanity without risking anyone's privacy.*

**What is this?** A free, open-source tool that keeps your AI chat history and notes in one encrypted folder on your own computer, so you can carry it from one AI app to another. Website: [uvwxyz.cc.cd](https://uvwxyz.cc.cd/)

</div>

---

<!-- cosmos-status:begin -->
## Tracing 13.8 billion years

Reading as of 2026-12-19 16:49:15 UTC+8 (it does not update itself): 2287/3163 steps reachable (72.3%) · 346 weak components · Human steps A 37/67 · B 48/67 · Version 70688e80cb0c

The percentage only measures connectivity, not how much is understood or proven. Some paths still need review. Maintainers refresh it with `make cosmos-status` ([steps](kernel/chain/README.md#cosmos-status)).

[How we count](docs/cosmos-status.md) · [Explore the story](https://zxx820102-create.github.io/xyz-portal/cosmos.html) · [Check one sentence](https://github.com/zxx820102-create/xyz-kernel/issues/new?template=verify_cosmos_edge.yml) · [XYZ home](https://uvwxyz.cc.cd/)
<!-- cosmos-status:end -->

## Why Now? (Today's Fragmented AI vs. With XYZ)

| Today's Fragmented AI | With `xyz-kernel` |
| :--- | :--- |
| Memory locked inside ChatGPT, Claude, DeepSeek, Kimi, Qwen, Grok, Cursor, or one cloud account | Encrypted locally in auto-sharded `.xyze` volumes under your own key — zero lock-in, works offline |
| Switching models means re-explaining your entire life and project from scratch | Local **MCP server** (entries the AI reads are sent to that AI's service) + 1-click **Sanitized Handoff Excerpt** that carries only the entries you pick |
| Every AI agent repeats the same dead ends or silently breaks another team's work | **Evidence Circuit** (`make evidence`) + **Controlled A/B** + **Tri-Spiral Router** keep only proven gains and save failed lessons |
| Public trust relies on promises from a single company | **Zero external Go dependencies** + 4 independent `.xyz` v2.0 verifiers (Go, Python, zero-crate Rust, Browser Web Crypto) |

---

## Spiral Evolution Toward a Shared Future for Humanity

XYZ is designed as a peaceful, borderless public commons that evolves in three compounding spirals:
- **Spiral 1 — Sovereign Personal Memory (Today)**: Every individual keeps their cross-AI memory encrypted on their own device (`xyz-memory start` + `mcp`), free from vendor lock-in.
- **Spiral 2 — Mutual-Aid Guilds & Domain Adapters (Growing Now)**: Families, clinics, educators, researchers, and developers exchange privacy-stripped **Wisdom Capsules** (problem + method + falsifier) and build adapters via GitHub Discussions & PRs.
- **Spiral 3 — Planetary Co-Evolution Commons (Long Horizon)**: Mistakes caught once are encoded into permanent regression circuits so humanity stops repeating them; breakthroughs verified across OSes and models flow peacefully back down to every person on Earth.

---

## Why XYZ Exists

Your most valuable thoughts, decisions, and work are currently fragmented across ChatGPT, Claude, Codex, local coding agents, and scattered files. Switch apps, switch models, or lose an account, and your continuity breaks.

`xyz-kernel` provides an open, zero-dependency foundation for four concrete guarantees:
- **Remember & Find (`xyz-memory`)**: Migrate exports from ChatGPT, Claude, Claude Code, Codex, and plain Markdown into AES-256-GCM encrypted, automatically multi-volume sharded `.xyze` vaults (`vol-0001.xyze`, ...) with cross-volume search and source-preserving deduplication.
- **Verify Anywhere (`.xyz` v2.0)**: Bit-for-bit portable signed capsules verified identically by four independent implementations (Go, Python, zero-crate Rust, and Browser Web Crypto).
- **Stay in Control**: Loopback-only local Studio (`127.0.0.1`), HttpOnly session cookies, per-owner revocation, and selective sanitized Markdown handoff/wisdom capsules (auto-redacting emails, local paths, and phone numbers).
- **Co-Evolve Without Breaking (`Small / Medium / Large XYZ`)**: Personal nodes evolve freely locally, share only privacy-stripped falsifiable wisdom capsules upward, and require non-author verification, controlled A/B checks, and our tamper-proof regression circuit (`make evidence`) before entering the shared core.

- **Why `.xyz` vs `.xyze`?** Both share the **exact same `.xyz` capsule format** underneath. `.xyze` (`E` = Encrypted) wraps it in AES-256-GCM and uses a distinct extension as a **visual safety guardrail**, so you never accidentally share a private encrypted memory file (`.xyze`) thinking it is a public verifiable capsule (`.xyz`).

---

## Choose Your Path (Humans & AI Agents)

| Who You Are | Start in 30 Seconds | What You Get Immediately |
| :--- | :--- | :--- |
| **Everyday User (No Coding)** | Verify only: save the single file [verifiers/web/xyz-browser-verifier.html](verifiers/web/xyz-browser-verifier.html) (it lives in the `verifiers/web/` folder, not the repo root) and double-click it; it works offline. To keep memory: pick one file from the table in [Download a ready-made program](#download-a-ready-made-program) and run it in a terminal, for example `./xyz-memory-darwin-arm64 start`. Builds up to alpha.2 have no `start` or `key-split`, so do not use them | Drag-and-drop encrypted local memory vault & offline verification, no Go install needed |
| **Developer (can run Go)** | Install [Go ≥ 1.22](https://go.dev/dl/), then `go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@main && xyz-memory start` (the binary lands in `$(go env GOPATH)/bin`) | The newest code, same Studio |
| **Daily AI User (ChatGPT / DeepSeek / Kimi / Claude / Cursor / Antigravity / Grok)** | Launch `xyz-memory start` or paste the 5-line local MCP config below | Search across all platforms locally, never lose continuity when switching AI apps |
| **AI Coding Agent** | Read [llms.txt](llms.txt) + [AGENTS.md](AGENTS.md), then run `make next` and `./bin/xyz-hyper hotspot` | Claim a conflict-free isolated worktree task and self-certify via `make evidence` |
| **Chain explorer** | After `make build`, run `./bin/xyz-hyper chain human-reach kernel/chain/testdata/human.tsv --links kernel/chain/testdata/human-links.tsv` ([synthetic examples](kernel/chain/README.md#human-reach)) | Check which human-related endpoints the root can reach in mode B and compare with the old parent links |
| **Domain / Team Builder (Fork)** | Fork this repo, build your domain UI or adapter while keeping `.xyz` v2.0 & `.xyze` compatibility | Full autonomy locally + clean upstream PRs via sanitized Wisdom Capsules |
| **Security Auditor / Systems Engineer** | Run `make ci-local` and `bash scripts/family_handoff.sh` | Reproducible proof of zero external deps, 4-language tamper checks, fuzzing, and crash recovery |
| **Non-Technical Contributor** | Join GitHub **Discussions**, translate docs, or test `/sanctuary` usability | Help shape calm, humane, accessible digital sovereignty for everyone |

---

## Four Pillars of Real Engineering Built Into the Codebase

Every capability below is implemented in pure standard-library code and guarded by automated regression circuits:

- **Zero-Dependency Cryptography & 4-Language Verification**: Pure stdlib Ed25519 signatures, AES-256-GCM encryption at rest, forward-secret handshakes ([pfs_handshake.go](kernel/pfs_handshake.go)), two-level Merkle roots ([portable_capsule.go](kernel/portable_capsule.go)), verified bit-for-bit identically across Go, Python, a **zero-crate pure Rust inner verifier** ([verify_xyz_v2.rs](verifiers/rust/verify_xyz_v2.rs)), and offline Browser Web Crypto ([xyz-browser-verifier.html](verifiers/web/xyz-browser-verifier.html)).
- **Crash-Safe Storage, Compression & Git Interop**: Sharded mmap WAL with atomic append ([sharded_mmap_wal.go](kernel/sharded_mmap_wal.go), [wal_append.go](kernel/wal_append.go)), compress-on-write DAG mesh ([compressed_dag_mesh.go](kernel/compressed_dag_mesh.go)), durable-first publish and mid-log corruption detection, bounded auto-resizing Bloom/flat index ([nano_bloom_lookup.go](kernel/nano_bloom_lookup.go)), Hebbian predictive cache ([predictive_hebbian_cache.go](kernel/predictive_hebbian_cache.go)), and bidirectional Git ↔ `.xyz` signed capsule bridge ([git_bridge.go](cmd/xyz-hyper/git_bridge.go)).
- **Conflict-Safe Multi-Agent & Sovereign Collaboration**: Frozen-ancestor zero-copy CoW branches ([cow_agent_layer.go](kernel/cow_agent_layer.go)), pausable durable VM runtime with external receipt idempotency ([durable_runtime.go](kernel/durable_runtime.go)), bitemporal 4-tier revocable sovereignty ([bitemporal_sovereignty.go](kernel/bitemporal_sovereignty.go), [consent_capability.go](kernel/consent_capability.go)), CRDT concurrent care offers ([p2p_care_offers.go](kernel/p2p_care_offers.go)), exact integer-unit escrow ([care_bounty_units.go](kernel/care_bounty_units.go)), and E2EE burn-after-read messaging ([sovereign_messaging.go](kernel/sovereign_messaging.go)).
- **Self-Awareness & Honest Co-Evolution**: Live hardware Limit-Cone compass ([limit_cone_live.go](kernel/limit_cone_live.go)) respecting CAP/FLP/Godel/No-Cloning impossibility walls, noise-filtered Git complexity hotspot & temporal coupling analyzer ([hotspot_git.go](cmd/xyz-hyper/hotspot_git.go)), online-updating JEPA world model with drift guardrails ([jepa_world_model.go](kernel/jepa_world_model.go)), honest reject-on-regression Controlled A/B evolution ([ab_evolution.go](kernel/ab_evolution.go)), tamper-proof evidence circuit ([evidence_gate.py](scripts/evidence_gate.py)), and Small/Medium/Large XYZ Tri-Spiral router ([tri_spiral.go](kernel/tri_spiral.go)).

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

> **Back up your key right away.** `start` auto-creates a private key, `owner.key`. If it is lost, this memory can never be opened again. Right after the first `start`, run `key-split` (below) in a terminal and keep the 3 recovery shares in 3 different places. Key location: macOS `~/Library/Application Support/xyz-memory/owner.key`; Linux `${XDG_CONFIG_HOME:-~/.config}/xyz-memory/owner.key`; Windows `%AppData%\xyz-memory\owner.key`.

### Download a ready-made program

No Go needed. These are pre-release (alpha) builds. Under Assets on the [v1.0.0-alpha.3 Releases page](https://github.com/zxx820102-create/xyz-kernel/releases/tag/v1.0.0-alpha.3) (or a newer release), download only one file:

| Your computer | How to tell | Download this file |
| :--- | :--- | :--- |
| Mac with an Apple chip (M1, M2, M3, M4…) | Apple menu → About This Mac: the "Chip" line says Apple | `xyz-memory-darwin-arm64` |
| Mac with an Intel chip | About This Mac: the "Processor" line says Intel | `xyz-memory-darwin-amd64` |
| Windows (64-bit, a typical Intel/AMD PC) | Settings → System → About: "System type" says 64-bit, x64-based | `xyz-memory-windows-amd64.exe` |
| Linux (x86_64) | Run `uname -m` in a terminal; it prints `x86_64` | `xyz-memory-linux-amd64` |

Files starting with `xyz-hyper`, the `.wasm` and `.xyz` files and `SHA256SUMS.txt` are for developers; skip them. If your computer is not in the table (for example Windows or Linux on ARM), alpha.3 has no ready-made program for it; follow "Build from source" below.

**Mac**: open Terminal (Finder → Applications → Utilities → Terminal) and type these lines (on an Intel Mac, replace `arm64` with `amd64`):

```bash
cd ~/Downloads
chmod +x xyz-memory-darwin-arm64
./xyz-memory-darwin-arm64 start
```

`chmod +x` lets the downloaded file run; without it you get `permission denied`. The program is not notarized by Apple, so the first run may show a dialog saying macOS cannot verify it. Close the dialog (do not choose Move to Trash), open System Settings → Privacy & Security, find the file near the bottom and click Open Anyway. Then type `./xyz-memory-darwin-arm64 start` again and choose Open or Open Anyway in the dialog.

**Windows**: open your Downloads folder, right-click an empty spot and choose Open in Terminal (on Windows 10, hold Shift while right-clicking and choose Open PowerShell window here), then type:

```powershell
.\xyz-memory-windows-amd64.exe start
```

If "Windows protected your PC" (SmartScreen) appears, click More info, then Run anyway.

**Linux**: in the download folder, run `chmod +x xyz-memory-linux-amd64 && ./xyz-memory-linux-amd64 start`.

The downloaded file name is the command you type. Wherever this page says `xyz-memory`, use your downloaded file instead, for example `./xyz-memory-darwin-arm64 key-split …` or `.\xyz-memory-windows-amd64.exe key-split …`.

### Build from source

These steps need Go ≥ 1.22. Run them from inside the cloned `xyz-kernel` directory (the folder containing `go.mod`):

```bash
# 1. Build the zero-dependency personal memory tool (pure Go stdlib)
go build -o bin/xyz-memory ./cmd/xyz-memory

# 2. One-word launch (auto-creates private key & vault in your OS config dir, opens Studio on 127.0.0.1)
./bin/xyz-memory start

# Optional: split your key into 3 offline 2-of-3 recovery shares (give 1 to family, 1 on paper, 1 on USB!)
# Run it in a real terminal (it refuses to print shares when piped). Use the key path for your system:
#   macOS:   ~/Library/Application Support/xyz-memory/owner.key
#   Linux:   ${XDG_CONFIG_HOME:-~/.config}/xyz-memory/owner.key
#   Windows: %AppData%\xyz-memory\owner.key
./bin/xyz-memory key-split --key "$HOME/Library/Application Support/xyz-memory/owner.key"   # macOS example
```

`start` needs no flags. The lower-level `studio` command (and `mcp`) needs both `--key FILE` and `--dir DIR`; the vault that `start` uses sits next to the key, in a `vault` folder. If you are unsure, just use `start`.

Open the printed `http://127.0.0.1:.../?token=...` link in your browser to drag-and-drop ChatGPT or Claude `conversations.json`, `.jsonl`, `.md`, or `.txt` files directly — auto-sharded into encrypted `.xyze` volumes, searchable across languages, and ready for 1-click sanitized handoff excerpts or wisdom capsules.

`xyz-memory remember "text"` (or `add`) saves one note into the vault that `start` uses, through the same path as the Studio note box, and prints its ID. Put `-` in place of the text to read it from stdin: run `xyz-memory remember -`, type the text, then press Ctrl-D (on Windows, Ctrl-Z then Enter). Typed this way, the text never appears on the command line, so it stays out of your shell history and `ps`. Piping it in with `echo` or `printf` still leaves it in your history.

`xyz-memory forget <ID> [--yes [--no-receipt] | --verify-receipt]`

Confirm a deletion yourself, in your own terminal or in Studio; through MCP an AI can only hand you this command. An AI that can run commands on your computer (for example a coding agent with terminal access) can do whatever you can do there, including this command; whether it may is set by that AI app's permissions. Without `--yes` nothing is deleted: if the ID is in the vault, it shows the entry and the warning and exits non-zero. With `--yes` it deletes and says how many entries were removed. Unless you pass `--no-receipt`, it keeps a deletion receipt (a keyed check value of the ID and the time, no text) in `forget-receipts.xyze` in the vault folder; `--verify-receipt` checks it.

This removes the memory from the local vault. You cannot undo it. Previous exports, your backups and the original files you imported are outside the vault and remain unchanged. This cannot remove content already shared with an AI from its chat history. The system does not guarantee immediate erasure of local APFS snapshots on macOS or old data blocks on SSDs.

Note: `forget` is new. The published v1.0.0-alpha.3 binaries do not have it (running it only prints usage), and neither does the v1.0.0-alpha.4 tag. To use `forget` now, build from source (the steps above, or `go install …@main` from the Developer row). `drop` in alpha.3 is not deletion: the memory stays in its original volume.

For batch folder import or structured ChatGPT/Claude ZIP exports:
```bash
# Batch-import a local folder of notes or JSONL sessions into auto-sharded encrypted volumes
./bin/xyz-memory import-folder --key ~/xyz-demo.key --dir ~/xyz-demo-vault --from /path/to/notes --source text

# Preview & pipe official ChatGPT/Claude/Codex/Claude-Code exports (see scripts/memory/README.md)
python3 -I -S scripts/memory/memory_import.py --source chatgpt /path/to/export.zip
```

### Connect to Any AI App (Claude, Cursor, Antigravity, Codex, Windsurf, Zed, Cline, DeepSeek, Kimi, Qwen, Grok, Muse)
- **Local MCP Clients** (Claude Desktop, Cursor, Antigravity, Codex, Windsurf, Zed, Cline, Roo Code, OpenCode): run `xyz-memory` as a read-only local MCP stdio server so your AI can search your encrypted `.xyze` vaults. Your data is stored on this computer; every entry the AI reads is sent to that AI's service (for Claude Desktop, Cursor and other cloud models, to that company, under its retention rules). Searches need at least 2 characters and return at most 10 entries; one connection can read at most 100 different entries, and for more you open Studio on this computer. Even with `XYZ_MCP_ALLOW_FORGET=1` the AI cannot delete: it can only hand you the `forget` command to run yourself. That handoff tool appears only when `XYZ_MCP_AUDIT_LOG` is set too (the config Studio generates already sets it), so every such call leaves an audit line (0-flag `["mcp"]` reuses `start`'s default vault, or pass `--key` and `--dir` for a custom vault):
```json
{
  "mcpServers": {
    "xyz-memory": {
      "command": "/path/to/xyz-memory",
      "args": ["mcp"]
    }
  }
}
```
- **Dual-Ark Cosmic History (`--cosmos cosmos.xyz`)**: Drop a verified public 138Ga ADR 0005 `cosmos.xyz` capsule next to your `vault/` folder (or pass `--cosmos FILE.xyz`) to unlock read-only `xyz_cosmos_reach` / `xyz_cosmos_path` MCP tools and the offline **138Ga Cosmic Causal Ruler** panel in Studio — strictly isolated from your encrypted `.xyze` private memory.
- **Conflict-Free Cloud/Folder Sync**: Each encrypted volume is written as an immutable `vol-<UTC>-<hash>.xyze` chunk, so syncing your `vault/` folder via iCloud, Dropbox, OneDrive, or Syncthing across devices never collides.
- **One-line install**. macOS / Linux: `curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | sh`; Windows: `irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 | iex`. Both verify SHA-256 before installing; see [docs/INSTALL.md](docs/INSTALL.md).
- **Verified install (macOS / Linux)**. `bash scripts/install.sh` checks `SHA256SUMS.txt` before installing to `~/.local/bin/xyz-memory`. If a different `xyz-memory` is already there (any version, including a newer source build), installation stops and leaves it untouched; an identical one is left as is. Use `XYZ_INSTALL_DIR="$HOME/xyz-kernel/bin" bash scripts/install.sh` to keep both, or `bash scripts/install.sh --force` to replace a regular file; the old file is first kept as `xyz-memory.bak-<UTC time>`. The installer prints the exact command to start the new copy.
- **Web & Mobile AI Clients** (ChatGPT, DeepSeek, Kimi, Qwen, Doubao, GLM, Gemini, Grok, Claude Web, Perplexity, Muse): open `xyz-memory start`, select the exact memories you want to share, and click **Copy Sanitized Excerpt / Wisdom Capsule** to paste only what you approve.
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
| **Encrypted Local Memory (`.xyze`)** | Auto multi-volume sharding, AES-256-GCM at rest, exact + offline bilingual fuzzy/semantic recall, 5-source dedup, loopback Studio UI & read-only MCP | Large ZIP exports use `scripts/memory/memory_import.py`; deep embedding models optional later |
| **Portable `.xyz` v2.0 Capsules** | Bit-for-bit verified across Go, Python, zero-crate Rust, and Browser Web Crypto + Ed25519 signatures | External trust/PKI key distribution is left to the user or team |
| **Multi-Agent & P2P Safety** | Frozen-ancestor CoW conflict detection, durable ledger idempotency, CRDT concurrent care offers, integer-unit escrow | Large-scale WAN federation & real-human pilot trials still ahead |
| **Self-Evolution (`JEPA`, `ControlledAB`, `Tri-Spiral`)** | Online transition updates, frozen-baseline drift checks, honest A/B rejection when slower, privacy-gated wisdom promotion | Offline/synthetic workloads only; local benchmarks never auto-deploy |

---

## Contributing (Humans & AI Agents)

Every human engineer and every AI agent (Claude, ChatGPT, Codex, Gemini, Cursor, OpenCode) follows the exact same verifiable contract:
- Start with [AGENTS.md](AGENTS.md), [docs/START-HERE.md](docs/START-HERE.md), and [CONTRIBUTING.md](CONTRIBUTING.md).
- Keep `go.mod` at **zero external dependencies**, `doctor --all` at **0 findings**, `deadcode` at **0 unreachable**, and **0 private leaks**.
- Read [docs/EVIDENCE-CIRCUIT.md](docs/EVIDENCE-CIRCUIT.md), [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), [docs/XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md), and [SECURITY.md](SECURITY.md).
