#!/bin/bash
# privacy_scan.sh：公开仓隐私闸。只用 git、grep、awk，bash 3.2 可跑，不依赖别的东西。
#
# 用法：
#   privacy_scan.sh --range BASE..HEAD   扫这个范围里每个提交的身份、提交信息、新增行、新增文件
#   privacy_scan.sh --tree               扫 HEAD 这棵树里所有受跟踪的文件
#   privacy_scan.sh --text FILE          另扫一个文本（PR 标题或正文等），可重复
# 三种可以合用。至少给一种。
#
# 拦什么：
#   identity  作者、提交者、tagger 的邮箱不是 noreply（白名单：noreply@github.com、*@users.noreply.github.com、noreply@anthropic.com）
#   path      本机绝对路径（白名单：runner 上的 home 目录）
#   email     邮箱样式（白名单：example.* 域名、.invalid、noreply、带 FAKE 字样的假数据）
#   phone     手机号（1[3-9] 开头 11 位、+86 开头）。文档里公认的两个示例号白名单
#   key       私钥头、GitHub 令牌前缀（经典与细粒度）、sk- 开头的密钥、AKIA 开头的云密钥。带 FAKE 字样，或文件名带 .fake 的夹具白名单
#   bigfile   新增或在树里的文件大于 1MB
#   binary    Mach-O、ELF、PE 可执行文件。文件名带 .fake 的白名单
#   filename  .env、*.pem、id_rsa、owner-corpus、wish 这些文件名
#   word      私词表命中。词表只从环境变量 PRIVACY_WORDS_FILE 指的文件读（一行一词，放在仓外或 CI secret），
#             没给就跳过这一类并打一行提示。词表绝不进仓库
#
# 输出里命中的内容只露前两个字符和长度，不整段打印（CI 日志是公开的）。
# 退出码：0 干净；1 有命中；2 用法或环境错误。
set -u
export LC_ALL=C

usage() {
  sed -n '2,24p' "$0" | sed 's/^# \{0,1\}//' >&2
}

