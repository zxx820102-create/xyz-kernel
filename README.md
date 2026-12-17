# XYZ Sovereign Living Kernel (`xyz-kernel`)

A zero-dependency, cross-platform (macOS / Linux / Windows / WebAssembly) systems kernel with bit-for-bit 4-language `.xyz` v2.0 container verification, local storage, forward-secret transport, and experimental JEPA and MAP-Elites components. Online training requires explicit observations. Local benchmark results do not deploy a change.

> **Read this first — run everything from inside the repo folder.** Commands such as `make next`, `./bin/xyz-hyper gate` or `./bin/xyz-hyper heal` use paths relative to the repository, so open a terminal and `cd` into your clone of `xyz-kernel` (the folder that contains `go.mod` and `TASKS.json`) before typing anything. Typing `./bin/...` from your home folder fails with "no such file".
> The binary is built by `make build` and lands at `./bin/xyz-hyper` (a git-ignored folder, so it does not exist until you build). The files named `xyz-hyper-darwin-arm64`, `xyz-hyper-linux-amd64` and `xyz-hyper-windows-amd64.exe` on the GitHub Release page are the same program: download one, then run it from the repo folder with its full path, e.g. `./xyz-hyper-darwin-arm64 help`. Wrong command? It prints the exact absolute usage and the folder to `cd` into.

## Repository Layout

```text
xyz-kernel/
├── cmd/xyz-hyper/     # CLI: domino, nervous, doctor, sig, atlas-live, host-pulse, pack/verify
├── kernel/            # Zero-dependency Go core (7 permanent modules, 0 functional orphan islands)
├── verifiers/         # Independent .xyz v2.0 verifiers (Python 3, zero-crate Rust, Web JS)
├── docs/              # Formal specs (XYZ-FORMAT-SPEC-v2.md, ARCHITECTURE.md)
└── .github/           # 3-OS CI (Ubuntu/macOS/Windows), Fuzzing, govulncheck, 4-OS Release
```

## Quickstart (3-Minute Guide: [docs/START-HERE.md](docs/START-HERE.md))

For `app`, `atlas-live` and `heal`, open the `/?token=…` link printed by **that service**. The bare address returns **403** until you sign in. Keep the link private. See [local access, phone testing and peer sync](docs/LOCAL-APP-SECURITY.md).

```bash
# Step 0, once: build the binary (the ./bin folder does not exist until you run this)
make build

# Open the Warm PWA (wishes, bounties, DM) using the printed link
./bin/xyz-hyper app

# Run the 35-line runnable SDK example in 1 second
go run ./examples/quickstart

# Run full vet + race tests + 0-warning doctor + live 16-organ nervous pulse + Go/Python/Rust .xyz verify
make verify-all

# Run continuous security fuzzing (Path + Capsule + VM)
make fuzz

# Inspect any local host data mounts read-only (code and data strictly separated)
./bin/xyz-hyper host-pulse /path/to/truth-workspace /path/to/receipts

# Launch zero-fake real-time SSE Living Code Flow Atlas
./bin/xyz-hyper atlas-live 127.0.0.1:8796

# Open the local Healing Portal using its printed link
./bin/xyz-hyper heal
```

## Engineering Standards
- **Zero external dependencies**: Pure Go standard library (`go.mod` has 0 third-party packages) and zero-crate Rust verifier.
- **Strict Code / Data separation**: Zero host paths or private data in source; local directories attach at runtime via `WorkspaceAdapter`.
- **Self-Certifying**: Verified continuously across Ubuntu, macOS, and Windows with race detection, native fuzzing, `govulncheck`, `xyz-hyper gate` (0 external deps, 0 leaks), and `doctor` (0 warnings).

See [docs/CONTRIBUTE-BY-ROLE.md](docs/CONTRIBUTE-BY-ROLE.md) (every human & every AI model), [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), [docs/XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md), [SECURITY.md](SECURITY.md), and [CONTRIBUTING.md](CONTRIBUTING.md).
