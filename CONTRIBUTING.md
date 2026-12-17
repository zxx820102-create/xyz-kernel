# Contributing to XYZ Kernel

We welcome contributions from humans and AI agents alike. Every change follows strict engineering discipline:

## Workflow
1. Fork or create a feature branch from `main` (never force-push `main`).
2. Keep universal kernel code 100% OS-agnostic and zero-external-dependency (`go.mod` stays pure Go stdlib).
3. Protect privacy: configure a GitHub noreply commit email (`git config user.email "<id>+<user>@users.noreply.github.com"`) and never commit local machine paths, private data, secrets, or compiled binaries.
4. Before choosing where to refactor, inspect live signals with `xyz-hyper evolve` (live Limit-Cone & Pareto compass) and `xyz-hyper hotspot` (noise-filtered complexity × churn & temporal coupling).
5. Run `make ci-local` (or `make verify-all` + `make fuzz`) locally before opening a Pull Request.
6. Independent non-author review is required before merging.

## Code Quality Gates
- `xyz-hyper doctor --all` and `xyz-hyper gate` must report **0 findings** across the entire repo (no function CC >= 18, no file > 450 lines, 0 external deps, 0 leaks).
- `bash scripts/deadcode_check.sh` must pass at **0 unreachable functions**.
- `go test -race ./...` must pass on Linux, macOS, and Windows CI runners.
- `.xyz` v2.0 output must verify bit-for-bit identically across Go, Python 3, Pure Rust, and Browser JS.
