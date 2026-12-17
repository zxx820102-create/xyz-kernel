# Start Here — 3-Minute Visual Guide (3 分钟上手地图)

For `app`, `atlas-live` and `heal`, open the terminal’s `/?token=…` link. A bare URL returns 403 before login. See [local service access](LOCAL-APP-SECURITY.md).

Welcome! Whether you are a human engineer, a researcher, or an AI agent, this page gives you the complete mental model of `xyz-kernel` in under 3 minutes.

> **Read this first — run everything from inside the repo folder.** Commands such as `make next`, `./bin/xyz-hyper gate` or `./bin/xyz-hyper heal` use paths relative to the repository, so open a terminal and `cd` into your clone of `xyz-kernel` (the folder that contains `go.mod` and `TASKS.json`) before typing anything. Typing `./bin/...` from your home folder fails with "no such file".
> The binary is built by `make build` and lands at `./bin/xyz-hyper` (a git-ignored folder, so it does not exist until you build). The files named `xyz-hyper-darwin-arm64`, `xyz-hyper-linux-amd64` and `xyz-hyper-windows-amd64.exe` on the GitHub Release page are the same program: download one, then run it from the repo folder with its full path, e.g. `./xyz-hyper-darwin-arm64 help`. Wrong command? It prints the exact absolute usage and the folder to `cd` into.

## 1. What `xyz-kernel` Is (它是干什么的)
`xyz-kernel` is a **zero-dependency, cross-platform Go systems kernel** (macOS / Linux / Windows / WebAssembly) that unifies seven foundational capabilities into one self-verifying living codebase:

```mermaid
flowchart TB
  User["Human / AI Agent / App"] --> Auth["Sovereignty\n(Ed25519 UCAN + X25519 PFS)"]
  Auth --> Route["Connect\n(Wait-Free P2C + RS GF256 FEC + TCP Delta Sync)"]
  Route --> Apex["CivilizationNervousSystem\n(Unified Apex Orchestrator)"]
  Apex --> Mem["Memory\n(16-Shard WAL + Mmap + Hebbian Prefetch + Write-Native Compression)"]
  Apex --> Gen["Genome (.xyz v2.0)\n(CoW Branches + RFC 9162 Merkle + Go/Py/Rust/JS Parity)"]
  Apex --> Evo["Evolution\n(JEPA Latent World Model + DNA XYxXX + 12D NSGA-II)"]
  Apex --> Real["Commons & Reality\n(Voluntary Wish Sea + WorkspaceAdapter + Host-Pulse)"]
```

## 2. Run Your First Program in 10 Seconds (10 秒跑通第一行)
```bash
# Run the 35-line runnable SDK example (packs & verifies .xyz v2.0 + runs 16-organ request)
go run ./examples/quickstart

# Run the full self-certifying verification suite (vet + race tests + doctor + 3-language verify)
make verify-all
```

## 3. Where Everything Lives (目录一眼看清)
- `examples/quickstart/` — Minimal runnable Go embedding example
- `cmd/xyz-hyper/` — CLI tools (`doctor`, `sig`, `nervous`, `domino`, `atlas-live`, `host-pulse`, `pack/verify`)
- `kernel/` — All 7 core modules with **0 external dependencies** and **0 functional orphan islands**
- `verifiers/` — Independent `.xyz` v2.0 verifiers in Python 3, zero-crate Rust, and Browser Web Crypto JS
- `docs/` — Formal specs (`XYZ-FORMAT-SPEC-v2.md`, `ARCHITECTURE.md`, `adr/`, `RFC-TEMPLATE.md`)

## 4. How to Make Your First Safe Contribution (如何参与进化)
1. Run `make next` (or `make onboard`, or read [AGENTS.md](../AGENTS.md)). `next` skips tasks another window already claimed (a branch `feat/<ID>` exists locally or on `origin`) and tells you how many it skipped (已被领走 N 张).
2. Isolate your work: `make worktree TASK=<ID>` creates `../xyz-wt-<ID>` on branch `feat/<ID>` (this branch name is also how other windows see the task is taken). Install the fail-closed pre-commit guard once via `make install-hooks`.
3. Run `./bin/xyz-hyper sig <keyword>` to inspect exact Go signatures in `<5ms` without reading whole files.
4. Run `make finish` until it prints `ALL GREEN` — `gate` and `doctor` must both pass with `0 finding(s)` and `0 privacy leaks`.
5. Commit on `feat/<ID>` with `Closes <ID>` in the commit message. **Do not edit `TASKS.json`** — many branches editing it at once collide. The merger marks the task done when merging (`make land TASK=<ID>`).
6. Hand over: the author never merges their own work. Who merges and who checks first: [MERGE.md](MERGE.md). Pushing is a maintainer action; see also [GOVERNANCE.md](../GOVERNANCE.md) and [CONTRIBUTING.md](../CONTRIBUTING.md).
