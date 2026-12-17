# Open Evolution Governance Model

To scale collaboration smoothly across thousands of human contributors and autonomous AI agents without regressions, bottlenecks, or chaos, `xyz-kernel` separates **automated machine verification** from **human & collective design judgment**.

## 1. Automated Gatekeepers (95% of Routine Load)
Every Pull Request — whether authored by a human or an AI agent — must automatically pass all machine gates before human review:
- **3-OS Real-Machine CI**: `ubuntu-latest`, `macos-latest`, `windows-latest` (`go vet`, race tests, full suite).
- **4-Language Parity**: `.xyz` v2.0 output verified bit-for-bit across Go, Python 3, zero-crate Rust, and Web JS.
- **Continuous Security Fuzzing**: Path traversal, `.xyz` binary parser, and fuel-metered VM fuzzers.
- **Static Security & Hygiene**: Official Go `govulncheck`, `xyz-hyper gate` (0 external deps + built-in privacy leak scan), and fail-closed `xyz-hyper doctor` (`0 finding(s)`).

## 2. Two-Track Evolution Process
- **Fast Track (Bug fixes, tests, docs, local optimizations)**: Open a PR directly using the PR checklist. Requires all CI gates green + 1 independent non-author review.
- **RFC / ADR Track (Format changes, cryptography, public interfaces, new dependencies)**: Submit a short proposal using [docs/RFC-TEMPLATE.md](docs/RFC-TEMPLATE.md) into `docs/adr/` stating the explicit **Falsifier** (what evidence would disprove the design) and backward-compatibility proof.

## 3. Core Non-Negotiable Invariants
1. **Authors Never Self-Approve**: Independent non-author verification is mandatory for security & format changes.
2. **Code vs. Local Data Separation**: Universal kernel code stays 100% OS-agnostic; local host data attaches only via runtime adapters.
3. **Zero Silent Regressions**: Security floors (`RPO=0`, `SecurityBits>=256`, constant-time pre-gunzip SHA-256) can never be traded away for speed.
