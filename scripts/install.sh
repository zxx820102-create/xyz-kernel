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
#   XYZ_NO_MODIFY_PATH=1  不改 shell 配置：安装目录不在 PATH 时，默认往 shell 配置末尾追加带标记的两行（先备份），
#                    装完会说明加在哪、怎么撤回；设了它就只打印命令。
#   XYZ_NO_SHORT_NAME=1  不建短名 xyz（默认：xyz 没被占用时建 xyz -> xyz-memory 链接）
# 参数：--force 替换已有的、和要装的不一样的 xyz-memory（管道运行时写 sh -s -- --force）。
#   已有文件和要装的逐字节相同：程序文件不动，退出 0（xyz 没被占用时仍会补建短名链接）。
#   不同（版本不同、认不出是什么程序都算）：不加 --force 就停下，不下载程序、不动原文件；
#   加了 --force：校验通过后先把原文件改名成 xyz-memory.bak-<UTC 时间>，再装新的。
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

# 已有文件：只接受普通文件，记下它的摘要（--force 也记：下载期间它变了就不装）。
target_digest() {
  if [ -L "$TARGET" ] || { [ -e "$TARGET" ] && [ ! -f "$TARGET" ]; }; then
    say "Refusing to replace a link or special file at $TARGET. Choose another XYZ_INSTALL_DIR." >&2
    return 1
  fi
  if [ -f "$TARGET" ]; then
    sha256 "$TARGET" || {
      say "Cannot read $TARGET, so it cannot be compared or backed up. Choose another XYZ_INSTALL_DIR." >&2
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
  # 只给人看：第一行、去掉控制字符、最多 120 字节。
  head -n 1 "$TMP/version" | tr -d '\000-\037\177' | cut -c 1-120
}

# fetch URL FILE：https 地址只走 https；file:// 与本机 http 只在显式给出时才放行。
fetch() {
  case "$1" in https://*) proto='=https' ;; *) proto='=http,file' ;; esac
  # --proto-redir：GitHub 下载会跳转到别的主机，跳转后也只许 https。
  curl -fsSL --proto "$proto" --proto-redir "$proto" --retry 2 -o "$2" "$1"
}

# 短名 xyz：装好后，只在没有任何东西已经叫 xyz 时才建 xyz -> xyz-memory（相对链接，不加 -f）。
# 打印 ours（已是指向 xyz-memory 的链接）、第一个占用者，或什么都不打印。
# 安全只靠两条：ln -s 不加 -f（绝不覆盖已有文件）；PATH 里已有 xyz（含悬空链接）就不建。
# 读 shell 配置只是提示用：alias/函数在交互 shell 里本来就压过 PATH，认漏了也劫持不了它们。
# 这一步（建短名）只用 grep 读 shell 配置文件，不执行、不修改；那里的 alias 用 command -v 看不到。
# 只有后面的 path_steps 在安装目录不在 PATH 时才会往其中一个文件末尾追加两行（先备份，XYZ_NO_MODIFY_PATH=1 可关）。
# Short name xyz, made only when nothing else answers to xyz; this step only greps the rc files (path_steps below may append two PATH lines to one of them).
# 认得出的 alias 写法 / Alias forms caught: alias xyz=…, alias 'xyz=…', alias "xyz=…", alias a=b xyz=…, fish alias xyz '…'，
# 不在行首也算（[ -x … ] && alias xyz=…、then alias xyz=…、A=1; alias xyz=…）；# 开头的注释行不算。
# 名字带引号（alias "xyz"=…、alias 'xyz'='…'）、\alias xyz=…、zsh-abbr 的 abbr xyz=… 也算。
# 宽一点不要紧：认错只会少建一个短名，不碰用户的任何东西。读不了的配置文件也当作已占用。
XYZ_RC_RE='(^|[\\;&|({[:space:]])(alias[[:space:]](.*[[:space:]])?["'"'"']?xyz["'"'"']?=|alias([[:space:]]+-[[:alnum:]-]+)*[[:space:]]+["'"'"']?xyz([[:space:]]|$)|(function[[:space:]]+)?xyz[[:space:]]*\(\)|function[[:space:]]+xyz([[:space:]{(]|$)|abbr([[:space:]]+[^[:space:]]+)*[[:space:]]+["'"'"']?xyz["'"'"']?([=[:space:]]|$)|SETUVAR([[:space:]]+--export)?[[:space:]]+_fish_abbr_xyz:)'
xyz_taken_by() {
  xl="$INSTALL_DIR/xyz"
  if [ -L "$xl" ]; then
    xd=$(readlink "$xl" 2>/dev/null) || xd='?'
    if [ "$xd" = xyz-memory ] || [ "$xd" = "$TARGET" ]; then say ours; else say "$xl (a link to $xd)"; fi
    return 0
  fi
  if [ -e "$xl" ]; then say "$xl (an existing file or folder)"; return 0; fi
  # PATH 里别处指向不存在之处的 xyz 链接（例如外接盘没挂上）也算占用：command -v 看不到它，盘一挂上它就抢先。
  xrest="${PATH:-}:"
  while [ -n "$xrest" ]; do
    xp=${xrest%%:*}; xrest=${xrest#*:}
    if [ -L "${xp:-.}/xyz" ] && [ ! -e "${xp:-.}/xyz" ]; then say "${xp:-.}/xyz (a link that points nowhere right now)"; return 0; fi
  done
  if xf=$(command -v xyz 2>/dev/null); then say "$xf (a command or shell function named xyz)"; return 0; fi
  xz="${ZDOTDIR:-$HOME}"; xc="${XDG_CONFIG_HOME:-$HOME/.config}"
  for xr in "$xz/.zshrc" "$xz/.zprofile" "$xz/.zshenv" "$xz/.zlogin" "$HOME/.bashrc" "$HOME/.bash_profile" "$HOME/.bash_login" \
    "$HOME/.bash_aliases" "$HOME/.profile" "$xc/fish/config.fish" "$xc/fish/fish_variables" "$xc"/fish/conf.d/*.fish; do
    [ -f "$xr" ] || continue
    if [ ! -r "$xr" ]; then say "$xr (could not read it)"; return 0; fi
    # 先滤掉注释行再数；grep -c 数到 0 时退出码是 1，set -e 下用 || 兜住。
    xn=$(grep -Ev '^[[:space:]]*#' "$xr" 2>/dev/null | grep -Ec "$XYZ_RC_RE") || xn=0
    if [ "$xn" != 0 ]; then say "$xr (alias or function)"; return 0; fi
  done
  if [ -e "$xc/fish/functions/xyz.fish" ] || [ -L "$xc/fish/functions/xyz.fish" ]; then say "$xc/fish/functions/xyz.fish"; fi
  return 0
}

# 候选措辞：安装目录不在 PATH 时，替用户写进 shell 配置（先备份、不重复、可关、说清怎么撤回）。
# 用 XYZ_NO_MODIFY_PATH=1 关掉；写不了就退回「只打印命令」。
XYZ_PATH_MARK='# added by xyz-memory install.sh - delete this line and the next one to undo (XYZ_NO_MODIFY_PATH=1 skips it)'

# 要写进哪个文件。zsh 看 ZDOTDIR；bash 在 macOS 上是登录 shell、不读 .bashrc，按 bash 自己的次序用第一个已有的文件，
# 都没有才新建 .bash_profile（已有 .bash_login 时新建 .bash_profile 会把它顶掉）；fish 单独放一个 conf.d 文件，不碰用户的任何文件。
pick_rc() {
  case "${SHELL:-}" in
    */zsh) say "${ZDOTDIR:-$HOME}/.zshrc" ;;
    */bash)
      if [ "$(uname -s)" = Darwin ]; then
        for f in .bash_profile .bash_login .profile; do
          if [ -e "$HOME/$f" ]; then say "$HOME/$f"; return 0; fi
        done
        say "$HOME/.bash_profile"
      else
        say "$HOME/.bashrc"
      fi ;;
    */fish) say "${XDG_CONFIG_HOME:-$HOME/.config}/fish/conf.d/xyz-memory-path.fish" ;;
    # 它们不读 .profile：不改文件（add_path_to_rc 拒绝 .cshrc/.tcshrc），只打印它们认的写法。
    # tcsh 启动时有 ~/.tcshrc 就只读它、不读 ~/.cshrc；macOS 的 /bin/csh 就是 tcsh，同样跟着走。
    */tcsh) if [ -e "$HOME/.tcshrc" ]; then say "$HOME/.tcshrc"; else say "$HOME/.cshrc"; fi ;;
    */csh)
      if [ "$(uname -s)" = Darwin ] && [ -e "$HOME/.tcshrc" ]; then say "$HOME/.tcshrc"; else say "$HOME/.cshrc"; fi ;;
    *) say "$HOME/.profile" ;;
  esac
}

