# GitHub Copilot Instructions

Follow **[AGENTS.md](../AGENTS.md)** as the single source of truth for this repository.

- Zero external third-party dependencies in `go.mod` (Go standard library only).
- Keep every Go source file modular (`<=450` lines) and every function below cyclomatic complexity `18` (`make doctor` must report `0 finding(s)`).
- Never hardcode host-specific filesystem paths, credentials, or user data; use environment variables (`XYZ_WORKSPACE_ROOT`, `XYZ_CARE_DATA_DIR`) or temp dirs in tests.
- Run `make onboard` for live repository status and `make verify-all` before opening a pull request.
