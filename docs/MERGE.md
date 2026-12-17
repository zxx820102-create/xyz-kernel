# MERGE.md — Who Merges, Who Checks First

One rule above all: **the author never merges or approves their own work.** Authors build and commit on `feat/<ID>`; a different person or window (the *merger*) verifies and merges. Only the maintainer pushes.

## Roles

| Role | Does | Never does |
|---|---|---|
| **Author** (any human or AI window) | `make worktree TASK=<ID>`, work in `../xyz-wt-<ID>`, `make finish` until `ALL GREEN`, commit with `Closes <ID>` | edit `TASKS.json`, merge, push, check their own work |
| **Checker** (not the author) | Reads the diff of `feat/<ID>`, re-runs `make finish` in `../xyz-wt-<ID>`, tries to break the claim in the commit message; says "checked" or lists problems | merge a branch they wrote |
| **Merger** (maintainer, or a window the maintainer named; not the author) | After the checker says "checked": `make land TASK=<ID>` in the main folder | push; `--no-verify`; merge without a check from someone else |
| **Maintainer** (owner of the remote) | Decides what gets pushed, tags and releases | — |

A merger may also be the checker, as long as neither is the author.

## Why `TASKS.json` is not touched by branches

If every branch flips its own task to `done`, any two branches that land in the same week conflict on the same file. So the rule is: branches say `Closes <ID>` in the commit message; the merger marks the task done **once, at merge time**, in the main folder. `make next` reads the claim from branch names (`feat/<ID>` locally or `origin/feat/<ID>`), not from the status field, so a task disappears from other windows' `next` the moment someone runs `make worktree`.

## The one merge path: `make land TASK=<ID>`

Run in the **main folder** (the clone that has `main` checked out), with `../xyz-wt-<ID>` next to it:

```bash
cd <your xyz-kernel clone>
make land TASK=<ID>
```

It refuses to start unless: branch `main` is checked out, no tracked files are modified in the main folder or in `../xyz-wt-<ID>`, `feat/<ID>` exists, and it is not already merged. Then it works on the **merged result**, in the main folder (so an old branch that predates a tool or a rule is judged together with today's `main`, with today's tools):

1. stages the merge: `git merge --no-ff --no-commit feat/<ID>` (nothing is committed yet; a conflict aborts the merge and stops);
2. marks `<ID>` as `done` in `TASKS.json` (`xyz-hyper mark-done`, touches only that one status) inside the same staged merge;
3. verifies the merged tree: `go vet`, `go test -count=1 ./...` (its own exit code, not just the `make finish` banner), then `make finish`, and requires that nothing was reformatted behind your back;
4. only if all of that passed, commits one merge commit `Merge feat/<ID> (Closes <ID>)` (the pre-commit hook runs `go vet` and `gate` again) and prints `本地已合，push 需要维护者`;
5. if any step fails it runs `git merge --abort`, prints `LAND REFUSED: ...` and `main` is exactly as it was. **It never pushes.**

If the merge conflicts or the merged result fails, ask the author to merge the latest `main` into `feat/<ID>`, re-run `make finish`, commit, and tell you again. Never resolve a conflict silently inside someone else's logic.

## Before you push (maintainer only)

- `git log --oneline origin/main..main` shows exactly what would go out; read it.
- `make finish` once more on `main`, and `gate` shows `0 privacy leaks`.
- Then the maintainer pushes. Nobody else pushes, and no branch is pushed by the tooling in this repo.

## Rehearsing safely

To try `make land` without touching your real `main`, clone the repo to a scratch folder, add a fake task to that clone's `TASKS.json`, and run the same steps there. `make land BASE=<branch> TASK=<ID>` exists only so such a rehearsal can use a non-`main` base branch.