# add_path_to_rc RC：0 = 写了；2 = 里面已经有这一行；1 = 不适合改（读写不了、目录名含引号等），原样不动。
# 成功时 PATH_LINE 是写入的那一行，PATH_BAK 是备份文件（RC 原来不存在则为空）。
add_path_to_rc() {
  rc=$1; PATH_BAK=
  nl='
'
  case "$rc" in */.cshrc | */.tcshrc) return 1 ;; esac
  case "$INSTALL_DIR" in /*) ;; *) return 1 ;; esac
  case "$INSTALL_DIR" in *'"'* | *'\'* | *'`'* | *"'"* | *'$'* | *"$nl"*) return 1 ;; esac
  case "$INSTALL_DIR" in
    "$HOME"/*) pe="\$HOME/${INSTALL_DIR#"$HOME"/}" ;;
    *) pe=$INSTALL_DIR ;;
  esac
  case "$rc" in
    *.fish) PATH_LINE="contains -- \"$pe\" \$PATH; or set -gx PATH \"$pe\" \$PATH" ;;
    *) PATH_LINE="export PATH=\"$pe:\$PATH\"" ;;
  esac
  if [ -L "$rc" ] && [ ! -e "$rc" ]; then return 1; fi
  if [ -e "$rc" ]; then
    { [ -f "$rc" ] && [ -r "$rc" ] && [ -w "$rc" ]; } || return 1
    if grep -Fqx -- "$PATH_LINE" "$rc" 2>/dev/null; then return 2; fi
    PATH_BAK="$rc.xyz-bak-$(date -u +%Y%m%dT%H%M%SZ)"
    if [ -e "$PATH_BAK" ] || [ -L "$PATH_BAK" ]; then PATH_BAK="$PATH_BAK.$$"; fi
    if [ -e "$PATH_BAK" ] || [ -L "$PATH_BAK" ] || ! cp -p "$rc" "$PATH_BAK" 2>/dev/null; then PATH_BAK=; return 1; fi
  else
    mkdir -p "$(dirname "$rc")" 2>/dev/null || return 1
  fi
  {
    # 原文件最后一行没有换行时先补一个，免得标记粘在用户那一行后面。
    if [ -s "$rc" ] && [ -n "$(tail -c 1 "$rc")" ]; then printf '\n'; fi
    printf '%s\n%s\n' "$XYZ_PATH_MARK" "$PATH_LINE"
  } >>"$rc" 2>/dev/null || return 1
  PATH_LAST=$(wc -l <"$rc" | tr -d ' ')
}

# 安装目录不在 PATH 里时的收尾：能写就写，再告诉他写在哪、怎么撤回；任何时候都给「这个窗口里现在就用」的完整路径。
path_steps() {
  rc=$(pick_rc)
  st=1
  if [ "${XYZ_NO_MODIFY_PATH:-}" != 1 ]; then
    st=0; add_path_to_rc "$rc" || st=$?
  fi
  case "$st" in
    0)
      say "已把 PATH 写进 $rc 的第 $((PATH_LAST - 1))–$PATH_LAST 行（最后两行） / Added as lines $((PATH_LAST - 1))–$PATH_LAST (the last two) of $rc:"
      say "  $XYZ_PATH_MARK"
      say "  $PATH_LINE"
      if [ -n "$PATH_BAK" ]; then say "原文件备份在 / Backup of the old file: $PATH_BAK"; fi
      say "撤回 / Undo: 删掉上面那两行（或把备份复制回去）。 / Delete those two lines (or copy the backup back)."
      say "以后不想让安装器改配置文件：装之前设 XYZ_NO_MODIFY_PATH=1。 / To keep the installer away from your shell files, set XYZ_NO_MODIFY_PATH=1."
      say "新开的终端窗口里直接打 / In a new terminal window, just type: $1" ;;
    2)
      say "PATH 已经写在 $rc 里了，新开一个终端窗口就能用。 / PATH is already set up in $rc; open a new terminal window."
      say "新开的终端窗口里直接打 / In a new terminal window, just type: $1" ;;
    *)
      say "$INSTALL_DIR 还不在 PATH 里（没有改你的配置文件）。想加的话（之后新开的终端生效）： / Not on PATH (no shell file was changed). To add it:"
      case "$rc" in
        *.fish) say "  fish_add_path \"$INSTALL_DIR\"" ;;
        */.cshrc | */.tcshrc) say "  （csh / tcsh 写法 / csh and tcsh syntax）"; say "  echo 'set path = (\"$INSTALL_DIR\" \$path)' >> $rc" ;;
        *) say "  echo 'export PATH=\"$INSTALL_DIR:\$PATH\"' >> $rc" ;;
      esac ;;
  esac
  say "这个窗口里现在就用 / Right now in this window:"
  say "  \"$TARGET\" start"
}

