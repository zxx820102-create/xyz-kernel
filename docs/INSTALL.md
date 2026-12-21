# 安装 xyz-memory（XYZ 内核的本地记忆程序）

XYZ 是开源内核与格式；xyz-memory 是它的命令行程序，装好后运行 `xyz-memory start` 打开本机的记忆室。

## 一行命令

macOS / Linux：

```sh
curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | sh
```

Windows（PowerShell）：

```powershell
irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 | iex
```

开发者（装了 Go 1.26 或更新）：

```sh
go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@latest
```

前两条做的事一样：

1. 认出系统和芯片（macOS / Linux / Windows × amd64 / arm64；Apple 芯片上的 Rosetta 终端也装原生 arm64 版）。
2. 不指定版本时，从 GitHub 取最新的 release。目前所有 release 都标为预发布，脚本也会取到。
3. 下载对应的程序和同一个 release 里的 `SHA256SUMS.txt`，核对 SHA-256。对不上就立即中止，什么都不装。
4. 装到当前用户目录，不需要 sudo 或管理员：macOS / Linux 是 `~/.local/bin/xyz-memory`，Windows 是 `%LOCALAPPDATA%\Programs\xyz-memory\xyz-memory.exe`。
5. 只在 macOS / Linux：再建一个短名 `xyz`，它是指向 `xyz-memory` 的链接，同一个程序。安全上只守两条：不覆盖已有文件（`ln -s` 不加 `-f`，安装目录里已有同名文件、链接或文件夹就不建）；PATH 里已有叫 xyz 的程序（含指向不存在之处的链接）就不建。另外在常见 shell 配置（`.zshrc` 等、`.bash_login`、fish 的 `config.fish`、`conf.d`、`functions/xyz.fish`、`fish_variables`）里看到 xyz 的 alias、函数或缩写也不建——这一步只是提示用，认不全也不影响安全：交互 shell 里 alias 和函数本来就压过 PATH 里的程序，建了链接也劫持不了它们。不建时说明是谁占的，原样不动；设 `XYZ_NO_SHORT_NAME=1` 也不建。Windows 安装器不建短名（离线包里有同字节的 `xyz.exe`，自己复制要记得以后两个一起换）。
6. 这个目录还不在 PATH 里时（候选措辞），按你用的 shell 往对应配置文件末尾追加两行（zsh：`$ZDOTDIR/.zshrc`，没设 ZDOTDIR 就是 `~/.zshrc`；bash：macOS 上取 `~/.bash_profile`、`~/.bash_login`、`~/.profile` 里第一个已有的，都没有就新建 `~/.bash_profile`，Linux 上是 `~/.bashrc`；fish：自己的 `conf.d/xyz-memory-path.fish`，不碰你的文件；csh / tcsh：不改文件，只打印 `set path = (…)` 的写法，指向的文件是 tcsh 实际读的那个（已有 `~/.tcshrc` 就是它，否则 `~/.cshrc`）；认不出的 shell 用 `~/.profile`）：一行以 `# added by xyz-memory install.sh` 开头的说明，一行 `export PATH=…`。追加前先把原文件复制成 `<文件>.xyz-bak-<UTC 时间>`；里面已经有这一行就不再加；写不了（读不了、只读、目录名含引号等）就只打印命令、不动文件。装完会写明加在哪、怎么撤回（删掉那两行）；设 `XYZ_NO_MODIFY_PATH=1` 就不改任何文件，只打印命令。无论哪种，都会给出「这个窗口里现在就用」的完整路径命令。最后提示下一步 `xyz-memory start`（建了短名就提示 `xyz start`，两条一样）。

那里已经有一个 `xyz-memory` 时：和要装的逐字节相同，就不动程序文件、正常结束（macOS / Linux 上 `xyz` 没被占用时会补建短名链接）；不同（版本不同、认不出是什么程序都算），就停下、不下载程序、不动它，并打印已有和将装的版本。确定要换时加 `--force`（Windows 设 `XYZ_FORCE=1`），原文件会先改名成 `xyz-memory.bak-<UTC 时间>`（Windows 是 `xyz-memory.exe.bak-<UTC 时间>`）留在同一目录。

安装脚本只在安装目录里建目录（没有时）、先写一个临时文件再改名成程序文件，PATH 不在时往你的 shell 配置末尾追加两行（并留一个备份，见第 6 条），加 `--force` 替换时多留一个上面说的备份，macOS / Linux 上 `xyz` 没被占用时多建一个 `xyz` 链接；下载用的临时目录用完即删。它不读也不写你的记忆数据。

### 现在能装到哪个版本