RANGE=''
TREE=0
TEXTS=()
while [ $# -gt 0 ]; do
  case "$1" in
    --range) [ $# -ge 2 ] || { usage; exit 2; }; RANGE=$2; shift 2 ;;
    --tree) TREE=1; shift ;;
    --text) [ $# -ge 2 ] || { usage; exit 2; }; TEXTS+=("$2"); shift 2 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "privacy_scan: 不认识的参数: $1" >&2; usage; exit 2 ;;
  esac
done
if [ -z "$RANGE" ] && [ "$TREE" = 0 ] && [ "${#TEXTS[@]}" = 0 ]; then usage; exit 2; fi

top=$(git rev-parse --show-toplevel 2>/dev/null) || { echo "privacy_scan: 不在 git 仓库里" >&2; exit 2; }
cd "$top" || exit 2

tmp=$(mktemp -d 2>/dev/null || mktemp -d -t privscan) || { echo "privacy_scan: 建不了临时目录" >&2; exit 2; }
trap 'rm -rf -- "$tmp"' EXIT
FIND=$tmp/find; LOC=$tmp/loc; TXT=$tmp/txt
: >"$FIND"; : >"$LOC"; : >"$TXT"

RE_PATH='(^|[^A-Za-z0-9_.-])/(Users|Volumes|home)/[^[:space:]")>,;]*'
ALLOW_PATH='^[^/]?/ho''me/runner($|/)'
RE_EMAIL='[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}'
ALLOW_EMAIL='^noreply@|@users\.noreply\.github\.com$|FAKE|@([A-Za-z0-9-]+\.)*example\.[A-Za-z]+$|\.invalid$'
RE_PHONE='(^|[^0-9A-Za-z])1[3-9][0-9]{9}([^0-9A-Za-z]|$)|\+86[ -]?1[3-9][0-9][ -]?[0-9]{4}[ -]?[0-9]{4}|\+86[ -][0-9]'
ALLOW_PHONE='13800138000|13812345678'
RE_KEY='-----BEGIN [A-Z ]*PRIVATE KEY-----|gh''p_[A-Za-z0-9]{20,}|github''_pat_[A-Za-z0-9_]{20,}|(^|[^A-Za-z0-9])sk-[A-Za-z0-9_-]{20,}|AKIA[0-9A-Z]{16}'
ALLOW_KEY='FAKE'

AWK_MASK='function mask(t,  n) { n = length(t); if (n <= 4) return "***"; return substr(t, 1, 2) "***(" n ")" }'

# add TAG 名称 [白名单正则] [nomask]：stdin 每行「位置<TAB>命中」，过白名单后记入 findings
add() {
  ALLOW=${3:-} NOMASK=${4:-} awk -F'\t' -v tag="$1" -v nm="$2" "$AWK_MASK"'
    BEGIN { a = ENVIRON["ALLOW"]; nomask = ENVIRON["NOMASK"] }
    a != "" && $2 ~ a { next }
    { loc = $1; if (nomask != "") sub(/:.*/, "", loc)   # 私词命中：位置只留粗粒度，免得文件名里的词从位置列漏出去
      printf "FAIL  [%s] %s  %s  [%s]\n", tag, nm, loc, (nomask != "" ? "***" : mask($2)) }' >>"$FIND"
}

# 往合并文本流里追加：位置行和文本行一一对应
stream_add() { # $1=位置前缀；stdin=文本行
  awk -v l="$1" -v lf="$LOC" -v tf="$TXT" '{ print l ":" NR >> lf; print $0 >> tf }'
}

scan_stream() { # tag name pattern allow
  [ -s "$TXT" ] || return 0
  grep -a -n -o -E -e "$3" "$TXT" 2>/dev/null |
    awk -F: 'NR==FNR { loc[FNR] = $0; next } { n = $1; t = substr($0, length(n) + 2); print loc[n] "\t" t }' "$LOC" - |
    add "$1" "$2" "${4:-}"
}

scan_tree() { # tag name pattern allow
  git grep -I -n -o -E -e "$3" HEAD -- . 2>/dev/null |
    sed -E 's/^HEAD:(.*):([0-9]+):(.*)$/\1:\2'"$(printf '\t')"'\3/' |
    awk -F'\t' '$1 !~ /\.fake/' |
    add "$1" "$2" "${4:-}"
}

# ---- 私词表 ----
WORDS=''
if [ -n "${PRIVACY_WORDS_FILE:-}" ] && [ -r "$PRIVACY_WORDS_FILE" ]; then
  grep -v -E '^[[:space:]]*(#|$)' "$PRIVACY_WORDS_FILE" >"$tmp/words" 2>/dev/null
  [ -s "$tmp/words" ] && WORDS=$tmp/words
fi
if [ -z "$WORDS" ]; then
  echo "NOTE  没有私词表（PRIVACY_WORDS_FILE 未设或为空），跳过私词检查；词表放仓外，不要进仓库"
fi

# ---- 身份、提交信息、新增行、新增文件 ----
check_blobs() { # $1=rows(oid size path loc)；$2=可选，只对这些路径查可执行文件头
  local rows=$1 cand=${2:-} oid size path loc m kind
  awk -F'\t' '$2 + 0 > 1048576 && $3 !~ /\.fake/ { printf "FAIL  [bigfile] 大于 1MB 的文件  %s  [%s 字节]\n", $4, $2 }' "$rows" >>"$FIND"
  awk -F'\t' '
    function bad(p, b) {
      b = p; sub(/.*\//, "", b)
      if (p ~ /\.fake/) return ""
      if (b ~ /^\.env($|\.)/ && b !~ /^\.env\.(example|sample|template)$/) return ".env"
      if (b ~ /\.pem$/) return ".pem"
      if (b ~ /^id_(rsa|dsa|ecdsa|ed25519)$/) return "id_rsa 类私钥文件"
      if (p ~ /owner-corpus/) return "owner-corpus"
      if (p ~ /(^|\/)wish(\/|$|\.)/) return "wish"
      return ""
    }
    { w = bad($3); if (w != "") printf "FAIL  [filename] 敏感文件名（%s）  %s  [%s]\n", w, $4, $3 }' "$rows" >>"$FIND"
  awk -F'\t' -v lf="$LOC" -v tf="$TXT" '{ print "file:" $3 >> lf; print $3 >> tf }' "$rows"
  if [ -n "$cand" ]; then
    awk -F'\t' 'NR==FNR { c[$0] = 1; next } ($3 in c)' "$cand" "$rows" >"$tmp/rows.m"
  else
    cp "$rows" "$tmp/rows.m"
  fi
  while IFS=$'\t' read -r oid size path loc; do
    case "$path" in *.fake*) continue ;; esac
    [ "$size" -ge 4 ] 2>/dev/null || continue
    m=$(git cat-file blob "$oid" 2>/dev/null | head -c 4 | od -An -tx1 | tr -d ' \n')
    kind=''
    case "$m" in
      7f454c46) kind=ELF ;;
      feedface|feedfacf|cefaedfe|cffaedfe|cafebabe|bebafeca) kind=Mach-O ;;
      4d5a*) kind=PE ;;
    esac
    [ -n "$kind" ] && printf 'FAIL  [binary] 可执行文件（%s）  %s  [%s]\n' "$kind" "$loc" "$path" >>"$FIND"
  done <"$tmp/rows.m"
}

