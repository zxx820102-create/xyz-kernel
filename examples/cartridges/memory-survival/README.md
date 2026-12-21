# Living Experience Cartridge: AI Memory Migration & Survival (`memory-survival-v1`)

This is a real, field-tested `.xyz` experience cartridge distilled from actual cross-platform memory migration, key-recovery, cloud-sync, and desktop-launch pitfalls encountered and solved in `xyz-kernel`.

## Pack & Verify Offline
```sh
go build -o bin/xyz-hyper ./cmd/xyz-hyper
./bin/xyz-hyper pack examples/cartridges/memory-survival /tmp/memory-survival-v1.xyz
./bin/xyz-hyper verify /tmp/memory-survival-v1.xyz
python3 -B verifiers/python/verify_xyz_v2.py /tmp/memory-survival-v1.xyz
```

## Trace a Real Causal Remedy Offline
```sh
./bin/xyz-hyper chain path examples/cartridges/memory-survival/memory-survival-v1.tsv \
  --from "跨平台AI对话导出" --to "离线主权记忆闭环"
```

Every row intentionally leaves the independent non-author verdict column blank until reviewed by a separate human or AI reviewer.
