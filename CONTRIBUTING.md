# 参与 XYZ · Contributing

欢迎人，也欢迎 AI 助手。XYZ 有两种东西可以参与：**代码**（本仓库，Apache-2.0）和**公共数据**（138 亿年链、人类进展图谱，CC BY-SA 4.0）。个人记忆不属于其中任何一种，不放进仓库。许可细节见 [DATA-LICENSE.md](DATA-LICENSE.md)。

Humans and AI assistants are both welcome. You can contribute **code** (this repository, Apache-2.0) or **public data** (the 13.8-billion-year chain and the human progress atlas, CC BY-SA 4.0). Personal memory is neither, and does not go into the repository.

## 1. 5 分钟跑起来 · Run it in 5 minutes

需要 Git 和 Go ≥ 1.26（`go.mod` 写的是 `go 1.26`），零第三方依赖。Needs Git and Go ≥ 1.26 (`go.mod` says `go 1.26`); no third-party dependencies.

```bash
git clone https://github.com/zxx820102-create/xyz-kernel.git && cd xyz-kernel
go build -o bin/xyz-memory ./cmd/xyz-memory   # 个人记忆工具 / the memory tool
make next                                      # 编译 xyz-hyper，领一张没人领的任务卡 / build xyz-hyper, get one unclaimed task
./bin/xyz-memory start                         # 本机记忆室，会一直运行，按 Ctrl-C 停 / local Studio on 127.0.0.1, runs until Ctrl-C
```

`start` 第一次运行会生成钥匙和库。只想试试的话，用一个临时的 `HOME` 运行，别碰你真正的库。`make next` 会打印任务、要改的文件、隔离工作树和验证命令。

On first run `start` creates a key and a vault; to just try it, run it with a throwaway `HOME` so your real vault is untouched. `make next` prints the task, the files, an isolated worktree and the verify command.

## 2. 第一件事去哪找 · Where to find a first issue

**眼下最想要的四件，都来自真实卡住的地方 · Four things that would help most right now**

