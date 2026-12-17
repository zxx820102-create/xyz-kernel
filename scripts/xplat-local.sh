#!/bin/sh
# 本机跨平台实跑闸：CI 计费停了也能在这台 Mac 上把 Linux 和 Windows 真跑一遍。不引入仓库依赖，不花钱。
#   scripts/xplat-local.sh [linux|windows|all]      默认 all
# Linux：  交叉编译每个带测试的包为 linux 测试二进制，放进 OrbStack 的 alpine 容器里真跑（不用拉 golang 镜像）。
#          想要容器里完整的 go test（可加 -race），设 XPLAT_LINUX_IMAGE=golang:<go.mod 版本>、XPLAT_RACE=1。
# Windows：交叉编译成 windows 测试二进制，经 Parallels 虚拟机的共享文件夹 \\Mac\Home 真跑（默认虚拟机名 Windows 11）。
#          虚拟机原来是挂起的，脚本跑完会照原样挂起回去（XPLAT_VM_KEEP=1 则不动它）。
# 日志与结果都落 $XPLAT_OUT（默认 ~/xyz-scratch/xplat-<时间>），不进仓库；只写不删，不用 rm。
# 退出码：全部通过 0，任何一包失败或环境缺失 1。
set -u
MODE=${1:-all}
REPO=$(cd "$(dirname "$0")/.." && pwd)
STAMP=$(date +%m%d-%H%M%S)
OUT=${XPLAT_OUT:-$HOME/xyz-scratch/xplat-$STAMP}
VM=${XPLAT_VM:-Windows 11}
mkdir -p "$OUT/bin" "$OUT/src" || exit 1
SUMMARY=$OUT/summary.txt
: >"$SUMMARY"
FAIL=0

say() { printf '%s\n' "$*" | tee -a "$SUMMARY"; }

# 源码快照：测试要读 testdata 等相对路径，所以把已提交的树导出一份，在里面编译、在里面跑（不动仓库工作树）。
git -C "$REPO" archive HEAD | tar -x -C "$OUT/src" || { say "ERR 导出源码快照失败"; exit 1; }
if [ -n "${XPLAT_SRC_OVERRIDE:-}" ]; then
  # 故意弄坏的演练：用另一棵树覆盖（先 cp -R 一份仓库到别处改，再设这个变量指向改过的目录）
  cp -R "$XPLAT_SRC_OVERRIDE"/. "$OUT/src"/
fi
# 有的测试要在 Git 工作树里运行（打包整个内核），所以把快照也初始化成一个单提交的 git 仓。
( cd "$OUT/src" && git init -q && git add -A && git -c user.name=xplat -c user.email=xplat@localhost commit -q -m snapshot ) >/dev/null 2>&1
PKGS=$(cd "$OUT/src" && go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... | sed '/^$/d')
MOD=$(cd "$OUT/src" && go list -m)
say "xplat-local: 仓 ${REPO}  头 $(git -C "$REPO" rev-parse --short HEAD)  日志目录 ${OUT}"
say "包：$(printf '%s' "$PKGS" | tr '\n' ' ')"

pkgdir() { printf '%s' "$1" | sed "s#^$MOD/*##"; }
pkgname() { d=$(pkgdir "$1"); [ -z "$d" ] && d=root; printf '%s' "$d" | tr '/' '_'; }

run_linux() {
  command -v docker >/dev/null 2>&1 || { say "linux: 缺 docker（OrbStack 没装或没开）"; FAIL=1; return; }
  docker info >/dev/null 2>&1 || { say "linux: docker 没在运行"; FAIL=1; return; }
  if [ -n "${XPLAT_LINUX_IMAGE:-}" ]; then
    RACE=""
    [ "${XPLAT_RACE:-0}" = 1 ] && RACE="-race"
    docker run --rm -v "$OUT/src":/src -w /src "$XPLAT_LINUX_IMAGE" go test $RACE -count=1 ./... >"$OUT/linux.log" 2>&1
    rc=$?
    say "linux(image=${XPLAT_LINUX_IMAGE} race=${XPLAT_RACE:-0}) go test ./... rc=${rc}  日志 ${OUT}/linux.log"
    [ $rc -eq 0 ] || FAIL=1
    return
  fi
  case $(docker info --format '{{.Architecture}}' 2>/dev/null) in
    aarch64|arm64) GA=arm64 ;;
    x86_64|amd64) GA=amd64 ;;
    *) say "linux: 认不出容器架构"; FAIL=1; return ;;
  esac
  : >"$OUT/linux.log"
  for p in $PKGS; do
    n=$(pkgname "$p"); d=$(pkgdir "$p")
    ( cd "$OUT/src" && CGO_ENABLED=0 GOOS=linux GOARCH=$GA go test -c -o "$OUT/bin/$n.linux.test" "$p" ) >>"$OUT/linux.log" 2>&1 || { say "linux ${p}: 编译失败（见 linux.log）"; FAIL=1; continue; }
    # alpine 里补上 git 和 coreutils（一些测试要 git、/usr/bin/true）；没网装不上就照跑，缺的工具会在末尾列出
    docker run --rm -v "$OUT":/x -w "/x/src/$d" alpine:latest sh -c 'apk add -q --no-cache git coreutils >/dev/null 2>&1; [ -e /usr/bin/true ] || ln -s /bin/true /usr/bin/true; git config --global --add safe.directory "*" 2>/dev/null; exec "$0" -test.count=1 -test.timeout=600s' "/x/bin/$n.linux.test" >"$OUT/linux-$n.log" 2>&1
    rc=$?
    say "linux ${p} rc=${rc}  日志 ${OUT}/linux-${n}.log"
    [ $rc -eq 0 ] || FAIL=1
  done
}

