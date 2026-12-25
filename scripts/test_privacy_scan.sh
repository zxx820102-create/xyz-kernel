#!/bin/bash
# test_privacy_scan.sh：给 privacy_scan.sh 的会红的测试。
# 每一类各造一条坏提交（或坏文件、坏文本），扫描器必须红；干净的必须绿，白名单必须绿。
# 本文件里所有「坏样本」都是运行时拼出来的，免得这个测试文件自己被扫描器拦下。
set -u
here=$(cd "$(dirname "$0")" && pwd)
SCAN=$here/privacy_scan.sh
tmp=$(mktemp -d 2>/dev/null || mktemp -d -t pscan-test) || exit 2
trap 'rm -rf -- "$tmp"' EXIT

export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
GOOD='111+tester@users.noreply.github.com'
export GIT_AUTHOR_NAME=Tester GIT_AUTHOR_EMAIL=$GOOD GIT_COMMITTER_NAME=Tester GIT_COMMITTER_EMAIL=$GOOD
unset PRIVACY_WORDS_FILE
AT='@'; U='Users'; V='Volumes'; H='home'
pass=0; fail=0

ok()  { pass=$((pass + 1)); echo "ok    $1"; }
bad() { fail=$((fail + 1)); echo "FAIL  $1"; }

newrepo() {
  repo=$(mktemp -d "$tmp/r.XXXXXX")
  cd "$repo" || exit 2
  git init -q .
  echo clean >README
  git add -A
  git commit -q -m base
  BASE=$(git rev-parse HEAD)
}
commit_all() { git add -A -f; git commit -q -m "${1:-change}"; }
run_scan() { out=$(bash "$SCAN" "$@" 2>&1); rc=$?; }
expect_red() { # 名称 类别标记 扫描参数…
  local name=$1 tag=$2; shift 2
  run_scan "$@"
  if [ "$rc" -eq 1 ] && printf '%s' "$out" | grep -q -e "\[$tag\]"; then ok "红  $name"
  else bad "红  ${name}（退出码 ${rc}，应为 1 且含 [$tag]）"; printf '%s\n' "$out" | sed 's/^/        /'; fi
}
expect_green() { # 名称 扫描参数…
  local name=$1; shift
  run_scan "$@"
  if [ "$rc" -eq 0 ]; then ok "绿  $name"
  else bad "绿  ${name}（退出码 ${rc}，应为 0）"; printf '%s\n' "$out" | sed 's/^/        /'; fi
}
range() { echo "--range $BASE..HEAD"; }
# 把 ASCII 数字换成全角数字（０-９，UTF-8 是 EF BC 90..99）。运行时拼出来，本文件里不留全角字面量。
fw() { local s=$1 i c out=''; for ((i = 0; i < ${#s}; i++)); do c=${s:i:1}; case "$c" in [0-9]) out+=$(printf "\\357\\274\\$(printf %o $((144 + c)))") ;; *) out+=$c ;; esac; done; printf '%s' "$out"; }
FWAT=$(printf '\357\274\240')   # 全角 ＠

# ---- 干净提交必须绿 ----
newrepo; echo 'hello world' >a.txt; commit_all
expect_green '干净提交' --range "$BASE..HEAD"
expect_green '干净树' --tree

# ---- 身份 ----
newrepo; echo a >a; git add -A; GIT_AUTHOR_EMAIL="someone${AT}corp.test" git commit -q -m x
expect_red '作者邮箱不是 noreply' identity --range "$BASE..HEAD"
newrepo; echo a >a; git add -A; GIT_COMMITTER_EMAIL="someone${AT}corp.test" git commit -q -m x
expect_red '提交者邮箱不是 noreply' identity --range "$BASE..HEAD"
newrepo; echo a >a; commit_all; GIT_COMMITTER_EMAIL="someone${AT}corp.test" git tag -a v0 -m t
expect_red 'tagger 邮箱不是 noreply' identity --range "$BASE..HEAD"
newrepo; echo a >a; git add -A
GIT_AUTHOR_EMAIL='12+x@users.noreply.github.com' GIT_COMMITTER_EMAIL="noreply${AT}github.com" git commit -q -m 'x

Co-Authored-By: Claude <noreply'"${AT}"'anthropic.com>'
expect_green 'noreply 作者、web-flow 提交者、anthropic 署名' --range "$BASE..HEAD"

# ---- 路径 ----
for d in "$U" "$V" "$H"; do
  newrepo; echo "see /$d/someone/work" >doc.txt; commit_all
  expect_red "路径 /$d/" path --range "$BASE..HEAD"
done
# 不分大小写：macOS 的盘不分大小写，小写、大写写法都是真路径（12-22 PR #79 复核）
for d in users USERS volumes VOLUMES Home; do
  newrepo; echo "see /$d/someone/work" >doc.txt; commit_all
  expect_red "路径大小写变体 /$d/（range）" path --range "$BASE..HEAD"
  expect_red "路径大小写变体 /$d/（整棵树）" path --tree
done
newrepo; echo x >doc.txt; commit_all "see /$(printf %s "$U" | tr A-Z a-z)/someone/work"
expect_red '提交信息里的小写路径' path --range "$BASE..HEAD"
newrepo; printf 'see /%s/someone/x\n' users >"$tmp/body-lc.txt"
expect_red 'PR 正文里的小写路径' path --text "$tmp/body-lc.txt"
newrepo; echo "GET https://api.example.org/users/12 and /v1/users/12 and curl api.test/${U}/9" >doc.txt; commit_all
expect_green '路径：URL 里的 users 不误拦' --range "$BASE..HEAD"
newrepo; echo "see /$H/runner/work/x and https://example.org/$H/page" >doc.txt; commit_all
expect_green '路径白名单（runner 的 home）' --range "$BASE..HEAD"
newrepo; echo "x" >doc.txt; commit_all "see /$U/someone/work"
expect_red '提交信息里的路径' path --range "$BASE..HEAD"
newrepo; echo "/$U/someone/work" >doc.txt; commit_all
expect_red '路径（整棵树）' path --tree

# ---- 邮箱 ----
newrepo; echo "mail someone${AT}corp.test" >doc.txt; commit_all
expect_red '邮箱样式（新增行）' email --range "$BASE..HEAD"
newrepo; echo x >doc.txt; commit_all "contact someone${AT}corp.test"
expect_red '邮箱样式（提交信息）' email --range "$BASE..HEAD"
newrepo; echo x >doc.txt; commit_all 'x

Co-authored-by: Someone <someone'"${AT}"'corp.test>'
expect_red '邮箱样式（trailer）' email --range "$BASE..HEAD"
newrepo; echo "mail someone${AT}corp.test" >doc.txt; commit_all
expect_red '邮箱样式（整棵树）' email --tree
newrepo; { echo "a${AT}example.com"; echo "b${AT}x.example.org"; echo "c${AT}mail.invalid"; echo "noreply${AT}github.com"; echo "1+x${AT}users.noreply.github.com"; echo "FAKE-TOKEN${AT}github.com"; } >doc.txt; commit_all
expect_green '邮箱白名单' --range "$BASE..HEAD"

# ---- 邮箱（@ 两侧空白、全角＠） ----
for sep in " $AT " " $AT" "$AT " "  $AT  " "$FWAT" " $FWAT "; do
  sample=someone${sep}corp.test
  newrepo; echo "mail ${sample}" >doc.txt; commit_all
  expect_red "邮箱变体「${sample}」（新增行）" email --range "$BASE..HEAD"
  expect_red "邮箱变体「${sample}」（整棵树）" email --tree
done
newrepo; echo x >doc.txt; commit_all "contact someone ${AT} corp.test"
expect_red '邮箱变体（提交信息）' email --range "$BASE..HEAD"
newrepo; printf 'cc someone %s corp.test\n' "$AT" >"$tmp/body-em.txt"
expect_red 'PR 正文里的空白邮箱' email --text "$tmp/body-em.txt"
newrepo; echo "a $AT example.com and b${FWAT}x.example.org and noreply $AT github.com and FAKE-T $AT github.com" >doc.txt; commit_all
expect_green '邮箱变体也走白名单' --range "$BASE..HEAD"
newrepo; echo "see $AT mention, scope ${AT}latest and a $AT b" >doc.txt; commit_all
expect_green '邮箱：没有域名样式的 @ 不误拦' --range "$BASE..HEAD"

# ---- 手机号 ----
newrepo; ph="137""43211111"; echo "call ${ph} now" >doc.txt; commit_all
expect_red '手机号（11 位）' phone --range "$BASE..HEAD"
newrepo; echo "call +""86 137"" 4321 1111" >doc.txt; commit_all
expect_red '手机号（+86）' phone --range "$BASE..HEAD"
newrepo; echo "docs 138""00138000 and 138""12345678 and +864 and 1700000000000 ts" >doc.txt; commit_all
expect_green '手机号白名单与长数字' --range "$BASE..HEAD"
# 全角数字、常见分隔（空格、-、.）先规范化再匹配
newrepo; echo "call $(fw "137""43211111") now" >doc.txt; commit_all
expect_red '手机号（全角数字，range）' phone --range "$BASE..HEAD"
expect_red '手机号（全角数字，整棵树）' phone --tree
newrepo; echo "call $(fw 137)43211111 now" >doc.txt; commit_all
expect_red '手机号（全角半角混写）' phone --range "$BASE..HEAD"
mkph() { printf '%s%s%s%s%s' 137 "$1" 4321 "$1" 1111; }   # 手机号样本运行时拼：分隔符由参数给
for sample in "$(mkph ' ')" "$(mkph -)" "$(mkph .)" "$(printf '137%s43211111' ' ')" "+86 $(mkph -)" "$(fw "$(mkph ' ')")"; do
  newrepo; echo "tel: ${sample}" >doc.txt; commit_all
  expect_red "手机号分段「${sample}」（range）" phone --range "$BASE..HEAD"
  expect_red "手机号分段「${sample}」（整棵树）" phone --tree
done
newrepo; echo x >doc.txt; commit_all "tel $(mkph ' ')"
expect_red '手机号分段（提交信息）' phone --range "$BASE..HEAD"
newrepo; printf 'tel %s\n' "$(mkph -)" >"$tmp/body-ph.txt"
expect_red 'PR 正文里的分段手机号' phone --text "$tmp/body-ph.txt"
newrepo; echo "ip 192.168.10.100 and 172.16.100.100, v1.2.3.4, date 2026-12-22 13:45:00, id 1234-5678-9012 and 12 13 14 15 16 17 18" >doc.txt; commit_all
expect_green '手机号：IP、日期、版本号、数字串不误拦' --range "$BASE..HEAD"
expect_green '手机号：IP、日期、版本号、数字串不误拦（整棵树）' --tree
newrepo; echo "docs 138 0013 8000 and 138-1234-5678" >doc.txt; commit_all
expect_green '手机号：白名单示例号分段写法也放行' --range "$BASE..HEAD"

# ---- 钥匙 ----
KEYS=("-----BEGIN ""PRIVATE KEY-----" "-----BEGIN RSA ""PRIVATE KEY-----" "gh""p_aaaaaaaaaaaaaaaaaaaaaaaaaaaa" "github""_pat_aaaaaaaaaaaaaaaaaaaaaaaa" "s""k-aaaaaaaaaaaaaaaaaaaaaaaa" "AK""IA0123456789ABCDEF")
i=0
for k in "${KEYS[@]}"; do
  i=$((i + 1))
  newrepo; printf 'token = %s\n' "$k" >cfg.txt; commit_all
  expect_red "钥匙样式 #$i" key --range "$BASE..HEAD"
done
newrepo; printf 'token = %s\n' "gh""p_FAKEaaaaaaaaaaaaaaaaaaaaaa" >cfg.txt; commit_all
expect_green '钥匙：带 FAKE 字样' --range "$BASE..HEAD"
newrepo; printf 'token = %s\n' "gh""p_aaaaaaaaaaaaaaaaaaaaaaaaaaaa" >cfg.fake; commit_all
expect_green '钥匙：文件名带 .fake' --range "$BASE..HEAD"
newrepo; printf 'token = %s\n' "gh""p_aaaaaaaaaaaaaaaaaaaaaaaaaaaa" >cfg.txt; commit_all
expect_red '钥匙样式（整棵树）' key --tree
newrepo; echo 'ask-for-something-really-long-name and task-aaaaaaaaaaaaaaaaaaaaaaaa' >doc.txt; commit_all
expect_green '钥匙：sk- 只认词头' --range "$BASE..HEAD"

# ---- 大文件、可执行文件 ----
newrepo; head -c 1100000 /dev/zero >big.dat; commit_all
expect_red '大于 1MB 的文件' bigfile --range "$BASE..HEAD"
newrepo; head -c 1100000 /dev/zero >big.dat; commit_all
expect_red '大于 1MB 的文件（整棵树）' bigfile --tree
newrepo; printf '\177ELF\002\001\001\000' >tool.bin; commit_all
expect_red 'ELF' binary --range "$BASE..HEAD"
newrepo; printf '\317\372\355\376\007\000\000\001' >tool.bin; commit_all
expect_red 'Mach-O' binary --range "$BASE..HEAD"
newrepo; printf 'MZ\220\000\003\000\000\000' >tool.exe; commit_all
expect_red 'PE' binary --range "$BASE..HEAD"
newrepo; printf '\177ELF\002\001\001\000' >tool.bin; commit_all
expect_red 'ELF（整棵树）' binary --tree
newrepo; printf '\211PNG\r\n\032\n\000\000' >pic.png; commit_all
expect_green '普通二进制（png）' --range "$BASE..HEAD"
expect_green '普通二进制（png，整棵树）' --tree

# ---- 文件名 ----
for f in .env prod.pem id_rsa owner-corpus/x.txt wish/a.txt; do
  newrepo; mkdir -p "$(dirname "$f")"; echo x >"$f"; commit_all
  expect_red "文件名 $f" filename --range "$BASE..HEAD"
done
newrepo; echo x >.env.example; echo x >wish_lineage.go; mkdir -p docs; echo x >docs/id_rsa.md; commit_all
expect_green '文件名白名单（.env.example、wish_lineage.go）' --range "$BASE..HEAD"

# ---- 私词表 ----
printf '# 注释\n\nquokkaword\n' >"$tmp/words"
newrepo; echo "hi quokkaword there" >doc.txt; commit_all
expect_green '没给私词表：跳过' --range "$BASE..HEAD"
printf '%s' "$out" | grep -q '跳过' && ok '没给私词表时有提示' || bad '没给私词表时应有提示'
PRIVACY_WORDS_FILE=$tmp/words expect_red '私词（新增行）' word --range "$BASE..HEAD"
printf '%s' "$out" | grep -q quokka && bad '私词不应出现在输出里' || ok '私词不出现在输出里'
newrepo; echo x >doc.txt; commit_all "about QuokkaWord"
PRIVACY_WORDS_FILE=$tmp/words expect_red '私词（提交信息，不分大小写）' word --range "$BASE..HEAD"
newrepo; echo x >quokkaword.txt; commit_all
PRIVACY_WORDS_FILE=$tmp/words expect_red '私词（文件名）' word --range "$BASE..HEAD"
printf '%s' "$out" | grep -q quokka && bad '私词（文件名）不应出现在输出里' || ok '私词（文件名）不出现在输出里'
newrepo; echo "quokkaword" >doc.txt; commit_all
PRIVACY_WORDS_FILE=$tmp/words expect_red '私词（整棵树）' word --tree
printf '%s' "$out" | grep -q 'doc.txt' && bad '私词（整棵树）位置不应带路径' || ok '私词（整棵树）位置不带路径'
newrepo; echo "clean" >doc.txt; commit_all
PRIVACY_WORDS_FILE=$tmp/words expect_green '私词表给了但没命中' --range "$BASE..HEAD" --tree
printf '\n# 只有注释\n' >"$tmp/words-empty"
PRIVACY_WORDS_FILE=$tmp/words-empty expect_green '空词表不当成匹配一切' --range "$BASE..HEAD"

# ---- 额外文本（PR 标题、正文） ----
newrepo
printf 'fix: thing\n\ncc someone%scorp.test\n' "$AT" >"$tmp/body.txt"
expect_red 'PR 正文里的邮箱' email --text "$tmp/body.txt"
printf 'feat: ok\n\nplain words only\n' >"$tmp/body-ok.txt"
expect_green 'PR 正文干净' --text "$tmp/body-ok.txt"
printf 'see /%s/someone/x\n' "$U" >"$tmp/body2.txt"
expect_red 'PR 正文里的路径' path --text "$tmp/body2.txt"

# ---- 无辜的 PR 不许变红（拿本仓历史 PR 和常见写法试出来的） ----
innocent() { printf '%s\n' "$2" >"$tmp/innocent.txt"; expect_green "不误拦：$1" --text "$tmp/innocent.txt"; }
newrepo
innocent '宇宙年龄的 11 位整数' "about 138""00000000 and 137""87000000 years"
innocent '16GiB 的字节数' "171""79869184 bytes"
innocent '圆周率小数' "pi 3.141""59265358"
innocent '一排尺寸数字' 'sizes 1536 1024 768 and 1600 3200 800'
innocent 'CI 运行记录和评论的链接' "https://github.com/x/y/actions/runs/168""76543210 and /pull/1#issuecomment-137""12345678"
innocent 'git 的 SSH 地址' "git clone git${AT}github.com:x/y.git"
innocent 'Dependabot 的签名' "Signed-off-by: dependabot[bot] <support${AT}github.com>"
innocent 'Cursor 的署名' "Co-authored-by: Cursor <cursoragent${AT}cursor.com>"
innocent 'Python 装饰器和矩阵乘' "use ${AT}unittest.skip here, y = x ${AT} self.weight"
innocent '两倍图文件名' "icon${AT}2x.png"
innocent '只说目录名，没有写是谁的' "starts with \`/$U/\` or \`/$H/\`, /$V/"
innocent 'CI 机器和通用示例的目录' "/$U/runner/work/x /$H/user/x /$U/you/x /$H/<name>/x /$U/.../x"
innocent '接口路由' "GET /users/123 and /users/42/posts"
innocent 'AWS 文档的示例钥匙' "AK""IAIOSFODNN7EXAMPLE"
newrepo; mkdir -p kernel/wish docs; echo x >kernel/wish/ledger.go; echo x >cmd_wish.go; echo x >kernel/wish.go; echo x >docs/wish.md; commit_all
expect_green '不误拦：许愿功能的代码和文档' --range "$BASE..HEAD"
newrepo; echo a >a; git add -A; GIT_AUTHOR_EMAIL="noreply${AT}openai.com" GIT_COMMITTER_EMAIL="noreply${AT}openai.com" git commit -q -m x
expect_green '不误拦：别家 AI 的 noreply 身份' --range "$BASE..HEAD"
# 放宽之后，真的仍要拦住
stillred() { printf '%s\n' "$3" >"$tmp/stillred.txt"; expect_red "仍拦：$1" "$2" --text "$tmp/stillred.txt"; }
stillred '名字以 you 开头的目录' path "/$U/yousomeone/work"
stillred '中文用户名的目录' path "/$U/张三/work"
stillred '小数点结尾的手机号' phone "请打 137""12345678."
stillred '冒号后的手机号' phone "电话:137""12345678，谢谢"
stillred '带空白的真邮箱' email "write to someone ${AT} corp.com"
stillred '同名不同域的 support' email "support${AT}corp.com"

# ---- GitHub 网页替人生成的提交：邮箱来自账户设置，改 PR 修不好，只提醒 ----
newrepo; echo a >a; git add -A; GIT_AUTHOR_EMAIL="someone${AT}corp.test" GIT_COMMITTER_EMAIL="noreply${AT}github.com" git commit -q -m x
expect_green '网页生成的提交：不红' --range "$BASE..HEAD"
printf '%s' "$out" | grep -q '^WARN.*Keep my email' && ok '网页生成的提交：提醒去哪里关' || bad '网页生成的提交：应提醒去哪里关'
printf '%s' "$out" | grep -q 'someone' && bad '提醒里不应出现完整邮箱' || ok '提醒里不出现完整邮箱'

# ---- 报出来的提交号要能直接 git show ----
newrepo; echo "mail someone${AT}corp.test" >doc.txt; commit_all "contact someone${AT}corp.test"
run_scan --range "$BASE..HEAD"
want=$(git rev-parse --short HEAD)
[ "$(printf '%s' "$out" | grep -c "$want")" -ge 2 ] && ok '报出的提交号完整' || { bad "报出的提交号应是 ${want}"; printf '%s\n' "$out" | sed 's/^/        /'; }

newrepo; mkdir 'a b'; echo "mail someone${AT}corp.test" >'a b/中 文.txt'; commit_all
run_scan --range "$BASE..HEAD" --tree
[ "$(printf '%s\n' "$out" | grep -c 'a b/中 文.txt:L\{0,1\}1  \[so')" = 2 ] && ok '文件名带空格和中文：位置照样准' || { bad '文件名带空格和中文：位置应写清'; printf '%s\n' "$out" | sed 's/^/        /'; }

# ---- 发版闸：发版在 Linux 上构建，那里的路径在 home 目录下，也要能认出来 ----
rel_re=$(sed -n "s/.*strings -a .* grep -E '\([^']*\)'.*/\1/p" "$here/../.github/workflows/release.yml")
printf '/%s/runner/work/x/cmd/a.go\n' "$H" | grep -q -E "$rel_re" && ok '发版闸认得 Linux 构建机的路径' || bad '发版闸应认得 Linux 构建机的路径'

# ---- 输出不抄原文 ----
newrepo; echo "mail zzlongname.private${AT}corp.test" >doc.txt; commit_all
run_scan --range "$BASE..HEAD"
printf '%s' "$out" | grep -q 'zzlongname' && bad '命中内容不应整段出现在输出里' || ok '命中内容只露前两个字符'

# ---- CI：没设私词表时 job 照过，但要在日志和 job summary 里写醒目一行 ----
repo_root=$(cd "$here/.." && pwd)
ci=$repo_root/.github/workflows/ci.yml
notice='私词检查未启用：未设私词表'
if grep -q -F "$notice" "$ci" && grep -q 'GITHUB_STEP_SUMMARY' "$ci"; then ok 'CI：没设私词表时写醒目提示（日志＋job summary）'
else bad "CI：ci.yml 里应有「${notice}」并写入 GITHUB_STEP_SUMMARY"; fi
if grep -q 'PRIVACY_WORDS' "$repo_root/CONTRIBUTING.md" && grep -q 'PRIVACY_WORDS' "$repo_root/README.md"; then ok '文档：README 与 CONTRIBUTING 说明怎么设 PRIVACY_WORDS'
else bad '文档：README 与 CONTRIBUTING 都应说明怎么设 PRIVACY_WORDS'; fi

# ---- 用法 ----
run_scan
[ "$rc" -eq 2 ] && ok '没参数：退出码 2' || bad "没参数应退出 2（得到 ${rc}）"
run_scan --range 'nope..nada'
[ "$rc" -eq 2 ] && ok '范围无效：退出码 2' || bad "范围无效应退出 2（得到 ${rc}）"

echo "== privacy_scan 测试：通过 ${pass}，失败 $fail =="
[ "$fail" -eq 0 ]
