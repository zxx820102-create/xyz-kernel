# Memory-survival cartridge (`memory-survival-v1`)

Ten short cause-and-remedy notes from building `xyz-kernel`: moving chat exports into a local encrypted store, backing up the key, handing a session to the next window, syncing across devices, and opening and closing the desktop app.

The notes are the authors' own summaries. They do not quote an outside page, so every row is graded 我们推断 (our inference) and has no `revid`, except MS-06 and MS-08 which are graded 候选 (candidate): the capabilities they describe live in open PRs #52 (shutdown endpoint) and #49 (`scripts/release_turtle_check.py`) and have not landed on main yet. The columns 机械核 and 非作者判 are empty on purpose: a separate reviewer fills them in. 收否 is 收 only so that `pack` includes the rows. The first row is the required root `Z0/Z0-1`.

## Pack and verify offline
```sh
go build -o bin/xyz-hyper ./cmd/xyz-hyper
./bin/xyz-hyper pack examples/cartridges/memory-survival /tmp/memory-survival-v1.xyz
./bin/xyz-hyper verify /tmp/memory-survival-v1.xyz
python3 -B verifiers/python/verify_xyz_v2.py /tmp/memory-survival-v1.xyz
```

## Check the table and follow one path
```sh
./bin/xyz-hyper chain check examples/cartridges/memory-survival/memory-survival-v1.tsv
./bin/xyz-hyper chain path examples/cartridges/memory-survival/memory-survival-v1.tsv 离线可恢复的记忆闭环 --mode B
```

`chain path` takes the target node and a mode. Mode B also follows rows that have no reviewer verdict yet, so it is the one that applies here.

`scripts/test_living_cartridge.py` runs every command above in CI.
