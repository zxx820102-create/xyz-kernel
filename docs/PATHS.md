# Who starts where · 从哪开始

This page holds the role table that used to sit on the README front page. 这张按角色的导航表原来在 README 首屏，现在挪到这里。

Install commands and which release has which command: see the top of [README.md](../README.md). 安装命令与各版本有哪些命令，以 README 首屏为准。

## Choose Your Path (Humans & AI Agents)

| Who You Are | Start in 30 Seconds | What You Get Immediately |
| :--- | :--- | :--- |
| **Everyday User (No Coding)** | Verify only: save the single file [verifiers/web/xyz-browser-verifier.html](../verifiers/web/xyz-browser-verifier.html) (it lives in the `verifiers/web/` folder, not the repo root) and double-click it; it works offline. To keep memory: pick one file from the table in [Download a ready-made program](../README.md#download-a-ready-made-program) and run it in a terminal, for example `./xyz-memory-darwin-arm64 start`. Builds up to alpha.2 have no `start` or `key-split`, so do not use them | Drag-and-drop encrypted local memory vault & offline verification, no Go install needed |
| **Developer (can run Go)** | Install [Go ≥ 1.22](https://go.dev/dl/), then `go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@main && xyz-memory start` (the binary lands in `$(go env GOPATH)/bin`) | The newest code, same Studio |
| **Daily AI User (ChatGPT / DeepSeek / Kimi / Claude / Cursor / Antigravity / Grok)** | Launch `xyz-memory start` or paste the 5-line local MCP config from the README | Search across all platforms locally, keep your continuity when switching AI apps |
| **AI Coding Agent** | Read [llms.txt](../llms.txt) + [AGENTS.md](../AGENTS.md), then run `make next` and `./bin/xyz-hyper hotspot` | Claim a conflict-free isolated worktree task and self-certify via `make evidence` |
| **Chain explorer** | After `make build`, run `./bin/xyz-hyper chain human-reach kernel/chain/testdata/human.tsv --links kernel/chain/testdata/human-links.tsv` ([synthetic examples](../kernel/chain/README.md#human-reach)) | Check which human-related endpoints the root can reach in mode B and compare with the old parent links |
| **Domain / Team Builder (Fork)** | Fork this repo, build your domain UI or adapter while keeping `.xyz` v2.0 & `.xyze` compatibility | Full autonomy locally + clean upstream PRs via sanitized Wisdom Capsules |
| **Security Auditor / Systems Engineer** | Run `make ci-local` and `bash scripts/family_handoff.sh` | Reproducible proof of zero external deps, 4-language tamper checks, fuzzing, and crash recovery |
| **Non-Technical Contributor** | Join GitHub **Discussions**, translate docs, or test `/sanctuary` usability | Help shape calm, humane, accessible digital sovereignty for everyone |


## 你是谁？选一条最顺手的路径进入

| 你的角色与意图 | 30 秒直接做什么 | 你会立刻得到什么 |
| :--- | :--- | :--- |
| **普通人 / 不会写代码** | 只想验真：单独保存 [verifiers/web/xyz-browser-verifier.html](../verifiers/web/xyz-browser-verifier.html) 这一个文件（在仓库的 `verifiers/web/` 文件夹里，不在根目录），双击即可离线打开。想留住记忆：按[下载现成程序](../README.zh-CN.md#下载现成程序)里的对照表下载一个文件，在终端里运行它，例如 `./xyz-memory-darwin-arm64 start`。alpha.2 及更早的包没有 `start` 和 `key-split`，请不要用 | 不用装 Go，本机打开网页就能拖入笔记、加密保存与验真 |
| **会写代码的人** | 装好 [Go ≥ 1.22](https://go.dev/dl/)，运行 `go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@main && xyz-memory start`（程序会装到 `$(go env GOPATH)/bin`） | 用最新源码，同一个记忆室 |
| **AI 重度用户（ChatGPT / DeepSeek / Kimi / Claude / Cursor / Antigravity / Grok）** | 跑 `xyz-memory start` 拖入导出记录，或在本地客户端贴入 README 里的 5 行 MCP 配置 | 跨平台加密记忆随时秒搜，换模型不失忆，一键复制交接摘录（复制前请自己再看一遍） |
| **AI 智能体 / 编程 Agent** | 先读 [llms.txt](../llms.txt) 与 [AGENTS.md](../AGENTS.md)，再跑 `make next` 与 `./bin/xyz-hyper hotspot` | 秒级领到不撞车的隔离工作树任务，自动避开噪音热点，靠 `make evidence` 自证 |
| **查传导链的人** | 先 `make build`，再运行 `./bin/xyz-hyper chain human-reach kernel/chain/testdata/human.tsv --links kernel/chain/testdata/human-links.tsv`（[合成示例](../kernel/chain/README.md#human-reach)） | 看正典 B 图从根能到哪些人步终点，对照旧表沿上条回到 Z0 的结果 |
| **想 Fork 造行业版 / 团队中 XYZ** | Fork 本仓，按自己行业定制界面或适配器，底层继续沿用 `.xyz` v2.0 与 `.xyze` 协议 | 自主演化不卡壳，好方法提炼成脱敏经验胶囊通过 PR 反哺大 XYZ |
| **安全研究员 / 系统架构师** | 直接跑 `make ci-local` 与 `bash scripts/family_handoff.sh`，抽查源码与 4 语言篡改对拍 | 不用听宣传，亲自在本地复现全部反例、模糊测试与零依赖安全边界 |
| **非技术共建者 / 星际疗愈同行者** | 前往 GitHub **Discussions** 提真实体验反馈、翻译其他语言首页、试用 `/sanctuary` 极简静室 | 帮这套底座真正做到普通人好用、温暖、有尊严 |

