# XYZ Release & Architecture Ruler（大中小架构 × 大中小版本过关尺子）

This document defines how `xyz-kernel` measures real maturity and decides when to roll **Patch**, **Minor**, and **Major** releases. Every contributor and AI window uses the same rule: **overall maturity is determined by the weakest link (the shortest plank), never by the strongest subsystem.**

## 1. Small / Medium / Large Hourglass Architecture（大中小架构分层）

- **Small Architecture — The Thin Waist (Ring 0–1)**
  - Scope: `.xyz` / `.xyze` container format, key derivation, GF(256) offline recovery, append-only local storage, tamper-proof verification, and hard forget boundaries (`kernel/gf256`, `kernel/capsule`, `kernel/ossec`, `kernel/chain`, `kernel/storage`, enforced by `cmd/xyz-hyper/ring_guard.go`).
  - Rule: Zero external dependencies, strict backward compatibility once frozen, and smallest possible attack surface.
- **Medium Architecture — Personal & Team Workflows (Ring 2–4 & Adapters)**
  - Scope: `xyz` / `xyz-memory` CLI, local loopback Memory Studio, stdio MCP bridge, multi-platform export adapters (`scripts/memory/memory_import.py`), and local collaboration / evidence gates.
  - Rule: Any upper-layer tool can be improved or replaced without breaking the Thin Waist. Every real human friction becomes a red-to-green regression test.
- **Large Architecture — Open Civilizational Commons**
  - Scope: Cross-device encrypted sync, non-author community PR collaboration, mutual-aid / healing portals, and open-source co-evolution across humans and AI agents.
  - Rule: Never build Large Architecture promises on top of an unproven Small or Medium Architecture.

## 2. Patch / Minor / Major Release Ruler（大中小版本过关尺子）

### Patch Release（小版本 · 天级滚动，例如 `alpha.5` → `alpha.6`）
- **Trigger**: One to three concrete user or contributor frictions eliminated (install/PATH recovery, platform export adapters, search/forget edge cases, or public-repo hygiene).
- **Mandatory Pass Criteria**:
  - Red-to-green regression test committed for every bug fix.
  - All local gates green (`make evidence`, `xyz-hyper doctor --all`, `xyz-hyper gate`, `scripts/deadcode_check.sh`, zero-leak audit).
  - Non-author review completed and Ubuntu / macOS / Windows CI + Security Audit green.

### Minor Release（中版本 · 周级跃迁，例如 `alpha` → `beta`）
- **Trigger**: A full end-to-end human workflow closes cleanly on real exports, not just synthetic fixtures.
- **Mandatory Pass Criteria for `beta`**:
  - Multiple non-author humans on macOS, Windows, and Linux complete install, real export import, search, offline key recovery, and forget with zero undocumented workarounds, zero data loss, and zero crashes.
  - Front-door README shows a real, verified visual preview of `xyz start` alongside truthful limitations.
  - Public repository hygiene passes zero-leak audit cleanly across all tracked files.

### Major Release（大版本 · 正式 `v1.0.0`）
- **Trigger**: The Thin Waist is frozen for long-term compatibility and the open-source feedback spiral runs without the original authors hand-holding every step.
- **Mandatory Pass Criteria for `v1.0.0`**:
  - `.xyz` / `.xyze` container format and key-recovery contract carry a written backward-compatibility guarantee backed by frozen test vectors.
  - External contributors can open, verify, and land PRs using only public repository documentation.
  - Non-technical users can install, open, search, back up, and recover their own memory vault without memorizing terminal commands.

## 3. Multi-Window Collaboration Protocol（多窗口零碰撞协作纪律）

- Treat `origin/main` as the single source of truth; never develop directly on a diverged shared checkout.
- Always open a fresh isolated `git worktree` from `origin/main` scoped to a non-overlapping directory or issue.
- Prefer small, single-purpose PRs that pass all automated gates and wait for non-author review before merge.
