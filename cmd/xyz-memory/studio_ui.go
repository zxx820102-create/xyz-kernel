package main

import "strings"

// Visible name slot (主窗定 12-21: 星际疗愈; English half undecided, candidate).
const (
	studioNameZH = "星际疗愈"
	studioNameEN = "XYZ Memory"
)

var studioHTML = strings.NewReplacer("{名}", studioNameZH, "{NAME}", studioNameEN).Replace(studioMarkup + studioScript)

// The page answers one question at a time: what do you want to find, or keep?
// One box does both. Below it is at most one thing worth doing next. Whatever is
// needed once a month is in the settings, and what can be done with an entry
// shows when it is asked for. Nothing else is on the screen.
const studioMarkup = `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>{名}</title>
` + studioStyle + `</head>
<body>
<div class="wrap">
  <header>
    <div>
      <h1 id="tTitle">{名}</h1>
      <div class="sub" id="stats"></div>
    </div>
    <div class="hdr-right">
      <button class="quiet" id="moreBtn" aria-expanded="false" aria-controls="settings">设置</button>
      <button class="quiet" id="stopStudioBtn">关闭</button>
    </div>
  </header>

  <div class="tip lost" id="lostBar" role="alert" hidden></div>

  <section class="card" id="stoppedCard" hidden>
    <div class="text" id="stoppedMsg" role="status" style="font-size:17px"></div>
  </section>

  <div id="room">
    <div id="hero" hidden>
      <h2 id="tHero"></h2>
      <p class="sub" id="tSub">存在这台电脑里，不联网也能用。</p>
    </div>

    ` + studioWaitingCard + `
    <section class="box">
      <textarea id="note" rows="1" aria-label="写一句，或找一句" placeholder="写一句，或找一句…"></textarea>
      <div class="row">
        <button class="primary" id="saveBtn">存到这台电脑里</button>
        <button type="button" class="drop" id="drop">放进文件</button>
        <input type="file" id="file" multiple hidden />
        <span class="sub keys" id="tKeys"></span>
      </div>
    </section>
    <div class="msg" id="msg" role="status" aria-live="polite"></div>

    <div class="tip" id="nudge" hidden>
      <span id="tNudge"></span>
      <button class="primary" id="nudgeBtn">在桌面放一个图标</button>
      <button class="soft" id="nudgeAlt" hidden>改主意了</button>
      <button class="quiet" id="nudgeLater">以后再说</button>
      <div id="nudgeForm" hidden></div>
    </div>

    <div id="firstRun" hidden>
      <details class="fold"><summary id="tExport"></summary><div class="text" id="tExportHow"></div></details>
      <div class="row">
        <button class="quiet" id="sampleBtn">用一句示例</button>
        <button class="quiet" id="moveInBtn">从另一台电脑搬过来</button>
      </div>
    </div>

    <section id="found" hidden>
      <div class="headrow">
        <strong id="listHead"></strong>
        <button class="quiet" id="filterBtn" aria-expanded="false" aria-controls="searchOpts">筛选</button>
      </div>
      <div id="searchOpts" hidden>
        <div class="row" id="filters"></div>
        <div class="row">
          <input type="date" id="dateFrom" aria-label="起始日期（按入库时间）" />
          <input type="date" id="dateTo" aria-label="结束日期（含当天）" />
          <select id="ctxSel" aria-label="命中处前后各留多少字"><option value="100" selected></option><option value="200"></option><option value="400"></option><option value="0"></option></select>
        </div>
        <div class="sub" id="dateNote"></div>
      </div>
      <div class="msg" id="searchNote"></div>
      <div class="list" id="list"></div>
      <button class="quiet" id="olderBtn" hidden>再往前看</button>
    </section>
  </div>

  ` + studioSettings + `
</div>

<div class="bar" id="bar">
  <span id="selCount">已选 0 条</span>
  <button class="primary" id="copyBtn">复制选中的内容</button>
  <button class="soft" id="wisdomBtn">复制成经验摘要</button>
  <button class="soft" id="failedBtn">复制成避坑摘要</button>
  <button class="soft" id="experienceBtn">复制成经验卡（表格）</button>
  <button class="soft" id="clearBtn">取消勾选</button>
</div>

<div id="dropHint" hidden><span id="tDropHint"></span></div>

<dialog id="askBox" aria-labelledby="askText">
  <div class="text" id="askText"></div>
  <div class="row">
    <button class="primary" id="askYes">好</button>
    <button class="soft" id="askNo">取消</button>
  </div>
</dialog>

`
