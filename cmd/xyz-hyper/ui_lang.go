package main

// uiLangJS：app 和 heal 两个页面共用的中英切换。中文是原文，写在页面里；英文查各页自己的 EN 表。
// 默认跟浏览器语言走，也可以点按钮换，换过就记在这个浏览器里。没查到的照原文显示，不留空白。
// tr('来自 {0}', 名字)：{0} 填进去的是别人写的原话，不翻译。句子里带数字的，EN 表里用 # 占位。
const uiLangJS = `
const LANG = (() => {
  try { const v = localStorage.getItem('xyz-lang'); if (v === 'zh' || v === 'en') return v; } catch {}
  return typeof navigator === 'undefined' || /^zh/i.test(navigator.language || 'zh') ? 'zh' : 'en';
})();
function tr(text, ...vals) {
  let out = String(text);
  if (LANG === 'en') {
    const nums = [], key = out.replace(/\d+(?:\.\d+)?/g, n => { nums.push(n); return '#'; });
    if (EN[out]) out = EN[out];
    else if (EN[key]) out = EN[key].replace(/#/g, () => nums.shift());
  }
  return out.replace(/\{(\d)\}/g, (_, i) => vals[i]);
}
async function errText(r) { return tr((await r.text()).trim()); }
function setUpLang() {
  try {
    const draft = document.querySelector('[data-draft]'), kept = sessionStorage.getItem('xyz-draft');
    if (draft && kept) { draft.value = kept; sessionStorage.removeItem('xyz-draft'); }
  } catch {}
  if (LANG !== 'en') return;
  document.documentElement.lang = 'en';
  document.title = tr(document.title);
  const walk = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  while (walk.nextNode()) {
    const n = walk.currentNode, t = n.nodeValue.trim();
    if (t && n.parentNode.tagName !== 'SCRIPT') n.nodeValue = n.nodeValue.replace(t, () => tr(t));
  }
  ['placeholder', 'title', 'aria-label'].forEach(a => document.querySelectorAll('[' + a + ']').forEach(el => el.setAttribute(a, tr(el.getAttribute(a)))));
}
function switchLang() {
  try {
    localStorage.setItem('xyz-lang', LANG === 'en' ? 'zh' : 'en');
    const draft = document.querySelector('[data-draft]');
    if (draft) sessionStorage.setItem('xyz-draft', draft.value); // 换语言要重画整页，写到一半的字先留住
  } catch {}
  location.reload();
}
setUpLang();
`
