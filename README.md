<div align="center">

# XYZ · 星际疗愈

**XYZ 是一个人的加密记忆保险箱的开源内核；「星际疗愈」是建立在它上面、给人用的 APP。**

**XYZ is the open-source core of a personal encrypted memory vault. 星际疗愈 is the app for people built on top of it.**

[English](#in-english) · [简体中文完整版](README.zh-CN.md) · [llms.txt](llms.txt) · [参与 Contributing](CONTRIBUTING.md) · [官网 Website](https://uvwxyz.cc.cd/)

[![CI](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/ci.yml)
[![Security](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml/badge.svg)](https://github.com/zxx820102-create/xyz-kernel/actions/workflows/security.yml)
[![Zero Deps](https://img.shields.io/badge/Go_Dependencies-0_External-0e8a16.svg)](go.mod)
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
- Windows 请[下载 .exe](#download-a-ready-made-program)。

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

### In English

- **Who it is for**: people who want their notes, AI chat history and the words they want to keep stored on their own computer; and developers and AI agents who build on it.
- **What it does**: imports ChatGPT/Claude exports and your own notes into one encrypted vault you search locally. Studio's Copy selected hands over only the entries you tick (it masks the emails, phone numbers, local paths, password-like text and recovery shares it can recognise; read it over yourself before pasting it to anyone or to an AI); over MCP, the AI can search every entry, and whatever it finds is sent to that AI's company.
- **Where it lives, who can read it**: in an encrypted folder on your computer (AES-256-GCM); the Studio opens only on `127.0.0.1`. The key, `owner.key`, is a file on the same computer with no passphrase: anyone or anything that can read your account's files can open the vault, and losing the key loses the vault, so back it up. Whatever you let an AI read is sent to that AI's company.

This is a pre-release (alpha). Do not keep your only copy here. It is not a medical product.

**Install (macOS on Apple silicon or Intel / Linux x86_64; Linux ARM64 from v1.0.0-alpha.5)**: three steps. 1) Open a terminal (macOS: press ⌘+Space, type Terminal, press Enter). 2) Paste the one-line command above and press Enter: it downloads the newest release (pre-releases included), checks its SHA-256 and installs `~/.local/bin/xyz-memory`. 3) When you see `Verified & installed`, run the last command it prints (like `~/.local/bin/xyz-memory start`). If that directory is not on your PATH, the installer appends two marked lines to your shell file (`~/.zshrc`; for bash the first existing of `~/.bash_profile`, `~/.bash_login`, `~/.profile` on macOS or `~/.bashrc` on Linux; its own file for fish; csh/tcsh get a printed command only), keeps a backup and tells you how to undo it; set `XYZ_NO_MODIFY_PATH=1` to stop it. The first run creates your key: open a second terminal window and back it up with `key-split` right away. Next time, open a terminal and run `xyz start` again (or `xyz-memory start`; if the shell says command not found, run `~/.local/bin/xyz-memory start`): every start prints a new link and the old link stops working; keep that window open, because closing it stops Studio. On Windows, download the .exe below. Versions, an existing file at the same path, another install directory and the short name `xyz` are in [docs/INSTALL.md](docs/INSTALL.md).

**Names**: XYZ is the open-source kernel and file format, for developers and AI agents; 星际疗愈 is the app and website for people. The repository `xyz-kernel` and the command `xyz-memory` keep their names; from v1.0.0-alpha.5 there is also the short name `xyz` for the same program.

Developer details start below. 开发者细节从这里往下。

---

## Compared with relying on each AI's own memory

| Each AI's built-in memory | With `xyz-kernel` |
| :--- | :--- |
| Memory is spread across ChatGPT, Claude, DeepSeek, Kimi, Qwen, Grok, Cursor, or one cloud account | After import it lives in an encrypted folder on your computer (`.xyze` volumes, AES-256-GCM) under your own `owner.key` file, and you can search it offline. The data is local files, and the `.xyz` container format has a public spec ([XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md)), so reading it does not depend on one company's service |
| Switching models means re-explaining your background and decisions | A local **MCP server** (the AI reads; to keep something it can only hand you a sentence, saved when you press Keep), or tick a few entries in Studio and copy a **handoff excerpt** into another AI (the excerpt holds only the entries you tick and masks the emails, phone numbers, local paths, password-like text and recovery shares it can recognise; read it over yourself first; MCP can search every entry) |
| Several agents edit one codebase and overwrite each other, or just say "it got better" | Changes must pass the `make evidence` regression check and non-author review before merging; a controlled A/B check that shows no gain is not accepted, and the failure is kept |
| Reliability rests on a vendor's word | `go.mod` has no third-party dependencies; `.xyz` v2.0 has four independent verifiers (Go, Python, Rust, browser) you can run yourself |

---

<!-- cosmos-status:begin -->
## Tracing 13.8 billion years

Reading as of 2026-12-22 14:56:58 UTC+8 (it does not update itself): 2349/3192 steps reachable (73.6%) · 325 weak components · Human steps A 44/69 · B 54/69 · Version e63be1156909

The percentage only measures connectivity, not how much is understood or proven. Some paths still need review. Maintainers refresh it with `make cosmos-status` ([steps](kernel/chain/README.md#cosmos-status)).

[How we count](docs/cosmos-status.md) · [Explore the story](https://zxx820102-create.github.io/xyz-portal/cosmos.html) · [Check one sentence](https://github.com/zxx820102-create/xyz-kernel/issues/new?template=verify_cosmos_edge.yml) · [XYZ home](https://uvwxyz.cc.cd/)
<!-- cosmos-status:end -->

---

## Ideas for later

What we grow into, stage by stage, and what counts as getting there: [docs/LADDER.md](docs/LADDER.md). Longer-term ideas (the three-spiral outline, the collaboration model, hardware and network plans) are in [docs/ROADMAP-2030.md](docs/ROADMAP-2030.md). They are ideas, not promises; what works today is what the install steps and commands above describe.

---

## What problem it addresses

Your chats with AI and your own notes are spread across different platforms. Change accounts, apps or models, or lose a service that shuts down, and you have to gather them again. `xyz-kernel` keeps them in one folder on your computer, and tries to use open, checkable pieces to do it:

- **Remember & find (`xyz-memory`)**: import exports from ChatGPT, Claude, Claude Code, Codex and plain notes into AES-256-GCM encrypted, multi-volume `.xyze` vaults (volumes are named like `vol-<UTC time>-<hash>.xyze`), search across volumes (BM25 ranking plus bilingual fuzzy matching), keep sources and remove duplicates.
- **Verify it yourself (`.xyz` v2.0)**: an open container format with four independent verifiers (Go, Python, Rust with no third-party crates, and browser Web Crypto) and Ed25519 signatures.
- **You stay in control**: Studio binds only to `127.0.0.1` and signs you in with a random token and an `HttpOnly` cookie; you can tick entries to make a handoff excerpt or wisdom capsule (it masks the emails, phone numbers, local paths, password-like text and recovery shares it can recognise; read it over yourself before copying it to anyone or to an AI). The vault file stays on your computer; whatever you let an AI read is sent to that AI service.
- **Changes get checked**: before reaching the main branch, a change passes the `make evidence` regression check, a real A/B comparison and non-author review (see [CONTRIBUTING.md](CONTRIBUTING.md)).

- **Why `.xyz` vs `.xyze`?** Both share the same `.xyz` capsule format underneath. `.xyze` (`E` = Encrypted) wraps it in AES-256-GCM and uses a different extension as a reminder: a `.xyze` file is private, so do not share it as if it were a public verifiable `.xyz` capsule.

---

## Where things are in the code

This is a directory index, not a promise of capability; what each file does, and how well, is whatever its tests show. Most of it lives in `kernel/`, and the ready-made `xyz-memory` does not necessarily use it.

- **Encryption & verification**: Ed25519 signatures, AES-256-GCM encryption, a session-key handshake demo ([pfs_handshake.go](kernel/pfs_handshake.go); the TCP capsule sync does not use it and sends plaintext, so use that sync only on this machine or a network you trust; the `xyz-memory` vault path does not go through it), two-level Merkle roots ([portable_capsule.go](kernel/portable_capsule.go)); the Python verifier ([verify_xyz_v2.py](verifiers/python/verify_xyz_v2.py)), the pure Rust verifier ([verify_xyz_v2.rs](verifiers/rust/verify_xyz_v2.rs)) and the browser Web Crypto page ([xyz-browser-verifier.html](verifiers/web/xyz-browser-verifier.html)).
- **Storage & search**: a sharded mmap write-ahead log with atomic append ([sharded_mmap_wal.go](kernel/sharded_mmap_wal.go), [wal_append.go](kernel/wal_append.go)), a compress-on-write DAG ([compressed_dag_mesh.go](kernel/compressed_dag_mesh.go)), a Bloom-filter index ([nano_bloom_lookup.go](kernel/nano_bloom_lookup.go)), a predictive cache ([predictive_hebbian_cache.go](kernel/predictive_hebbian_cache.go)), and conversion between Git and `.xyz` capsules ([git_bridge.go](cmd/xyz-hyper/git_bridge.go)).
- **Collaboration & consent**: copy-on-write branches ([cow_agent_layer.go](kernel/cow_agent_layer.go)), a pausable durable runtime ([durable_runtime.go](kernel/durable_runtime.go)), revocable consent records ([bitemporal_sovereignty.go](kernel/bitemporal_sovereignty.go), [consent_capability.go](kernel/consent_capability.go)), CRDT concurrent offers of help ([p2p_care_offers.go](kernel/p2p_care_offers.go)), integer-unit accounting ([care_bounty_units.go](kernel/care_bounty_units.go)), and an in-process demo of encrypted messages ([sovereign_messaging.go](kernel/sovereign_messaging.go); both sides' keys are made in the same process, so it is not end-to-end encryption between two devices).
- **Measurement & comparison**: a live hardware-limit reading ([limit_cone_live.go](kernel/limit_cone_live.go)), a Git complexity-hotspot and temporal-coupling analyzer ([hotspot_git.go](cmd/xyz-hyper/hotspot_git.go)), an online-learning prediction model ([jepa_world_model.go](kernel/jepa_world_model.go)), A/B comparison ([ab_evolution.go](kernel/ab_evolution.go)), the evidence-check script ([evidence_gate.py](scripts/evidence_gate.py)) and a layered router ([tri_spiral.go](kernel/tri_spiral.go)).

---

## How to work together

Collaborate through GitHub Issues, Discussions and PRs; a first-timer can start from an issue labelled `good first issue`. Rules and steps are in [CONTRIBUTING.md](CONTRIBUTING.md); the small / medium / large layered-collaboration outline is in [docs/ROADMAP-2030.md](docs/ROADMAP-2030.md).

---

## Quickstart: Local Sovereign Memory Studio

> **Back up your key right away.** `start` auto-creates a private key, `owner.key`. If it is lost, this memory can never be opened again. Right after the first `start`, run `key-split` (below) in a terminal and keep the 3 recovery shares in 3 different places. Key location: macOS `~/Library/Application Support/xyz-memory/owner.key`; Linux `${XDG_CONFIG_HOME:-~/.config}/xyz-memory/owner.key`; Windows `%AppData%\xyz-memory\owner.key`.

### Download a ready-made program

No Go needed. These are pre-release (alpha) builds. On the [Releases page](https://github.com/zxx820102-create/xyz-kernel/releases), under Assets of the newest release, download only one file:

| Your computer | How to tell | Download this file |
| :--- | :--- | :--- |
| Mac with an Apple chip (M1, M2, M3, M4…) | Apple menu → About This Mac: the "Chip" line says Apple | `xyz-memory-darwin-arm64` |
| Mac with an Intel chip | About This Mac: the "Processor" line says Intel | `xyz-memory-darwin-amd64` |
| Windows (64-bit, a typical Intel/AMD PC) | Settings → System → About: "System type" says 64-bit, x64-based | `xyz-memory-windows-amd64.exe` |
| Linux (x86_64) | Run `uname -m` in a terminal; it prints `x86_64` | `xyz-memory-linux-amd64` |

Files starting with `xyz-hyper`, the `.wasm` and `.xyz` files and `SHA256SUMS.txt` are for developers; skip them. From v1.0.0-alpha.5 each `xyz-memory-…` file also comes as `xyz-…` (for example `xyz-darwin-arm64`): the same bytes under the short name, so one of the two is enough. From v1.0.0-alpha.5 there are also files for ARM: `xyz-memory-linux-arm64` (Linux, `uname -m` prints `aarch64`) and `xyz-memory-windows-arm64.exe` (Windows on ARM). v1.0.0-alpha.3 has neither ARM file; if your computer is not covered by the release you see, follow "Build from source" below.

**Rather not open a terminal?** (Only in releases after v1.0.0-alpha.6; if the Assets you see do not list these files, use the table above for now.) Download the desktop bundle: `XYZ-macOS-arm64.zip` for a Mac with an Apple chip, `XYZ-macOS-amd64.zip` for an Intel Mac, `XYZ-Windows-amd64.zip` for Windows, `XYZ-Linux-amd64.zip` for Linux. After unzipping: on Mac double-click `Start-XYZ.command`; on Windows double-click `XYZ\Start-XYZ.bat`; on Linux run `XYZ/Start-XYZ.sh` (in some file managers a double-click on `XYZ/XYZ.desktop` works too). The bundles are not signed or notarized: macOS blocks the first double-click, so go to System Settings → Privacy & Security, click Open Anyway, and double-click again; if Windows SmartScreen appears, click More info → Run anyway.

**Mac**: open Terminal (Finder → Applications → Utilities → Terminal) and type these lines (on an Intel Mac, replace `arm64` with `amd64`):

```bash
cd ~/Downloads
chmod +x xyz-memory-darwin-arm64
./xyz-memory-darwin-arm64 start
```

`chmod +x` lets the downloaded file run; without it you get `permission denied`. The program is not notarized by Apple, so the first run may show a dialog saying macOS cannot verify it. Close the dialog (do not choose Move to Trash), open System Settings → Privacy & Security, find the file near the bottom and click Open Anyway. Then type `./xyz-memory-darwin-arm64 start` again and choose Open or Open Anyway in the dialog.

**Windows**: open your Downloads folder, right-click an empty spot and choose Open in Terminal (on Windows 10, hold Shift while right-clicking and choose Open PowerShell window here), then type:

```powershell
.\xyz-memory-windows-amd64.exe start
```

If "Windows protected your PC" (SmartScreen) appears, click More info, then Run anyway.

**Linux**: in the download folder, run `chmod +x xyz-memory-linux-amd64 && ./xyz-memory-linux-amd64 start`.

The downloaded file name is the command you type. Wherever this page says `xyz-memory`, use your downloaded file instead, for example `./xyz-memory-darwin-arm64 key-split …` or `.\xyz-memory-windows-amd64.exe key-split …`.

### Build from source

These steps need Go ≥ 1.26 (`go.mod` says `go 1.26`). Run them from inside the cloned `xyz-kernel` directory (the folder containing `go.mod`):

```bash
# 1. Build the zero-dependency personal memory tool (pure Go stdlib)
go build -o bin/xyz-memory ./cmd/xyz-memory

# 2. One-word launch (auto-creates private key & vault in your OS config dir, opens Studio on 127.0.0.1)
./bin/xyz-memory start

# Optional: split your key into 3 offline recovery shares (any 2 restore it; 1 alone cannot) — e.g. 1 with family, 1 on paper, 1 on USB
# Run it in a real terminal (it refuses to print shares when piped). Use the key path for your system:
#   macOS:   ~/Library/Application Support/xyz-memory/owner.key
#   Linux:   ${XDG_CONFIG_HOME:-~/.config}/xyz-memory/owner.key
#   Windows: %AppData%\xyz-memory\owner.key
./bin/xyz-memory key-split --key "$HOME/Library/Application Support/xyz-memory/owner.key"   # macOS example

# Lost the key? Rebuild it from any 2 of the 3 shares. It writes the new key file only after the rebuilt key opens your vault:
./bin/xyz-memory key-recover --s1 "<share 1>" --s2 "<share 2>" --key "$HOME/Library/Application Support/xyz-memory/owner.key"
```

`start` needs no flags. The lower-level `studio` command (and `mcp`) needs both `--key FILE` and `--dir DIR`; the vault that `start` uses sits next to the key, in a `vault` folder. If you are unsure, just use `start`.

Open the printed `http://127.0.0.1:.../?token=...` link in your browser to drag-and-drop ChatGPT or Claude `conversations.json`, `.jsonl`, `.md`, or `.txt` files directly — auto-sharded into encrypted `.xyze` volumes, searchable by keyword (Chinese or English), and ready for 1-click handoff excerpts or wisdom capsules (masked as described above; read them over before pasting).

`xyz-memory remember "text"` (or `add`) saves one note into the vault that `start` uses, through the same path as the Studio note box, and prints its ID. Put `-` in place of the text to read it from stdin: run `xyz-memory remember -`, type the text, then press Ctrl-D (on Windows, Ctrl-Z then Enter). Typed this way, the text never appears on the command line, so it stays out of your shell history and `ps`. Piping it in with `echo` or `printf` still leaves it in your history.

`xyz-memory forget <ID> [--yes [--no-receipt] | --verify-receipt]`

Confirm a deletion yourself, in your own terminal or in Studio; through MCP an AI can only hand you this command. An AI that can run commands on your computer (for example a coding agent with terminal access) can do whatever you can do there, including this command; whether it may is set by that AI app's permissions. Without `--yes` nothing is deleted: if the ID is in the vault, it shows the entry and the warning and exits non-zero. With `--yes` it deletes and says how many entries were removed. Unless you pass `--no-receipt`, it keeps a deletion receipt (a keyed check value of the ID and the time, no text) in `forget-receipts.xyze` in the vault folder; `--verify-receipt` checks it.

What it covers and what it cannot: every read (search, stats, show, list, merge, export, MCP, Studio) compares each entry's ID with the receipt and hides a forgotten one, whichever volume or backup copy at the top of the vault folder it turns up in (a volume in a subfolder of the vault, opened directly with `show --in`, is not checked); you are told, and `forget` on that ID clears that copy for good. If you type a forgotten sentence again yourself (`remember`, or the Studio note box), it is saved again and its receipt row is taken back. Import, a dropped file and `import-folder` do not bring a forgotten entry back, and say how to save it by hand; one known gap: with `import-folder`, a file whose name only differs in letter case or Unicode form (for example NFD) can bring it back. Not covered: with `--no-receipt` nothing records the ID, so an earlier copy of that volume (a backup, a folder copy) put back later brings the entry back, with no warning. A sentence an older version forgot and that you then saved again with that older version stays hidden, because its receipt remains; run `remember` on it once by hand to get it back. Copies outside the vault folder, other computers, and a whole-folder restore that also rolls the receipt back are likewise not covered.

This removes the memory from the local vault. You cannot undo it. Previous exports, your backups and the original files you imported are outside the vault and remain unchanged. This cannot remove content already shared with an AI from its chat history. The system does not guarantee immediate erasure of local APFS snapshots on macOS or old data blocks on SSDs.

Note: `forget` is in the ready-made programs from v1.0.0-alpha.5. The v1.0.0-alpha.3 binaries do not have it (running it only prints usage), and neither does the v1.0.0-alpha.4 tag (which has no ready-made programs). On those, build from source (the steps above, or `go install …@main` from the Developer row). `drop` in alpha.3 is not deletion (nor in any later version): it writes a copy without the entry, and the memory stays in its original volume.

For batch folder import or structured ChatGPT/Claude ZIP exports:
```bash
# Batch-import a local folder of notes or JSONL sessions into auto-sharded encrypted volumes
./bin/xyz-memory import-folder --key ~/xyz-demo.key --dir ~/xyz-demo-vault --from /path/to/notes

# An official ChatGPT .zip can go into the folder as is (or into Studio, up to 64 MB); the time and title an export carries are stored with each message. Over the Studio limit, the page prints this command with your real key and folder to copy
# Preview & pipe official ChatGPT/Claude/Codex/Claude-Code exports (see scripts/memory/README.md)
python3 -I -S scripts/memory/memory_import.py --source chatgpt /path/to/export.zip
```

### Connect to your AI app
- **Local MCP clients** (for example Claude Desktop and Cursor; Antigravity, Codex, Windsurf, Zed, Cline, Roo Code and OpenCode are set up the same way, but we have not tested each one): run `xyz-memory` as a local MCP stdio server so your AI can search your encrypted `.xyze` vaults. Through this server the AI cannot change them: when you change a plan it can hand you one sentence, which waits in Studio until you press Keep; from then on a search that finds the old plan shows the new one first. With the config Studio gives you, it shows how often an AI searched today, and one button pauses all of them. An AI that can run commands on your computer (such as Claude Code) could write without this server, so read a command before you approve it. Your data is stored on this computer; every entry the AI reads is sent to that AI's service (for Claude Desktop, Cursor and other cloud models, to that company, under its retention rules). Each entry says when it was written, if the export recorded that; otherwise only when it was saved here, which does not show which of two entries is newer. Matching is by words, so the tool asks the AI to send several synonyms at once and not to read 0 matches as "never said"; whether it does is up to that AI. Searches need at least 2 characters and return at most 10 entries; one connection can read at most 100 different entries, and for more you open Studio on this computer. Even with `XYZ_MCP_ALLOW_FORGET=1` the AI cannot delete: it can only hand you the `forget` command to run yourself. That handoff tool appears only when `XYZ_MCP_AUDIT_LOG` is set too (the config Studio generates already sets it), so every such call leaves an audit line (0-flag `["mcp"]` reuses `start`'s default vault, or pass `--key` and `--dir` for a custom vault):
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
- **Mounting the public 13.8-billion-year data (`--cosmos cosmos.xyz`)**: put a public `cosmos.xyz` capsule (packed per ADR 0005) next to your `vault/` folder, or pass `--cosmos FILE.xyz`, and `xyz-memory mcp` gains the read-only `xyz_cosmos_reach` / `xyz_cosmos_path` tools; Studio can open the matching panel. It is a separate public dataset, not your private memory.
- **Syncing across devices**: each volume is written once as a `vol-<UTC>-<hash>.xyze` file whose name carries the time and a hash, so when you put `vault/` in iCloud, Dropbox, OneDrive or Syncthing, volumes written on different devices do not share a name. We have not tested each sync service; if two devices write at the same time, keep an eye on it yourself.
- **One-line install**. macOS / Linux: `curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | sh`; Windows: `irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 | iex`. Both verify SHA-256 before installing; see [docs/INSTALL.md](docs/INSTALL.md).
- **Verified install (macOS / Linux)**. `bash scripts/install.sh` checks `SHA256SUMS.txt` before installing to `~/.local/bin/xyz-memory`. If a different `xyz-memory` is already there (any version, including a newer source build), installation stops and leaves it untouched; an identical one is left as is. Use `XYZ_INSTALL_DIR="$HOME/xyz-kernel/bin" bash scripts/install.sh` to keep both, or `bash scripts/install.sh --force` to replace a regular file; the old file is first kept as `xyz-memory.bak-<UTC time>`. The installer prints the exact command to start the new copy. It also adds the short name `xyz` (a link to `xyz-memory`, same program). It does not overwrite an existing file (`ln -s` without `-f`) and skips the link when `xyz` is already on PATH (a link that points nowhere counts). It also skips it when it spots an `xyz` alias, function or abbreviation in the usual shell config files; that scan is only a courtesy and can miss some, which is harmless because in your interactive shell an alias or function always wins over a program on PATH. If typing `xyz` runs something else, remove the link and keep typing `xyz-memory`. Making the short name does not edit your shell config; only when the install directory is not on PATH does the installer append two PATH lines to one shell file (with a backup and undo instructions; set `XYZ_NO_MODIFY_PATH=1` to skip it). Scripts and MCP configs should keep `xyz-memory`.
- **Web & Mobile AI Clients** (ChatGPT, DeepSeek, Kimi, Qwen, Doubao, GLM, Gemini, Grok, Claude Web, Perplexity, Muse): open `xyz-memory start`, select the exact memories you want to share, and click **Copy selected** and paste it. The text masks the emails, phone numbers, local paths, password-like text and recovery shares it can recognise; read it over yourself first. Once pasted, that text is with that AI service.
- **AI Crawler Index**: see [llms.txt](llms.txt) and [AGENTS.md](AGENTS.md).

---

## Full Kernel & Check CLI (`xyz-hyper`)

```bash
# Build the unified kernel CLI
make build

# Run the mandatory regression checks and the 5-source memory evidence check
make evidence

# Run the end-to-end tests for the family oral-history handoff (includes a standalone Python reader, to check the handed-over data can be read without XYZ)
bash scripts/family_handoff.sh

# Run the full local checks (vet, -race, coverage ratchet, 0 deadcode, 0 doctor findings, 4-language verify, 4-OS build, fuzz)
make ci-local

# Launch the local web app (wishes, bounties, guilds, DMs; opens on this machine only, sign in with the token link it prints)
./bin/xyz-hyper app

# Local hardware-limit reading; Git complexity hotspots and temporal coupling (experimental)
./bin/xyz-hyper evolve
./bin/xyz-hyper hotspot
```

> Security note: For `studio`, `app`, `atlas-live`, and `heal`, always open the `/?token=...` link printed by that local service. Bare addresses return `401`/`403` until signed in. See [docs/LOCAL-APP-SECURITY.md](docs/LOCAL-APP-SECURITY.md).

---

## Repository Layout

```text
xyz-kernel/
├── cmd/xyz-memory/    # Local memory Studio, auto multi-volume .xyze vaults, wisdom capsules
├── cmd/xyz-hyper/     # Unified kernel CLI: app, heal, evolve, hotspot, doctor, gate, pack/verify, git-seal
├── kernel/            # Zero-dependency Go core (storage, .xyz v2.0, consent, P2P CRDT offers, tri-spiral, JEPA)
├── verifiers/         # Independent .xyz v2.0 verifiers: Python, zero-crate Rust, Browser Web Crypto
├── scripts/memory/    # Stdlib Python converters for ChatGPT, Claude, Codex, Claude Code & plain text
├── scripts/           # Evidence circuit (evidence_gate.py, regressions.json), local CI, family handoff drill
├── docs/              # Specs & guides (START-HERE.md, ARCHITECTURE.md, XYZ-FORMAT-SPEC-v2.md, EVIDENCE-CIRCUIT.md)
└── .github/workflows/ # Native Ubuntu, macOS & Windows CI, govulncheck, fuzzing, gated releases
```

---

## Honest Status: what works today and what does not

| Area | Tested today | Current boundary / not done yet |
| :--- | :--- | :--- |
| **Encrypted local memory (`.xyze`)** | Auto multi-volume sharding, AES-256-GCM at rest, cross-volume search (BM25 plus bilingual synonyms, local and offline; English words must be spelled right), 5-source dedup, local Studio, MCP that reads and can only propose | An official ChatGPT ZIP imports directly (time and title kept); very large ZIP exports use `scripts/memory/memory_import.py`; there is no embedding-based search |
| **Portable `.xyz` v2.0 capsules** | Four verifiers (Go, Python, Rust, browser Web Crypto) plus Ed25519 signatures | How public keys are distributed and trusted is left to the user or team |
| **Multi-agent & P2P collaboration** | Frozen-ancestor copy-on-write conflict detection, receipt idempotency, CRDT concurrent offers of help, integer-unit accounting that balances | Large-scale WAN federation and real-person pilots are not done |
| **Evaluation & comparison (`JEPA`, `ControlledAB`)** | Online updates, frozen-baseline drift checks, rejection when slower, a promotion flow for sanitized wisdom capsules | Verified only on offline / synthetic workloads |

### Known limits

- The key `owner.key` is a file on the same computer with no passphrase: anyone or anything that can read your account's files can open the vault, and losing it means the vault cannot be opened again.
- Over MCP the AI can search every entry (there is no per-entry consent), and whatever it finds is sent to that AI service.
- The ready-made programs are not notarized by Apple; on first run macOS shows a "cannot verify" dialog and Windows shows SmartScreen.
- The v1.0.0-alpha.3 ready-made program has no `remember`, `forget` or `--version`; the v1.0.0-alpha.4 tag has no ready-made programs.
- This is a pre-release (alpha); do not keep your only copy here. If you find a problem, please tell us in [Issues](https://github.com/zxx820102-create/xyz-kernel/issues).

---

## Contributing (humans & AI agents)

People and AI assistants follow the same reproducible rules:
- Start with [AGENTS.md](AGENTS.md), [docs/START-HERE.md](docs/START-HERE.md), and [CONTRIBUTING.md](CONTRIBUTING.md).
- Hard requirements: `go.mod` stays at **zero third-party dependencies**, `doctor --all` at **0 findings**, `deadcode` at **0 unreachable**, and **0 private leaks**.
- Privacy gate: the `privacy` CI job scans commits, the tree and the PR title/body. The private-word check (names, family words) only runs when the repository has an Actions secret `PRIVACY_WORDS`; without it the job still passes but prints "私词检查未启用：未设私词表" in the log and the job summary. How to set it: see [CONTRIBUTING.md](CONTRIBUTING.md#private-word-list-for-maintainers).
- Further reading: [docs/EVIDENCE-CIRCUIT.md](docs/EVIDENCE-CIRCUIT.md), [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md), [docs/XYZ-FORMAT-SPEC-v2.md](docs/XYZ-FORMAT-SPEC-v2.md), and [SECURITY.md](SECURITY.md).

---

## More · 更多

- [docs/PATHS.md](docs/PATHS.md): who starts where — the role table for people, developers and AI agents (从哪开始：按角色的导航表).
- [CONTRIBUTING.md](CONTRIBUTING.md): run it in 5 minutes, first issues, rules for AI assistants and for public data.
- [llms.txt](llms.txt): the short version for AI assistants.
- License: code [Apache-2.0](LICENSE); public data (the 13.8-billion-year chain, the human progress atlas) CC BY-SA 4.0; personal memory belongs to its owner and is not licensed. See [DATA-LICENSE.md](DATA-LICENSE.md).

---

## Standing on whose shoulders

This project mostly puts together things others built first. What the code actually uses:

- **Go standard library**: `crypto/aes`, `crypto/cipher` (AES-GCM), `crypto/sha256`, `crypto/hmac`, `crypto/ed25519`, `compress/gzip`. `xyz-memory` uses only the Go standard library, with no third-party dependencies.
- **Standards and specifications**: AES-GCM (NIST SP 800-38D), SHA-256 (FIPS 180-4), HMAC (RFC 2104), Ed25519 (RFC 8032), gzip (RFC 1952), JSON-RPC 2.0 and the Model Context Protocol (MCP; `xyz-memory mcp` uses it to talk to AI clients).
- **Algorithms**: Okapi BM25 (search ranking, `xyz-memory`); Shamir secret sharing over GF(2^8) (the 3 recovery shares from `key-split`); Merkle trees (the `.xyz` container). Used only in `kernel/`: X25519 and HKDF (the forward-secret handshake), Reed–Solomon error correction, Bloom filters, CRDTs.
- **Data**: the original sentences in the 13.8-billion-year chain come from public Wikipedia revisions; thanks to Wikipedia's contributors, credited under CC BY-SA (see [DATA-LICENSE.md](DATA-LICENSE.md)).
- Thanks as well to everyone who has reported a problem or suggested a change.

If you do any of these pieces better in your own project, that counts as this going right.
