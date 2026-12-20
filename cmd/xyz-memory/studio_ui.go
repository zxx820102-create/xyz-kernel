package main

const studioHTML = studioMarkup + studioScript

const studioMarkup = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>XYZ Sovereign Memory Studio · Local Encrypted</title>
<style>
  :root { --bg:#faf7f2; --card:#fffdf9; --line:#e8dfd3; --ink:#2a2521; --muted:#786d63; --accent:#ae5737; --soft:#f3ebe0; }
  * { box-sizing:border-box; }
  body { margin:0; font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Segoe UI",sans-serif; background:var(--bg); color:var(--ink); line-height:1.6; }
  .wrap { max-width:860px; margin:0 auto; padding:28px 18px 96px; }
  header { display:flex; justify-content:space-between; align-items:flex-end; gap:12px; flex-wrap:wrap; margin-bottom:20px; }
  h1 { margin:0; font-size:22px; font-weight:600; }
  .sub { font-size:13px; color:var(--muted); margin-top:4px; }
  .hdr-right { display:flex; gap:8px; align-items:center; flex-wrap:wrap; }
  .pill { background:var(--soft); color:var(--ink); padding:6px 12px; border-radius:999px; font-size:12px; font-weight:500; }
  .card { background:var(--card); border:1px solid var(--line); border-radius:18px; padding:18px; margin-bottom:16px; box-shadow:0 8px 28px rgba(60,45,30,.04); }
  .drop { display:block; width:100%; border:1.5px dashed #d6c8b6; border-radius:14px; padding:16px; text-align:center; cursor:pointer; background:#fcf9f4; color:var(--ink); font-size:14px; font-weight:400; transition:.15s; }
  .drop:focus-visible, button:focus-visible, input:focus-visible, select:focus-visible, textarea:focus-visible { outline:2px solid var(--accent); outline-offset:2px; }
  .drop.over { border-color:var(--accent); background:#fdf1ea; }
  .row { display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-top:10px; }
  select, input[type=text], input[type=date], textarea { font:inherit; color:var(--ink); background:#fff; border:1px solid var(--line); border-radius:10px; padding:8px 12px; }
  input[type=text] { flex:1; min-width:200px; }
  textarea { width:100%; min-height:68px; margin-top:10px; resize:vertical; }
  button { cursor:pointer; border:none; border-radius:999px; padding:8px 16px; font:inherit; font-size:13px; font-weight:500; }
  button.primary { background:var(--accent); color:#fff; }
  button.soft { background:var(--soft); color:var(--ink); }
  button.soft.active { background:var(--ink); color:#fff; }
  .list { display:grid; gap:10px; margin-top:12px; }
  .item { display:flex; gap:10px; align-items:flex-start; background:#fcfaf6; border:1px solid var(--line); border-radius:12px; padding:12px; overflow-wrap:anywhere; word-break:break-word; }
  .item-body { flex:1; min-width:0; }
  .meta { font-size:12px; color:var(--muted); display:flex; gap:8px; flex-wrap:wrap; margin-bottom:4px; }
  .meta .forget { margin-left:auto; padding:4px 10px; font-size:12px; }
  .badge { background:var(--soft); padding:1px 8px; border-radius:999px; color:var(--ink); }
  .text { white-space:pre-wrap; word-break:break-word; font-size:14px; }
  .bar { position:fixed; left:50%; bottom:18px; transform:translateX(-50%); background:var(--ink); color:#fff; padding:10px 16px; border-radius:999px; display:none; align-items:center; gap:10px; flex-wrap:wrap; justify-content:center; box-shadow:0 12px 32px rgba(0,0,0,.22); z-index:10; max-width:94vw; }
  .bar.show { display:flex; }
  .msg { font-size:13px; color:var(--accent); margin-top:8px; min-height:20px; overflow-wrap:anywhere; }
  .tip { display:flex; justify-content:space-between; align-items:center; gap:10px; flex-wrap:wrap; background:#fdf4e7; border:1px solid #ead4b7; border-radius:12px; padding:10px 14px; margin-bottom:14px; font-size:13px; color:#5e3f24; }
  .tip code { background:rgba(184,93,59,.1); padding:1px 6px; border-radius:6px; font-size:12px; }
  select, input[type=text], input[type=date], textarea { max-width:100%; }
  .text mark { background:#ffe58a; color:var(--ink); border-radius:3px; padding:0 1px; }
  .item.self { border-color:var(--accent); border-width:2px; }
  .meta .around, .text-more { padding:4px 10px; font-size:12px; }
  .text-more { margin-top:6px; }
  @media (max-width:600px) { .wrap { padding:16px 12px 96px; } .card { padding:14px; } input[type=text] { min-width:0; width:100%; } button { width:auto; } }
</style>
</head>
<body>
<div class="wrap">
  <header>
    <div>
      <h1 id="tTitle">XYZ 主权记忆室</h1>
      <div class="sub" id="tSub">仅本机 127.0.0.1 运行 · 本地 AES-256-GCM 自动多卷加密 · 数据存在本机</div>
    </div>
    <div class="hdr-right">
      <div class="pill" id="stats">…</div>
      <button class="primary" id="connectAIBtn">连接我的 AI</button>
      <button class="soft" id="langBtn">EN / 中文</button>
    </div>
  </header>

  <section class="card" id="connectAICard" style="display:none">
    <div class="row" style="margin-top:0;justify-content:space-between">
      <strong id="tConnectAI">一键接入你的 AI（Claude Desktop / Cursor / Windsurf / Codex）· 数据存在本机；你让 AI 读到的内容会发给那家 AI 服务 · 本地哈希链审计</strong>
      <button class="primary" id="copyAICfgBtn">复制 MCP 配置 JSON</button>
    </div>
    <textarea id="aiCfgOut" readonly aria-label="MCP 配置 JSON（只读，可复制）" style="font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px;min-height:110px"></textarea>
    <div class="msg" id="aiCfgMsg"></div>
  </section>

  <div class="tip" id="keyTip">
    <span id="tKeyTip">防丢提醒：可点击右侧免终端生成 2-of-3 离线恢复份额并现场演练验证（丢钥匙将无法解密）。分卷已采用无冲突命名，可直接放进网盘/Syncthing 跨设备同步。</span>
    <div class="hdr-right">
      <button class="primary" id="keyWizBtn">2-of-3 备份向导</button>
      <button class="soft" id="dismissTip">知道了</button>
    </div>
  </div>
  <section class="card" id="keyWizCard" style="display:none">
    <div class="row" style="margin-top:0;justify-content:space-between">
      <strong id="tKeyWiz">2-of-3 离线防丢份额与恢复演练（仅本机内存，永不入网）</strong>
      <button class="primary" id="genSharesBtn">生成 3 份恢复份额</button>
    </div>
    <div class="list" id="sharesOut"></div>
    <div class="row">
      <input type="text" id="shA" aria-label="恢复份额 A" placeholder="份额 A (如 1-...)" />
      <input type="text" id="shB" aria-label="恢复份额 B" placeholder="份额 B (如 2-...)" />
      <button class="soft" id="verifySharesBtn">验证能否恢复钥匙</button>
    </div>
    <div class="msg" id="keyWizMsg"></div>
  </section>

  <section class="card">
    <button type="button" class="drop" id="drop">拖入 ChatGPT / Claude 的 conversations.json、.jsonl、.md 或 .txt 文件，或点击选择（自动去重、按卷加密）</button>
    <input type="file" id="file" hidden />
    <textarea id="note" aria-label="要记下的内容" placeholder="也可以直接在这里记下一段想法、决定或从任意 AI 复制过来的段落…"></textarea>
    <div class="row">
      <select id="src" aria-label="这段内容来自哪里">
        <option value="text">Notes / 笔记摘录</option>
        <option value="chatgpt">ChatGPT</option>
        <option value="claude">Claude</option>
        <option value="deepseek">DeepSeek</option>
        <option value="kimi">Kimi</option>
        <option value="qwen">Qwen / 通义千问</option>
        <option value="doubao">Doubao / 豆包</option>
        <option value="glm">GLM / 智谱</option>
        <option value="gemini">Gemini</option>
        <option value="grok">Grok</option>
        <option value="muse">Muse</option>
        <option value="codex">Codex</option>
        <option value="claude-code">Claude Code</option>
      </select>
      <button class="primary" id="saveBtn">加密收入本地记忆库</button>
    </div>
    <div class="msg" id="msg" role="status" aria-live="polite"></div>
  </section>

  <section class="card" id="cosmosCard">
    <div style="display:flex;justify-content:space-between;align-items:center;gap:10px;flex-wrap:wrap;margin-bottom:8px">
      <strong id="tCosmosTitle">因果卡带尺（公开只读 · .xyz 已验真）</strong>
      <div class="hdr-right">
        <span class="pill" id="cosmosMeta"></span>
        <button class="primary" id="starterCartBtn">装载示范卡带</button>
        <button class="soft" id="forgeToggleBtn">铸造 .xyz 卡带</button>
        <button class="soft" id="installCartBtn">安装 .xyz 卡带</button>
        <input type="file" id="cartFile" accept=".xyz" hidden />
      </div>
    </div>
    <div id="forgeBox" style="display:none;margin-bottom:10px;padding:12px;border:1px solid var(--line);border-radius:12px;background:#fcfaf6">
      <div class="row" style="margin-top:0">
        <input type="text" id="forgeName" aria-label="卡带名" placeholder="卡带名（如 physics / clinic / family）" />
        <button class="primary" id="forgeMountBtn">铸造并挂载</button>
        <button class="soft" id="forgeDlBtn">铸造并导出 .xyz</button>
      </div>
      <textarea id="forgeText" aria-label="因果内容，每行一条" placeholder="每行一条因果：起点 -> 终点 | 机制说明 | 来源（或直接粘贴 16 列标准 TSV）"></textarea>
    </div>
    <div class="row" id="cosmosQueryRow" style="margin-top:0;display:none">
      <select id="cosmosCart" aria-label="选择卡带" style="display:none"></select>
      <input type="text" id="cosmosTarget" aria-label="要追溯的节点名或 ID" placeholder="输入任意节点名或 ID（如 本机主权AI协同 / 核合成），离线追溯完整因果链…" />
      <button class="primary" id="cosmosBtn">追溯因果链</button>
    </div>
    <div class="row" id="cosmosChips" style="display:none"></div>
    <div class="msg" id="cosmosMsg"></div>
    <div class="list" id="cosmosOut"></div>
  </section>

  <section class="card">
    <div class="row" style="margin-top:0">
      <input type="text" id="q" aria-label="搜索记忆" placeholder="跨所有加密卷即时搜索关键词…" />
      <button class="primary" id="searchBtn">搜索</button>
    </div>
    <div class="row" id="searchOpts">
      <input type="date" id="dateFrom" aria-label="起始日期（按入库时间）" />
      <input type="date" id="dateTo" aria-label="结束日期（含当天）" />
      <select id="ctxSel" aria-label="命中处前后各留多少字"><option value="100"></option><option value="200" selected></option><option value="400"></option><option value="0"></option></select>
    </div>
    <div class="sub" id="dateNote"></div>
    <div class="msg" id="searchNote"></div>
    <div class="row" id="filters"></div>
    <div class="list" id="list"></div>
  </section>
</div>

<div class="bar" id="bar">
  <span id="selCount">已选 0 条</span>
  <button class="primary" id="copyBtn">复制安全交接摘录</button>
  <button class="soft" id="wisdomBtn">提炼脱敏经验胶囊</button>
  <button class="soft" id="failedBtn">提炼避坑反例胶囊</button>
  <button class="soft" id="clearBtn">取消勾选</button>
</div>

`
