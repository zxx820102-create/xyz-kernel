#!/bin/bash
# 旧库夹具生成器：用某一版 xyz-memory 生成一份小样例库，交给 vault_compat_test.go 永远读一遍。
# 用法：bash gen.sh REF NAME SCRATCH
#   REF     git 标签或提交（如 v1.0.0-alpha.2、origin/main）
#   NAME    夹具目录名（本目录下新建，已存在就停）
#   SCRATCH 一个空的临时目录（放源码、二进制和临时 HOME；脚本不删任何东西）
# 只用虚构内容（input-1.json、input-2.json）和测试专用钥匙；绝不要对真实库运行。
set -euo pipefail
[ $# -eq 3 ] || { echo "usage: bash gen.sh REF NAME SCRATCH" >&2; exit 2; }
ref=$1 name=$2 scratch=$3
here=$(cd "$(dirname "$0")" && pwd)
repo=$(git -C "$here" rev-parse --show-toplevel)
out="$here/$name"
[ ! -e "$out" ] || { echo "$out already exists" >&2; exit 1; }
[ -d "$scratch" ] && [ -z "$(ls -A "$scratch")" ] || { echo "SCRATCH must be an empty directory" >&2; exit 1; }
forget_id=fc859594dc6c2386dbee432f1a11011d4d86d2e1bc32b48c289be98dd624e977
note='虚构笔记：用 remember 记下的一句话，测试专用。'

mkdir -p "$scratch/src" "$scratch/home" "$scratch/stage"
git -C "$repo" archive "$ref" | tar -x -C "$scratch/src"
(cd "$scratch/src" && go build -trimpath -o "$scratch/xyz-memory" ./cmd/xyz-memory)
bin() { HOME="$scratch/home" XDG_CONFIG_HOME="$scratch/home" "$scratch/xyz-memory" "$@"; }

key="$scratch/test.key"
printf '%s' 'XYZ-TEST-ONLY-KEY-NOT-FOR-REAL!!' >"$key"
chmod 600 "$key"
mkdir -p "$out"
vault="$out/vault"

if bin help forget >/dev/null 2>&1; then
  # 有 forget 的版本：照用户的路走 import-dir → remember → forget --yes。
  bin import-dir --key "$key" --dir "$vault" <"$here/input-1.json"
  bin import-dir --key "$key" --dir "$vault" <"$here/input-2.json"
  id=$(bin remember --key "$key" --dir "$vault" "$note" | sed -n 's/^id=//p')
  printf '{"notes":[{"id":"%s","text":"%s"}]}\n' "$id" "$note" >"$out/notes.json"
  bin forget "$forget_id" --yes --key "$key" --dir "$vault"
else
  # 没有 forget 的旧版：只有 drop（复制除这条外的全部记录到新卷）。
  # 先导进暂存夹，再把 drop 后的卷放进库，原卷留在 SCRATCH 不进夹具。
  bin import-dir --key "$key" --dir "$scratch/stage" <"$here/input-1.json"
  vol=$(cd "$scratch/stage" && ls vol-*.xyze)
  mkdir -m 700 "$vault"
  bin drop --key "$key" --in "$scratch/stage/$vol" --id "$forget_id" --out "$vault/$vol"
  bin import-dir --key "$key" --dir "$vault" <"$here/input-2.json"
fi
cp "$key" "$out/TEST-ONLY-NOT-A-REAL-KEY.bin"
printf 'ref=%s\ncommit=%s\n%s\n' "$ref" "$(git -C "$repo" rev-parse "$ref^{commit}")" "$(go version)" >"$out/BUILD.txt"
ls -la "$vault"
