# XYZ Kernel (`xyz-kernel`) — 本地加密 AI 主权记忆与共同进化内核

[English](README.md) | **简体中文**

**把散落在 ChatGPT、Claude、Codex、Claude Code、Grok、Antigravity 与本地笔记里的记忆，零外部依赖加密收归己有；用 Go / Python / 零 Crate Rust / 浏览器 Web Crypto 四端逐比特验真 `.xyz` v2.0 胶囊；让全人类与 AI 智能体在「小 XYZ → 中 XYZ → 大 XYZ」三层螺旋里安全共同进化。**

[![CI](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml)
[![Security](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

---

## 为什么需要 XYZ？

你过去几年里最珍贵的想法、决定、研究与对话，现在被锁在不同的 AI 平台和设备里。一旦换账号、换软件、换模型，或者某个服务停止运营，你的记忆连续性就会瞬间断裂。

`xyz-kernel` 用一套零第三方依赖的开源底座，给你四条实打实的保障：
- **记得住、找得到（`xyz-memory`）**：支持把 ChatGPT、Claude、Claude Code、Codex 与纯文本笔记导入本地 AES-256-GCM 加密的多卷 `.xyze` 记忆库（自动分卷 `vol-0001.xyze`…），跨卷毫秒检索，保留来源证据去重。
- **到处验得真（`.xyz` v2.0）**：标准开放容器格式，由 Go、Python、零第三方库 Rust 与离线浏览器 Web Crypto 四套独立实现逐比特一致验真，并支持 Ed25519 签名与防解压炸弹保护。
- **真由本人做主**：主权记忆室严格只绑本机 `127.0.0.1`、带随机 `HttpOnly` 口令，支持勾选条目一键生成脱敏摘录或经验胶囊（自动遮蔽邮箱、本机路径与手机号），原件永远不离开你的电脑。
- **越用越好、不把系统改崩（小 / 中 / 大 XYZ 三层螺旋）**：个人节点自由演化，只向上共享经过脱敏且带证伪反例的经验胶囊；进入公共主干前必须过非作者复核、真实 A/B 对照与防伪回归电路（`make evidence`）。

---

## 快速上手：启动你的本地主权记忆室

请在克隆下来的 `xyz-kernel` 仓库根目录（含 `go.mod`）内执行以下命令：

```bash
# 1. 编译零依赖本地记忆工具（纯 Go 标准库）
go build -o bin/xyz-memory ./cmd/xyz-memory

# 2. 在仓库外生成你自己的 32 字节本地密钥（切勿放进 Git！）
./bin/xyz-memory init-key --key ~/xyz-demo.key

# 3. 启动仅本机可访问的「XYZ 主权记忆室」可视化界面
./bin/xyz-memory studio --key ~/xyz-demo.key --dir ~/xyz-demo-vault
```

打开终端打印的 `http://127.0.0.1:.../?token=...` 链接，即可直接拖入 `.md`、`.txt`、`.jsonl` 或 `xyz.memory.v1` 文件，自动去重并按卷加密入库，跨卷搜索，勾选几条一键复制安全交接摘录或脱敏经验胶囊。

批量导入整夹笔记或官方导出包：
```bash
# 一键批量导入整个本地文件夹（自动多卷加密）
./bin/xyz-memory import-folder --key ~/xyz-demo.key --dir ~/xyz-demo-vault --from /path/to/notes --source text

# 预览并安全管道导入 ChatGPT / Claude / Codex / Claude Code 官方导出（详见 scripts/memory/README.md）
python3 -I -S scripts/memory/memory_import.py --source chatgpt /path/to/export.zip
```

---

## 怎样接进你正在用的各种 AI（Claude / Cursor / Antigravity / Codex / Grok / Muse）？

- **支持 MCP 的本地 AI 客户端**（Claude Desktop、Cursor、Antigravity、Codex、Windsurf 等）：`xyz-memory` 内置零依赖只读 MCP 协议服务，填一段本地配置就能让 AI 在本机直接搜索你的加密 `.xyze` 卷，原件绝不上传云端：
```json
{
  "mcpServers": {
    "xyz-memory": {
      "command": "/path/to/xyz-kernel/bin/xyz-memory",
      "args": ["mcp", "--key", "/private/path/owner.key", "--dir", "/private/path/vault"]
    }
  }
}
```
- **网页版 AI**（ChatGPT、Grok、Claude 网页版、Perplexity、Muse 等）：打开 `xyz-memory studio`，勾选你愿意分享的几条记忆，点一下**「复制安全交接摘录」**或**「提炼脱敏经验胶囊」**，直接粘贴过去即可。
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
| **本地加密多卷记忆（`.xyze`）** | 自动多卷分片、AES-256-GCM 静态加密、跨卷搜索、五来源去重、本机可视化记忆室、只读 MCP 接入 | 目前为精准关键词检索（本地语义检索规划中）；大体积官方 ZIP 导出走 `scripts/memory/memory_import.py` |
| **便携 `.xyz` v2.0 胶囊** | Go、Python、零依赖 Rust、浏览器 Web Crypto 四端逐比特验真 + Ed25519 验签 | 外部公钥信任分发由用户或团队自行约定 |
| **多智能体与 P2P 协作安全** | 冻结祖先 CoW 冲突检测、持久化回执幂等防重放、CRDT 并发帮手候选、整数分账守恒 | 大规模公网联邦与真人试点仍在推进 |
| **共同进化（`JEPA` / `ControlledAB` / 三层螺旋）** | 在线转移更新、冻结基线漂移检查、变慢诚实拒收、脱敏经验胶囊三层晋级 | 仅在合成/离线负载验证；本地基准绝不自动上线 |

---

## 参与共建（面向全人类与所有 AI 智能体）

所有人类开发者与 AI 模型（Claude、ChatGPT、Codex、Gemini、Cursor、OpenCode）共用同一套可复现契约：
- 起步请读 [AGENTS.md](AGENTS.md)、[docs/START-HERE.md](docs/START-HERE.md) 与 [CONTRIBUTING.md](CONTRIBUTING.md)。
- 硬红线：`go.mod` 保持 **0 第三方依赖**、`doctor --all` 保持 **0 告警**、`deadcode` 保持 **0 不可达函数**、**0 隐私泄露**。
- 延伸文档：[docs/EVIDENCE-CIRCUIT.md](docs/EVIDENCE-CIRCUIT.md)、[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)、[docs/XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md)、[SECURITY.md](SECURITY.md)。
