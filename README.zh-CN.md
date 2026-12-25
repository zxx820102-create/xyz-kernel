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
- **能做什么**：把 ChatGPT、Claude 等的导出和你自己的笔记收进一个加密库，在本机搜。用记忆室的「复制选中的内容」时，只交出你勾选的那几条（会遮住看得出的邮箱、手机号、本机路径、密码样式和恢复份额；复制给别人或 AI 前请自己再看一遍）；接 MCP 时，AI 能搜到库里每一条，搜到的原文会发给那家 AI。
- **东西存哪、谁能看**：存在你这台电脑的一个加密文件夹里（AES-256-GCM），记忆室只在本机 `127.0.0.1` 打开。钥匙 `owner.key` 是同一台电脑上的一个文件，没有口令：能读你这个账户文件的人或程序也能打开，丢了钥匙就再也打不开，所以要备份钥匙。你让 AI 读到的那几条，会发给那家 AI 公司。

现在是预发布（alpha）版：先别把它当成唯一的一份。不是医疗产品。

**安装（macOS〔Apple 芯片或 Intel〕/ Linux x86_64；Linux ARM64 从 v1.0.0-alpha.5 起）**：三步，每步一行。

1. 打开终端：macOS 按 ⌘＋空格，输入「终端」，回车；Linux 一般按 Ctrl＋Alt＋T。
2. 把下面这一行整行粘进去，回车（会下载最新版、核对 SHA-256，装到 `~/.local/bin/xyz-memory`）：

```bash
curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | bash
```

3. 看到 `Verified & installed` 后，运行它最后打印的那条命令（形如 `~/.local/bin/xyz-memory start`），浏览器里会打开本机记忆室。