- 最新的 release 以 [Releases 页](https://github.com/zxx820102-create/xyz-kernel/releases)上最新的那个为准（预发布也算）。从 alpha.5 起，它有现成程序的平台：macOS arm64、macOS amd64、Linux amd64、Linux arm64、Windows amd64、Windows arm64。
- `go install …@main` 从源码构建、取最新源码（alpha.4 标签没有现成程序；`@latest` 取哪个标签以 Go 的解析为准，不一定是最新的预发布）。程序装到 `$(go env GOPATH)/bin`（设了 GOBIN 就装到 GOBIN）。
- alpha.5 起现成程序有 `start`、`remember`、`forget`、`--version`（alpha.6 在此之上加了搜索前后文与日期窗口、短 ID、导入不用选来源，见 [CHANGELOG.md](../CHANGELOG.md)）；更早的 alpha.3 没有后三个（alpha.4 只有标签、没有现成程序）。从源码构建的程序装在 `~/.local/bin` 时，之后再跑一行安装会停下、不会用旧的 release 盖掉它。

## 想先看脚本再运行（两步法）

macOS / Linux：

```sh
curl -fsSLO https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh
less install.sh          # 看完再决定
sh install.sh
```

Windows（PowerShell）：

```powershell
irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 -OutFile install.ps1
notepad install.ps1      # 看完再决定
Get-Content -Raw -Encoding UTF8 .\install.ps1 | Invoke-Expression
```

第三行用 `-Encoding UTF8` 读：脚本里有中文，Windows PowerShell 5.1 直接 `-File` 运行不带 BOM 的文件时会按本地代码页读错。

## 选项

macOS / Linux 把环境变量写在 `sh` 前面，参数写在 `sh -s --` 后面：

```sh
curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | XYZ_VERSION=v1.0.0-alpha.3 sh     # 装指定版本
curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | XYZ_INSTALL_DIR="$HOME/bin" sh     # 换安装目录
curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | sh -s -- --force                   # 替换已有的不同版本（先备份）
```

Windows 先设环境变量再运行（同一个窗口里）：

```powershell
$env:XYZ_VERSION = 'v1.0.0-alpha.3'      # 装指定版本
$env:XYZ_INSTALL_DIR = 'D:\tools'        # 换安装目录
$env:XYZ_FORCE = '1'                     # 替换已有的不同版本（先备份）
irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 | iex
```

- **升级**：脚本分不出新旧，只看文件是否相同。已有的和要装的不同就停下，打印两边的版本（已有程序 5 秒内报不出 `--version` 时写「认不出版本」，alpha.3 及更早都是这样）。确认要换再加 `--force`（Windows 设 `XYZ_FORCE=1`）：校验通过后，原文件改名成 `xyz-memory.bak-<UTC 时间>` 留在同一目录，再装新的；想换回去，把备份改回原名即可（脚本会打印这条命令）。链接和文件夹一律不替换。
- **镜像**：设 `XYZ_BASE_URL`（两边同名）。镜像根目录的结构要和 GitHub 的 `releases/download` 一样（`<根>/<版本>/xyz-memory-…` 和 `<根>/<版本>/SHA256SUMS.txt`）。只收 https、file:// 或本机 http。目前还没有官方镜像。
- **卸载**：先删 shell 配置里装的时候加的那两行（以 `# added by xyz-memory install.sh` 开头那行和它下一行；fish 是删 `conf.d/xyz-memory-path.fish`；装的时候留下的 `<文件>.xyz-bak-<时间>` 备份不要了也可删），再删掉安装目录里的那一个程序文件（用过 `--force` 的话，还有同目录的 `xyz-memory.bak-…` 备份；建过短名的话，还有同目录的 `xyz` 链接）。
- **PATH 写入管不到的**：zsh 的 `ZDOTDIR` 只写在 `~/.zshenv` 里、没有 export 到安装器进程时，安装器看不到它，会在 `~` 新建 `.zshrc`，而你的 zsh 实际读 `$ZDOTDIR/.zshrc`，新开窗口仍可能 command not found（候选措辞：这时把那两行挪过去，或照提示给的完整路径运行）；csh / tcsh 只打印命令不改文件；`.zshrc` 是指向别处（比如 dotfiles 仓库）的链接时，两行会写进链接指向的文件。
- **短名 xyz**：只看安装器自己能看到的地方：安装器进程的 PATH、上面列的常见 shell 配置文件（不跟进 `source` 进来的文件，zsh 的 `hash`/`autoload`、插件目录、tcsh 都不看）。打 `xyz` 跑的不是它时，删掉安装目录里的 `xyz` 链接即可，`xyz-memory` 不受影响。

## 校验能挡住什么

SHA-256 校验能发现下载不完整、文件被换成别的、或被改了哪怕一个字节（测试里专门改一个字节验证会中止）。它挡不住能同时改掉程序和 `SHA256SUMS.txt` 的人：两者来自同一个 release。v1.0.0-alpha.3 的 release 由 GitHub Actions 的发布流程按该标签里的 `.github/workflows/release.yml` 构建并上传（上传者 github-actions[bot]）。想多一道核对，可以把 GitHub release 页面上的 `SHA256SUMS.txt` 和镜像里的比一比，或者自己从源码构建。

测试：`cmd/xyz-memory/install_oneliner_test.go`（macOS / Linux，脚本经管道交给 sh，假 release 走 file:// 和只绑 127.0.0.1 的本地服务）、`cmd/xyz-memory/install_ps1_test.go`（Windows）、`cmd/xyz-memory/day1_test.go` 的 `TestInstallGuard`（已有文件：相同不动、不同就停、`--force` 先备份）、`cmd/xyz-memory/install_shortname_test.go`（短名 xyz：被占就不建，sh 与 dash 各跑）。

---

## English

xyz-memory is the local memory program of the XYZ kernel. After installing, run `xyz-memory start`.

- **macOS / Linux:** `curl -fsSL https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.sh | sh`
- **Windows (PowerShell):** `irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 | iex`
- **Developers (Go 1.26+):** `go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@latest` (use `@main` for the newest source; which tag `@latest` resolves to is up to Go and may not be the newest pre-release; the v1.0.0-alpha.4 tag has no ready-made programs)

The scripts detect OS and CPU, fetch the newest GitHub release (all current releases are pre-releases) or `XYZ_VERSION`, verify the binary against `SHA256SUMS.txt` from the same release, abort on any mismatch, and install into a per-user directory without sudo/admin (`~/.local/bin` or `%LOCALAPPDATA%\Programs\xyz-memory`). When the install directory is not on PATH, the Unix script appends two marked lines to your shell file (zsh: `$ZDOTDIR/.zshrc` or `~/.zshrc`; bash: on macOS the first existing of `~/.bash_profile`, `~/.bash_login`, `~/.profile`, on Linux `~/.bashrc`; fish: its own `conf.d/xyz-memory-path.fish`; csh/tcsh: nothing is edited, a `set path` line is printed), after copying the file to `<file>.xyz-bak-<UTC time>`; it tells you which lines and how to undo (delete those two lines). `XYZ_NO_MODIFY_PATH=1` makes it print the command only. Not covered: a `ZDOTDIR` set only in `~/.zshenv` (the installer cannot see it and creates `~/.zshrc` instead). To undo, delete those two lines (and the `.xyz-bak-…` backup if you do not want it). The Windows script only prints a PATH hint. On macOS / Linux the script also adds the short name `xyz` (a link to `xyz-memory`, same program). Two rules keep this safe: it never overwrites anything (`ln -s` without `-f`; an existing file, link or folder named `xyz` in the install directory is left alone), and it skips the link when `xyz` is already on its PATH (including a link that points nowhere right now). It also skips it when it finds an `xyz` alias, function or abbreviation in the usual shell config files (`.bash_login`, fish `conf.d` and `fish_variables` included); that scan is a courtesy and may miss some forms, which is harmless because an alias or function always wins over a program on PATH in an interactive shell. When it skips, it says what uses `xyz`; `XYZ_NO_SHORT_NAME=1` skips it. The Windows script does not add a short name (the offline bundle ships a byte-identical `xyz.exe`; if you copy it yourself, replace both files on every upgrade).

The newest release is whichever is newest on the Releases page (pre-releases included); from v1.0.0-alpha.5 on it has macOS arm64/amd64, Linux amd64/arm64 and Windows amd64/arm64 programs. The Linux arm64 and Windows arm64 programs exist from v1.0.0-alpha.5 on; v1.0.0-alpha.3 has neither. Neither alpha.3 nor the alpha.4 tag has `--version` or `forget`; for those on an old install, build from source (`@main`) or install a newer release. If an `xyz-memory` already exists and is byte-identical to the download, the program file is left as is (on macOS / Linux the short-name link `xyz` is still added if nothing uses `xyz`). If it differs (any version, recognized or not), the script stops without touching it and shows both versions; it cannot tell newer from older, so a source build is never silently replaced by an older release. Pass `--force` (`XYZ_FORCE=1` on Windows) to replace it; the old file is first renamed to `xyz-memory.bak-<UTC time>` in the same directory.

To read the script first: download it (`curl -fsSLO …/install.sh` / `irm …/install.ps1 -OutFile install.ps1`), read it, then run `sh install.sh` or `Get-Content -Raw -Encoding UTF8 .\install.ps1 | Invoke-Expression`.

The checksum detects incomplete, swapped or modified downloads. It cannot detect someone who replaces both the binary and `SHA256SUMS.txt` in the same release; for that, compare against the release page or build from source.
