# Changelog

All notable changes to `xyz-kernel` are documented here.

## [Unreleased]

### 新增
- **每天拿一条旧的问你：还算数吗**（`daily_ask.go`，候选措辞）：改了主意却没记下，以后就找不对，所以每天最多问一条你自己至少三天前记下的短话，先问像打算、像近况的。点「还算数」，以后搜到它会写着哪天确认过，AI 也看得到（`STILL HELD on …`）；点「改主意了」，写下现在的说法，以后先看到新的；点「今天先不问」，过一周再说。确认过的，隔一个月、两个月、四个月再问。聊天记录和长文件不问。「设置」里能关，也写着问过几条、改了几条。回答锁着存在库旁边，只记编号和日子，不记原话；换电脑不带过去。忘掉一条，它的回答也一起删。
- **换个说法也找得到**（`near_words.go`、`word_sense.go`，记忆室页面）：打「芫荽」，当时说的是「香菜」；打「善款」，说的是「捐款」。以前找不到，现在能。靠约五百组日常说法的词表（由没看过考题的人写），和一份公开的词向量（五万四千个中文词，意思相近的挨在一起；ConceptNet Numberbatch，CC BY-SA 4.0，见 NOTICE），都在本机算，不联网。打的词都对上了的，「换个说法」收成一行；整句问、只靠零碎的字撞上的，照字面和照意思合成一张单子，上面写明「没有整句对得上的，下面几条可能沾边」。两份考卷都是三方互不通气出的（`TestOtherWordsExam`，`make readings` 重算）。存心避开原话的那份，120 件：只打一个词，按字找 45 件，现在 92 件；随手几个字 57 → 110；整句问（只列十条）2 → 98。照自然样子问的那份，150 件：127 → 142、133 → 148、134 → 147；混进三千多条真实的话当干扰，是 139、143、143。没参与写的人另编过 20 件存心避开原话的，找到 12 到 15 件，所以别指望十拿九稳；没说过的事，它也常会给几条沾边的。程序大了约 1 MB；三万条的库，每次找约 0.1 秒，粘进很长一段会到几秒。只在页面上用，AI 和命令行照旧。
- **记忆室整页重做：一个框，一次只提一件事**（`studio_ui*.go`、`studio_settings_ui.go`、`studio_cosmos_ui.go`，候选措辞）：以前功能一块块往上堆，存了 14 条的人打开它，眼前是 2164 个字、90 个能点的东西，找东西的框离顶 767 像素。现在只有一个框：边打边找以前说过的；想记，点「存到这台电脑里」；打的是一整句、又找到旧说法时，旧的那条旁边直接有「改主意了」，点开就是你刚打的这句。同样 14 条：886 个字、18 个能点的，框离顶 126 像素。每条只露原话和日子，能做的事点「⋯」才出来；提醒一次只有一件（放图标 → 备份 → 抄钥匙 → 接 AI），正在打字时不插话，可以「以后再说」；其余都收进「设置」，每行写着现在什么情况。文件可以拖到页面任何地方；第一次打开会告诉你怎么从 ChatGPT、Claude 拿到以前的记录；备份文件拖进来会带你去还原。弹出来问的话，按钮上写的就是要做的事；撤不回的，默认停在「先不」上。页面上能点的东西有测试守着上限（`studio_quiet_page_test.go`）。
- **AI 经 MCP 搜到的记忆带时间**（`cmd/xyz-memory/mcp_search.go`，候选措辞）：导出里有时间的标 `written`；没有的只标 `saved`（存进来的时间），并写明 `saved` 不能用来判断哪句更新：今天导入的旧日记也是「今天存的」。以前库里存着时间，交给 AI 时丢了。不加参数、不放宽上限（每次 10 条、每次连接 100 条不变）。
- **告诉 AI 这份记忆怎么用**（同上）：`initialize` 返回 `instructions`，工具说明也补了大半同样的话：按字词匹配，请把问题和几种同义说法放进同一次查询；0 条不等于没说过；两句都有 `written` 时以较晚的为准；回答要带上那句话的日期，别把旧打算当成现状；AI 自己存不了，别说「我记住了」，本人说了新的事或改了主意，就在同一次回复里递一句（见下一条）；搜出旧条目时会再提醒一次。AI 照不照做，取决于那家 AI。库是空的会直说。
- **AI 提一句，你点了才存**（`cmd/xyz-memory/mcp_propose.go`、`proposals.go`、`studio_updates.go`，候选措辞）：你改了主意，AI 可以拟一句「原来……现在……」递到记忆室，你看过、可以改字，点「存下」才进库，点「不要」就删掉。递来的话单独加密放在 `vault/.xyz-proposals/`，搜索、统计、导出都看不到；一次连接最多递 10 句，最多等 20 句。以前 MCP 一个字都递不进来。
- **搜到旧的，先看到现在算数的**（`updates.go`）：改主意的那句话最后一行写着「（日期 改定，取代 id:…）」。以后命令行、记忆室、AI 搜到旧的那条，都会把现在算数的排在前面，旧的标上「后来改了」。它就是一条普通笔记，旧版程序照样能读，压缩、换电脑也不丢。记忆室里每条结果都有「改主意了」，不接 AI 也能用。忘掉旧的那条时，会告诉你还有哪句话里写着它。难的小考里 25 件改主意的事（编的；假定每次改口当下都记了一句、连上了旧的那条）：能找到现在算数的从 5 件变 25 件，旧说法没有一件再被当成还算数（`TestRecallExamWhenChangesWereKept`）。拖进来的 .txt、粘贴的笔记就算末行写成一样，也不算改主意（自带编号的 `xyz.memory.v1` 文件例外：那是搬家用的，导入前先确认来路）。
- **看得见 AI 来过几次，一键暂停**（`ai_access.go`）：记忆室显示 AI 今天来查过几次、最近一次什么时候来（只记次数，不记内容；只有用记忆室给的配置接上的才有记录）；点「暂停 AI 读取」，已经连着的 AI 也立刻读不到（v1.0.0-alpha.6 和更早的程序不认这个开关）。由程序拦，不靠叮嘱 AI。能改这台电脑上文件的程序仍可以绕过它。
- **每个 MCP 工具都标明会不会改东西**（`mcp_search.go`）：读的标「只读」，递话的标「不破坏」。以前只有删除交接工具标了；按 MCP 规范，不标就默认「会改动、可能有破坏性」，客户端可能因此多弹一次确认。
- **搜索小考**（`cmd/xyz-memory/recall_exam_test.go`、`testdata/changed_mind*.jsonl`）：70 件合成小事，量「现在的说法有没有被搜出来」。容易的 30 件（改口时说清改了什么），多种说法一起搜找到 27 件。难的 25 件（「国庆去云南」→「机票退了，订了青岛的房子」）只找到 5 件，另有 18 件只翻出过时的那句：按字搜连不起来，这是还没解决的问题。没改过主意的 15 件找到 13 件。数字往下掉就红。题目少、全是合成的，只用来比较改前改后，不代表真实库的命中率。
- **Claude 桌面版扩展包**（`scripts/package_mcpb.py`、`release.yml`）：以后的发布多出 `XYZ-Memory.mcpb`，双击就能把本机记忆接进 Claude 桌面版，不用手写配置；Windows ARM 用 `XYZ-Memory-Windows-arm64.mcpb`。它能搜、能递一句话，往里存仍要你在记忆室里点。官方校验工具通过，Linux 上解包真跑过；真的 Claude 桌面版、macOS、Windows 上还没试过。
- **备份、换电脑、把两台电脑合起来，都在网页上点**（`studio_backup.go`、`studio_restore.go`）：记忆室顶上的「备份」会写明上次是哪天（没备份过也会说）。点一下下载一个加密文件，里面没有钥匙；抄钥匙的向导也在这里。到新电脑或另一台电脑上，填任意两份恢复份额、选这个文件，就合进来：只加不删，用那台电脑自己的钥匙重新锁好，两边忘掉过的都不带回来。以前两台电脑钥匙不同，没有任何办法合。备份过以后，打开页面不用再点「我知道这是内测」。终端的 `suitcase restore` 不写 `--key/--dir` 时，就还原到 `start` 会打开的位置。
- **一次能拖几个文件**（`studio_ui_script_import.go`）：以前拖两个只存第一个、第二个不声不响没存。现在逐个存、逐个说明结果。老式中文编码（GBK、UTF-16）的 .txt 能读了；PDF、Word、Excel 会说明现在还不收、怎么办，不再说「像是音频」。
- **怎么接 AI，写在页面上**：Claude Code 一行命令（在真的 Claude Code 上接通过），Claude 桌面版三步；以前只给一段 JSON。
- **第二天双击就能回来**（`cmd/xyz-memory/launcher_icon.go`、`studio_icon.go`，候选措辞）：记忆室里多了「在桌面放一个图标」（macOS、Windows、Linux）。本人点了才放，不覆盖同名文件，能一键拿掉；图标里只有「打开这个程序」，没有口令和钥匙。关闭页只留一句「下次怎么回来」。`key-split` 说清打出来的三行是什么、放哪里、怎么恢复。Linux 上用鼠标真的双击走过一遍；macOS、Windows 真机还没人试过。