- 装完后，若安装目录不在 PATH 里，安装器会往你的 shell 配置末尾加两行 PATH，先备份并写明怎么撤回（csh／tcsh 只打印）。
- 不想让它改你的文件：把命令写成 `curl … | XYZ_NO_MODIFY_PATH=1 bash`。
- 第一次运行会生成钥匙。**请马上另开一个终端窗口**，运行它打印的那条 `key-split` 命令备份；钥匙丢了就再也打不开。
- Windows 请[下载 .exe](#下载现成程序)。

**下次回来：再运行一次 start（旧链接作废）**：打开终端，运行 `xyz start`（没有短名就用 `xyz-memory start`）。

- 更省事：在记忆室里点「在桌面放一个图标」，以后双击就回来（v1.0.0-alpha.6 之后的版本才有）。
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

## 和只用云端 AI 的记忆相比

| 只用各家 AI 自带的记忆 | 用 `xyz-kernel` 之后 |
| :--- | :--- |
| 记忆分散在 ChatGPT、Claude、DeepSeek、Kimi、通义千问、豆包、Grok、Cursor 各自的云端 | 导入后存在你电脑上的加密文件夹（`.xyze` 分卷，AES-256-GCM），钥匙是你自己的 `owner.key` 文件，断网也能搜。数据是本地文件，`.xyz` 容器格式有公开规范（[XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md)），不依赖某一家的服务才能读 |
| 换新模型或新窗口，要重新解释自己的背景和决定 | 本地 **MCP 接口**（AI 只能读；想记的话它只能递给你，你点了才存），或在记忆室勾选几条、复制**交接摘录**，带到新的 AI（摘录只含你勾选的条目，会遮住看得出的邮箱、手机号、本机路径、密码样式和恢复份额，复制前请自己再看一遍；MCP 能搜到库里每一条） |
| 多个 Agent 改同一份代码，容易互相覆盖，或只凭感觉说“变好了” | 合并前要过 `make evidence` 回归检查和非作者复核；A/B 对照没有变好的改动不收，并留下失败记录 |
| 可靠性只能相信厂商的说法 | `go.mod` 里没有第三方依赖；`.xyz` v2.0 有 Go、Python、Rust、浏览器四份独立的验证程序，可以自己对照 |

---

<!-- cosmos-status:begin -->
## 一起恢复 138 亿年

截至 2026-12-22 14:56:58 UTC+8 的读数，不会自己更新：从起点走通 2349/3192 步（73.6%） · 弱连通分量 325 · 人步 A 44/69 · B 54/69 · 版本 e63be1156909

这个百分比只表示连通程度，不表示搞懂或证实了多少。走通的路里还有待核的部分。维护者用 `make cosmos-status` 刷新（[步骤](kernel/chain/README.md#cosmos-status)）。

[读数怎么算](docs/cosmos-status.md) · [读宇宙卷](https://zxx820102-create.github.io/xyz-portal/cosmos.html) · [一起核一句原文](https://github.com/zxx820102-create/xyz-kernel/issues/new?template=verify_cosmos_edge.yml) · [XYZ 官网](https://uvwxyz.cc.cd/)
<!-- cosmos-status:end -->

---

## 以后想做的事

从零点几到几万，每一级会长成什么、凭什么算到了：[docs/LADDER.md](docs/LADDER.md)。长期想法（三圈演进、协作方式、硬件与网络设想）写在 [docs/ROADMAP-2030.md](docs/ROADMAP-2030.md)。那些是想法，不是承诺；今天能用的，以上面的安装和命令为准。

---

## 它解决什么问题

你和各家 AI 的对话、自己的笔记，现在分散在不同的平台里。换账号、换软件、换模型，或者某个服务停止运营，就得重新整理。`xyz-kernel` 的做法是把它们收进你电脑上的一个文件夹，并且尽量用公开、可核对的东西来做：

- **记得住、找得到（`xyz-memory`）**：可以导入 ChatGPT、Claude、Claude Code、Codex 的导出和纯文本笔记，存进本地 AES-256-GCM 加密的多卷 `.xyze` 库（自动分卷，文件名形如 `vol-<UTC 时间>-<哈希>.xyze`），跨卷搜索（BM25 排序加中英模糊匹配），保留来源并去重。
- **能自己验（`.xyz` v2.0）**：开放的容器格式，有 Go、Python、Rust（不依赖第三方 crate）和浏览器 Web Crypto 四份独立的验证程序，支持 Ed25519 签名。
- **由你控制**：记忆室只绑本机 `127.0.0.1`，用随机令牌和 `HttpOnly` cookie 登录；可以勾选条目生成交接摘录或经验胶囊（会遮住看得出的邮箱、手机号、本机路径、密码样式和恢复份额；复制给别人或 AI 前请自己再看一遍）。库文件存在你的电脑上；你让 AI 读到的内容会发给那家 AI 服务。
- **改动要经过核对**：进入主干之前，要过 `make evidence` 回归检查、真实的 A/B 对照和非作者复核（见 [CONTRIBUTING.md](CONTRIBUTING.md)）。

- **为什么区分 `.xyz` 与 `.xyze`？** 两者底层是同一套 `.xyz` 胶囊格式；`.xyze`（`E` = Encrypted）在最外层加了 AES-256-GCM，并用不同的扩展名提醒你：`.xyze` 是私密文件，不要当成可以公开验证的 `.xyz` 发出去。

---

## 代码在哪里

下面是目录索引，不是能力保证；每个文件做什么、做到什么程度，以它自己的测试为准。其中多数在 `kernel/` 里，现成的 `xyz-memory` 不一定用到。

- **加密与验证**：Ed25519 签名、AES-256-GCM 加密、会话密钥握手演示（[pfs_handshake.go](kernel/pfs_handshake.go)；TCP 胶囊同步不用它、走明文，只能在本机或你信任的网络里用；`xyz-memory` 的库不经过它）、两层 Merkle 树（[portable_capsule.go](kernel/portable_capsule.go)）；Python 验证程序（[verify_xyz_v2.py](verifiers/python/verify_xyz_v2.py)）、纯 Rust 验证程序（[verify_xyz_v2.rs](verifiers/rust/verify_xyz_v2.rs)）、浏览器 Web Crypto 验证页（[xyz-browser-verifier.html](verifiers/web/xyz-browser-verifier.html)）。
- **存储与检索**：分片 mmap 预写日志与原子追加（[sharded_mmap_wal.go](kernel/sharded_mmap_wal.go)、[wal_append.go](kernel/wal_append.go)）、写入时压缩的 DAG（[compressed_dag_mesh.go](kernel/compressed_dag_mesh.go)）、布隆过滤器索引（[nano_bloom_lookup.go](kernel/nano_bloom_lookup.go)）、预测式缓存（[predictive_hebbian_cache.go](kernel/predictive_hebbian_cache.go)），以及 Git 与 `.xyz` 胶囊互转（[git_bridge.go](cmd/xyz-hyper/git_bridge.go)）。
- **协作与同意**：写时复制的分支（[cow_agent_layer.go](kernel/cow_agent_layer.go)）、可暂停的持久化运行时（[durable_runtime.go](kernel/durable_runtime.go)）、可撤回的同意记录（[bitemporal_sovereignty.go](kernel/bitemporal_sovereignty.go)、[consent_capability.go](kernel/consent_capability.go)）、CRDT 并发互助候选（[p2p_care_offers.go](kernel/p2p_care_offers.go)）、整数最小单位分账（[care_bounty_units.go](kernel/care_bounty_units.go)）、同一进程内的加密私信演示（[sovereign_messaging.go](kernel/sovereign_messaging.go)；双方的密钥在同一个进程里生成，不是两台设备之间的端到端加密）。
- **度量与对照**：本机硬件极限读数（[limit_cone_live.go](kernel/limit_cone_live.go)）、Git 复杂度热点与时间耦合分析（[hotspot_git.go](cmd/xyz-hyper/hotspot_git.go)）、在线学习的预测模型（[jepa_world_model.go](kernel/jepa_world_model.go)）、A/B 对照（[ab_evolution.go](kernel/ab_evolution.go)）、证据检查脚本（[evidence_gate.py](scripts/evidence_gate.py)）、分层路由（[tri_spiral.go](kernel/tri_spiral.go)）。

---

## 怎么一起做

在 GitHub 的 Issues、Discussions 和 PR 里协作；第一次来可以从带 `good first issue` 标签的 issue 开始。规则和步骤见 [CONTRIBUTING.md](CONTRIBUTING.md)；分层协作的设想（小 / 中 / 大三层）放在 [docs/ROADMAP-2030.md](docs/ROADMAP-2030.md)。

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

**不想开终端**（v1.0.0-alpha.6 之后的版本才有；你看到的 Assets 里没有这几个文件，就先按上面的表来）：下载桌面包。Apple 芯片的 Mac 选 `XYZ-macOS-arm64.zip`，Intel 的 Mac 选 `XYZ-macOS-amd64.zip`，Windows 选 `XYZ-Windows-amd64.zip`，Linux 选 `XYZ-Linux-amd64.zip`。解压后，Mac 双击 `Start-XYZ.command`；Windows 双击 `XYZ\Start-XYZ.bat`；Linux 运行 `XYZ/Start-XYZ.sh`（有的文件管理器里双击 `XYZ/XYZ.desktop` 也行）。这些包没有签名和公证：macOS 第一次双击会被系统拦下，到「系统设置 → 隐私与安全性」点「仍要打开」，再双击一次；Windows 弹出 SmartScreen 时点「更多信息 → 仍要运行」。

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

# 可选防丢保险：把本地密钥拆成 3 份离线恢复份额（任意 2 份可以还原；只拿到 1 份还原不出钥匙）
# 必须在真实终端里运行（管道/重定向时它拒绝打印份额）。密钥路径按你的系统选：
#   macOS：   ~/Library/Application Support/xyz-memory/owner.key
#   Linux：   ${XDG_CONFIG_HOME:-~/.config}/xyz-memory/owner.key
#   Windows： %AppData%\xyz-memory\owner.key
./bin/xyz-memory key-split --key "$HOME/Library/Application Support/xyz-memory/owner.key"   # 这是 macOS 的写法

# 钥匙丢了？用 3 份恢复码里的任意 2 份还原。它先确认还原出的钥匙能打开你的库，才写出新的钥匙文件：
./bin/xyz-memory key-recover --s1 "<第 1 份>" --s2 "<第 2 份>" --key "$HOME/Library/Application Support/xyz-memory/owner.key"
```

`start` 不需要任何参数。更底层的 `studio`（和 `mcp`）必须同时给 `--key 密钥文件` 与 `--dir 库目录`；`start` 用的库目录就在密钥旁边的 `vault` 文件夹里。拿不准就直接用 `start`。

打开终端打印的 `http://127.0.0.1:.../?token=...` 链接，即可直接拖入 ChatGPT 或 Claude 的 `conversations.json`、`.jsonl`、`.md` 或 `.txt` 文件，自动去重并按卷加密入库，可以用中文或英文关键词跨卷搜索，勾选几条一键复制交接摘录或经验胶囊（会遮住看得出的邮箱、手机号、本机路径、密码样式和恢复份额，复制前请自己再看一遍）。

`xyz-memory remember "一句话"`（也可写 `add`）把这句话记进 `start` 用的同一个库，和 Studio 里打字保存走同一条路，并打印这条的 ID。把文字换成 `-` 就从标准输入读：运行 `xyz-memory remember -` 后再输入文字，按 Ctrl-D 结束（Windows 上按 Ctrl-Z 再回车）。这样文字不进命令行，也就不进 shell 历史和 `ps`；用 `echo` 或 `printf` 管道喂进去，文字仍会进历史。

`xyz-memory forget <ID> [--yes [--no-receipt] | --verify-receipt]`

删除请你本人在自己的终端或 Studio 里确认；经由 MCP，AI 只能把这条命令交给你。能在你电脑上直接运行命令的 AI（比如开了终端权限的编程助手）能做你在这台电脑上能做的事，包括这条命令；让不让它做，看那个 AI 应用的权限设置。不带 `--yes` 什么都不删：库里有这个 ID 时，显示这条和下面的提醒，并以非 0 结束；带 `--yes` 才删，并写明删了几条。除非加 `--no-receipt`，会在库目录的 `forget-receipts.xyze` 里留一份删除回执（只有这条 ID 的校验值和时间，没有正文），用 `--verify-receipt` 核对。

管得到、管不到：每一次读（search、stats、show、list、merge、导出、MCP、Studio）都拿每条的 ID 去比回执，已忘记的只要出现在库目录顶层的任一卷或备份里就不显示（库目录里子文件夹中的卷用 `show --in` 直接点名读时不核）；会告诉你，对那个 ID 再运行 `forget` 能把这份副本永久清掉。你自己亲手把已忘记的一句重新记下（`remember`，或 Studio 的笔记框），它会重新存下，并撤掉这条的回执行。import、拖进来的文件和 `import-folder` 带不回已忘记的条目，并告诉你怎么亲手记回；已知一处例外：`import-folder` 遇到文件名只差大小写或 Unicode 写法（如 NFD）的文件，可能把它带回来。管不到的：加 `--no-receipt` 就没有任何东西记着这条的 ID，之后如果这一卷更早的旧副本（备份、整夹拷贝）放回库里，删掉的这条会回来，而且没有提示。旧版 forget 过、又在旧版里重新记回的一句，因为回执还在，新版仍藏着它：亲手 `remember` 一次就能找回。库目录以外的副本、别的电脑、连回执一起回到旧版的整夹恢复，同样管不到。

这条记忆会从本机删除，无法恢复。之前导出的文件、你自己做的备份、导入前的原始文件，不在本机库里，这次删除碰不到它们。曾经交给 AI 读过的内容，在 AI 那边的对话记录里，这里删不到。macOS 的 APFS 本地快照和 SSD 上的旧数据块，系统不保证马上擦掉。

注意：现成程序从 v1.0.0-alpha.5 起才有 `forget`。v1.0.0-alpha.3 里没有它（运行只会打印用法），v1.0.0-alpha.4 标签里也没有（这个标签没有现成程序）。用的是这两个版本，请从源码编译（上面的步骤，或「会写代码的人」那行的 `go install …@main`）。`drop` 不是删除：它另写一份不含这条的副本，原来那一卷里的这条记忆还在。

批量导入整夹笔记或官方导出包：
```bash
# 一键批量导入整个本地文件夹（自动多卷加密）
./bin/xyz-memory import-folder --key ~/xyz-demo.key --dir ~/xyz-demo-vault --from /path/to/notes

# ChatGPT 官方导出的 .zip 可以直接放进文件夹（或拖进 Studio，上限 64 MB），导出里带的时间和标题会一起存下；超过 Studio 上限时页面会给出一条带你真实钥匙和库路径的命令，直接复制（上面这条里的 xyz-demo 路径只是演示）
# 预览并安全管道导入 ChatGPT / Claude / Codex / Claude Code 官方导出（详见 scripts/memory/README.md）
python3 -I -S scripts/memory/memory_import.py --source chatgpt /path/to/export.zip
```

---

## 接进你在用的 AI

- **支持 MCP（stdio）的本地 AI 客户端**（例如 Claude Desktop、Cursor；Antigravity、Codex、Windsurf、Zed、Cline、Roo Code、OpenCode 等按同样方式配置，我们没有逐个测过）：`xyz-memory` 内置 MCP 服务，填一段配置就能让 AI 搜索你的加密 `.xyze` 卷。AI 经这个接口改不了库：你改主意时，它可以拟一句话递到记忆室，你点「存下」才算；以后搜到旧的那条，会先看到现在算数的。用记忆室给的配置接上，就看得到 AI 今天来查过几次，也能一键暂停。能在你电脑上运行命令的 AI（比如 Claude Code）不经这个接口也能写，它要运行命令时请看一眼再点同意。数据存在本机；AI 读到的内容会发给那家 AI 服务（接 Claude Desktop、Cursor 这类云端模型时，就是发给那家公司，按它的规则保存）。导出里记了时间的，会告诉 AI 是什么时候写下的；没记的只说什么时候存进来，那个时间分不出两句话谁新谁旧。搜索按字词匹配，所以工具说明会请 AI 一次多递几种说法，搜到 0 条也别当成「没说过」；照不照做看那家 AI。每次搜索至少 2 个字、最多回 10 条；一次连接最多读到 100 条不同的记忆，要看更多请你本人打开本机 Studio。即使设了 `XYZ_MCP_ALLOW_FORGET=1`，AI 也删不了，只能把 `forget` 命令交给你自己运行；这个交接工具要同时设了 `XYZ_MCP_AUDIT_LOG` 才会出现（Studio 生成的配置已带），每次调用都会留一行审计（无参数 `["mcp"]` 自动复用 `start` 默认密钥与库目录，也可显式传 `--key` 与 `--dir`）：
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
- **挂载公开的 138 亿年因果数据（`--cosmos cosmos.xyz`）**：把按 ADR 0005 打包的公开 `cosmos.xyz` 放在 `vault/` 同级目录（或传 `--cosmos FILE.xyz`），`xyz-memory mcp` 就多出只读的 `xyz_cosmos_reach` / `xyz_cosmos_path` 工具，Studio 里也能打开对应的视窗。它是另一份公开数据，不是你的私密记忆。
- **跨设备同步**：每个分卷写成一个不再改动的 `vol-<UTC>-<hash>.xyze` 文件，名字里带时间和哈希，所以把 `vault/` 放进 iCloud、Syncthing 或网盘时，不同设备写出的分卷不会同名。我们没有逐家网盘实测；两台设备同时写入时，请自己留意。
- **一行安装**。macOS / Linux：`curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | sh`；Windows：`irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 | iex`。两条都先核对 SHA-256 再装，详见 [docs/INSTALL.md](docs/INSTALL.md)。
- **校验安装（macOS / Linux）**。运行 `bash scripts/install.sh`，校验 `SHA256SUMS.txt` 后装到 `~/.local/bin/xyz-memory`。如果那里已有一个不同的 `xyz-memory`（任何版本，包括从源码构建的新版），安装会停止、不动它；完全相同的就保持原样。用 `XYZ_INSTALL_DIR="$HOME/xyz-kernel/bin" bash scripts/install.sh` 换目录保留两份，确认要替换原文件再用 `bash scripts/install.sh --force`（仅限普通文件），原文件会先留成 `xyz-memory.bak-<UTC 时间>`。安装完成后，按提示里的完整路径启动新程序。安装器还会建短名 `xyz`（指向 `xyz-memory` 的链接，同一个程序）。它不会覆盖已有文件（`ln -s` 不加 `-f`），PATH 里已有 `xyz`（含指向不存在之处的链接）就不建。在常见 shell 配置里看到 `xyz` 的 alias、函数或缩写也不建；这一步只是顺手提示，可能认不全，认漏了也无害：交互 shell 里 alias 和函数本来就压过 PATH 里的程序。打 `xyz` 跑的不是它时，删掉那个链接、继续打 `xyz-memory` 即可。建短名这一步不改你的 shell 配置；只有安装目录不在 PATH 时，安装器才会往一个配置文件末尾追加两行 PATH（先备份、写明怎么撤回，设 `XYZ_NO_MODIFY_PATH=1` 就不动）。脚本和 MCP 配置请继续写 `xyz-memory`。
- **网页版与移动端 AI**（ChatGPT、DeepSeek、Kimi、通义千问 Qwen、豆包、智谱 GLM、Gemini、Grok、Claude 网页版、Perplexity、Muse 等）：打开 `xyz-memory start`，勾选你愿意分享的几条记忆，点一下**「复制选中的内容」**或**「复制成经验摘要」**，粘贴过去即可；文字会遮住看得出的邮箱、手机号、本机路径、密码样式和恢复份额，粘贴前请自己再看一遍。粘贴后，那段文字就在那家 AI 服务那里了。
- **AI 爬虫与多智能体入口**：详见 [llms.txt](llms.txt) 与 [AGENTS.md](AGENTS.md)。

---

## 完整内核与检查命令（`xyz-hyper`）

```bash
# 编译统一内核命令行
make build

# 运行必测回归与五来源记忆证据检查
make evidence

# 运行家庭口述史交接的端到端测试（含一个独立的 Python 阅读器，检查交出去的数据能脱离 XYZ 读出来）
bash scripts/family_handoff.sh

# 运行全套本地检查（vet、-race、覆盖率棘轮、0 死代码、0 告警、四端验真、四平台交叉编译、模糊测试）
make ci-local

# 启动本地 Web 应用（愿望、悬赏、小组、私信；只在本机打开，用终端打印的令牌链接登录）
./bin/xyz-hyper app

# 本机硬件极限读数；Git 复杂度热点与时间耦合（实验性）
./bin/xyz-hyper evolve
./bin/xyz-hyper hotspot
```

---

## 诚实清单：今天能用的和还不行的

| 能力 | 今天已测过 | 当前边界 / 还没做到 |
| :--- | :--- | :--- |
| **本地加密多卷记忆（`.xyze`）** | 自动分卷、AES-256-GCM 加密存储、跨卷搜索（BM25 加中英同义词，本地离线；英文要拼对）、五来源去重、本机记忆室、只能读和提议的 MCP | ChatGPT 官方 ZIP 可直接导入（保留时间与标题）；体积很大的 ZIP 导出走 `scripts/memory/memory_import.py`；还没有向量嵌入检索 |
| **便携 `.xyz` v2.0 胶囊** | Go、Python、Rust、浏览器 Web Crypto 四个验证程序 + Ed25519 验签 | 公钥怎么可信地分发，由用户或团队自己约定 |
| **多智能体与 P2P 协作** | 冻结祖先的写时复制冲突检测、回执幂等去重、CRDT 并发互助候选、整数分账守恒 | 公网上的大规模联邦和真人试点还没做 |
| **评测与对照（`JEPA` / `ControlledAB`）** | 在线更新、冻结基线的漂移检查、变慢就拒收、脱敏经验胶囊的晋级流程 | 只在合成 / 离线负载上验证过 |

### 已知的不足

- 钥匙 `owner.key` 是同一台电脑上没有口令的文件：能读你这个账户文件的人或程序也能打开库；丢了钥匙就再也打不开。
- 接 MCP 时，AI 能搜到库里每一条（没有逐条同意），搜到的原文会发给那家 AI 服务。
- 现成程序没有经过苹果公证；第一次运行时，macOS 会弹出无法验证的提示，Windows 会弹出 SmartScreen 提示。
- v1.0.0-alpha.3 的现成程序没有 `remember`、`forget`、`--version`；alpha.4 标签没有现成程序。
- 现在是预发布（alpha）版，请不要把它当成唯一的一份。发现问题，欢迎到 [Issues](https://github.com/zxx820102-create/xyz-kernel/issues) 告诉我们。

---

## 参与共建

不论是人还是 AI 助手，都按同一套可复现的规则来：
- 起步请读 [AGENTS.md](AGENTS.md)、[docs/START-HERE.md](docs/START-HERE.md) 与 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 硬性要求：`go.mod` 保持 **0 第三方依赖**、`doctor --all` 保持 **0 告警**、`deadcode` 保持 **0 不可达函数**、**0 隐私泄露**。
- 隐私检查：CI 里的 `privacy` 会扫提交、整棵树、PR 标题和正文。人名、家人词那一项要仓库设了 Actions secret `PRIVACY_WORDS` 才查；没设也会通过，但日志和小结里会写「私词检查未启用：未设私词表」。设法见 [CONTRIBUTING.md](CONTRIBUTING.md#private-word-list-for-maintainers)。
- 延伸文档：[docs/EVIDENCE-CIRCUIT.md](docs/EVIDENCE-CIRCUIT.md)、[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)、[docs/XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md)、[SECURITY.md](SECURITY.md)。

---

## 更多

- [docs/PATHS.md](docs/PATHS.md)：从哪开始——按角色的导航表（普通人、开发者、AI 智能体）。
- [CONTRIBUTING.md](CONTRIBUTING.md)：5 分钟跑起来、新手任务在哪、给 AI 助手的规矩、参与公共数据的规则。
- [llms.txt](llms.txt)：给 AI 助手看的短版。
- 许可：代码 [Apache-2.0](LICENSE)；公共数据（138 亿年链、人类进展图谱）CC BY-SA 4.0；个人记忆属于本人、不授权。详见 [DATA-LICENSE.md](DATA-LICENSE.md)。

---

## 站在谁的肩上

这个项目只是把前人已经做好的东西拼在一起。代码里实际用到的有：

- **Go 标准库**：`crypto/aes`、`crypto/cipher`（AES-GCM）、`crypto/sha256`、`crypto/hmac`、`crypto/ed25519`、`compress/gzip`。`xyz-memory` 只用 Go 标准库，没有第三方依赖。
- **标准与规范**：AES-GCM（NIST SP 800-38D）、SHA-256（FIPS 180-4）、HMAC（RFC 2104）、Ed25519（RFC 8032）、gzip（RFC 1952）、JSON-RPC 2.0 和 Model Context Protocol（MCP，`xyz-memory mcp` 用它跟 AI 客户端通信）。
- **算法**：Okapi BM25（搜索排序，`xyz-memory`）；GF(2^8) 上的 Shamir 秘密共享（`key-split` 的 3 份恢复码）；Merkle 树（`.xyz` 容器）。只在 `kernel/` 里用到的有：X25519 与 HKDF（前向保密握手）、Reed–Solomon 纠错码、布隆过滤器、CRDT。
- **数据**：138 亿年链里的原句来自维基百科的公开版本，感谢维基百科的贡献者；依 CC BY-SA 署名，见 [DATA-LICENSE.md](DATA-LICENSE.md)。
- 也感谢每一位报过问题、提过修改的人。

如果你在自己的项目里把其中某一块做得更好，也算这件事做对了。
