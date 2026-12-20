#!/bin/sh
# xyz-memory 一行安装（macOS / Linux），只依赖 sh、curl 和系统自带的 SHA-256 工具。
# Zero-dependency verified installer for xyz-memory (macOS & Linux).
#
#   curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | sh
#
# 做什么：识别系统与芯片 → 从 GitHub Release 下载对应 xyz-memory 和 SHA256SUMS.txt
# → 校验 SHA-256，对不上立即中止 → 装到 ~/.local/bin（不需要 sudo）。
# 环境变量 / Environment:
#   XYZ_VERSION      指定版本，如 v1.0.0-alpha.3；不设则用 GitHub 上最新的 release（含预发布）
#   XYZ_INSTALL_DIR  安装目录，默认 $HOME/.local/bin
#   XYZ_REPO         默认 zxx820102-create/xyz-kernel
#   XYZ_BASE_URL     镜像根目录，结构同 GitHub 的 releases/download：<根>/<版本>/文件；
#                    只收 https、file 或本机 http。镜像里的 SHA256SUMS.txt 只和镜像一样可信。
#   XYZ_API_URL      查“最新版本”的地址，默认 GitHub API（测试用）
# 参数：--force 替换一个不是本项目的同名普通文件（管道运行时写 sh -s -- --force）。
#
# 整个脚本包在 main 里、最后一行才调用：管道下载中途断了，不会执行半截脚本。
set -eu

say() { printf '%s\n' "$*"; }
die() { printf '%s\n' "$*" >&2; exit 1; }

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum < "$1"
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 < "$1"
  else
    die "找不到 sha256sum 或 shasum，无法校验。 / Need sha256sum or shasum to verify."
  fi | awk '{print $1}'
}

# 已有文件：只接受普通文件；--force 之外先记下它的摘要。
target_digest() {
  if [ -L "$TARGET" ] || { [ -e "$TARGET" ] && [ ! -f "$TARGET" ]; }; then
    say "Refusing to replace a link or special file at $TARGET. Choose another XYZ_INSTALL_DIR." >&2
    return 1
  fi
  if [ -f "$TARGET" ] && [ "$FORCE" != 1 ]; then
    sha256 "$TARGET" || {
      say "Cannot read $TARGET. Choose another XYZ_INSTALL_DIR or pass --force to replace it." >&2
      return 1
    }
  fi
}

# 约 5 秒内要答出 --version，不依赖 timeout(1)；输出写文件，免得子进程占住管道。
probe_version() {
  "$TARGET" --version </dev/null >"$TMP/version" 2>/dev/null &
  probe_pid=$!
  ticks=50
  while kill -0 "$probe_pid" 2>/dev/null; do
    if [ "$ticks" -eq 0 ]; then
      kill -KILL "$probe_pid" 2>/dev/null || :
      wait "$probe_pid" 2>/dev/null || :
      return 1
    fi
    sleep 0.1 2>/dev/null || sleep 1
    ticks=$((ticks - 1))
  done
  wait "$probe_pid" 2>/dev/null || return 1
  cat "$TMP/version"
}

# fetch URL FILE：https 地址只走 https；file:// 与本机 http 只在显式给出时才放行。
fetch() {
  case "$1" in https://*) proto='=https' ;; *) proto='=http,file' ;; esac
  # --proto-redir：GitHub 下载会跳转到别的主机，跳转后也只许 https。
  curl -fsSL --proto "$proto" --proto-redir "$proto" --retry 2 -o "$2" "$1"
}

