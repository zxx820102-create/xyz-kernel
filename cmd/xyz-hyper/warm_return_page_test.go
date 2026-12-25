package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// 用极小的假 DOM 真跑页面里的脚本：喂什么状态，就看它在「我的愿」和下面的列表里各写了什么。
const warmPageProbe = `
const vm = require('node:vm'), input = JSON.parse(require('node:fs').readFileSync(0, 'utf8')), byId = {};
const node = () => ({ children: [], className: '', textContent: '', value: '', style: {},
  appendChild(c) { this.children.push(c); return c; }, replaceChildren() { this.children = []; },
  querySelector(sel) { return this.children.find(c => (' ' + c.className + ' ').includes(' ' + sel.slice(1) + ' ')) || null; },
  insertBefore(c, at) { this.children = this.children.filter(x => x !== c); this.children.splice(at ? this.children.indexOf(at) : this.children.length, 0, c); },
  setAttribute() {}, addEventListener() {}, scrollIntoView() {} });
const text = n => [n.textContent, ...n.children.map(text)].filter(Boolean).join('\n');
const env = { location: { hostname: '127.0.0.1', origin: 'http://127.0.0.1:8788' },
  localStorage: { getItem: k => input.owned.includes(k) ? 'x' : null, setItem() {} }, fetch: () => new Promise(() => {}),
  alert: msg => out.alerts.push(msg),
  document: { createElement: node, getElementById: id => byId[id] = byId[id] || node() } };
const out = { alerts: [] };
vm.runInNewContext(input.page.split('<script>')[1].split('</script>')[0], env);
const reply = (status, body, header) => ({ ok: status === 200, status, json: async () => body, text: async () => '', headers: { get: k => header[k] || null } });
const wishWith = async header => {
  env.fetch = async url => reply(200, url === '/api/wish' ? { id: 'new' } : input.state, header);
  env.document.getElementById('wishText').value = '新愿';
  await env.postWish();
  return text(byId.wishPlaced);
};
(async () => {
  env.renderWishes(input.state);
  out.mine = byId.myWishes.children.map(text); out.others = byId.wishList.children.map(text);
  out.back = await wishWith({ [input.header]: '1' });
  out.link = await wishWith({});
  env.fetch = async () => reply(403);
  await env.refresh(); out.locked = byId.warmthBadge.textContent;
  env.fetch = async () => { throw new TypeError('Failed to fetch'); };
  await env.refresh(); out.offline = byId.warmthBadge.textContent;
  byId.wishText.value = '没放进去的愿';
  await env.postWish(); out.kept = byId.wishText.value;
  process.stdout.write(JSON.stringify(out));
})();`

func TestWarmPageTellsWisherWhereThingsStand(t *testing.T) {
	if mine := strings.Index(warmHumanAppHTML, `id="myWishes"`); mine < 0 || mine > strings.Index(warmHumanAppHTML, `id="wishText"`) {
		t.Error("自己的愿应排在写愿框上面，回来第一眼看到")
	}
	if !strings.Contains(warmHumanAppHTML, "onvisibilitychange") {
		t.Error("页面切回来时应重新取状态")
	}
	bin, err := exec.LookPath("node")
	if err != nil {
		t.Skip("跑页面脚本需要 node")
	}
	wish := func(id, author, status, name, msg string) map[string]any {
		return map[string]any{"id": id, "author_id": author, "text": "愿" + id, "status": status, "offer_name": name, "offer_message": msg}
	}
	input, err := json.Marshal(map[string]any{
		"page": warmHumanAppHTML, "header": returnHeader, "owned": []string{"warm-owner:a", "warm-owner:b", "warm-owner:d"},
		"state": map[string]any{"node_id": "me", "wishes": []any{
			wish("a", "me", "open", "", ""), wish("b", "me", "offered", "阿禾", "撑不住也没关系"),
			wish("c", "me", "open", "", ""), wish("d", "me", "confirmed", "阿禾", "我在"), wish("e", "friend", "offered", "小周", "加油"),
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-e", warmPageProbe)
	cmd.Stdin, cmd.Stderr = bytes.NewReader(input), os.Stderr
	raw, err := cmd.Output()
	if err != nil {
		t.Fatalf("页面脚本跑不通：%v", err)
	}
	var got struct {
		Mine, Others, Alerts              []string
		Back, Link, Locked, Offline, Kept string
	}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}
	const yes, no = "有人回应了你的愿", "你的愿还没有人回应"
	if len(got.Mine) != 2 || !strings.Contains(got.Mine[0], yes) || !strings.Contains(got.Mine[0], "来自 阿禾 的回应：撑不住也没关系") ||
		!strings.Contains(got.Mine[1], no) || !strings.Contains(got.Mine[1], "愿a") || strings.Contains(got.Mine[1], "的回应") {
		t.Errorf("我的愿应先列有回应的并写出原话，再如实写还没有人回应：%q", got.Mine)
	}
	if rest := strings.Join(got.Others, "\n"); len(got.Others) != 3 || strings.Contains(rest, yes) || strings.Contains(rest, no) {
		t.Errorf("别人的愿、不是这个浏览器许的愿、已了结的愿不该冒充「我的愿」：%q", got.Others)
	}
	const seen = "目前只有能打开这台电脑链接的人看得到"
	if !strings.Contains(got.Back, "放好了") || !strings.Contains(got.Back, seen) || !strings.Contains(got.Back, "http://"+warmReturnAddr+"/ （无痕窗口除外）") {
		t.Errorf("许完愿应说清放好了、谁看得到、回哪里看：%q", got.Back)
	}
	if !strings.Contains(got.Link, seen) || !strings.Contains(got.Link, "留好") || strings.Contains(got.Link, "http://") {
		t.Errorf("浏览器不会被记住时（局域网），不能说直接打开地址就行：%q", got.Link)
	}
	if !strings.Contains(got.Locked, "要重新登录") || strings.Contains(got.Locked, "连不上") || !strings.Contains(got.Offline, "连不上") {
		t.Errorf("要重新登录和连不上是两回事，都得说出来：%q / %q", got.Locked, got.Offline)
	}
	if len(got.Alerts) != 1 || !strings.Contains(got.Alerts[0], "你写的字还在") || got.Kept != "没放进去的愿" {
		t.Errorf("程序关着时点许愿应给一句话并留住写好的字：%q / %q", got.Alerts, got.Kept)
	}
}