run_windows() {
  command -v prlctl >/dev/null 2>&1 || { say "windows: 缺 prlctl（Parallels 没装）"; FAIL=1; return; }
  state=$(prlctl list -a 2>/dev/null | awk -v vm="$VM" '$0 ~ vm {print $2}' | head -1)
  [ -n "$state" ] || { say "windows: 找不到虚拟机 ${VM}"; FAIL=1; return; }
  was=$state
  if [ "$state" != running ]; then
    prlctl resume "$VM" >>"$OUT/windows.log" 2>&1 || prlctl start "$VM" >>"$OUT/windows.log" 2>&1
    i=0
    while [ $i -lt 30 ]; do
      prlctl exec "$VM" cmd /c ver >/dev/null 2>&1 && break
      sleep 3; i=$((i+1))
    done
  fi
  arch=$(prlctl exec "$VM" cmd /c "echo %PROCESSOR_ARCHITECTURE%" 2>/dev/null | tr -d '\r\n ')
  WA=""
  case $arch in
    ARM64) WA=arm64 ;;
    AMD64) WA=amd64 ;;
    *) say "windows: 虚拟机没响应或认不出架构（得到 ${arch}）"; FAIL=1 ;;
  esac
  rel=""
  if [ -n "$WA" ]; then
    case $OUT in
      "$HOME"/*) rel=${OUT#"$HOME"/} ;;
      *) say "windows: XPLAT_OUT 必须在 HOME 下（共享文件夹 Mac/Home）"; FAIL=1 ;;
    esac
  fi
  if [ -n "$WA" ] && [ -n "$rel" ]; then
    wrel=$(printf '%s' "$rel" | tr '/' '\\')
    : >"$OUT/windows.log"
    for p in $PKGS; do
      n=$(pkgname "$p"); d=$(pkgdir "$p"); wd=$(printf '%s' "$d" | tr '/' '\\')
      ( cd "$OUT/src" && CGO_ENABLED=0 GOOS=windows GOARCH=$WA go test -c -o "$OUT/bin/$n.windows.test.exe" "$p" ) >>"$OUT/windows.log" 2>&1 || { say "windows ${p}: 编译失败（见 windows.log）"; FAIL=1; continue; }
      prlctl exec "$VM" cmd /c "pushd \\\\Mac\\Home\\$wrel\\src\\$wd && \\\\Mac\\Home\\$wrel\\bin\\$n.windows.test.exe -test.count=1 -test.timeout=600s" >"$OUT/windows-$n.log" 2>&1
      rc=$?
      say "windows(${WA}) ${p} rc=${rc}  日志 ${OUT}/windows-${n}.log"
      [ $rc -eq 0 ] || FAIL=1
    done
  fi
  if [ "$was" != running ] && [ "${XPLAT_VM_KEEP:-0}" != 1 ]; then
    prlctl suspend "$VM" >>"$OUT/windows.log" 2>&1 && say "windows: 虚拟机已照原样挂起回去"
  fi
}

case $MODE in
  linux) run_linux ;;
  windows) run_windows ;;
  all) run_linux; run_windows ;;
  *) echo "用法：$0 [linux|windows|all]" >&2; exit 2 ;;
esac
GAPS=$(cat "$OUT"/linux-*.log "$OUT"/windows-*.log 2>/dev/null | grep -o 'exec: "[^"]*": executable file not found' | sort -u | tr '\n' ';')
[ -z "$GAPS" ] || say "环境缺工具（这些失败不是代码问题，但等于没验）：${GAPS}"
if [ $FAIL -eq 0 ]; then say "xplat-local: 全部通过"; else say "xplat-local: 有失败或缺环境（见上）"; fi
exit $FAIL