main() {
  FORCE=0
  if [ $# -gt 1 ] || { [ $# -eq 1 ] && [ "$1" != --force ]; }; then
    die "Usage: sh install.sh [--force]"
  fi
  if [ $# -eq 1 ]; then FORCE=1; fi
  command -v curl >/dev/null 2>&1 || die "需要 curl。 / curl is required."

  REPO="${XYZ_REPO:-zxx820102-create/xyz-kernel}"
  INSTALL_DIR="${XYZ_INSTALL_DIR:-$HOME/.local/bin}"
  TARGET="$INSTALL_DIR/xyz-memory"
  for u in "${XYZ_BASE_URL:-https://}" "${XYZ_API_URL:-https://}"; do
    case "$u" in
      https://* | file://* | http://127.0.0.1[:/]* | http://localhost[:/]*) ;;
      *) die "XYZ_BASE_URL / XYZ_API_URL 只收 https://、file:// 或本机 http：$u" ;;
    esac
  done

  TMP="$(mktemp -d 2>/dev/null || mktemp -d -t xyz-install)"
  trap 'rm -rf "$TMP"' EXIT
  trap 'exit 130' INT TERM

  # 先查再下载。只有文件名或用法提示，说明不了它是什么程序。
  before=$(target_digest) || exit 1
  if [ -n "$before" ]; then
    if ! current=$(probe_version) ||
      [ "$(printf '%s\n' "$current" | wc -l | tr -d ' ')" != 1 ] ||
      ! printf '%s\n' "$current" | grep -Eq '^xyz-memory [^[:space:]]+ \(github\.com/zxx820102-create/xyz-kernel\)$'; then
      say "Refusing to overwrite $TARGET: --version did not identify an xyz-kernel build." >&2
      say "Set XYZ_INSTALL_DIR to a different directory or run the installer with --force to replace it." >&2
      say "已有的 $TARGET 认不出是本项目的程序（v1.0.0-alpha.3 及更早的版本还不会报 --version），没有动它。换目录用 XYZ_INSTALL_DIR，确定要替换用 --force。" >&2
      exit 1
    fi
  fi

  OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
  ARCH="$(uname -m)"
  case "$OS" in
    darwin | linux) ;;
    *) die "暂不支持 $OS。Windows 请用 install.ps1（见 docs/INSTALL.md）。 / Unsupported OS: $OS" ;;
  esac
  case "$ARCH" in
    x86_64 | amd64) ARCH=amd64 ;;
    arm64 | aarch64) ARCH=arm64 ;;
    *) die "暂不支持的芯片：$ARCH / Unsupported architecture: $ARCH" ;;
  esac
  # Apple 芯片上的 Rosetta 终端会报 x86_64，改装原生 arm64。
  if [ "$OS" = darwin ] && [ "$ARCH" = amd64 ] &&
    [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || echo 0)" = 1 ]; then
    ARCH=arm64
  fi
  ASSET="xyz-memory-$OS-$ARCH"

  VERSION="${XYZ_VERSION:-}"
  if [ -z "$VERSION" ]; then
    # /releases/latest 不含预发布；目前所有 release 都是预发布，所以取列表第一条。
    api="${XYZ_API_URL:-https://api.github.com/repos/$REPO/releases?per_page=1}"
    fetch "$api" "$TMP/releases.json" ||
      die "查不到最新版本（GitHub API 不通或限流）。可指定版本重试：XYZ_VERSION=v1.0.0-alpha.3 / Could not look up the latest release; set XYZ_VERSION."
    # 不管 JSON 排没排版，都按逗号和花括号断行后找 "tag_name"。
    # shellcheck disable=SC2020
    VERSION=$(tr ',{' '\n\n' < "$TMP/releases.json" |
      sed -n 's/^[[:space:]]*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)
    [ -n "$VERSION" ] || die "GitHub 上还没有 release。 / No release found for $REPO."
  fi
  case "$VERSION" in
    *[!0-9A-Za-z.+-]* | [!v]* | v | v[!0-9]*) die "版本号应形如 v1.0.0-alpha.3，收到：$VERSION / Bad version: $VERSION" ;;
  esac
  BASE_URL="${XYZ_BASE_URL:-https://github.com/$REPO/releases/download}"
  BASE_URL="${BASE_URL%/}/$VERSION"

  say "下载 / Downloading $ASSET ($VERSION) ..."
  fetch "$BASE_URL/SHA256SUMS.txt" "$TMP/SHA256SUMS.txt" ||
    die "下载 SHA256SUMS.txt 失败，已中止。 / Failed to download SHA256SUMS.txt."
  EXPECTED="$(awk -v f="$ASSET" '$2 == f || $2 == "*"f {print $1}' "$TMP/SHA256SUMS.txt")"
  if [ -z "$EXPECTED" ]; then
    say "ERROR: $ASSET not found in SHA256SUMS.txt" >&2
    die "这个版本没有 $OS/$ARCH 的现成程序。可换版本（XYZ_VERSION），或装 Go 后从源码构建：go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@latest"
  fi
  fetch "$BASE_URL/$ASSET" "$TMP/$ASSET" || die "下载 $ASSET 失败，已中止。 / Failed to download $ASSET."

  ACTUAL="$(sha256 "$TMP/$ASSET")"
  if [ "$ACTUAL" != "$EXPECTED" ]; then
    say "ERROR: SHA-256 mismatch! expected=$EXPECTED actual=$ACTUAL" >&2
    die "校验失败：下载的文件和 SHA256SUMS.txt 对不上，已中止，什么都没装。请稍后重试；一直失败请到 GitHub 提 issue。"
  fi

  mkdir -p "$INSTALL_DIR"
  # 下载期间目标文件变了，就不沿用之前的检查结果。
  after=$(target_digest) || exit 1
  if [ "$before" != "$after" ]; then
    die "Refusing to overwrite $TARGET: it changed during download. Check it and retry. / 下载期间它变了，请核对后重试。"
  fi
  # 先写同目录临时文件再改名，避免留下半个程序。
  cp "$TMP/$ASSET" "$TARGET.tmp.$$"
  chmod 0755 "$TARGET.tmp.$$"
  mv -f "$TARGET.tmp.$$" "$TARGET"
  say "已校验并安装 / Verified & installed: $TARGET"

  case ":${PATH:-}:" in
    *":$INSTALL_DIR:"*)
      say "下一步 / Next: xyz-memory start" ;;
    *)
      case "${SHELL:-}" in
        */zsh) rc="$HOME/.zshrc" ;;
        */bash) rc="$HOME/.bashrc" ;;
        *) rc="$HOME/.profile" ;;
      esac
      say "$INSTALL_DIR 还不在 PATH 里。加进去（之后新开的终端生效）： / Add it to PATH:"
      say "  echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> $rc"
      say "下一步 / Next: xyz-memory start"
      say "（现在就用 / Or right now: \"$TARGET\" start）" ;;
  esac
}

main "$@"