if [ -n "$RANGE" ]; then
  git rev-list "$RANGE" >"$tmp/commits" 2>/dev/null || { echo "privacy_scan: 范围无效: $RANGE" >&2; exit 2; }

  # 作者、提交者
  git log --format='%h%x09%ae%x09%ce' "$RANGE" |
    awk -F'\t' "$AWK_MASK"'
      function ok(e) { return (e == "noreply@github.com" || e == "noreply@anthropic.com" || e ~ /@users\.noreply\.github\.com$/) }
      { if (!ok($2)) printf "FAIL  [identity] 作者邮箱不是 noreply  commit %s  [%s]\n", $1, mask($2)
        if (!ok($3)) printf "FAIL  [identity] 提交者邮箱不是 noreply  commit %s  [%s]\n", $1, mask($3) }' >>"$FIND"
  # tagger：只看指向这个范围里提交的带注解标签
  git for-each-ref --format='%(objecttype)%09%(*objectname)%09%(taggeremail)%09%(refname:short)' refs/tags |
    awk -F'\t' "$AWK_MASK"'
      function ok(e) { return (e == "noreply@github.com" || e == "noreply@anthropic.com" || e ~ /@users\.noreply\.github\.com$/) }
      NR==FNR { c[$1] = 1; next }
      $1 == "tag" && ($2 in c) { e = $3; gsub(/[<>]/, "", e); if (!ok(e)) printf "FAIL  [identity] tagger 邮箱不是 noreply  tag %s  [%s]\n", $4, mask(e) }' "$tmp/commits" - >>"$FIND"

  # 提交信息（含作者名、trailer）
  git log --format='@@@COMMIT@@@ %h%n%an%n%cn%n%B' "$RANGE" |
    awk -v lf="$LOC" -v tf="$TXT" '
      /^@@@COMMIT@@@ / { c = substr($0, 15); next }
      { print "commit " c " 提交信息" >> lf; print $0 >> tf }'

  # 每个提交新增的行
  git -c core.quotepath=false log --no-merges -p -U0 --no-color --no-ext-diff --no-textconv --format='@@@COMMIT@@@ %h' "$RANGE" |
    awk -v lf="$LOC" -v tf="$TXT" '
      /^@@@COMMIT@@@ / { c = substr($0, 15); hdr = 0; next }
      /^diff --git / { hdr = 1; p = ""; next }
      hdr && /^\+\+\+ / { p = substr($0, 7); next }
      hdr && /^--- / { next }
      /^@@ / { hdr = 0; s = $0; sub(/^@@ -[0-9,]+ \+/, "", s); sub(/[ ,].*$/, "", s); ln = s + 0; next }
      !hdr && /^\+/ { if (p !~ /\.fake/) { print c ":" p ":L" ln >> lf; print substr($0, 2) >> tf } ln++ }'

  # 新增或修改的文件：大小、文件头、文件名
  git -c core.quotepath=false log --no-merges --no-renames --raw --no-abbrev --diff-filter=AM --format='@@@COMMIT@@@ %h' "$RANGE" |
    awk -F'\t' '
      /^@@@COMMIT@@@ / { c = substr($0, 15); next }
      /^:/ { split($1, f, " "); if (f[2] == "160000") next; print f[4] "\t" c "\t" $2 }' | sort -u >"$tmp/raw"
  cut -f1 "$tmp/raw" | sort -u | git cat-file --batch-check='%(objectname) %(objectsize)' 2>/dev/null >"$tmp/sizes"
  awk -F'\t' 'NR==FNR { split($0, s, " "); sz[s[1]] = s[2]; next }
    ($1 in sz) && sz[$1] ~ /^[0-9]+$/ { print $1 "\t" sz[$1] "\t" $3 "\tcommit " $2 ":" $3 }' "$tmp/sizes" "$tmp/raw" >"$tmp/rows.range"
  check_blobs "$tmp/rows.range"
