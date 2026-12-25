package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// 两个页面里的脚本都在 node 里真跑：假 DOM 只记下写了什么字、发了什么请求、问了什么话。
const pageProbe = `
const vm = require('node:vm'), input = JSON.parse(require('node:fs').readFileSync(0, 'utf8')), byId = {}, store = input.store || {};
const log = { sent: [], asked: [] }, ctx2d = new Proxy({}, { get: () => () => ({ addColorStop() {} }), set: () => true });
const node = () => ({ children: [], className: '', textContent: '', value: '', style: {}, dataset: {}, hidden: false, listeners: {},
  classList: { set: new Set(), toggle(c, on) { on = on === undefined ? !this.set.has(c) : on; on ? this.set.add(c) : this.set.delete(c); return on; }, add(c) { this.set.add(c); }, remove(c) { this.set.delete(c); } },
  appendChild(c) { this.children.push(c); return c; }, replaceChildren() { this.children = []; }, getContext: () => ctx2d,
  querySelector() { return null; }, insertBefore() {}, setAttribute() {}, scrollIntoView() {}, addEventListener(e, f) { this.listeners[e] = f; },
  getBoundingClientRect: () => ({ top: 700, bottom: 90 }) });
const text = n => [n.textContent, ...n.children.map(text)].filter(Boolean).join('\n');
const $ = id => byId[id] = byId[id] || node();
const env = { console, location: { hostname: '127.0.0.1', origin: 'http://127.0.0.1:8788' }, innerWidth: 390, innerHeight: 844, devicePixelRatio: 1,
  localStorage: { getItem: k => k in store ? store[k] : null, setItem(k, v) { store[k] = v; } }, requestAnimationFrame() {}, addEventListener() {}, CSS: { escape: s => s },
  alert: m => log.asked.push(m), confirm: m => { log.asked.push(m); return input.answer; }, prompt: m => { log.asked.push(m); return '一句回应'; },
  document: { createElement: node, getElementById: $, querySelector: sel => $(sel), querySelectorAll: () => [], documentElement: {}, title: '', body: node(),
    createTreeWalker: () => ({ nextNode: () => false }) }, NodeFilter: {},
  fetch: async (url, req) => {
    if (req && req.method === 'POST') log.sent.push(url + ' ' + req.body);
    const hit = Object.keys(input.replies).sort((a, b) => b.length - a.length).find(k => url.startsWith(k)), [status, body, headers] = input.replies[hit] || [200, {}, {}];
    return { ok: status === 200, status, json: async () => body, text: async () => String(body), headers: { get: k => (headers || {})[k] || null } };
  } };
env.window = env;
vm.createContext(env);
vm.runInContext(input.page.split('<script>')[1].split('</script>')[0], env);
const wait = () => new Promise(r => setTimeout(r, 20));
(async () => {
  await wait();
  await vm.runInContext('(async () => {' + input.act + '})()', env);
  await wait();
  const seen = {};
  input.show.forEach(id => seen[id] = $(id).innerHTML || text($(id)));
  process.stdout.write(JSON.stringify({ ...log, seen, store, peerRow: $('peerRow').style.display }));
})();`

type pageRun struct {
	Sent, Asked []string
	Seen, Store map[string]string
	PeerRow     string
}

func runPage(t *testing.T, page string, in map[string]any) pageRun {
	t.Helper()
	bin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("跑页面脚本需要 node")
	}
	in["page"] = page
	raw, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-e", pageProbe)
	cmd.Stdin, cmd.Stderr = strings.NewReader(string(raw)), os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("页面脚本跑不通：%v", err)
	}
	var got pageRun
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	return got
}

func healReplies(extra map[string]any) map[string]any {
	replies := map[string]any{
		"/api/wishes":     []any{200, map[string]any{"public_count": 1, "wishes": []any{map[string]any{"id": "p1", "description": "想有人陪我录外婆的故事"}}}},
		"/api/wall-pulse": []any{200, map[string]string{"line": "还在等的愿：未接入"}},
	}
	for k, v := range extra {
		replies[k] = v
	}
	return replies
}

