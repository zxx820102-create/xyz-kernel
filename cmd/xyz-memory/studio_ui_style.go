package main

const studioStyle = `<style>
  :root { --bg:#faf7f2; --card:#fffdf9; --line:#e8dfd3; --ink:#2a2521; --muted:#756a60; --accent:#ae5737; --soft:#f3ebe0; }
  * { box-sizing:border-box; }
  [hidden] { display:none !important; }
  body { margin:0; font-family:-apple-system,BlinkMacSystemFont,"PingFang SC","Microsoft YaHei","Segoe UI",sans-serif; background:var(--bg); color:var(--ink); line-height:1.65; }
  .wrap { max-width:720px; margin:0 auto; padding:32px 20px 120px; }
  header { display:flex; justify-content:space-between; align-items:flex-start; gap:12px; margin-bottom:28px; }
  h1 { margin:0; font-size:18px; font-weight:600; }
  h2 { margin:0; font-size:26px; font-weight:600; line-height:1.35; }
  .sub { font-size:13px; color:var(--muted); }
  .hdr-right { display:flex; gap:4px; align-items:center; margin:-6px -12px 0 0; flex:none; }
  .row { display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-top:10px; }
  .headrow { display:flex; justify-content:space-between; align-items:center; margin-top:28px; min-height:36px; }
  .headrow button { margin-right:-12px; }
  #firstRun .row { margin-left:-12px; }
  #olderBtn { margin:8px 0 0 -12px; }
  .headrow strong { font-size:14px; color:var(--muted); font-weight:500; }

  #hero { margin:24px 0; }
  #hero p { font-size:15px; margin:8px 0 0; }
  .box { background:var(--card); border:1px solid var(--line); border-radius:18px; padding:14px 16px; box-shadow:0 10px 32px rgba(60,45,30,.07); }
  .box:focus-within { border-color:var(--accent); }
  .box textarea { border:none; background:none; padding:4px 2px; margin:0; font-size:18px; line-height:1.6; min-height:36px; max-height:50vh; resize:none; }
  .keys { margin-left:auto; }

  .card { background:var(--card); border:1px solid var(--line); border-radius:18px; padding:18px; margin-bottom:18px; }
  select, input[type=text], input[type=date], textarea { font:inherit; color:var(--ink); background:#fff; border:1px solid var(--line); border-radius:10px; padding:8px 12px; max-width:100%; }
  input[type=text] { flex:1; min-width:200px; }
  textarea { width:100%; min-height:68px; margin-top:10px; resize:vertical; }
  button { cursor:pointer; border:none; border-radius:999px; padding:9px 16px; font:inherit; font-size:14px; font-weight:500; }
  button.primary { background:var(--accent); color:#fff; }
  button.soft, .drop { background:var(--soft); color:var(--ink); }
  button.soft.active { background:var(--ink); color:#fff; }
  button.quiet { background:none; color:var(--muted); padding:9px 12px; }
  button.quiet:hover { background:var(--soft); color:var(--ink); }
  button:disabled { opacity:.55; cursor:default; }
  button:focus-visible, summary:focus-visible, input:focus-visible, select:focus-visible, textarea:focus-visible { outline:2px solid var(--accent); outline-offset:2px; }
  .box textarea:focus-visible { outline-color:transparent; }

  .list { display:grid; gap:0; }
  .item { display:flex; gap:10px; align-items:flex-start; padding:14px 0; border-top:1px solid var(--line); overflow-wrap:anywhere; word-break:break-word; }
  .nearHead { font-size:14px; color:var(--muted); padding:22px 0 8px; border-top:1px solid var(--line); }
  .item-body { flex:1; min-width:0; }
  #waitingList .item { border-top:none; padding:4px 0 0; }
  .text { white-space:pre-wrap; word-break:break-word; font-size:15px; }
  .text mark { background:#ffe58a; color:var(--ink); border-radius:3px; padding:0 1px; }
  .meta { font-size:13px; color:var(--muted); display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-top:2px; }
  .meta button { padding:3px 10px; font-size:13px; }
  .meta .acts { margin:0 -10px 0 auto; font-size:20px; line-height:1; padding:6px 10px; }
  .do { display:flex; gap:8px; flex-wrap:wrap; align-items:center; margin-top:8px; font-size:13px; color:var(--muted); }
  .do button { padding:6px 12px; font-size:13px; }
  .badge.now { background:var(--accent); color:#fff; padding:1px 8px; border-radius:999px; }
  .item.self > .item-body { border-left:3px solid var(--accent); padding-left:12px; }
  .item.old > .item-body > .text { color:var(--muted); }
  .later { margin-top:6px; padding-left:10px; border-left:3px solid var(--accent); font-size:15px; white-space:pre-wrap; }
  .tick { display:block; font-size:14px; padding:4px 0; cursor:pointer; }

  .msg { white-space:pre-wrap; font-size:14px; color:var(--accent); margin-top:10px; overflow-wrap:anywhere; }
  .msg:empty { margin:0; }
  .set .msg { color:var(--ink); }
  .tip { display:flex; justify-content:space-between; align-items:center; gap:10px; flex-wrap:wrap; background:#fdf4e7; border:1px solid #ead4b7; border-radius:14px; padding:12px 16px; margin-top:18px; font-size:14px; color:#5e3f24; }
  #tNudge { flex:1; min-width:220px; white-space:pre-wrap; overflow-wrap:anywhere; }
  #nudge.wide #tNudge, #nudgeForm { flex-basis:100%; }
  #nudge.writing > button { display:none; } /* one decision at a time */
  #nudge.wide { justify-content:flex-start; font-size:15px; }
  .lost { position:sticky; top:8px; z-index:50; background:#7c2d12; color:#fff; border-color:#7c2d12; font-size:15px; margin-bottom:18px; }
  .fold { margin-top:22px; }
  .fold.small { margin-top:6px; }
  .fold summary { cursor:pointer; font-size:14px; }
  .fold .text { margin:10px 0 0 16px; font-size:14px; color:var(--muted); }

  .set { border-top:1px solid var(--line); }
  .set:last-child { border-bottom:1px solid var(--line); }
  .set > summary { display:flex; justify-content:space-between; gap:12px; align-items:center; cursor:pointer; padding:16px 4px; list-style:none; }
  .set > summary::-webkit-details-marker { display:none; }
  .set > summary::after { content:"›"; color:var(--muted); font-size:20px; line-height:1; transition:transform .15s; }
  .set[open] > summary::after { transform:rotate(90deg); }
  .set > summary .sub { margin-left:auto; text-align:right; }
  .set .in { padding:0 4px 22px; }
  .set h3 { font-size:14px; margin:20px 0 2px; font-weight:600; }
  .set h3:first-child { margin-top:0; }
  #aiCfgOut { font-family:ui-monospace,SFMono-Regular,Menlo,monospace; font-size:12px; min-height:110px; }
  #sharesOut .item { filter:blur(5px); transition:filter .15s ease; user-select:none; }
  #sharesOut .item:hover, #sharesOut .item:focus-within { filter:none; user-select:text; }

  .bar { position:fixed; left:50%; bottom:18px; transform:translateX(-50%); background:var(--ink); color:#fff; padding:10px 16px; border-radius:20px; display:none; align-items:center; gap:10px; flex-wrap:wrap; justify-content:center; box-shadow:0 12px 32px rgba(0,0,0,.22); z-index:10; max-width:94vw; }
  .bar.show { display:flex; }
  dialog { border:none; border-radius:18px; padding:22px; max-width:min(520px,92vw); max-height:86vh; overflow:auto; color:var(--ink); background:var(--card); box-shadow:0 24px 80px rgba(40,25,10,.35); }
  dialog::backdrop { background:rgba(42,37,33,.45); }
  dialog .row { margin-top:18px; justify-content:flex-end; }
  #dropHint { position:fixed; inset:10px; z-index:60; display:flex; align-items:center; justify-content:center; border:3px dashed var(--accent); border-radius:24px; background:rgba(250,247,242,.94); font-size:22px; pointer-events:none; }
  @media (max-width:600px) { .wrap { padding:18px 14px 120px; } header { margin-bottom:18px; } h2 { font-size:22px; } .keys { display:none; } .bar { border-radius:16px; left:12px; right:12px; transform:none; bottom:10px; padding:10px 12px; } #wisdomBtn, #failedBtn, #experienceBtn { display:none; } input[type=text] { min-width:0; width:100%; } }
</style>
`
