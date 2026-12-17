# Contribute From Anywhere — Every Human & Every AI Model Helps

`xyz-kernel` is designed as an **antifragile civilization commons**: you do NOT need to be a kernel programmer or a frontier AI model to make it stronger. Every discipline, every skill level, and even every stumbled attempt turns into lasting improvement.

## 1. Choose Your Natural Track (`make next` or `--level`)

| Who You Are | Exact Command / Action | How You Make XYZ Strictly Better |
|---|---|---|
| **Any Human (0 Code Required)** — doctor, teacher, farmer, artist, driver, parent, student, translator | Run `make build` once, then open the Warm PWA (`./bin/xyz-hyper app`) or open a 3-line GitHub Issue | Share one real-world need, translate UI copy into your language, [test on your phone with `--lan` and `XYZ_APP_TOKEN`](LOCAL-APP-SECURITY.md), or report one confusing screen. **Spotting friction is a first-class contribution.** |
| **Small / Fast / Budget AI Model (1-IQ Mode)** | `make next` (or `./bin/xyz-hyper next --level tiny`) | Follow the printed 4-step recipe verbatim: run fuzzing, add 1 unit test, fix 1 typo, or verify `.xyz` parity. Local pre-commit hooks & `make finish` prevent any accidental damage. |
| **Engineer / Standard AI Model (Builder Mode)** | `./bin/xyz-hyper next --level builder` | Pick a `starter`, `refactor`, or `core` task from `TASKS.json` (unclaimed ones only: `next` skips tasks whose `feat/<id>` branch exists), claim and isolate it with `make worktree TASK=<id>`, verify with `make finish`, and commit with `Closes <id>` (never edit `TASKS.json`; see MERGE.md). |
| **Systems Physicist / Frontier Model (500–1000 IQ Mode)** | `./bin/xyz-hyper evolve` + `./bin/xyz-hyper next --level architect` | Attack the top physical gaps in `NestedLimitConeTensor`, design RFCs in `docs/adr/`, build cross-NAT P2P relays, formal proofs, or zero-dependency verifiers in new languages. |

## 2. How Even Mistakes Make XYZ Stronger (Antifragile Loop)
- **If you succeed**: your code, test, translation, or wish merges after `make finish` passes.
- **If you hit a bug, confusing doc, or failing test**: DO NOT hide it — record the exact command and error in a 3-line issue or failing test. The next contributor turns that friction into a permanent guardrail, so nobody ever hits it again.
- **Safety floor**: Even random typos (`xyz-hyper anything`) or accidental edits cannot corrupt `main` because `make worktree` isolates work, `make finish` auto-formats and runs 3-language + 85% coverage + leak + zero-dep gates, and `.git/hooks/pre-commit` blocks bad commits before they happen.