// 撤回先问一句，写出是哪一句；点了取消，什么都不发。
func TestHealWithdrawAsksFirst(t *testing.T) {
	for _, sure := range []bool{false, true} {
		got := runPage(t, healingPortalHTML, map[string]any{"replies": healReplies(nil), "answer": sure, "act": "await actions.withdraw('p1')", "show": []string{"note"}})
		if len(got.Asked) != 1 || !strings.Contains(got.Asked[0], "想有人陪我录外婆的故事") || !strings.Contains(got.Asked[0], "找不回来") {
			t.Errorf("撤回前应问一句并写出那条愿：%q", got.Asked)
		}
		if sent := len(got.Sent) > 0; sent != sure {
			t.Errorf("确认=%v 时发出的请求：%q", sure, got.Sent)
		}
	}
}

// 「只给自己」存完说清去哪看；面板里读得回来；删掉也先问。
func TestHealPrivateWishesShowInThePanel(t *testing.T) {
	replies := healReplies(map[string]any{
		"/api/wish":    []any{200, map[string]any{"id": "s1", "public": false}, map[string]string{privateTokenHeader: "tok-s1"}},
		"/api/private": []any{200, map[string]string{"id": "s1", "text": "只写给自己的一句"}},
	})
	act := "document.getElementById('txt').value = '只写给自己的一句'; document.querySelector('input[name=\"vis\"]:checked').value = 'priv'; await document.getElementById('f').onsubmit({preventDefault(){}});"
	got := runPage(t, healingPortalHTML, map[string]any{"replies": replies, "act": act + "await renderPrivate();", "show": []string{"note", "privateCards", "wait", "seaStat"}})
	if !strings.Contains(got.Seen["note"], "只给自己的愿") || !strings.Contains(got.Store["xyz_heal_private_v1"], "tok-s1") {
		t.Errorf("存完应说去哪里再看到，并留下凭据：%q %q", got.Seen["note"], got.Store)
	}
	if !strings.Contains(got.Seen["privateCards"], "只写给自己的一句") {
		t.Errorf("面板里应读得回来：%q", got.Seen["privateCards"])
	}
	if got.Seen["wait"] != "" || !strings.Contains(got.Seen["seaStat"], "公开的愿 1 条 · 还在等回应 1 条") {
		t.Errorf("没接上的读数不该拿出来：%q / %q", got.Seen["wait"], got.Seen["seaStat"])
	}
	got = runPage(t, healingPortalHTML, map[string]any{"replies": replies, "answer": false, "act": act + "await renderPrivate(); await actions.withdraw('s1');", "show": []string{}})
	if n := len(got.Asked); n != 1 || !strings.Contains(got.Asked[0], "只写给自己的一句") || strings.Contains(strings.Join(got.Sent, " "), "withdraw") {
		t.Errorf("删私愿也应先问，取消就不发：%q %q", got.Asked, got.Sent)
	}
	replies["/api/wish"] = []any{200, map[string]any{"id": "s1", "public": false}, map[string]string{}}
	got = runPage(t, healingPortalHTML, map[string]any{"replies": replies, "act": act, "show": []string{"note"}})
	if !strings.Contains(got.Seen["note"], listPrivateFlag) || !strings.Contains(got.Seen["note"], "这个浏览器里看不到") {
		t.Errorf("局域网上读不回来，应照实说去哪读：%q", got.Seen["note"])
	}
}

func warmReplies(author string, syncReady bool) map[string]any {
	return map[string]any{
		"/api/state": []any{200, map[string]any{"node_id": "me", "sync_ready": syncReady, "warmth_text": "", "my_credits_text": "", "my_timebank_text": "",
			"wishes": []any{map[string]any{"id": "w1", "author_id": author, "author_name": "我", "text": "想练口语", "status": "offered", "offer_name": "小周", "offer_message": "我陪你"}}}},
		"/api/offer": []any{200, map[string]string{"id": "w1", "author_id": author}},
	}
}

// 帮忙的人回应完，看到的是「已送到」；愿在朋友那台电脑上的，要说等下次同步。
func TestWarmHelperIsToldWhereTheReplyWent(t *testing.T) {
	got := runPage(t, warmHumanAppHTML, map[string]any{"replies": warmReplies("me", false), "act": "await offerHelp('w1')", "show": []string{"wishPlaced", "wishList"}})
	if !strings.Contains(got.Seen["wishPlaced"], "已送到") || !strings.Contains(got.Seen["wishPlaced"], "等许愿的人来看") {
		t.Errorf("回应完应说已送到、等许愿的人来看：%q", got.Seen["wishPlaced"])
	}
	if list := got.Seen["wishList"]; !strings.Contains(list, "已送到，等许愿的人") || strings.Contains(list, "来自 我") {
		t.Errorf("卡片上的话是说给回应人听的：%q", list)
	}
	got = runPage(t, warmHumanAppHTML, map[string]any{"replies": warmReplies("friend", false), "act": "await offerHelp('w1')", "show": []string{"wishPlaced"}})
	if strings.Contains(got.Seen["wishPlaced"], "已送到") || !strings.Contains(got.Seen["wishPlaced"], "下次同步以后") {
		t.Errorf("还没同步过去，不能说已送到：%q", got.Seen["wishPlaced"])
	}
}