fi

# ---- 整棵树 ----
if [ "$TREE" = 1 ]; then
  git rev-parse -q --verify HEAD >/dev/null || { echo "privacy_scan: 没有 HEAD" >&2; exit 2; }
  git -c core.quotepath=false ls-tree -r -l HEAD |
    awk -F'\t' '{ split($1, f, " "); if (f[2] != "blob") next; print f[3] "\t" f[4] "\t" $2 "\ttree:" $2 }' >"$tmp/rows.tree"
  # 只有 git 认为是二进制的文件才需要看文件头
  git -c core.quotepath=false diff --numstat --no-renames "$(git hash-object -t tree /dev/null)" HEAD 2>/dev/null |
    awk -F'\t' '$1 == "-" && $2 == "-" { print $3 }' >"$tmp/cand"
  check_blobs "$tmp/rows.tree" "$tmp/cand"
  scan_tree path 本机路径 "$RE_PATH" "$ALLOW_PATH"
  scan_tree email 邮箱样式 "$RE_EMAIL" "$ALLOW_EMAIL"
  scan_tree phone 手机号 "$RE_PHONE" "$ALLOW_PHONE"
  scan_tree key 钥匙样式 "$RE_KEY" "$ALLOW_KEY"
  if [ -n "$WORDS" ]; then
    git grep -I -n -o -i -F -f "$WORDS" HEAD -- . 2>/dev/null |
      sed -E 's/^HEAD:(.*):([0-9]+):(.*)$/\1:\2'"$(printf '\t')"'\3/' | awk -F'\t' -v OFS='\t' '$1 !~ /\.fake/ { $1 = "tree"; print }' | add word 私词表命中 '' nomask
  fi
fi

# ---- 额外文本（PR 标题与正文） ----
if [ "${#TEXTS[@]}" -gt 0 ]; then
  for f in "${TEXTS[@]}"; do
    [ -r "$f" ] || { echo "privacy_scan: 读不了 --text 文件: $f" >&2; exit 2; }
    stream_add "text:$(basename "$f")" <"$f"
  done
fi

# ---- 合并文本流上的各类检查 ----
scan_stream path 本机路径 "$RE_PATH" "$ALLOW_PATH"
scan_stream email 邮箱样式 "$RE_EMAIL" "$ALLOW_EMAIL"
scan_stream phone 手机号 "$RE_PHONE" "$ALLOW_PHONE"
scan_stream key 钥匙样式 "$RE_KEY" "$ALLOW_KEY"
if [ -n "$WORDS" ] && [ -s "$TXT" ]; then
  grep -a -n -o -i -F -f "$WORDS" "$TXT" 2>/dev/null |
    awk -F: 'NR==FNR { loc[FNR] = $0; next } { print loc[$1] "\t" "x" }' "$LOC" - | add word 私词表命中 '' nomask
fi

sort -u "$FIND" -o "$FIND"
n=$(wc -l <"$FIND" | tr -d ' ')
if [ "$n" -gt 0 ]; then
  head -n 80 "$FIND"
  [ "$n" -gt 80 ] && echo "……另有 $((n - 80)) 条没显示"
  echo "privacy_scan: 红，$n 处命中（命中内容只露前两个字符；改掉再提交，提交信息、作者邮箱也算）"
  exit 1
fi
echo "privacy_scan: 绿，0 处命中"
exit 0