- **许愿的人第二天回得来**（`xyz-hyper app`，`cmd/xyz-hyper/warm_return.go`、`warm_app_ui.go`，候选措辞）：许完愿当场说「放好了」、谁看得到、怎么回来；重启后同一浏览器打开原地址就能进（30 天没来过要重新登录，`--forget-browsers` 全部作废，只限本机）；自己的愿在最上面，有回应显示原话，没有就写「还没有人回应」。愿仍只存在这台电脑上，别的电脑上的人要点对点同步后才可能回应。
- **许愿页第二批**（`xyz-hyper heal`、`app`，候选措辞）：heal 里「只给自己」的愿现在读得回来（只有写下它的那个浏览器读得到；终端用 `heal --list-private`）；「撤回」先问一句；没关又开一次，给出原来那条能用的链接；heal 也能 30 天内直接回来；费解的词换成平常话；两页都能切中英文。

### 修正与变更
- **换新电脑、合两台电脑，更像把原来的搬过去**（`receipt_moved.go`、`ingest.go`、`studio_restore.go`）：从备份合进来的笔记，留着原来入库的日子，以前全变成合并那天；另一台电脑上忘掉过的，以后在这台再导入聊天导出也照样挡住，以前会回来；两台各自导过同一份聊天、编号不同的，「改主意」合过来还认得。那台的删除记录只在导入时挡，不会藏掉这台本来就有的。v1.0.0-alpha.6 仍能打开这样的库、在里面忘掉一句（它自己导入时不认另一台的记录）。
- **请没参与的人当陌生人用了一遍新页面，照着改**：存完立刻接着打的字、改主意时又回大框续写的字，不再被清掉；回车只是找，每次都说「还没存」；筛选开着没找到，说「在筛选的范围里没有」，不再说「以前没说过」；钥匙要照着纸把任意两份打回来、验过，才算抄好；手抄时中间留了空格也认；日期选反了自动换过来。
- **合并备份不看先后**（`receipt_moved.go`、`ingest_apart.go`）：先合新备份再合旧备份，忘掉的也不回来；两台都用 v1.0.0-alpha.6 导过 Claude、旧编号撞在一起的，以前整个合不进去，现在合得起来，一句不少、一句不多。
- **照着「主人天天用」走了一遍，把会丢字、会误会的地方改掉**（`studio_ui_script*.go`、`studio_backup*.go`、`studio_session.go`、`mcp_connect.go`、`mcp_open.go`，候选措辞）：打开记忆室的窗口关了、网页还开着时，点「存」以前一直停在「正在存…」，现在说没存上、字还在框里；只存了备份、没抄钥匙，按钮写「钥匙还没抄」；忘记一条长的，先给你看搜到的那句和整条有多少字，忘完说那个词还剩几条；忘掉「改主意」的那句，会说旧的又算数了；两份一样的合起来显示，写明「没有删」；同时双击两次只开一个；浏览器打不开时给一条能走通的办法；接过旧版的 Claude Code，那一行命令会换成新的；程序在临时位置运行时先不给连接配置；只装扩展的人对 Claude 说「打开我的记忆室」就能进去；「这是内测」那一问，点「存」时就地问，点「确定」接着存，不用翻回页顶再点一遍（仍是每次打开都问，直到存了备份、抄了钥匙）。
- **和别的词一起搜时，单个汉字也能搜到了**（`cmd/xyz-memory/han_term.go`）：库里按两个字两个字切词，「猫 口味」里的「猫」以前对不上「猫换粮了」。命令行、Studio、MCP 都生效；连着写的长词（猫头鹰）不会被拆成单字。
- **一条记忆的正文不能再冒充另一条**（`mcp_search.go`）：正文里换行后写「- [chatgpt | user | …」，以前在交给 AI 的结果里看着像另一条记录；现在正文的后续各行都缩进。
- **记忆室首页那张「这是内测版」卡片点掉以后，备份钥匙的入口不再一起消失**（`studio_ui*.go`）。
- **换新电脑恢复钥匙，说明里补上最容易栽的一步**（`recovery.go`）：新电脑上只要先打开过一次程序，就会生成一把新钥匙挡住旧的。现在写明「恢复完再打开；已经打开过就先把新钥匙改名」，报错也这么说。
- **反复导入越来越新的聊天导出，每句只留一份，忘掉的不回来**（`import_seat.go`、`import_known.go`、`import_receipts.go`）：以前导一次新的就整库翻倍、忘掉的原样回来，Claude 导出偶尔整份导不进。现在认平台自己的对话号和消息号；alpha.5、alpha.6 写的旧库和旧的删除回执也认，库里旧记录的编号不动，alpha.6 仍能打开。个别认不准：旧版 Claude 记录里，整段只有一句「你好」这类短话的对话，可能多一份或少一份。
- **已经翻倍的旧库，打开时两份当一份看**（`twins.go`）：对话、时间到秒、说话人、来源、正文都一样的才算同一条。不删任何东西；忘掉时两份一起忘。
- **长文件存成多条，不再悄悄丢掉**（`long_notes.go`）：超过 512 KB 的笔记以前整篇不存、也不说；短一些的整篇算一条，搜什么都命中它。现在超过三千字就按段落、标题切成小条；改过再导，只加改动附近的几条。旧版整篇存过的，再导不会又存一遍，忘掉的也不回来。`import-folder` 会说清哪些文件没存、里面还有几个文件夹没进去。
- **AI 一次搜索不再被长回答撑爆**（`mcp_read.go`）：长的条目先给命中处的一段，标明 PART；AI 要看全文再用 `xyz_memory_read` 读，只限这次搜到过的那几条。
- **AI 能替你把记忆室打开**（`mcp_open.go`）：只装了 Claude 桌面版扩展包的人，不用另外下载也能打开记忆室；口令不经过 AI。
- **有一个文件打不开时，说清是哪一个**（`vault_cache.go`）：记忆文件夹里混进别的钥匙锁的、或没同步完的一卷，记忆室以前整页空白，像全丢了。现在写明文件名、别的记忆都还在、挪开它就好。
- **问句里的「什么、怎么、上次、来着」不再当搜索词**（`han_term.go`）：以前「我对什么过敏」会先搜出一堆带「什么」的句子。
- **复制给别的 AI 的摘录带上日期和标题**，被取代的那条会标明；整行复制恢复份额（带 `Share #1:`）也认；记录旁边的 `user/assistant/note`、卷名换成「我 / AI / 笔记」。
- **浏览器没能打开时会说出来**（`open_browser.go`）：以前双击图标、浏览器没起来，窗口仍写「正在用浏览器打开」。
- **换成新版后，双击打开的就是新版**（`studio_session.go`）：旧版的记忆室还开着时，以前会直接打开旧的那个页面。
- **macOS 双击包写明要 macOS 13 或更新**（`scripts/package_desktop.py`）：以前写 12，程序本身的最低要求是 13。
- **关闭前提醒没存的字；不在默认位置的库，不再给一条会打开别的库的命令**（`studio_shutdown.go`）。
- **Windows 双击包不再把带口令的链接打在窗口里**（`scripts/package_desktop.py`）：macOS、Linux 包本来就不打，Windows 的 `Start-XYZ.bat` 漏了同一个开关。

### 已知、还没改
- `compact` 之后，自己不带时间的记录（手记、部分旧导入）的 `saved` 时间会变成压缩那天。把原来的时间写进记录会让旧版程序在某些情况下打不开库，所以这次没做。

## [1.0.0-alpha.6] - 2026-12-21

本版包含 v1.0.0-alpha.5 之后合入 main 的 PR：#2、#34、#35、#36、#37、#38、#39、#40、#41、#42、#43、#45、#48、#56、#60（`git log v1.0.0-alpha.5..origin/main --merges` 逐个核过，合入到提交 38d2dbb）。桌面双击包（PR #46）还没合入，不在本版。发布包由 `.github/workflows/release.yml` 在推 `v*` 标签时构建；从源码构建需要 Go ≥ 1.26（`go.mod`）。下面按 PR 号标出每一条的来源。

### 新增
- **搜索带前后文、日期窗口、相邻记录**（#34，接替未合入的 #31）：详见下面「Search with context」一节。
- **导入不用选来源**（#60，`cmd/xyz-memory/import_onebox.go`、`studio*.go`、`main.go`）：Studio 首页去掉了「这段内容来自哪里」的下拉框。拖进来的文件按内容认：ChatGPT 官方导出（`.json` 或 `.zip`）和 Claude 官方导出能认出，导入完成后提示「认出是 X 的导出，共 N 条」；认不出的当作笔记存（`.jsonl` 按行）。直接粘贴或手打的文字一律存成一条笔记，不去猜它像不像导出。命令行 `import-folder` 的 `--source` 改成可不填，不填就按内容认，原来的写法照样能用。以前手动选过来源存下的内容，再导入同一个文件时按「同一份文件、同一角色、同一段文字」对上，不会多出一份（`import_crosssource_test.go`）。搜索页按来源筛选的按钮保留（那一处是看的，不是填的）。
- **短 ID 能直接用**（#56，`cmd/xyz-memory/id_prefix.go`、`forget_shortid.go`）：搜索结果里显示的是 ID 前 12 位（`id:f377cb4faf26`）。`forget`、`show`、`search --around` 现在认这种短 ID（8–64 位十六进制，开头的 `id:` 可带可不带）：库里恰好对上一条才用这一条；对上多条就列出候选（最多 10 个）、什么都不做；一条都对不上就写「库里没有这个 ID」。`forget` 的预览多显示完整 ID，在终端里还显示原文开头 40 个字（管道或文件里不显示原文）。`drop --id` 仍要写完整 64 位。命令参数写错时，只打印这个命令自己的用法并说明错在哪（原来是整页帮助）；不认识的命令或没写命令仍打整页帮助。
- **DeepSeek、Kimi、通义千问（Qwen）的导出转换器**（#38，`scripts/memory/memory_import.py`）：`--source deepseek|kimi|qwen`，Python 标准库，只读你明确列出的文件。只用合成样本测过，没有用真实导出验证。这三家请走这个转换器（先 `--emit` 再交给 `xyz-memory import`）；`xyz-memory` 自己的 Studio 拖入和 `import-folder` 里没有针对这三家的识别。
- **开发者命令**（`xyz-hyper`，不是普通使用要用的）：`xyz-hyper contract continuity <handoff.json>`（#41，`kernel/contract/continuity.go`）：同一段对话有多份长短不同的存档时，给出 confirmed / needs_confirmation / needs_recheck / cancelled 四种状态，请求的行范围超出存档长度时报「被截断」，不再悄悄取最后一行；只给建议，不改数据。`xyz-hyper twin [--json]`（#43）：只读自检，要在 `xyz-kernel` 仓库里运行，查 import 环、两个命令是否都在、样例钥匙拆分与恢复、样例保留计划；任一项失败退出码 1，在仓库外运行退出码 2 并说明没有做任何检查。

### 修正与变更
- **forget 之后不复活：回执命中就藏**（#48，`cmd/xyz-memory/forget_*.go`）：已忘记的 ID 只要和库目录里 `forget-receipts.xyze` 的回执对上，读（search、stats、show、list、merge、导出、MCP、Studio）时就不显示，不管它出现在库目录顶层的哪一卷或备份里；会告诉你对那个 ID 再运行 `forget` 能把旧卷里的那份永久清掉（预览和提示都先写明「会永久删除、没法撤销」）。你自己亲手 `remember`（或 Studio 的笔记框）已忘记的那一句，会重新存下并撤掉这条的回执行（其余回执不动）；批量 import、拖进来的文件和 `import-folder` 带不回已忘记的条目，并提示怎么亲手记回。`--no-receipt` 照实说明：没有回执就没有东西记着这条，之后更早的旧副本放回库里它会回来，而且没有提示。
- **搜索同分时顺序固定**（#35，`cmd/xyz-memory/multivol.go`、`search_window.go`）：分数高的在前；同分按时间新→旧（记录自己有 `time` 就用它，否则用卷封存时间；两样都没有的排最后），再按 ID 升序。命令行、Studio、MCP 共用同一个比较。以前同分记录的先后每次可能不同。
- **（#42）导入 ChatGPT / Claude 官方导出时保留时间、对话标题、会话**（`cmd/xyz-memory/direct_parsers.go`、`records.go`；坑 PIT-S1221-02）：记录多了三个可选键 `time`（UTC，精确到秒）、`title`、`conv`，只有导出里真有才写，不猜；同一段对话按写下的先后排。`id` 的算法没变。日期窗和同分排序对有 `time` 的记录按它自己的时间算，没有的仍按卷封存时间。搜索结果带 `title`、`conv`。
- **（#42）重导同一个文件会给旧记录补上时间和标题**：同一 id 的两份只要六个固定键相等、可选键不互相矛盾就合并；补的内容写进一个新卷，旧卷不动；Studio 回报 `enriched`。六个固定键对不上仍报冲突。
- **（#42）Studio 和 `import-folder` 认 ChatGPT 官方 `.zip`**（`export_zip.go`；PIT-S1221-04/05）：只解出 `conversations*.json`，条目 ≤ 10 万、单个文件 ≤ 128 MB、合计 ≤ 1 GB（按实际读到的字节算）。Studio 单次上限 8 → 64 MB，超限回 413 并写明上限和命令行办法；`import-folder` 不再悄悄跳过大文件。
- **（#42）搜索页一直说「命中 N 条」、封顶时明说「只显示前 N 条」，统计行写成「库里共 N 条」**（PIT-S1221-06）。接口里 `total` 仍是库里总条数（界面统计行、来源标签、空库提示在用），`matched` 是命中数。Studio 结果行显示对话标题；`import-folder` 补了时间会印 `enriched=N`。
- **（#42）新导出（同一批对话、多了新的）不再整次导入失败**：同 id 的两份只差来源哈希或对话标题（平台上改过名）时算同一条，留先入库的那份哈希和标题；时间、正文对不上仍报冲突，报错现在中英都写明怎么办。同一段对话里、来自同一份导出的带时间记录，「看前后」按时间排（老记录补上时间后也一样；同一段对话被整份再存过一遍时，两份各排各的、各自连贯）；同一秒内的提问和回答按时间的小数部分排，存的时间仍只到秒。Studio 拦下超限文件时，页面会取一条带真实钥匙和库路径的命令给你复制，命令开头是正在运行的程序的绝对路径（不依赖它在不在 PATH 里）。
- **（#37）装完回来更不容易卡住（陌生人走查 PIT-S1221-01／09／10／13／14，候选措辞）**：`scripts/install.sh` 在安装目录不在 PATH 时，按 SHELL 往 `~/.zshrc`／`~/.bashrc`／`~/.bash_profile`／`~/.profile` 末尾追加带标记的两行（先备份、不重复；fish 写自己的 `conf.d` 文件），写明加在哪、怎么撤回；`XYZ_NO_MODIFY_PATH=1` 可关；读写不了或目录名含引号就只打印命令。`start` 打印的备份钥匙命令改用完整路径，并说明窗口要开着、下次再运行一次 `start`（旧链接作废）；Studio 401 页先教回终端；`start`／`studio` 新增 `--port`（自己选的端口被占就拒绝，默认端口被占时说清换了哪个）；README 安装段拆成三步并教怎么打开终端。未做：`start` 仍占着前台窗口。

### Search with context, date windows and neighbours（#34）
- new `xyz-memory search WORDS [--from D --to D | --month YYYY-MM] [-c CHARS] [-n N]` and `search --around ID -k N` (terminal only, like `show`/`find`); Studio's `/api/search` takes the same `context/from/to/month/around/k`, highlights hits with `<mark>` and keeps `text` whole. A date means the record's own `time` when it has one (kept by #42 from ChatGPT/Claude exports), otherwise when it entered the vault (the volume's sealed time in its name), not when it was first written; records with neither (alpha.2/3 volumes) are reported as left out of a date window, never guessed. MCP search is unchanged (mainline limits only: 10 per call, short queries refused; no new parameters).

### 已知限制
- **带 `time`/`title`/`conv` 的卷，旧版 xyz-memory 和 `scripts/memory/memory_import.py` 读不了**（旧版只认六个键）。要退回旧版，先别导入 ChatGPT/Claude 导出，或留一份旧版的备份。`memory_import.py` 仍不写时间。
- 导出里的对话序号每次可能变：新对话排在前面再导出时，整份导出会再存一遍（同一句话在库里有两条，搜索结果成对出现）。id 里含序号，不能改，否则补不了老记录的时间；ChatGPT 导出是否新对话在前，还没用真导出核过。
- 冻结的心钥格式说明书（`docs/vault/`）写的是外层容器，没有规定里面每条记录的键，所以不受影响；记录键的约定在 `cmd/xyz-memory/records.go`。
- 对话标题还不参与搜索，只随结果显示。
- `--no-receipt` 的删除没有回执，旧卷放回后会复活（见 #48 一条）；库目录子文件夹里的卷用 `show --in` 点名读时不核回执。
- #38 的三家转换器只用合成样本测过；`xyz-memory` 自己的 Studio 拖入和 `import-folder` 没有针对这三家的识别，请用转换器。

### 文档与内部
- **文档**：对外说法降调、只写能验的，愿景段落移到 `docs/ROADMAP-2030.md`（开头注明是想法不是承诺），补致谢、「已知的不足」和用任意 2 份恢复码还原钥匙的步骤，搜索说法改为中文或英文关键词搜索、不是跨语言（#36）；`docs/RELEASE-RULER.md` 发版尺子，并清掉 3 处注释里的个人名字（#39）；`docs/STUDIO-PREVIEW.md` 与合成数据的 Studio 截图（#40）；INSTALL 里的最新版本说法改到本版。
- **内部，没有行为变化**：`heal_portal` 的 HTTP 部分与命令行/终端读取拆成两个文件（#45）；CI 里 `actions/setup-node` 从 4 升到 7（#2）。

## [1.0.0-alpha.5] - 2026-12-21

v1.0.0-alpha.4 标签（2026-12-19，提交 b441e39）存在，但 GitHub Releases 上没有它的发布包。它带来的内容原写在 [Unreleased]，现归入本版末尾「来自 v1.0.0-alpha.4 标签」一节，随 alpha.5 第一次进入发布包。本版包含 alpha.3 之后合入 main 的 PR #6–#30、#32；PR #31（搜索上下文片段、日期窗、`--around`）仍未合入，不在本版。发布包由 `.github/workflows/release.yml` 在推 `v*` 标签时构建，产物含 `xyz-memory-<平台>` 和同字节的短名 `xyz-<平台>`。从源码构建需要 Go ≥ 1.26（`go.mod`）。

### 新增
- **短名 `xyz`**（#32，`cmd/xyz-memory/main.go`、`scripts/install.sh`、`.github/workflows/release.yml`）：同一个程序按 argv[0] 以 `xyz` 或 `xyz-memory` 启动都能用，帮助里写用户实际敲的名字；`--version`、MCP serverInfo、配置目录仍叫 `xyz-memory`。release 多出同字节的 `xyz-<平台>`。`install.sh` 装好后，只在 `xyz` 没被占用（PATH 里的程序或悬空链接、能认出的 alias/函数/abbr）时建 `xyz -> xyz-memory` 链接，不加 `-f`；`XYZ_NO_SHORT_NAME=1` 跳过。`install.ps1` 不建 `xyz.exe`。
- **一行安装**（#26、#7，`scripts/install.sh`、`scripts/install.ps1`）：POSIX sh，只走 https，按 `SHA256SUMS.txt` 校验 SHA-256；不设 `XYZ_VERSION` 时取 GitHub API 列表第一条 release（含预发布）。目标处已有不同的 `xyz-memory` 就停下、不动它；逐字节相同则保持原样；加 `--force` 才替换，替换前把原文件留成 `xyz-memory.bak-<UTC 时间>`；链接和文件夹不替换。探测已有程序的 `--version` 最多等 5 秒（#7）。
- **`remember` / `add`**（#19，`cmd/xyz-memory/remember.go`）：从命令行存一条笔记，走和 Studio 笔记框相同的路径；`-` 从标准输入读。
- **`--version` / `version`**（#7 新增，#19 起与 `help`、`-h`、`<命令> --help` 一样退出 0 并打印到标准输出）。
- **`forget`**（#9、#19、#23，`cmd/xyz-memory/forget*.go`）：不加 `--yes` 只显示这条和警告、说明没删、非 0 退出；加 `--yes` 删除并报删了几条；默认在库目录的 `forget-receipts.xyze` 留删除回执（ID 与时间的带钥校验值，不含正文），`--no-receipt` 不留，`--verify-receipt` 核对；整卷原子重封，删到 0 条的卷整卷收掉、不留空卷（#23）。Studio 每条搜索结果有带确认框的忘记按钮（#20），忘记后显示还剩几条并重搜（#23）。
- **心钥格式说明书与测试向量**（#30，`docs/vault/HOW-TO-OPEN.md`、`docs/vault/vectors.json`）：冻结字节布局，Go 与 Node WebCrypto 两套独立核对，两端写死必测集合；生产代码未改，`go.mod` 升到 `go 1.26`。
- **Studio 双击启动器（内测）**（#29，`cmd/xyz-memory/launcher.go`）：`install-launcher --beta` 在 macOS 桌面放一个启动器，不加 `--beta` 不装；终端不打印口令；首屏去掉过头的话；先点「我知道这是内测」才能存。
- **`scan-garbled`**（#23）：只读列出看起来是二进制被当成文字存下的条目，不删。
- **xyz-hyper**：ATOM1 记忆原子记录与 `atom check`（#22，`kernel/atom/`）；Ring-0 seed/proof/retention 契约，retention 只作建议（#16，`kernel/contract/`）；本机愿圈界面与照实的隐私措辞（#15）；链的六类关系旁表（#11，`kernel/chain/rel.tsv`）与三批冻结金样登记（#13、#17、#18）；说法词表检查并入仓库（#12，`docs/claim-terms.tsv`、`xyz-hyper gate`）。

### 修正与收紧
- **`key-recover` 写盘前先试解**（#25，`cmd/xyz-memory/recovery.go`）：用恢复出的钥匙对库试解；一卷都打不开就提示两份里至少有一份可能抄错、非 0 退出、不写钥匙文件；目标 `--key` 已存在（或无法确认不存在）就拒绝；新增可选 `--dir`。此前抄错一个字符仍可能退出 0 并写出错钥匙。
- **MCP 照实与上限**（#27，`cmd/xyz-memory/mcp_limits.go`、`forget_mcp.go`）：去掉对外不照实的「不上传」类说法（能力卡去掉 `zero_cloud_upload`/`local_only`，Studio 效率报告去掉写死的 `cloud_bytes_uploaded:0`）；搜索词少于 2 个字直接拒绝，每次最多 10 条，每个会话最多 100 条不同记录；删除须本人在本机确认：只有同时设 `XYZ_MCP_ALLOW_FORGET=1` 和 `XYZ_MCP_AUDIT_LOG` 才出现删除交接工具，它只把步骤交给人，拒收 `no_receipt`，审计日志多进程加锁；`remember`/`start` 首次生成钥匙时提醒备份。
- **Studio**：校验本机 Host，能力信息改由带口令的 `GET /api/capabilities` 提供，MCP 配置指向运行中的程序与当前库（#8）；`/api/import` 只收同源 `application/json`，导入区可用键盘和读屏操作（#20）。
- **拒收非文字输入**（#23，`cmd/xyz-memory/nontext.go`）：Studio 与文件夹导入遇到音频、图片、视频等二进制会说明并拒收，不再存成乱码；文件夹导入报跳过了几个。
- **seed `Decode` 参数与分片长度校验、模糊测试**（#14）；`mcp.go` gofmt（#6）；Studio 认证/JSON 辅助函数去重，行为不变（#10）。

### 测试
- **旧库与无障碍守护**（#24）：把 alpha.2、alpha.3、alpha.4、main 格式的样例库钉成测试夹具（测试钥匙、内容虚构），改动后读不出就失败，含旧库上 `forget`；Studio 读屏名、键盘可达、无外连、对比度静态测试，主色 #b85d3b→#ae5737 以达到 WCAG AA 4.5:1，补 7 个控件的中英 aria-label。

### 文档
- README 首屏产品先行、名字两层、`llms.txt`、`CONTRIBUTING.md`、`DATA-LICENSE.md`、`LICENSE` 补全文（#28）；README 普通人安装路与链读数改现算（#21）；README、`llms.txt` 的版本与命令说法按本版改写。

### 来自 v1.0.0-alpha.4 标签（原 [Unreleased]）
- **Conflict-Free Sync & Cached BM25 Recall (`cmd/xyz-memory/`)**: Switched multi-volume naming to immutable `vol-<UTC>-<hash>.xyze` chunks for conflict-free iCloud/Syncthing/Dropbox sync, added in-process file-fingerprint vault caching with incremental reload and BM25 bilingual ranking, and enabled zero-flag `xyz-memory mcp` (defaulting to `start`'s vault) with configurable `limit` (capped at 10 per call since #27) and O(1) `xyz_memory_stats`.
- **Security, Fuzzing & Release Hardening**: Added Studio HTTP security headers (`CSP`, `X-Frame-Options`, `X-Content-Type-Options`, `Referrer-Policy`, `Cache-Control: no-store`), dismissible key-backup reminder in Studio UI, 3 new fuzz targets for `cmd/xyz-memory` (`FuzzParseDirectInput`, `FuzzRecoverKey2Of3`, `FuzzHandleMCPRequest`), `linux/arm64` & `windows/arm64` release artifacts, `scripts/install.sh` SHA-256 verified installer, and `make bench` performance benchmark target.
- **ADR 0005 Cosmic Chain `.xyz` v2.0 Capsule Bridge (`cmd/xyz-hyper/chain_capsule.go`)**: Added `xyz-hyper chain pack <src.tsv> --out <cosmos.xyz>` and `xyz-hyper chain verify <cosmos.xyz>` plus transparent `.xyz` v2.0 capsule input across all `chain` query commands (`reach`, `gaps`, `cuts`, `frontier`, `spectrum`, `path`, `dag`, `human-reach`), enforcing fail-closed outer SHA-256, Merkle root, strict 3-entry (`edges.tsv`/`nodes.tsv`/`manifest.json`), and byte-for-byte dual-table rebuild verification.
- **Dual-Ark MCP, Bilingual Global Studio, Zero-Terminal Cartridge Forge & 2-of-3 Key Wizard (`cmd/xyz-memory/`, `examples/cartridges/`)**: `xyz-memory mcp` supports `--cosmos <cosmos.xyz>` and auto-discovers read-only ADR 0005 causal cartridges (`cosmos.xyz` + `capsules/*.xyz`) to expose fail-closed verified `xyz_cosmos_reach` and `xyz_cosmos_path` (with optional `capsule` selector) alongside private `.xyze` memory; Studio adds auto-detecting **EN / 中文** bilingual UI, 1-click browser-native fail-closed `.xyz` cartridge hot-plug (`POST /api/cosmos/install`), zero-terminal browser `.xyz` cartridge forging & export (`POST /api/cosmos/pack`), browser 2-of-3 GF(256) key backup & dry-run recovery verification (`POST /api/key/split`, `POST /api/key/verify-recovery`), and 1-click globally redacted falsifiable `FailedLesson` negative-knowledge distillation (`POST /api/failed-lesson`, redacting emails, Unix/Windows paths, domestic/international phones, and API secrets); added `examples/cartridges/systems-engineering.tsv` multi-discipline sample cartridge; `xyz-memory start` auto-opens Studio (`--no-open` opt-out); added regression suites to `scripts/regressions.json`.
- **4-Ring Hourglass Poset × Intra-Ring E8 Architecture Guard & Enterprise Ed25519 Signer Allowlist (`cmd/xyz-hyper/ring_guard.go`, `cmd/xyz-memory/signer_policy.go`, `docs/ARCHITECTURE.md`)**: Codified the empirically derived 4-Ring Graded-DAG architecture, wired a zero-dependency Go AST Ring Guard + `cmd/xyz-memory` complexity scan directly into `xyz-hyper doctor --all` and `xyz-hyper gate` (refactoring `cmd/xyz-memory/main.go` and `studio.go` to 0 doctor findings), and added fail-closed Ed25519 trusted-signer allowlisting (`trusted_signers.txt` / `XYZ_TRUSTED_SIGNERS`) for enterprise & peer-reviewed `.xyz` causal cartridges.
- **Modular Kernel Architecture**: Extracted standalone zero-dependency `kernel/gf256` subpackage (Cauchy Reed-Solomon erasure coding) with thin backwards-compatible wrappers in `kernel/reed_solomon_gf256.go`.

## [1.0.0-alpha.3] - 2026-12-19
### Added & Fixed
- **Day-1 UX & Release Gate (`DAY1-1219`)**: 1-word `xyz-memory start`, 2-of-3 GF(256) offline key recovery (`key-split` / `key-recover`), direct ChatGPT/Claude `conversations.json` drag-and-drop parsing, standalone `kernel/trispiral` subpackage, release gate executing README commands against built binaries, and automatic pre-release marking for hyphenated tags.

## [1.0.0-alpha.2] - 2026-12-17
### Added
- **Local Sovereign Memory Studio & Auto Multi-Volume `.xyze` Vaults** (`cmd/xyz-memory/`): Loopback-only (`127.0.0.1`) visual web UI with random HttpOnly session cookies, drag-and-drop import, automatic multi-volume AES-256-GCM sharding (`vol-0001.xyze`, ...), cross-volume search, folder batch import (`import-folder`), 1-click sanitized Markdown handoff excerpts, and 1-click privacy-stripped Wisdom Capsules (`POST /api/wisdom-capsule`).
- **Zero-Dependency Read-Only MCP Stdio Server** (`cmd/xyz-memory/mcp.go`): Plug local encrypted `.xyze` memory directly into Claude Desktop, Cursor, Antigravity, Codex, Windsurf, and any MCP client (`xyz_memory_stats` + `xyz_memory_search`).
- **5-Source Cross-AI Memory Migration Converters** (`scripts/memory/`): Pure Python stdlib converters for ChatGPT, Claude, Codex, Claude Code, and plain text with source-preserving deduplication.
- **Small / Medium / Large XYZ Tri-Spiral Evolution Router** (`kernel/tri_spiral.go`): Privacy-gated, falsifiable wisdom promotion across personal, guild, and universal core tiers with preserved `FailedLessons`.
- **Tamper-Proof Evidence Circuit & Family Oral-History Acceptance Drill** (`scripts/evidence_gate.py`, `scripts/regressions.json`, `scripts/family_handoff.sh`): Enforces mandatory regression execution and source-tree digest stability.
- **Live Limit-Cone Compass & Noise-Filtered Git Hotspot Analyzer** (`kernel/limit_cone_live.go`, `cmd/xyz-hyper/hotspot_git.go`): Live micro-kernel hardware readings plus noise-filtered complexity x churn, temporal coupling, and change amplification analysis.
- **Bilingual Global Front Door & Multi-OS Release Packaging**: Full `README.md` + `README.zh-CN.md`, updated `llms.txt`, GitHub Discussions, Tri-Spiral issue labels, and multi-OS prebuilt `xyz-memory` + `xyz-hyper` release artifacts.

### Fixed & Hardened
- **Independent Multi-Agent Audit Fixes**: Web Crypto Ed25519 signature + gunzip-bomb verification (`verifiers/web/xyz-browser-verifier.html`), in-memory private capsule assembly, stale public wish cache invalidation, concurrent HTTP state races, duplicate evidence self-promotion prevention, durable runtime external receipt idempotency, frozen-ancestor CoW conflict detection, private wish withdrawal after cold restart, CRDT concurrent care offers, exact integer-unit bounty splitting, durable-first WAL publish with mid-log corruption detection, auto-resizing `NanoIndex`, JEPA frozen-baseline drift guardrails, and native Windows ACL / coarse-clock / `listVaultVolumes` fixes (all 3 OSes green on GitHub Actions).

## [0.3.0] - 2026-12-15
### Added
- **Persistent P2P Care Node & Warm Human App** (`kernel/p2p_care_node.go`, `cmd/xyz-hyper/warm_app.go`): Disk-persistent Ed25519 identity, 2-node HTTP/TCP CRDT sync, two-step wish-maker-only gratitude confirmation, Timebank mutual-aid credits, 3-share Loved-Ones Social Key Recovery, and a daylight-ivory everyday human app (`xyz-hyper app`).
- **Multi-Winner Collaborative Care Bounty Escrow** (`kernel/care_bounty_escrow.go`): Upfront escrow lock, flexible multi-helper split payouts, expired 100% refund, and anti-ghosting fair settlement.
- **Humane Commons Exchange** (`kernel/humane_commons_exchange.go`): 0% platform commission 3-party escrow (`Requester <-> Maker <-> Courier`), safe-speed courier time floor, and neighborhood group-buy pooling.
- **Sovereign E2EE Messaging & Exploration Guilds** (`kernel/sovereign_messaging.go`, `kernel/exploration_guild.go`): X25519 PFS 1-on-1 DMs with Burn-After-Read & TTL ("月后即焚"), Group Circles with epoch key rotation on member leave, and Human+AI Exploration Guilds with role division & non-author verification.
- **Live LHI K-Line Dock & 2026–2030 Roadmap** (`cmd/xyz-hyper/lhi_live.go`, `docs/ROADMAP-2030.md`).

## [0.2.0] - 2026-12-15
### Added
- **Planetary Federated Collaboration & CRDT Spiral Merge** (`kernel/federated_merge_mesh.go`, `docs/adr/0002-planetary-federated-collaboration.md`): 1,000 parallel agents across 10 lock-free shard cells in ~1.1ms; mathematically proven Commutative, Associative, Idempotent Small→Medium→Large `SpiralState` CRDT with zero silent data loss (`siblings`).
- **Beyond-Blockchain CALM Hybrid Consensus** (`kernel/sovereign_consensus.go`, `docs/adr/0003-beyond-blockchain-calm-consensus.md`): Agent-Centric Ed25519 Source Chains for 99.9% monotonic activity + deterministic `2f+1` Ed25519 BFT Quorum finality (~3.95ms, 0 PoW energy) + cryptographic Equivocation Fraud Proofs.
- **Calibrated Love & Healing Index (LHI) K-Line Ledger** (`kernel/love_index_ledger.go`): Anti-Goodhart co-signed mutual care, honest bidirectional crisis/war shock telemetry, sublinear damping, and OHLCV candlesticks.
- **Quadratic Care Flow Economy & 13.8Ga Cosmic Commons** (`kernel/care_flow_economy.go`): Quadratic Funding matching, Silvio Gesell circulation demurrage, and falsifiable 13.8-billion-year causal knowledge DAG with retroactive non-author verification rewards.
- **OpenSSF & Global Human/AI Collaboration Standards**: `AGENTS.md`, `GOVERNANCE.md`, `docs/START-HERE.md`, `examples/quickstart`, `security.yml` (`govulncheck` + 0-dep gate + `doctor` 0-warning gate).

## [0.1.0] - 2026-12-15
### Added
- **Universal `.xyz` v2.0 Container Format**: 40-byte constant-time pre-gunzip SHA-256 header, 64 MiB gzip-bomb guard, RFC 9162 length-prefixed 2-level Merkle root, Ed25519 provenance, verified bit-for-bit across Go, Python 3, zero-crate Rust, and Browser JS.
- **Nanosecond Storage & Write-Native Compression**: 16-shard parallel WAL + zero-copy `mmap` index, 0-alloc L1 Bloom lookup, Shannon-entropy write-native compression, AES-256-GCM Golden Encryption Boundary, and Predictive Hebbian Memory hot-read cache.
- **Sovereign Security & Transport**: X25519 Ephemeral PFS + HKDF-SHA256 + anti-replay, Ed25519 UCAN attenuating capabilities with cascading revocation, GF(256) Cauchy Reed-Solomon FEC, and 2-node live TCP Merkle delta sync.
- **Living Nervous System & Evolution**: JEPA latent world model (EMA + VICReg anti-collapse), DNA double-helix XY×XX recombination with epigenetic switching, 4D MAP-Elites quality-diversity archive, and 12D NSGA-II Pareto self-tuning.
- **Cross-OS Engineering**: Clean `cmd/` + `kernel/` + `verifiers/` + `docs/` layout, zero external dependencies, 3-OS GitHub Actions CI (Ubuntu, macOS, Windows), native Go security fuzzing, CodeQL static analysis, and automated 4-platform release workflow.