// 没设好名单时，填什么都会被拒，这个框就不摆出来。
func TestWarmSyncBoxOnlyWhenItCanWork(t *testing.T) {
	for _, peers := range []string{"", "http://127.0.0.1:8789"} {
		t.Setenv(syncPeersEnv, peers)
		h, err := newWarmHumanAppHandler(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		ready, _ := warmState(t, h)["sync_ready"].(bool)
		got := runPage(t, warmHumanAppHTML, map[string]any{"replies": warmReplies("me", ready), "act": "", "show": []string{}})
		if want := map[bool]string{true: "", false: "none"}[peers != ""]; ready != (peers != "") || got.PeerRow != want {
			t.Errorf("名单 %q：sync_ready=%v，同步框 display=%q", peers, ready, got.PeerRow)
		}
	}
	if !strings.Contains(warmHumanAppHTML, `id="peerRow" style="display:none"`) {
		t.Error("读到状态之前，同步框应先藏着")
	}
}

var han = regexp.MustCompile(`\p{Han}`)

// 页面上的每句中文都要有英文；左边写错一个字，英文界面就会漏出中文，所以逐句对。
func TestPagesHaveEnglishForEverySentence(t *testing.T) {
	numbers := regexp.MustCompile(`\d+(?:\.\d+)?`)
	for name, p := range map[string]struct {
		page, table string
		fromServer  []string
	}{
		"app":  {warmHumanAppHTML, warmAppEN, []string{warmWarmthText(1, nil), warmCreditsText(70), warmTimebankText(0), warmDemoBountyTitle, warmDemoGuildTitle}},
		"heal": {healingPortalHTML, healPortalEN, []string{wallPulseLine()}},
	} {
		has := func(s string) bool {
			return strings.Contains(p.table, "\n'"+s+"': '") || strings.Contains(p.table, "\n'"+numbers.ReplaceAllString(s, "#")+"': '")
		}
		page := strings.Replace(strings.Replace(p.page, p.table, "", 1), uiLangJS, "", 1)
		html, script, _ := strings.Cut(page, "<script>")
		html = html[strings.Index(html, "<title>"):]
		html = regexp.MustCompile(`(?s)<style>.*?</style>`).ReplaceAllString(html, "")
		var lines []string
		for _, line := range strings.Split(script, "\n") {
			if i := strings.Index(line, "// "); i >= 0 {
				line = line[:i]
			}
			lines = append(lines, line)
		}
		found := p.fromServer
		for _, m := range regexp.MustCompile(`>([^<>]+)<|(?:placeholder|title|aria-label)="([^"]+)"`).FindAllStringSubmatch(html, -1) {
			found = append(found, strings.TrimSpace(m[1]+m[2]))
		}
		for _, m := range regexp.MustCompile(`'([^']*)'`).FindAllStringSubmatch(strings.Join(lines, "\n"), -1) {
			found = append(found, m[1])
		}
		n := 0
		for _, s := range found {
			if !han.MatchString(s) || s == "未接入" || strings.HasSuffix(s, "未接入") {
				continue
			}
			n++
			if !has(s) {
				t.Errorf("%s 缺英文：%s", name, s)
			}
		}
		if n < 40 {
			t.Errorf("%s 只找到 %d 句中文，多半是没找全", name, n)
		}
	}
}

// 走查里最看不懂的那些词，不再出现在页面上。
func TestPagesUsePlainWords(t *testing.T) {
	for _, word := range []string{"令牌", "证伪", "验真", "托管", "密文", "X25519", "归零", "主权", "两步感恩", "战队", "代号", "等光", "节点"} {
		if strings.Contains(warmHumanAppHTML, word) {
			t.Errorf("app 页面还写着「%s」", word)
		}
		if strings.Contains(healingPortalHTML, word) {
			t.Errorf("heal 页面还写着「%s」", word)
		}
	}
	if strings.Contains(needTokenText, "Authorization") {
		t.Error("打不开网页的人看不懂请求头")
	}
}