# 建短名（XYZ_NO_SHORT_NAME=1 跳过），再打印下一步。
next_steps() {
  run=xyz-memory
  if [ "${XYZ_NO_SHORT_NAME:-}" != 1 ]; then
    taken=$(xyz_taken_by)
    if [ "$taken" = ours ]; then
      say "短名 / Short name: $INSTALL_DIR/xyz 已指向 xyz-memory / already points to xyz-memory."
      run=xyz
    elif [ -n "$taken" ]; then
      say "未建短名 xyz：它已被 $taken 占用，原样没动；请用 xyz-memory。"
      say "Short name xyz not created: xyz is already used by $taken. Nothing there was changed; use xyz-memory."
    elif ln -s xyz-memory "$INSTALL_DIR/xyz" 2>/dev/null; then
      say "短名 / Short name: $INSTALL_DIR/xyz -> xyz-memory（同一个程序，xyz-memory 照样能用 / same program; xyz-memory keeps working）"
      say "  打 xyz 跑的不是它时，删掉这个链接就行 / If typing xyz runs something else, remove this link: rm \"$INSTALL_DIR/xyz\""
      run=xyz
    else
      say "未建短名 xyz（建不了链接）；请用 xyz-memory。 / Short name xyz not created (could not make the link); use xyz-memory."
    fi
  fi
  # 「现在就用」那行一直给 xyz-memory 的完整路径：不依赖 PATH 和短名，也和 README、llms.txt 写的一致。
  next="$run start"
  if [ "$run" = xyz ]; then
    next="xyz start（和 xyz-memory start 一样 / same as xyz-memory start）"
  fi
  case ":${PATH:-}:" in
    *":$INSTALL_DIR:"*)
      say "下一步 / Next: $next" ;;
    *) path_steps "$next" ;;
  esac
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

  # 先记下已有文件；拿到 SHA256SUMS.txt 后再和要装的比。
  before=$(target_digest) || exit 1

  OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
  ARCH="$(uname -m)"
  case "$OS" in
    darwin | linux) ;;
    *) die "暂不支持 ${OS}。Windows 请用 install.ps1（见 docs/INSTALL.md）。 / Unsupported OS: $OS" ;;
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

  fetch "$BASE_URL/SHA256SUMS.txt" "$TMP/SHA256SUMS.txt" ||
    die "下载 SHA256SUMS.txt 失败，已中止。 / Failed to download SHA256SUMS.txt."
  EXPECTED="$(awk -v f="$ASSET" '$2 == f || $2 == "*"f {print $1}' "$TMP/SHA256SUMS.txt")"
  if [ -z "$EXPECTED" ]; then
    say "ERROR: $ASSET not found in SHA256SUMS.txt" >&2
    die "这个版本没有 $OS/$ARCH 的现成程序。可换版本（XYZ_VERSION），或装 Go 后从源码构建：go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@latest"
  fi
  if [ -n "$before" ]; then
    if [ "$before" = "$EXPECTED" ]; then
      say "已是 ${VERSION}：$TARGET 和要装的文件逐字节相同，没有改动它。 / Already installed: $TARGET is identical to $ASSET ($VERSION)."
      next_steps
      exit 0
    fi
    if [ "$FORCE" != 1 ]; then
      current=$(probe_version) || current=
      [ -n "$current" ] || current="认不出版本 / unknown（v1.0.0-alpha.3 及更早的版本还不会报 --version）"
      say "Refusing to replace $TARGET: it differs from $ASSET ($VERSION). Nothing was changed." >&2
      say "  已有 / existing: $current  sha256 $(printf '%.12s' "$before")…" >&2
      say "  将装 / new:      $VERSION  sha256 $(printf '%.12s' "$EXPECTED")…" >&2
      say "已有的 $TARGET 和要装的不一样，没有动它（新的可能比它旧）。" >&2
      say "确定要换：加 --force（管道运行写 sh -s -- --force），原文件会先改名成 xyz-memory.bak-<时间> 留在同一目录。" >&2
      say "两份都留：用 XYZ_INSTALL_DIR 换一个目录。 / Pass --force to replace it (the old file is kept as .bak-<time>), or set XYZ_INSTALL_DIR." >&2
      exit 1
    fi
  fi
  say "下载 / Downloading $ASSET ($VERSION) ..."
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
  BACKUP=
  if [ -n "$before" ]; then
    # 走到这里一定是 --force：原文件改名留作备份，不覆盖已有的备份。
    BACKUP="$TARGET.bak-$(date -u +%Y%m%dT%H%M%SZ)"
    if [ -e "$BACKUP" ] || [ -L "$BACKUP" ]; then BACKUP="$BACKUP.$$"; fi
    if [ -e "$BACKUP" ] || [ -L "$BACKUP" ]; then
      die "备份文件名 $BACKUP 已被占用，没有动原文件。 / Backup name taken; nothing was changed."
    fi
    mv "$TARGET" "$BACKUP" || die "无法备份 ${TARGET}，没有动它。 / Could not back up $TARGET; nothing was changed."
  fi
  if ! mv "$TARGET.tmp.$$" "$TARGET"; then
    if [ -n "$BACKUP" ]; then mv "$BACKUP" "$TARGET" || say "原文件在 $BACKUP / The old file is at $BACKUP" >&2; fi
    die "无法装到 ${TARGET}。 / Could not install to $TARGET."
  fi
  say "已校验并安装 / Verified & installed: $TARGET"
  if [ -n "$BACKUP" ]; then
    say "原文件已备份 / Previous file kept at: $BACKUP"
    say "  想换回去 / To restore: mv \"$BACKUP\" \"$TARGET\""
  fi

  next_steps
}

main "$@"
