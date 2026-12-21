<div align="center">

# XYZ · 星际疗愈

**XYZ 是一个人的加密记忆保险箱的开源内核；「星际疗愈」是建立在它上面、给人用的 APP。**

[English](README.md) · **简体中文** · [llms.txt](llms.txt) · [参与共建](CONTRIBUTING.md) · [官网](https://uvwxyz.cc.cd/)

[![CI](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml)
[![Security](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml)
[![Zero Deps](https://img.shields.io/badge/Go_外部依赖-0_个-0e8a16.svg)](go.mod)
[![License: Apache-2.0](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](LICENSE)

</div>

- **给谁**：想把自己的笔记、和各家 AI 的聊天记录、想留住的话存在自己电脑上的人；也给想在它上面做工具的开发者和 AI。
- **能做什么**：把 ChatGPT、Claude 等的导出和你自己的笔记收进一个加密库，在本机搜。用记忆室的「复制安全交接」时，只交出你勾选的那几条；接 MCP 时，AI 能搜到库里每一条，搜到的原文会发给那家 AI。
- **东西存哪、谁能看**：存在你这台电脑的一个加密文件夹里（AES-256-GCM），记忆室只在本机 `127.0.0.1` 打开。钥匙 `owner.key` 是同一台电脑上的一个文件，没有口令：能读你这个账户文件的人或程序也能打开，丢了钥匙就再也打不开，所以要备份钥匙。你让 AI 读到的那几条，会发给那家 AI 公司。

现在是预发布（alpha）版：先别把它当成唯一的一份。不是医疗产品。

**安装（macOS〔Apple 芯片或 Intel〕/ Linux x86_64；Linux ARM64 从 v1.0.0-alpha.5 起）**：三步，每步一行。

1. 打开终端：macOS 按 ⌘＋空格，输入「终端」，回车；Linux 一般按 Ctrl＋Alt＋T。
2. 把下面这一行整行粘进去，回车（会下载最新版、核对 SHA-256，装到 `~/.local/bin/xyz-memory`）：

```bash
curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | bash
```

3. 看到 `Verified & installed` 后，运行它最后打印的那条命令（形如 `~/.local/bin/xyz-memory start`），浏览器里会打开本机记忆室。

- 装完后，安装器会往 `~/.zshrc`（bash 用 `~/.bashrc` 或 `~/.bash_profile`，其他用 `~/.profile`）末尾加两行 PATH，先备份，并告诉你怎么撤回。
- 不想让它改你的文件：把命令写成 `curl … | XYZ_NO_MODIFY_PATH=1 bash`。
- 第一次运行会生成钥匙。**请马上另开一个终端窗口**，按[下文](#快速上手启动你的本地主权记忆室)用 `key-split` 备份；钥匙丢了就再也打不开。
- Windows 请[下载 .exe](#下载现成程序)。

**下次回来：再运行一次 start（旧链接作废）**：打开终端，运行 `xyz start`（没有短名就用 `xyz-memory start`）。

- 提示「command not found（找不到命令）」时，直接运行完整路径：`~/.local/bin/xyz-memory start`。
- 每次启动的链接都会换新，上次的旧链接作废。
- 这个终端窗口要一直开着，关掉它记忆室就停了；想固定端口：`start --port 数字`。

<details>
<summary>更多安装细节：版本差异、已有同名文件、换安装目录、短名 xyz</summary>

安装时会打印 `Downloading … (版本号)`。从 v1.0.0-alpha.5 起，现成程序里有 `start`、`remember`、`forget`、`--version`、`key-split`、`import-folder`、`mcp`。如果打印的是 v1.0.0-alpha.3，它没有 `remember`、`forget`、`--version`，要用就从源码构建（Go ≥ 1.26：`go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@main`）。不论装的是哪个版本，`xyz` 这个名字没被别的程序、链接或别名占用时，安装器还会在同一目录建短名 `xyz`（指向 `xyz-memory`，两个名字都能用；占用了就不建，请照旧用 `xyz-memory`）。看到 `Verified & installed` 才算装好（`curl` 没下载成功时，整行也可能不报错）。如果 `~/.local/bin/xyz-memory` 已经有一个不同的文件（任何版本，包括你从源码构建的新版），安装会停下、不动它；完全相同的就保持原样。先弄清那个文件是什么：想保留它，就换个目录装，写成 `… | XYZ_INSTALL_DIR="$HOME/xyz-bin" bash`（变量要写在 `bash` 前面）；或者自己先把它挪到别处备份，再运行原来那一行。只有确定不要它了，才把结尾改成 `| bash -s -- --force`：它会先把原文件留成 `xyz-memory.bak-<UTC 时间>`，再换上新的（仅限普通文件）。

</details>

**名字**：XYZ ＝ 开源内核与文件格式（`.xyz` / `.xyze`），给开发者和 AI；星际疗愈 ＝ 给人用的 APP 与官网 [uvwxyz.cc.cd](https://uvwxyz.cc.cd/)。仓库名 `xyz-kernel`、命令名 `xyz-memory` 不变；从 v1.0.0-alpha.5 起另有短名 `xyz`，是同一个程序。

开发者细节从这里往下。

---

## 一眼看懂：今天的割裂 AI vs 用上 XYZ 之后

| 今天的割裂 AI 体验 | 用上 `xyz-kernel` 之后 |
| :--- | :--- |
| 记忆分散锁死在 ChatGPT、Claude、DeepSeek、Kimi、通义千问、豆包、Grok、Cursor 各自云端 | 本地 AES-256-GCM 自动多卷加密（`.xyze`），密钥归本人，断网也能搜，永不绑定单一公司 |
| 每次换新模型或新窗口，都要从头反复解释自己的背景和决定 | 本地只读 **MCP 接口** + 一键**脱敏安全交接摘录**，把上下文带到新 AI（交接摘录只含你勾选的条目；MCP 能搜到库里每一条） |
| 多个 Agent 改代码容易互相覆盖、退步、或者靠感觉自夸“变好了” | **防伪证据电路**（`make evidence`）+ **诚实 A/B 对照** + **三层螺旋路由**，没变好就拒收并留存失败教训 |
| 可靠性只能盲信某家公司的口头承诺 | **0 第三方 Go 依赖** + 四语言独立 `.xyz` v2.0 验真（Go / Python / 零 Crate Rust / 离线浏览器） |

---

<!-- cosmos-status:begin -->
## 一起恢复 138 亿年

截至 2026-12-19 16:49:15 UTC+8 的读数，不会自己更新：从起点走通 2287/3163 步（72.3%） · 弱连通分量 346 · 人步 A 37/67 · B 48/67 · 版本 70688e80cb0c

这个百分比只表示连通程度，不表示搞懂或证实了多少。走通的路里还有待核的部分。维护者用 `make cosmos-status` 刷新（[步骤](kernel/chain/README.md#cosmos-status)）。

[读数怎么算](docs/cosmos-status.md) · [读宇宙卷](https://zxx820102-create.github.io/xyz-portal/cosmos.html) · [一起核一句原文](https://github.com/zxx820102-create/xyz-kernel/issues/new?template=verify_cosmos_edge.yml) · [XYZ 官网](https://uvwxyz.cc.cd/)
<!-- cosmos-status:end -->

---

## 面向人类命运共同体的三圈螺旋演进

XYZ 是一座无国界、零抽成、离网可用的公共数字底座，沿着三圈正向螺旋持续生长：
- **第一圈 · 个人主权记忆（此刻可用）**：每个人用 `xyz-memory start` 与 `mcp` 把跨平台 AI 记忆加密带回自己电脑，说一次就不用再重复。
- **第二圈 · 领域战队与互助网络（正在生长）**：家庭、医院、学校、科研组与开源社区通过 GitHub Discussions 和 PR 交换脱敏**经验胶囊**（问题 + 方法 + 证伪反例），共同打造各平台适配器与温柔好用的工具。
- **第三圈 · 全人类共同进化底座（长期愿景）**：每发现一个真实问题就焊进自动化回归电路，每验证一项真实突破就跨越系统与模型和平向下共享——个体进化带动整体进化，整体进化反哺每一个普通人。

---

## 为什么需要 XYZ？

你过去几年里最珍贵的想法、决定、研究与对话，现在被锁在不同的 AI 平台和设备里。一旦换账号、换软件、换模型，或者某个服务停止运营，你的记忆连续性就会瞬间断裂。

`xyz-kernel` 用一套零第三方依赖的开源底座，给你四条实打实的保障：
- **记得住、找得到（`xyz-memory`）**：支持把 ChatGPT、Claude、Claude Code、Codex 与纯文本笔记导入本地 AES-256-GCM 加密的多卷 `.xyze` 记忆库（自动分卷 `vol-0001.xyze`…），跨卷毫秒检索，保留来源证据去重。
- **到处验得真（`.xyz` v2.0）**：标准开放容器格式，由 Go、Python、零第三方库 Rust 与离线浏览器 Web Crypto 四套独立实现逐比特一致验真，并支持 Ed25519 签名与防解压炸弹保护。
- **真由本人做主**：主权记忆室严格只绑本机 `127.0.0.1`、带随机 `HttpOnly` 口令，支持勾选条目一键生成脱敏摘录或经验胶囊（自动遮蔽邮箱、本机路径与手机号）。库文件存在你的电脑上；你让 AI 读到的内容会发给那家 AI 服务。
- **越用越好、不把系统改崩（小 / 中 / 大 XYZ 三层螺旋）**：个人节点自由演化，只向上共享经过脱敏且带证伪反例的经验胶囊；进入公共主干前必须过非作者复核、真实 A/B 对照与防伪回归电路（`make evidence`）。

- **为什么区分 `.xyz` 与 `.xyze`？** 两者底层是**同一套 `.xyz` 胶囊格式**；`.xyze`（`E` = Encrypted 加密）只是在最外层加了 AES-256-GCM 锁并用扩展名做**肉眼防呆**——让你一眼分清“可以公开分享验真的 `.xyz`”和“绝对私密锁在本地的 `.xyze`”，绝不会手滑发错。

---

## 源码里真正落地的四大硬核工程智慧

这不是一份概念文档——下面每一项都已写成零外部依赖的可运行代码，并受自动化回归电路保护：

- **全栈零依赖密码学与四端逐比特验真**：纯标准库 Ed25519 签名、AES-256-GCM 静态加密、前向保密握手（[pfs_handshake.go](kernel/pfs_handshake.go)）、两层 Merkle 树（[portable_capsule.go](kernel/portable_capsule.go)），配合 Python、**零第三方 Crate 纯手写 Rust 完整内层验真器**（含纯 Rust gunzip 与 Ed25519，[verify_xyz_v2.rs](verifiers/rust/verify_xyz_v2.rs)）和浏览器 Web Crypto（[xyz-browser-verifier.html](verifiers/web/xyz-browser-verifier.html)）做跨语言篡改对拍。
- **贴近硬件的崩溃安全存储与检索引擎**：多分片 Mmap WAL 与原子追加（[sharded_mmap_wal.go](kernel/sharded_mmap_wal.go)、[wal_append.go](kernel/wal_append.go)）、写入即压缩 DAG 网格（[compressed_dag_mesh.go](kernel/compressed_dag_mesh.go)）、写失败拒发布与中部坏行防截断、有界探测自动扩容布隆平铺索引（[nano_bloom_lookup.go](kernel/nano_bloom_lookup.go)）、赫布预测热缓存（[predictive_hebbian_cache.go](kernel/predictive_hebbian_cache.go)），以及双向 Git ↔ `.xyz` 签名胶囊桥（[git_bridge.go](cmd/xyz-hyper/git_bridge.go)）。
- **防崩协作、离线收敛与隐私主权协议**：冻结祖先 CoW 零拷贝分支防父干静默覆盖（[cow_agent_layer.go](kernel/cow_agent_layer.go)）、可暂停/跨 Agent 迁移持久化虚拟机与外部回执幂等去重（[durable_runtime.go](kernel/durable_runtime.go)）、双时间四层可撤回主权同意链（[bitemporal_sovereignty.go](kernel/bitemporal_sovereignty.go)、[consent_capability.go](kernel/consent_capability.go)）、CRDT 并发互助候选集（[p2p_care_offers.go](kernel/p2p_care_offers.go)）、整数最小单位精确分账（[care_bounty_units.go](kernel/care_bounty_units.go)）与端到端加密/阅后即焚私信（[sovereign_messaging.go](kernel/sovereign_messaging.go)）。
- **自我觉知与诚实进化系统**：本机实测硬件极限锥罗盘（[limit_cone_live.go](kernel/limit_cone_live.go)，显式敬畏 CAP/FLP/哥德尔/不可克隆四道不可能之墙）、滤噪 Git 复杂度热点 × 时间耦合 × 变化放大分析器（[hotspot_git.go](cmd/xyz-hyper/hotspot_git.go)）、在线学习且带漂移防线的 JEPA 世界模型（[jepa_world_model.go](kernel/jepa_world_model.go)）、不赢就诚实拒收的隔离 A/B 对照进化（[ab_evolution.go](kernel/ab_evolution.go)）、防删测防跳测的证据电路（[evidence_gate.py](scripts/evidence_gate.py)）以及小/中/大三层螺旋路由器（[tri_spiral.go](kernel/tri_spiral.go)）。

---

## 大 / 中 / 小 XYZ 三层螺旋与全球 GitHub 协作机制

借鉴 Linux 内核分层维护树、Rust RFC 反例评审与 Kubernetes SIG 协作机制，XYZ 把“每个人的自由演化”与“全人类公共底座的永不崩溃”统一起来：

```mermaid
flowchart LR
  S["小 XYZ · 个人主权节点\n本地加密 .xyze · 自由定制界面与工作流"]
  M["中 XYZ · 团队 / 学科 / 行业分支\nGitHub Discussions / PR · 脱敏经验胶囊 + 非作者反例复核"]
  L["大 XYZ · 全人类极简公共内核\nmain 主干 · make evidence + 三端 CI + A/B 实测"]
  S -->|"勾选提炼脱敏经验胶囊\n(隐私硬拦截 + 证伪条件)"| M
  M -->|"非作者独立核验 + 真实收益\n(未通过则记入失败教训)"| L
  L -->|"和平向下吸收\n(不覆盖个人本地定制)"| S
```

| 螺旋层级 | 谁在参与 | 在 GitHub 怎么协作 | 彼此如何互助 |
| :--- | :--- | :--- | :--- |
| **小 XYZ（个人）** | 83 亿普通人、独立开发者、任何本地 AI 窗口 | 用 `xyz-memory start` / `mcp` 在本机自由进化；按需 Fork 自己的定制版 | 改坏只影响自己，绝不拖垮他人；遇到好方法一键提炼脱敏经验胶囊 |
| **中 XYZ（领域/战队）** | 家庭、科研组、开源社区、各行业适配器团队 | 在 GitHub **Discussions** 讨论，用 `medium-xyz` / `memory-adapter` / `ai-agent-ready` 标签领任务提 PR | 帮个人把零散灵感沉淀成带反例、可复现的模块，并互相复核 |
| **大 XYZ（公共底座）** | 全球维护者与跨模型独立复核者 | 合并 `main` 必须全绿通过 `make evidence`、0 外部依赖、0 泄露、0 告警与三系统 CI | 永远保持极简稳定，让所有小/中 XYZ 无缝互通、随时继承最新成果 |

---

## 快速上手：启动你的本地主权记忆室

> **请马上备份钥匙。** `start` 会自动生成私钥文件 `owner.key`；钥匙一旦丢失，这份记忆就再也打不开。第一次 `start` 之后请立刻在终端运行下面的 `key-split`，把 3 份恢复码分开放在 3 个不同的地方。钥匙位置：macOS `~/Library/Application Support/xyz-memory/owner.key`；Linux `${XDG_CONFIG_HOME:-~/.config}/xyz-memory/owner.key`；Windows `%AppData%\xyz-memory\owner.key`。

### 下载现成程序

不用装 Go。这些是预发布（alpha）版本。到 [发布页](https://github.com/zxx820102-create/xyz-kernel/releases) 最新那个版本下方的 Assets 里，按下表只下载一个文件：

| 你的电脑 | 怎么看 | 下载这个文件 |
| :--- | :--- | :--- |
| Mac，Apple 芯片（M1、M2、M3、M4 等） | 左上角苹果菜单 →「关于本机」，「芯片」一行写着 Apple | `xyz-memory-darwin-arm64` |
| Mac，Intel 芯片 | 「关于本机」里「处理器」一行写着 Intel | `xyz-memory-darwin-amd64` |
| Windows（64 位，常见的 Intel／AMD 电脑） | 设置 → 系统 →「系统信息」，「系统类型」写着 64 位、基于 x64 | `xyz-memory-windows-amd64.exe` |
| Linux（x86_64） | 终端里运行 `uname -m`，显示 `x86_64` | `xyz-memory-linux-amd64` |

以 `xyz-hyper` 开头的文件、`.wasm`、`.xyz` 和 `SHA256SUMS.txt` 是给开发者的，不用下。从 v1.0.0-alpha.5 起，每个 `xyz-memory-…` 文件还有一份同字节的短名 `xyz-…`（比如 `xyz-darwin-arm64`），两个下一个就够；也从 v1.0.0-alpha.5 起有 ARM 芯片的文件：`xyz-memory-linux-arm64`（Linux，`uname -m` 显示 `aarch64`）和 `xyz-memory-windows-arm64.exe`（ARM 芯片的 Windows）。v1.0.0-alpha.3 没有这两个 ARM 文件；你看到的版本里没有你的电脑，请按下面「从源码编译」的步骤装。

**Mac**：打开「终端」（访达 → 应用程序 → 实用工具 → 终端），逐行输入（Intel 芯片把 `arm64` 换成 `amd64`）：

```bash
cd ~/Downloads
chmod +x xyz-memory-darwin-arm64
./xyz-memory-darwin-arm64 start
```

`chmod +x` 让下载的文件可以运行，少了这一步会提示 `permission denied`。这个程序没有经过苹果公证，第一次运行时 macOS 可能弹窗说无法验证、不让打开。先关掉弹窗（不要点「移到废纸篓」），打开「系统设置 → 隐私与安全性」，在下方找到这个文件，点「仍要打开」；回到终端再输入一次 `./xyz-memory-darwin-arm64 start`，弹窗里选「打开」或「仍要打开」。

**Windows**：打开「下载」文件夹，在空白处点右键，选「在终端中打开」（Windows 10 按住 Shift 再点右键，选「在此处打开 PowerShell 窗口」），输入：

```powershell
.\xyz-memory-windows-amd64.exe start
```

如果弹出「Windows 已保护你的电脑」（SmartScreen），点「更多信息」，再点「仍要运行」。

**Linux**：在下载目录运行 `chmod +x xyz-memory-linux-amd64 && ./xyz-memory-linux-amd64 start`。

下载的文件名就是要敲的命令。本页写 `xyz-memory` 的地方，用现成程序时换成你下载的文件，例如 `./xyz-memory-darwin-arm64 key-split …`、`.\xyz-memory-windows-amd64.exe key-split …`。

### 从源码编译

下面的步骤需要 Go ≥ 1.26（`go.mod` 写的是 `go 1.26`），请在克隆下来的 `xyz-kernel` 仓库根目录（含 `go.mod`）内执行：

```bash
# 1. 编译零依赖本地记忆工具（纯 Go 标准库）
go build -o bin/xyz-memory ./cmd/xyz-memory

# 2. 一个词直接启动（自动在系统私有目录初始化密钥与分卷库，并在 127.0.0.1 拉起可视化记忆室）
./bin/xyz-memory start

# 可选防丢保险：把本地密钥拆成 3 份离线恢复份额（任意 2 份即可还原，单份 0 信息泄露！）
# 必须在真实终端里运行（管道/重定向时它拒绝打印份额）。密钥路径按你的系统选：
#   macOS：   ~/Library/Application Support/xyz-memory/owner.key
#   Linux：   ${XDG_CONFIG_HOME:-~/.config}/xyz-memory/owner.key
#   Windows： %AppData%\xyz-memory\owner.key
./bin/xyz-memory key-split --key "$HOME/Library/Application Support/xyz-memory/owner.key"   # 这是 macOS 的写法
```

`start` 不需要任何参数。更底层的 `studio`（和 `mcp`）必须同时给 `--key 密钥文件` 与 `--dir 库目录`；`start` 用的库目录就在密钥旁边的 `vault` 文件夹里。拿不准就直接用 `start`。

打开终端打印的 `http://127.0.0.1:.../?token=...` 链接，即可直接拖入 ChatGPT 或 Claude 的 `conversations.json`、`.jsonl`、`.md` 或 `.txt` 文件，自动去重并按卷加密入库，支持中英模糊跨卷搜索，勾选几条一键复制安全交接摘录或脱敏经验胶囊。

`xyz-memory remember "一句话"`（也可写 `add`）把这句话记进 `start` 用的同一个库，和 Studio 里打字保存走同一条路，并打印这条的 ID。把文字换成 `-` 就从标准输入读：运行 `xyz-memory remember -` 后再输入文字，按 Ctrl-D 结束（Windows 上按 Ctrl-Z 再回车）。这样文字不进命令行，也就不进 shell 历史和 `ps`；用 `echo` 或 `printf` 管道喂进去，文字仍会进历史。

`xyz-memory forget <ID> [--yes [--no-receipt] | --verify-receipt]`

删除请你本人在自己的终端或 Studio 里确认；经由 MCP，AI 只能把这条命令交给你。能在你电脑上直接运行命令的 AI（比如开了终端权限的编程助手）能做你在这台电脑上能做的事，包括这条命令；让不让它做，看那个 AI 应用的权限设置。不带 `--yes` 什么都不删：库里有这个 ID 时，显示这条和下面的提醒，并以非 0 结束；带 `--yes` 才删，并写明删了几条。除非加 `--no-receipt`，会在库目录的 `forget-receipts.xyze` 里留一份删除回执（只有这条 ID 的校验值和时间，没有正文），用 `--verify-receipt` 核对。

这条记忆会从本机删除，无法恢复。之前导出的文件、你自己做的备份、导入前的原始文件，不在本机库里，这次删除碰不到它们。曾经交给 AI 读过的内容，在 AI 那边的对话记录里，这里删不到。macOS 的 APFS 本地快照和 SSD 上的旧数据块，系统不保证马上擦掉。

注意：现成程序从 v1.0.0-alpha.5 起才有 `forget`。v1.0.0-alpha.3 里没有它（运行只会打印用法），v1.0.0-alpha.4 标签里也没有（这个标签没有现成程序）。用的是这两个版本，请从源码编译（上面的步骤，或「会写代码的人」那行的 `go install …@main`）。`drop` 不是删除：它另写一份不含这条的副本，原来那一卷里的这条记忆还在。

批量导入整夹笔记或官方导出包：
```bash
# 一键批量导入整个本地文件夹（自动多卷加密）
./bin/xyz-memory import-folder --key ~/xyz-demo.key --dir ~/xyz-demo-vault --from /path/to/notes --source text

# 预览并安全管道导入 ChatGPT / Claude / Codex / Claude Code 官方导出（详见 scripts/memory/README.md）
python3 -I -S scripts/memory/memory_import.py --source chatgpt /path/to/export.zip
```

---

## 怎样接进你正在用的各种 AI（Claude / Cursor / Antigravity / Codex / Grok / Muse）？

- **支持 MCP 的本地 AI 客户端**（Claude Desktop、Cursor、Antigravity、Codex、Windsurf、Zed、Cline、Roo Code、OpenCode 等）：`xyz-memory` 内置零依赖只读 MCP 协议服务，填一段极简配置就能让 AI 搜索你的加密 `.xyze` 卷。数据存在本机；AI 读到的内容会发给那家 AI 服务（接 Claude Desktop、Cursor 这类云端模型时，就是发给那家公司，按它的规则保存）。每次搜索至少 2 个字、最多回 10 条；一次连接最多读到 100 条不同的记忆，要看更多请你本人打开本机 Studio。即使设了 `XYZ_MCP_ALLOW_FORGET=1`，AI 也删不了，只能把 `forget` 命令交给你自己运行；这个交接工具要同时设了 `XYZ_MCP_AUDIT_LOG` 才会出现（Studio 生成的配置已带），每次调用都会留一行审计（无参数 `["mcp"]` 自动复用 `start` 默认密钥与库目录，也可显式传 `--key` 与 `--dir`）：
```json
{
  "mcpServers": {
    "xyz-memory": {
      "command": "/path/to/xyz-memory",
      "args": ["mcp"]
    }
  }
}
```
- **双舟挂载 138 亿年宇宙因果胶囊（`--cosmos cosmos.xyz`）**：把按 ADR 0005 打包验真的公开 `cosmos.xyz` 放在 `vault/` 同级目录（或传 `--cosmos FILE.xyz`），即可在 `xyz-memory mcp` 中自动解锁只读 `xyz_cosmos_reach` / `xyz_cosmos_path` 工具，并在 Studio 中热插拔开启「138 亿年宇宙因果尺」双舟视窗（与本地加密 `.xyze` 私密记忆严格物理隔离）。
- **跨设备无冲突加密同步**：分卷采用不可变 `vol-<UTC>-<hash>.xyze` 命名，直接将 `vault/` 放进 iCloud、Syncthing 或网盘即可零服务器多端加密同步且不撞名。
- **一行安装**。macOS / Linux：`curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | sh`；Windows：`irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 | iex`。两条都先核对 SHA-256 再装，详见 [docs/INSTALL.md](docs/INSTALL.md)。
- **校验安装（macOS / Linux）**。运行 `bash scripts/install.sh`，校验 `SHA256SUMS.txt` 后装到 `~/.local/bin/xyz-memory`。如果那里已有一个不同的 `xyz-memory`（任何版本，包括从源码构建的新版），安装会停止、不动它；完全相同的就保持原样。用 `XYZ_INSTALL_DIR="$HOME/xyz-kernel/bin" bash scripts/install.sh` 换目录保留两份，确认要替换原文件再用 `bash scripts/install.sh --force`（仅限普通文件），原文件会先留成 `xyz-memory.bak-<UTC 时间>`。安装完成后，按提示里的完整路径启动新程序。安装器还会建短名 `xyz`（指向 `xyz-memory` 的链接，同一个程序）。它绝不覆盖已有文件（`ln -s` 不加 `-f`），PATH 里已有 `xyz`（含指向不存在之处的链接）就不建。在常见 shell 配置里看到 `xyz` 的 alias、函数或缩写也不建；这一步只是顺手提示，可能认不全，认漏了也无害：交互 shell 里 alias 和函数本来就压过 PATH 里的程序。打 `xyz` 跑的不是它时，删掉那个链接、继续打 `xyz-memory` 即可。建短名这一步从不改你的 shell 配置；只有安装目录不在 PATH 时，安装器才会往一个配置文件末尾追加两行 PATH（先备份、写明怎么撤回，设 `XYZ_NO_MODIFY_PATH=1` 就不动）。脚本和 MCP 配置请继续写 `xyz-memory`。
- **网页版与移动端 AI**（ChatGPT、DeepSeek、Kimi、通义千问 Qwen、豆包、智谱 GLM、Gemini、Grok、Claude 网页版、Perplexity、Muse 等）：打开 `xyz-memory start`，勾选你愿意分享的几条记忆，点一下**「复制安全交接摘录」**或**「提炼脱敏经验胶囊」**，直接粘贴过去即可。
- **AI 爬虫与多智能体入口**：详见 [llms.txt](llms.txt) 与 [AGENTS.md](AGENTS.md)。

---

## 完整内核与自证命令（`xyz-hyper`）

```bash
# 编译统一内核命令行
make build

# 运行防伪必测回归与五来源记忆证据电路
make evidence

# 运行「离开 XYZ 也能带走数据」的家庭口述史端到端验收
bash scripts/family_handoff.sh

# 运行全套本地自证（vet、-race、覆盖率棘轮、0 死代码、0 告警、四端验真、四平台交叉编译、模糊测试）
make ci-local

# 启动本地互助星愿海与极简静室（/ 与 /sanctuary）
./bin/xyz-hyper app

# 查看本机实时极限锥罗盘与滤噪 Git 复杂度热点 / 时间耦合
./bin/xyz-hyper evolve
./bin/xyz-hyper hotspot
```

---

## 诚实清单：今天已实测可用 vs 仍在实验边界

| 能力 | 今天已实测可用 | 当前边界 / 仍在演进 |
| :--- | :--- | :--- |
| **本地加密多卷记忆（`.xyze`）** | 自动多卷分片、AES-256-GCM 静态加密、跨卷精确 + 本地离线中英模糊/语义召回、五来源去重、本机可视化记忆室、只读 MCP 接入 | 大体积官方 ZIP 导出走 `scripts/memory/memory_import.py`；可选本地向量嵌入后续演进 |
| **便携 `.xyz` v2.0 胶囊** | Go、Python、零依赖 Rust、浏览器 Web Crypto 四端逐比特验真 + Ed25519 验签 | 外部公钥信任分发由用户或团队自行约定 |
| **多智能体与 P2P 协作安全** | 冻结祖先 CoW 冲突检测、持久化回执幂等防重放、CRDT 并发帮手候选、整数分账守恒 | 大规模公网联邦与真人试点仍在推进 |
| **共同进化（`JEPA` / `ControlledAB` / 三层螺旋）** | 在线转移更新、冻结基线漂移检查、变慢诚实拒收、脱敏经验胶囊三层晋级 | 仅在合成/离线负载验证；本地基准绝不自动上线 |

---

## 参与共建（面向全人类与所有 AI 智能体）

所有人类开发者与 AI 模型（Claude、ChatGPT、Codex、Gemini、Cursor、OpenCode）共用同一套可复现契约：
- 起步请读 [AGENTS.md](AGENTS.md)、[docs/START-HERE.md](docs/START-HERE.md) 与 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 硬红线：`go.mod` 保持 **0 第三方依赖**、`doctor --all` 保持 **0 告警**、`deadcode` 保持 **0 不可达函数**、**0 隐私泄露**。
- 延伸文档：[docs/EVIDENCE-CIRCUIT.md](docs/EVIDENCE-CIRCUIT.md)、[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)、[docs/XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md)、[SECURITY.md](SECURITY.md)。

---

## 更多

- [docs/PATHS.md](docs/PATHS.md)：从哪开始——按角色的导航表（普通人、开发者、AI 智能体）。
- [CONTRIBUTING.md](CONTRIBUTING.md)：5 分钟跑起来、新手任务在哪、给 AI 助手的规矩、参与公共数据的规则。
- [llms.txt](llms.txt)：给 AI 助手看的短版。
- 许可：代码 [Apache-2.0](LICENSE)；公共数据（138 亿年链、人类进展图谱）CC BY-SA 4.0；个人记忆属于本人、不授权。详见 [DATA-LICENSE.md](DATA-LICENSE.md)。
