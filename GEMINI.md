# GEMINI.md

This repository uses **[AGENTS.md](AGENTS.md)** as the single canonical contract for all AI agents and human contributors.

## Instant Start (3 Commands)
```bash
make next        # Exact step-by-step recipe for the next verified task (works for ANY model)
make onboard     # Live AST-computed repo health, counts, and open tasks (<30ms)
make verify-all  # Full vet + race tests + 85% coverage floor + gate + Go/Py/Rust .xyz v2.0 parity
```

## Non-Negotiable Invariants
- Read `AGENTS.md` before editing.
- Keep `go.mod` at **0 external third-party dependencies**.
- Never commit local host paths, keys, or personal data.
- Run `go run ./cmd/xyz-hyper sig <keyword>` to inspect exact Go signatures instead of guessing.
- Pick starter or core tasks from [docs/GOOD-FIRST-TASKS.md](docs/GOOD-FIRST-TASKS.md) or [docs/HANDOFF-NEXT-WINDOW.md](docs/HANDOFF-NEXT-WINDOW.md).