1. **让改过的主意找得到 · Find the changed mind.** 「国庆去云南」后来变成「机票退了，订了青岛的房子」：搜「云南」多半只出旧的那句，25 题只找到 5 题。The search still shows people their old plans. Raise the floors in `cmd/xyz-memory/recall_exam_test.go` without lowering any other: `go test -v -run TestRecallExam ./cmd/xyz-memory`.
2. **在你的电脑上双击一次 · Double-click it on your machine（不用写代码 · no code）。** 从下一个发布版起：macOS、Windows 上的桌面图标，和 Claude 桌面版扩展包 `XYZ-Memory.mcpb`，我们都没有真机试过。Tell us where you got stuck with the [friction form](https://github.com/zxx820102-create/xyz-kernel/issues/new?template=human_friction.yml).
3. **用你自己的导出试一次 · Try your own export（不用写代码 · no code）。** DeepSeek、Kimi、Qwen 的转换器（`scripts/memory/memory_import.py`）只用编的样本测过。Run it on yours and report only whether the counts match; never paste the content.
4. **压缩后不丢日期 · Keep dates through `compact`.** 自己不带时间的记录，压缩后「存进来的时间」会变成压缩那天。A fix must keep old releases able to open the vault: an earlier attempt failed exactly there.

别的入口 · Other ways in:

- GitHub 上标了 [good first issue](https://github.com/zxx820102-create/xyz-kernel/issues?q=is%3Aissue+is%3Aopen+label%3A%22good+first+issue%22) 的 issue，例如把 README 首屏译成别的语言（#5）。
- `make next`：从 `TASKS.json` 里挑一张没人领的卡。
- [docs/GOOD-FIRST-TASKS.md](docs/GOOD-FIRST-TASKS.md) 和 [docs/CONTRIBUTE-BY-ROLE.md](docs/CONTRIBUTE-BY-ROLE.md)：按难度、按角色分的任务。
- 不写代码也能参与：核一句原文（见第 4 节）、换一个新手的视角走一遍安装并记下卡在哪、在 Discussions 提真实体验。

## 3. 代码 · Code

### Workflow
1. Fork or create a feature branch from `main` (do not force-push `main`).
2. Keep the shared kernel code OS-agnostic and free of external dependencies (`go.mod` stays pure Go stdlib).
3. Protect privacy: configure a GitHub noreply commit email (`git config user.email "<id>+<user>@users.noreply.github.com"`) and never commit local machine paths, private data, secrets, or compiled binaries. Commit metadata (author, email, message) is public and permanent once pushed, so check it before you push: `bash scripts/privacy_scan.sh --range origin/main..HEAD` (also run by `make privacy` and the `privacy` CI job). If you press "Update branch", "Merge" or edit files on github.com, also tick Settings → Emails → "Keep my email addresses private": those commits use your account email, not your local git config (the check only warns about them, because a PR author cannot fix them).
4. Before choosing where to refactor, inspect live signals with `xyz-hyper evolve` (live Limit-Cone & Pareto compass) and `xyz-hyper hotspot` (noise-filtered complexity × churn & temporal coupling).
5. Run `make verify-all` before opening a Pull Request; that one command is enough (it needs Python 3 and `rustc`; without them, say what you skipped). CI repeats the tests on Linux, macOS and Windows.
6. Independent non-author review is required before merging.

### Private word list (for maintainers)
The `privacy` CI job can also look for private words (people's names, family terms) that must never appear in a public repository. The list itself must never be committed: it lives only in an Actions secret.
1. Write the list to a local file **outside** the repository, one word per line (lines starting with `#` and blank lines are ignored).
2. In the repository on GitHub: Settings → Secrets and variables → Actions → New repository secret. Name it `PRIVACY_WORDS`, paste the file content as the value, save.
3. Re-run the `privacy` job. The log should no longer show "私词检查未启用：未设私词表".
4. To check locally before pushing: `PRIVACY_WORDS_FILE=/path/outside/the/repo/words.txt bash scripts/privacy_scan.sh --tree --range origin/main..HEAD`.

Until the secret exists the job still passes, but it prints "私词检查未启用：未设私词表" in the log and the job summary, so a green check does not mean names were checked. Fork PRs cannot read secrets, so they always show that line. Edit the secret on GitHub only; never paste the words into an issue, PR, commit or workflow file.

### Code Quality Gates
- `xyz-hyper doctor --all` and `xyz-hyper gate` must report **0 findings** across the entire repo (no function CC >= 18, no file > 450 lines, 0 external deps, 0 leaks).
- `bash scripts/deadcode_check.sh` must pass at **0 unreachable functions**.
- `go test -race ./...` must pass on Linux, macOS, and Windows CI runners.
- `.xyz` v2.0 output must verify bit-for-bit identically across Go, Python 3, Pure Rust, and Browser JS.
- New contributions to code are licensed under Apache-2.0 ([LICENSE](LICENSE)).

## 4. 公共数据 · Public data

规则：

1. **先当候选**：任何人提的边或格子，先作为候选公开挂着，不直接进主链。
2. **两位判官**：两位审核者各自判过才落地。两位判官和作者必须是三个不同的提交者；同一个人开的几个账号或几个 AI 只算一个提交者。作者不能审自己的提交。有分歧就留在候选。
3. **可撤回**：每次落地都能用 `git revert` 撤回。
4. **个人记忆不进公共区**：不放任何人的原话、聊天记录、日记、家人信息、联系方式。公共区只收公开来源的事实。
5. **出处只认能核的**：带版本号的公开页面（维基百科 `oldid`）、能解析的 DOI。不收截图、「我听说」和 AI 编的引文。不收「某种情绪能治病」一类说法；医学相关的边要标证据等级。

今天怎么提：用 issue 模板 [verify_cosmos_edge](.github/ISSUE_TEMPLATE/verify_cosmos_edge.yml)，或开 PR。官网等别的入口还没有，开了会写在这里。

[核一条宇宙历史的边](https://github.com/zxx820102-create/xyz-kernel/issues/new?template=verify_cosmos_edge.yml)只需要一句话。先点开维基百科的固定版本，把手指放在连接前因和后果的那几个字上。它真的说前者引出后者吗？只说属于同一类、出现得更早、列在一起，都不足以说明传承。方向反了、名字说得太具体，也值得指出。

表单会公开。请附词条名、带 `oldid` 的版本链接与必要的一句原文，保留限定词，注明维基百科贡献者和 [CC BY-SA 许可](https://creativecommons.org/licenses/by-sa/4.0/)。请把自己的推断和原文分开，说明自己有没有提出过这条连接。没有 GitHub，也可以用[宇宙卷里的提问](https://zxx820102-create.github.io/xyz-portal/cosmos.html#ask-ai)自己对照原页。

**从候选到已核**要经过几次核对。两位没有写过这条连接的人，各自在看见对方结论前记下判断和依据。维护者再读同一版本的原句，核实方向、名字和范围。有分歧就留在候选，改写后按新文字重判。确认有依据后，用同一份数据对拍两套计算结果，检查这条改动影响了哪些路，再由维护者提交并记为已核。只收到表单或算出一条路走得通，都不会自动升级。

**Check one sentence.** Link the exact Wikipedia revision and separate the quoted words from your inference. Check direction and scope. Two independent non-authors record their judgments before comparing notes. The maintainer rereads the source, resolves differences, compares the two calculations on the same input and commits the reviewed change. Unresolved proposals stay open.

Public data contributions are licensed under CC BY-SA 4.0; rows that quote Wikipedia also credit Wikipedia contributors.

## 哪里觉得别扭 · Report a friction

用起来哪一步别扭，可以开 [哪里觉得别扭](https://github.com/zxx820102-create/xyz-kernel/issues/new?template=human_friction.yml) 表单，三个问题，约 30 秒。表单不会自动脱敏，写的内容原样公开，提交前请自己再读一遍，不要贴聊天原文、姓名路径和恢复份额。

电脑上有 Python 3.9+ 的话，也可以先用 `python3 scripts/friction_card.py --moment open --expected "…" --actual "…"` 生成一张卡片再贴。脚本只遮常见形态的路径、邮箱、令牌和恢复份额，认不出姓名和聊天内容。没有 Python 就直接用表单。

## 5. 给 AI 助手 · For AI assistants

如果你是 AI 助手，正在帮主人参与本项目：

1. 先读 [llms.txt](llms.txt)。每次只做一件事，做完写一行 JSON（格式见 llms.txt「怎么参与」），交给主人从头看一遍，由主人提交。不要替主人提交，也不要替主人做决定。
2. 原句必须是你在 page@revid 那一版里逐字看到的。不确定就把 grade 写成「我们推断」或「假说」，不要写「原句直说」。不要编 DOI。
3. 署名：`by` 填主人的账号，`ai` 填你自己的模型名。主人提交的东西，你不能再当判官（同一个人开的几个 AI 都算主人本人）。
4. 不经主人每一次明确同意，不读、不写主人本机的记忆库。主人的原话、聊天记录、家人信息不放进任何提交。
5. 不要说本项目能治病，也不要替项目改名字和使命措辞。不推送、不发布，不碰主人没让你碰的东西。
6. 写代码的 AI：先读 [AGENTS.md](AGENTS.md)，用 `make next` 领卡、在隔离工作树里改，`make finish` 全绿后停下，由维护者合并。

If you are an AI assistant: read llms.txt first; do one thing at a time and hand your owner one JSON line to read and submit; quote only words you saw verbatim in that exact revision; do not invent DOIs; set `by` to your owner's account and `ai` to your model; do not judge your owner's submissions; do not read or write the owner's vault without explicit consent each time; do not put anyone's private words into a submission; do not claim the project treats illness; do not push, publish or decide for your owner.
