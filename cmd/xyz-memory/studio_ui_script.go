package main

// studioScript is the Studio page script, assembled from studioScriptI18N (strings, language, state helpers),
// studioScriptSettings (settings, the next step, questions; studio_settings_ui.go), studioScriptUpdates (sentences to
// keep, studio_updates_ui.go), studioScriptBackup, studioScriptImport (files and notes), studioScriptCosmos and
// studioScriptLogic (the box and the entries, studio_ui_script_logic.go).
const studioScript = studioScriptI18N + studioScriptSettings + studioScriptUpdates + studioScriptBackup + studioScriptImport + studioScriptCosmos + studioScriptLogic

// 候选措辞：本次新增或改过的页面用字（hits、stats、shown、tooBig、dateNote，
// 以及导入后「补上了时间或标题」的提示）都待项目负责人定。
const studioScriptI18N = `<script>
const I18N = {
  zh: {
    title: '{名}',
    sub: '存在这台电脑里，不联网也能用。',
    betaTitle: '这是内测版',
    beta: '请先别把唯一的一份存在这里：这台电脑坏了，或者钥匙丢了，这里的东西就找不回来。坐到这台已登录电脑前的人，都能打开这一页、看到里面的东西。怎么备份：点右上角的「设置」，打开「备份与换电脑」。',
    betaAck: '我知道这是内测，存下',
    betaFirst: '还没存。要先点「我知道这是内测，存下」。',
    cancel: '先不',
    more: '设置',
    hero: '把不想再讲第二遍的话，放在这里。',
    note: '写一句，或找一句…',
    keys: '边打边找 · ⌘/Ctrl+回车 存下',
    recent: '最近存的',
    otherWords: '没有这几个字，换个说法可能是这几条',
    alsoOther: '没有你要的？换个说法，也可能是这几条',
    mixed: '没有整句对得上的，下面几条可能沾边。要记下它，点「存到这台电脑里」。',
    noneHere: '在筛选的范围里没有。',
    filterOff: '不筛选了，全部找',
    newToMe: '以前没说过类似的。要记下它，点「存到这台电脑里」。',
    olderBtn: '再往前看',
    older: n => '只列了最近 ' + n + ' 条。更早的，写几个字就能找，或用「筛选」选日期。',
    filter: '筛选',
    filterOn: '筛选（开着）',
    actsOf: s => '这条能做什么：' + s,
    pickShort: '选中，一起复制',
    today: '今天',
    kept: '存好了。',
    already: '这句以前存过，没有重复存。',
    notKeptYet: '这是在找，还没存。要记下它，点「存到这台电脑里」。',
    dropHint: '松手就放进来',
    moveIn: '从另一台电脑搬过来',
    exportQ: '怎么拿到以前和 ChatGPT、Claude 聊过的记录？',
    exportHow: 'ChatGPT：设置 → 数据管理 → 导出数据。\nClaude：设置 → 隐私 → 导出数据。\n它们会发一封邮件给你，点里面的链接，下载一个压缩包。不用解开，整个拖到这一页上就行。\n（菜单名字可能会变，以它们页面上的为准。）',
    stopBtn: '关闭',
    stopTitle: '关闭记忆室：正在写的东西会先写完',
    stopped: '已关闭',
    stopConfirm: '要关闭本机记忆室吗？正在导入的会先写完再关。关了以后，这个页面就打不开了，要重新启动才能再用。',
    stopFail: '没关成：',
    // 候选措辞，待项目负责人定：stopNoIcon 和 icon 开头的几句（中英各一）。
    stopDraft: '框里还有一段没存的字，关掉就没了。想留下：先点「先不」，再点「存到这台电脑里」。\n\n',
    stopNoIcon: '桌面上还没有放图标。想下次双击就回来：先点「先不」，再到「设置 → 桌面图标」里放一个。\n\n',
    iconAsk: '明天怎么回来？这一页关掉以后，今天的链接就打不开了。在桌面放一个图标，以后双击它就能进来。',
    iconAdd: '在桌面放一个图标',
    iconRemove: '拿掉桌面图标',
    iconWait: '正在弄…系统要是问能不能访问桌面，请点允许。',
    iconReady: n => '桌面上有「' + n + '」图标了。下次回来，双击它就行。',
    iconLinux: ' 双击后系统要是问怎么打开，选「执行」（Execute）；要是没反应，右键点它，选「允许启动」（Allow Launching）。',
    iconOld: '桌面上的图标指着程序以前的位置，双击可能打不开。先拿掉它，再重新放一个。',
    iconTaken: n => '桌面上已经有一个叫「' + n + '」的文件，不是这里放的，没有动它。想放图标，先把它改名或挪走，再重新打开这一页。',
    iconTemp: '这个程序现在在一个临时位置运行，放了图标明天也会失效，所以先不放。请把程序挪到固定的文件夹（macOS：拖进「应用程序」），从那里打开，再回来放图标。',
    iconFail: '没弄成，桌面上的东西没有动：',
    stopNoReply: '没连上本机记忆室，不确定有没有关掉。请回到启动它的地方看一眼。',
    connectAITitle: '接上以后，AI 能先来这里查，不用你重讲。数据存在本机；你让 AI 读到的内容会发给那家 AI 服务。',
    copyAICfg: '用 Claude 桌面版等：复制配置',
    // 候选措辞：claudeCode 开头的几句（中英各一）。
    claudeCode: '用 Claude Code：复制一行命令',
    aiCfgNext: '接下来，Claude 桌面版这样贴：\n1. 打开 Claude 桌面版的「设置 → 开发者（Developer）→ 编辑配置（Edit Config）」。\n2. 先把那个文件复制一份留着，再打开它，把上面这段贴进去保存。里面已经有 mcpServers 的，只加 "xyz-memory" 那一段。\n3. 退出 Claude 桌面版再打开，对它说「搜一下我的记忆」。\nCursor 等别的工具，贴进它们自己的 MCP 配置文件，步骤一样。',
    aiCfgCopied: '已复制。',
    aiCfgManual: '没能自动复制，请手动全选上面这段复制。',
    who: { user: '我', assistant: 'AI', note: '笔记' },
    claudeCodeCopied: '已复制。打开终端（Mac：按 ⌘+空格，输入「终端」，回车；Windows：在开始菜单里输入 PowerShell，回车），粘贴，按回车。再新开一个 Claude Code 窗口，对它说「搜一下我的记忆」。以前接过旧版的，这一行会换成新的；没接过的，它会先说一句「找不到」，不要紧。这个程序的文件以后别挪动，挪了要重新接。',
    claudeCodeManual: '没能自动复制，请手动选中上面这一行复制，粘贴到你自己的终端。',
    keyWizTitle: '每一份默认打码，防旁人偷看；点一下或把鼠标移到某一份上才显示。抄在纸上分开放，只在这一页显示。',
    genShares: '生成 3 份恢复份额',
    verifyShares: '验证能否恢复钥匙',
    drop: '放进文件',
    noteLabel: '写一句，或找一句',
    aiCfgLabel: 'MCP 配置 JSON（只读，可复制）',
    shareALabel: '恢复份额 A',
    shareBLabel: '恢复份额 B',
    forgeNameLabel: '卡带名',
    forgeTextLabel: '因果内容，每行一条',
    cartLabel: '选择卡带',
    cosmosLabel: '要追溯的节点名或 ID',
    emptyNote: '框里还是空的，先写点内容再保存。',
    pick: s => '选中这条：' + s,
    save: '存到这台电脑里',
    cosmosTitle: '因果卡带（给懂电脑的人）',
    cosmosNone: '还没有装',
    starterCart: '装载示范卡带',
    forgeToggle: '铸造 .xyz 卡带',
    forgeMount: '铸造并挂载',
    forgeDl: '铸造并导出 .xyz',
    forgeNamePh: '卡带名（如 physics / clinic / family）',
    forgeTextPh: '每行一条因果：起点 -> 终点 | 机制说明 | 来源（或直接粘贴 16 列标准 TSV）',
    installCart: '安装 .xyz 卡带',
    cosmosPh: '输入任意节点名或 ID，离线追溯完整因果链…',
    trace: '追溯因果链',
    dateFromLabel: '起始日期（按入库时间）',
    dateToLabel: '结束日期（含当天）',
    ctxLabel: '命中处前后各留多少字',
    ctxOpts: ['前后各 100 字', '前后各 200 字', '前后各 400 字', '整条全文'],
    dateNote: '日期：ChatGPT/Claude 导出的记录按它写下的时间算，其余按入库（卷封存）的时间算；旧版本存的记录没有时间。',
    aroundBtn: '看前后',
    aroundOne: s => '看这条前后的记录：' + s,
    backBtn: '回到搜索结果',
    thisOne: '这条',
    confirmed: d => d + '说过还算数',
    timeUnknown: '时间不明',
    showFull: '展开全文',
    showSnippet: '收起',
    shown: (n, total) => '只显示前 ' + n + ' 条，最像的在前；想看别的，把词写具体些，或用「筛选」选日期。',
    undated: n => '另有 ' + n + ' 条旧记录没有时间，没列入日期窗。',
    aroundNote: '它前后存的几条',
    all: '全部',
    empty: '没找到。换个说法再试，或者多打一两个词。',
    sampleBtn: '用一句示例',
    sampleText: '今天很累，但我还是温柔地走完了这一天。',
    trustBtn: '现场验真',
    trustTitle: '现场验真',
    trustClose: '关闭',
    trustRecheck: '重新验真',
    trustChecking: '正在用本机钥匙逐卷打开核对…',
    trustOK: '✅ 每一卷都能用这把钥匙完整打开，内容哈希对得上',
    trustFail: (n, names) => '⚠️ 有 ' + n + ' 卷打不开：' + names + '。先别再写入，先把这个目录整个备份一份。',
    trustNoRead: '⚠️ 没能读到记忆目录。先别再写入，先看看目录还在不在。',
    trustLocal: '本机：Studio 只在本机回环地址上开，不往外发。',
    trustNotLocal: '⚠️ 这个 Studio 没有只开在本机，请先关掉，再用默认方式重新打开。',
    trustMcpNote: '你若把 MCP 接给某个 AI，它搜到的内容会交给那家服务。',
    trustCipher: c => '算法：' + c,
    trustVols: (a, b) => '能打开的卷：' + a + ' / ' + b,
    trustRecs: n => '记忆：' + n + ' 条',
    trustRecsUnknown: '记忆条数：这次没数成（有卷打不开）',
    trustStatsErr: '⚠️ 每一卷都打得开，但有记录在两卷里对不上，这次没数成。先别再写入，先把这个目录整个备份一份。',
    trustRecsConflict: '记忆条数：这次没数成（有记录两份对不上）',
    trustAt: t => '核对时刻：' + t,
    trustErr: e => '现场验真暂时不可用：' + e,
    copy: '复制选中的内容',
    wisdom: '复制成经验摘要',
    failed: '复制成避坑摘要',
    experience: '复制成经验卡（表格）',
    clear: '取消勾选',
    forgetOne: s => '忘记这条：' + s,
    forgetAsk: s => '要忘记的是这一条：「' + s + '」\n\n',
    forgot: n => n > 0 ? '已忘记 ' + n + ' 条。' : '没有找到这一条，可能已经忘记过了。',
    allCarts: n => '全部卡带 (' + n + ' · 自动匹配)',
    stats: (v, t) => '库里共 ' + t + ' 条',
    hits: n => '找到 ' + n + ' 条',
    // 候选措辞，待项目负责人定：hiddenCopy、receiptsUnreadable 两句（中英各一）。
    hiddenCopy: names => '旧卷 ' + names + ' 里还留着已忘记的内容，不显示。要彻底清掉：在终端运行一次 xyz-memory search 加上那句里的一个词，它会给出整条 forget 命令，照着运行；这会永久删除、没法撤销；想找回这句，请在框里亲手再写一遍。',
    receiptsUnreadable: '删除回执（forget-receipts.xyze）读不出来，没能核对有没有已忘记的内容。',
    noReceiptNote: '\n\n不留回执的提醒：没有回执，库就认不出这条。以后如果这一卷更早的旧副本（备份、整夹拷贝）放回库里，这条会重新出现，而且不会有提示。',
    resaved: '这句之前忘掉过，现在按你的意思重新记下。',
    blockedForgotten: n => n + ' 条之前忘掉过，这次拖进来的没有带回；想记回哪一句，请在框里亲手写一遍。',
    sel: n => '已勾选 ' + n + ' 条',
    // 候选措辞：importing、notOffice、savedCopy 几句（中英各一）。
    importing: '正在存…',
    // 候选措辞：lost 到 repeated 几句（中英各一）。
    lost: '没连上记忆室：打开它的那个窗口可能关了。这一页还没存的字只在这里，先别关这一页。请重新打开记忆室（双击桌面图标，或用原来的办法），把字复制过去再存。',
    notSaved: '没存上，字还在框里。',
    notDone: '没连上记忆室，不知道有没有做成。重新打开后再搜一次看看。',
    forgetBtn: '忘记',
    forgetting: '正在忘掉…',
    allOfIt: n => '（这一整条共 ' + n + ' 字，会一起删掉）\n\n',
    stillFound: (q, n) => ' 搜「' + q + '」还有 ' + n + ' 条，在下面。',
    repeated: n => '另有 ' + n + ' 条是重复导入的，合并显示，没有删。',
    emptyFile: '这个文件是空的，没有东西可存。',
    unsureForgotten: n => '有 ' + n + ' 条没能和以前的删除记录全部核对完；看到忘掉过的，请再忘一次。',
    notOffice: '现在还不收 PDF、Word、Excel 这类文件，先没有存。请在原来的程序里「另存为」纯文本（.txt）再拖进来，或直接复制文字贴到框里。',
    notText: '这像是一段音频、图片或视频，现在还存不了原声，先没有存。',
    tooBig: n => '这个文件太大：Studio 一次最多收 ' + n + ' MB（zip 约 ' + Math.floor(n * 0.74) + ' MB），先没有存，原文件没动。怎么办：把它放进一个文件夹，在终端用 xyz-memory import-folder 导入（zip 可以直接放进去，不受这个限制；README 里有写法，钥匙和库的路径要换成你自己的）。',
    forgotten: (n, hits) => '这句已删除。库里还剩 ' + n + ' 条；再搜这句：' + hits + ' 条' + (hits ? '（别的来源里还存着一模一样的一句）' : '') + '。',
    cartOk: d => '验签通过并已热插拔卡带：' + d.name + '.xyz（' + d.nodes + ' 节点 / ' + d.edges + ' 边，Merkle ' + String(d.root_merkle_hex || '').slice(0, 12) + '）'
  },
  en: {
    title: '{NAME}',
    sub: 'Kept on this computer. Works without the internet.',
    betaTitle: 'This is a beta',
    beta: 'Please do not keep your only copy of anything here yet: if this computer breaks or the key is lost, what is here cannot be recovered. Anyone sitting at this logged-in computer can open this page and see what is inside. To back up, press Settings at the top right, then "Back up and move".',
    betaAck: 'I understand this is a beta, save it',
    betaFirst: 'Not saved yet. First press "I understand this is a beta, save it".',
    cancel: 'Not now',
    more: 'Settings',
    hero: 'Put here what you do not want to explain twice.',
    note: 'Write something, or find something…',
    keys: 'Finds as you type · ⌘/Ctrl+Enter saves',
    recent: 'Saved lately',
    otherWords: 'Not in these words; it may be one of these',
    alsoOther: 'Not what you want? Said in other words, it may be one of these',
    mixed: 'Nothing holds all of it; these may touch on it. To keep it, press "Save on this computer".',
    noneHere: 'Nothing within the filter.',
    filterOff: 'Drop the filter, look everywhere',
    newToMe: 'You have not said anything like this before. To keep it, press "Save on this computer".',
    olderBtn: 'Show earlier ones',
    older: n => 'These are the latest ' + n + '. For earlier ones type a few words, or pick dates under Filter.',
    filter: 'Filter',
    filterOn: 'Filter (on)',
    actsOf: s => 'What you can do with: ' + s,
    pickShort: 'Select, to copy together',
    today: 'Today',
    kept: 'Saved.',
    already: 'You saved this before; it was not stored twice.',
    notKeptYet: 'This only looks; nothing is saved yet. To keep it, press "Save on this computer".',
    dropHint: 'Let go to bring it in',
    moveIn: 'Bring it from another computer',
    exportQ: 'How do I get my past chats out of ChatGPT and Claude?',
    exportHow: 'ChatGPT: Settings, Data controls, Export data.\nClaude: Settings, Privacy, Export data.\nThey send you an email with a link to a zip file. No need to unpack it: drop the whole file on this page.\n(Menu names may change; go by what their page says.)',
    stopBtn: 'Close',
    stopTitle: 'Stop Studio safely: anything being written is finished first',
    stopped: 'Stopped',
    stopConfirm: 'Stop Studio? An import that is running is finished first. After that this page stops working until you start Studio again.',
    stopFail: 'Not stopped: ',
    stopDraft: 'There is unsaved text in the box; closing loses it. To keep it: press Not now, then save it on this computer.\n\n',
    stopNoIcon: 'There is no icon on your desktop yet. To come back with a double-click next time: press Not now, then add one under Settings, Desktop icon.\n\n',
    iconAsk: 'How do you come back tomorrow? Once this page is closed, today\'s link stops working. Put an icon on your desktop, and a double-click brings you back.',
    iconAdd: 'Put an icon on my desktop',
    iconRemove: 'Remove the desktop icon',
    iconWait: 'Working… If the system asks about access to your desktop, allow it.',
    iconReady: n => 'The "' + n + '" icon is on your desktop. Double-click it to come back.',
    iconLinux: ' If the system asks what to do with it, choose "Execute"; if nothing happens, right-click it and choose "Allow Launching".',
    iconOld: 'The icon on your desktop points to where the program used to be, so it may not open. Remove it, then add a new one.',
    iconTaken: n => 'There is already a file called "' + n + '" on your desktop that was not put there from here; it was left alone. To add the icon, rename or move that file, then open this page again.',
    iconTemp: 'The program is running from a temporary place, so an icon would stop working tomorrow and none is offered. Move the program to a permanent folder (macOS: drag it into Applications), open it from there, then add the icon.',
    iconFail: 'That did not work; nothing on your desktop was changed: ',
    stopNoReply: 'Could not reach Studio, so it is not certain it stopped. Please look at the place where you started it.',
    connectAITitle: 'Once connected, your AI can look here first, so you need not explain things again. Data is stored on this device; what you let the AI read is sent to that AI service.',
    copyAICfg: 'For Claude Desktop and others: copy the config',
    claudeCode: 'For Claude Code: copy one command',
    aiCfgNext: 'Next, for Claude Desktop:\n1. Open Settings, Developer, Edit Config in Claude Desktop.\n2. Keep a copy of that file, then open it, paste the text above and save. If it already has mcpServers, add only the "xyz-memory" part.\n3. Quit and reopen Claude Desktop and say "search my memory".\nFor Cursor and other tools, paste it into their own MCP config file in the same way.',
    aiCfgCopied: 'Copied.',
    aiCfgManual: 'Could not copy by itself: select all of the text above and copy it.',
    who: { user: 'me', assistant: 'AI', note: 'note' },
    claudeCodeCopied: 'Copied. Open a terminal (Mac: press ⌘+Space, type Terminal, Enter; Windows: type PowerShell in the Start menu, Enter), paste it and press Enter. Then open a new Claude Code window and say "search my memory". It replaces the connection of an older version; if there was none, it first says it found nothing, which is fine. Do not move this program afterwards, or connect again if you do.',
    claudeCodeManual: 'Could not copy by itself: select the line above, copy it and paste it into your own terminal.',
    keyWizTitle: 'Each share is blurred against onlookers; click, tap or hover one to show it. Write them on paper and keep them apart; they are shown only on this page.',
    genShares: 'Generate 3 Shares',
    verifyShares: 'Verify Recovery',
    drop: 'Add files',
    noteLabel: 'Write something, or find something',
    aiCfgLabel: 'MCP config JSON (read-only, copyable)',
    shareALabel: 'Recovery share A',
    shareBLabel: 'Recovery share B',
    forgeNameLabel: 'Cartridge name',
    forgeTextLabel: 'Causal edges, one per line',
    cartLabel: 'Choose cartridge',
    cosmosLabel: 'Node name or ID to trace',
    emptyNote: 'The box is empty. Write something first, then save.',
    pick: s => 'Select: ' + s,
    save: 'Save on this computer',
    cosmosTitle: 'Causal cartridges (for tech-savvy helpers)',
    cosmosNone: 'None yet',
    starterCart: 'Load Starter Cartridge',
    forgeToggle: 'Forge .xyz Cartridge',
    forgeMount: 'Forge & Mount',
    forgeDl: 'Forge & Download .xyz',
    forgeNamePh: 'Cartridge name (e.g. physics / clinic / family)',
    forgeTextPh: 'One causal edge per line: From -> To | Mechanism | Source (or paste 16-col TSV)',
    installCart: 'Install .xyz Cartridge',
    cosmosPh: 'Enter any node name or ID to trace its verified causal chain offline…',
    trace: 'Trace Chain',
    dateFromLabel: 'From date (by time saved)',
    dateToLabel: 'To date (inclusive)',
    ctxLabel: 'Characters kept around each hit',
    ctxOpts: ['100 characters each side', '200 characters each side', '400 characters each side', 'Whole text'],
    dateNote: 'Dates: records from a ChatGPT or Claude export use when they were written; the rest use when they entered the vault (volume sealed); records saved by older versions have no time.',
    aroundBtn: 'Nearby',
    aroundOne: s => 'Show records next to: ' + s,
    backBtn: 'Back to results',
    thisOne: 'This one',
    confirmed: d => 'still held ' + d,
    timeUnknown: 'time unknown',
    showFull: 'Show full text',
    showSnippet: 'Collapse',
    shown: (n, total) => total + ' matches, showing only the first ' + n + '; for others use a more specific word, or pick dates under Filter.',
    undated: n => n + ' older records have no time and were left out of the date window.',
    aroundNote: 'What was saved right before and after it',
    all: 'All',
    empty: 'Nothing found. Try another way of saying it, or a word or two more.',
    sampleBtn: 'Use an example',
    sampleText: 'Today was tiring, but I got through it gently.',
    trustBtn: 'Check now',
    trustTitle: 'Check on this computer',
    trustClose: 'Close',
    trustRecheck: 'Check again',
    trustChecking: 'Opening every volume with your key on this computer…',
    trustOK: '✅ Every volume opens fully with this key and its content hashes match',
    trustFail: (n, names) => '⚠️ ' + n + ' volume(s) will not open: ' + names + '. Do not write more yet; back up this whole folder first.',
    trustNoRead: '⚠️ Could not read the memory folder. Do not write more yet; check that the folder is still there.',
    trustLocal: 'Local: Studio listens on this computer\'s loopback address only and sends nothing out.',
    trustNotLocal: '⚠️ This Studio is not limited to this computer. Close it and reopen it the default way.',
    trustMcpNote: 'If you connect an AI through MCP, what it searches is handed to that service.',
    trustCipher: c => 'Cipher: ' + c,
    trustVols: (a, b) => 'Volumes that open: ' + a + ' / ' + b,
    trustRecs: n => 'Memories: ' + n,
    trustRecsUnknown: 'Memory count: not counted this time (a volume will not open)',
    trustStatsErr: '⚠️ Every volume opens, but a record differs between two volumes, so nothing was counted. Do not write more yet; back up this whole folder first.',
    trustRecsConflict: 'Memory count: not counted this time (a record differs between two volumes)',
    trustAt: t => 'Checked at: ' + t,
    trustErr: e => 'Check unavailable for now: ' + e,
    copy: 'Copy selected',
    wisdom: 'Copy as lesson summary',
    failed: 'Copy as pitfall summary',
    experience: 'Copy as experience card (table)',
    clear: 'Clear selection',
    forgetOne: s => 'Forget: ' + s,
    forgetAsk: s => 'You are about to forget: "' + s + '"\n\n',
    forgot: n => n > 0 ? 'Forgotten: ' + n + '.' : 'Not found. It may already be forgotten.',
    allCarts: n => 'All Cartridges (' + n + ' · Auto)',
    stats: (v, t) => t + ' in the library',
    hits: n => n + (n === 1 ? ' match' : ' matches'),
    // Candidate wording (待项目负责人定): hiddenCopy, receiptsUnreadable.
    hiddenCopy: names => 'Old volume ' + names + ' still holds forgotten content; it is not shown. To clear it for good, run xyz-memory search with a word from it in a terminal; it prints the whole forget command to run. This deletes permanently and cannot be undone. To get the sentence back, write it again by hand in the box.',
    receiptsUnreadable: 'The deletion receipt (forget-receipts.xyze) could not be read, so forgotten content was not checked.',
    noReceiptNote: '\n\nNo-receipt note: with no receipt the vault cannot recognise this memory. If an earlier copy of this volume (a backup or a folder copy) is put back later, it comes back, with no warning.',
    resaved: 'You had forgotten this one before; it is saved again now, as you asked.',
    blockedForgotten: n => n + ' forgotten note(s) were not brought back by the dropped file; to save one again, write it yourself in the box.',
    sel: n => n + ' selected',
    importing: 'Saving…',
    lost: 'The memory room does not answer: the window it runs in may have been closed. Text you have not saved exists only on this page, so keep it open. Open the memory room again (the desktop icon, or however you usually do) and copy the text over.',
    notSaved: 'Not saved; the text is still in the box.',
    notDone: 'The memory room did not answer, so it is unknown whether this was done. Open it again and search once more.',
    forgetBtn: 'Forget',
    forgetting: 'Forgetting…',
    allOfIt: n => '(the whole entry, ' + n + ' characters, is deleted)\n\n',
    stillFound: (q, n) => ' Searching "' + q + '" still finds ' + n + ', below.',
    repeated: n => n + ' more were imported twice; shown once, nothing deleted.',
    emptyFile: 'This file is empty; there is nothing to save.',
    unsureForgotten: n => n + ' could not be checked against every old deletion record; if you see something you had forgotten, forget it again.',
    notOffice: 'PDF, Word, Excel and similar files are not supported yet, so nothing was saved. Save it as plain text (.txt) in its own program and drop that in, or copy the text into the box.',
    notText: 'This looks like audio, an image or a video. Voice recordings cannot be stored yet, so nothing was saved.',
    tooBig: n => 'This file is over the ' + n + ' MB Studio takes at once (about ' + Math.floor(n * 0.74) + ' MB for a zip). Nothing was saved and your original is untouched. Put it in a folder and import it in a terminal with xyz-memory import-folder (a zip can go in as is; see the README).',
    forgotten: (n, hits) => 'Deleted. ' + n + ' left in the vault; searching this sentence again finds ' + hits + (hits ? ' (an identical sentence is still stored from another source)' : '') + '.',
    cartOk: d => 'Verified & hot-plugged ' + d.name + '.xyz (' + d.nodes + ' nodes / ' + d.edges + ' edges, Merkle ' + String(d.root_merkle_hex || '').slice(0, 12) + ')'
  }
};
let lang = (function() {
  try { const s = localStorage.getItem('xyz_lang'); if (s === 'zh' || s === 'en') return s; } catch {}
  return (navigator.language || 'zh').toLowerCase().startsWith('zh') ? 'zh' : 'en';
})();
let activeSrc = '', aroundId = '', selected = new Set(), forgetVersion = 0;
let iconInfo = {}; // what the server last said about the desktop icon
let studioStopped = false; // set once the server confirmed it is stopping
let betaAck = false; // page memory only: asked again every time the page opens (RED P0-2)
const $ = id => document.getElementById(id);
const T = () => I18N[lang];
const brief = s => { s = String(s || '').replace(/\s+/g, ' ').trim(); return s.length > 30 ? s.slice(0, 30) + '…' : s; };

function applyLang() {
  const t = T();
  document.documentElement.lang = lang === 'zh' ? 'zh-CN' : 'en';
  document.title = t.title;
  $('tTitle').textContent = t.title;
  $('moreBtn').textContent = t.more;
  $('stopStudioBtn').textContent = studioStopped ? t.stopped : t.stopBtn;
  $('stopStudioBtn').title = t.stopTitle;
  $('tHero').textContent = t.hero;
  $('tSub').textContent = t.sub;
  $('note').placeholder = t.note;
  $('note').setAttribute('aria-label', t.noteLabel);
  $('saveBtn').textContent = t.save;
  $('drop').textContent = t.drop;
  $('tDropHint').textContent = t.dropHint;
  $('tKeys').textContent = t.keys;
  $('tExport').textContent = t.exportQ;
  $('tExportHow').textContent = t.exportHow;
  $('sampleBtn').textContent = t.sampleBtn;
  $('filterBtn').textContent = t.filter;
  $('olderBtn').textContent = t.olderBtn;
  $('dateFrom').setAttribute('aria-label', t.dateFromLabel);
  $('dateTo').setAttribute('aria-label', t.dateToLabel);
  $('ctxSel').setAttribute('aria-label', t.ctxLabel);
  Array.from($('ctxSel').options).forEach((o, i) => { o.textContent = t.ctxOpts[i]; });
  $('dateNote').textContent = t.dateNote;
  renderIcon();
  $('tConnectAI').textContent = t.connectAITitle;
  $('copyAICfgBtn').textContent = t.copyAICfg;
  $('claudeCodeBtn').textContent = t.claudeCode;
  $('aiCfgOut').setAttribute('aria-label', t.aiCfgLabel);
  renderBackup();
  $('tKeyWiz').textContent = t.keyWizTitle;
  $('genSharesBtn').textContent = t.genShares;
  $('verifySharesBtn').textContent = t.verifyShares;
  $('shA').setAttribute('aria-label', t.shareALabel);
  $('shB').setAttribute('aria-label', t.shareBLabel);
  $('vA').setAttribute('aria-label', t.shareALabel);
  $('vB').setAttribute('aria-label', t.shareBLabel);
  $('tCosmosTitle').textContent = t.cosmosTitle;
  $('starterCartBtn').textContent = t.starterCart;
  $('forgeToggleBtn').textContent = t.forgeToggle;
  $('forgeMountBtn').textContent = t.forgeMount;
  $('forgeDlBtn').textContent = t.forgeDl;
  $('forgeName').placeholder = t.forgeNamePh;
  $('forgeName').setAttribute('aria-label', t.forgeNameLabel);
  $('forgeText').placeholder = t.forgeTextPh;
  $('forgeText').setAttribute('aria-label', t.forgeTextLabel);
  $('installCartBtn').textContent = t.installCart;
  $('cosmosCart').setAttribute('aria-label', t.cartLabel);
  $('cosmosTarget').placeholder = t.cosmosPh;
  $('cosmosTarget').setAttribute('aria-label', t.cosmosLabel);
  $('cosmosBtn').textContent = t.trace;
  $('copyBtn').textContent = t.copy;
  $('wisdomBtn').textContent = t.wisdom;
  $('failedBtn').textContent = t.failed;
  $('experienceBtn').textContent = t.experience;
  $('clearBtn').textContent = t.clear;
  applySettingsLang();
  renderWaiting(true);
  renderAI();
  updateBar();
}

`
