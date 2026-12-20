# xyz-memory 一行安装（Windows PowerShell 5.1 或 PowerShell 7）
# Zero-dependency verified installer for xyz-memory (Windows).
#
#   irm https://raw.githubusercontent.com/zxx820102-create/xyz-kernel/main/scripts/install.ps1 | iex
#
# 做什么：识别芯片 → 从 GitHub Release 下载对应 xyz-memory.exe 和 SHA256SUMS.txt
# → 用 .NET 自带的 SHA256 校验 SHA-256（不依赖 Get-FileHash，模块路径被别的 PowerShell 改过时也能用），对不上立即中止 → 装到当前用户目录（不需要管理员）。
# 环境变量 / Environment（irm | iex 不能带参数，所以全用环境变量）:
#   XYZ_VERSION      指定版本，如 v1.0.0-alpha.3；不设则用 GitHub 上最新的 release（含预发布）
#   XYZ_INSTALL_DIR  安装目录，默认 %LOCALAPPDATA%\Programs\xyz-memory
#   XYZ_FORCE=1      替换已有的、和要装的不一样的 xyz-memory.exe：校验通过后先把原文件
#                    改名成 xyz-memory.exe.bak-<UTC 时间>，再装新的。不设时，已有文件相同就
#                    什么都不动；不同（版本不同、认不出都算）就停下，不下载程序、不动原文件。
#   XYZ_REPO / XYZ_BASE_URL / XYZ_API_URL  同 install.sh：仓库、镜像根目录、查最新版本的地址
# 短名：和 install.sh 不同，这里不建 xyz.exe，只装 xyz-memory.exe。复制出来的 xyz.exe 不会跟着升级，
# 以后会停在旧版；离线包里有同字节的 xyz.exe，自己复制的话每次升级要两个一起换。
# Short name: this script does not create xyz.exe (a copy would not follow upgrades).
#
# 整段包在函数里、最后一行才调用；出错用 throw，不会关掉你的 PowerShell 窗口。

function Install-XyzMemory {
    [CmdletBinding()] param()
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    if ($PSVersionTable.PSVersion.Major -ge 6 -and -not $IsWindows) {
        throw '这个脚本只给 Windows 用；macOS / Linux 请用 install.sh。 / Use install.sh on macOS and Linux.'
    }
    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    } catch { }

    $repo = if ($env:XYZ_REPO) { $env:XYZ_REPO } else { 'zxx820102-create/xyz-kernel' }
    $dir = if ($env:XYZ_INSTALL_DIR) { $env:XYZ_INSTALL_DIR } else { Join-Path $env:LOCALAPPDATA 'Programs\xyz-memory' }
    $target = Join-Path $dir 'xyz-memory.exe'
    $force = ($env:XYZ_FORCE -eq '1')
    foreach ($u in @($env:XYZ_BASE_URL, $env:XYZ_API_URL)) {
        if ($u -and $u -notmatch '^(https://|file:///|http://(127\.0\.0\.1|localhost)[:/])') {
            throw "XYZ_BASE_URL / XYZ_API_URL 只收 https://、file:// 或本机 http：$u"
        }
    }

    function Get-XyzFile([string]$Uri, [string]$OutFile) {
        if ($Uri -like 'file:*') {
            Copy-Item -LiteralPath ([Uri]$Uri).LocalPath -Destination $OutFile
        } else {
            Invoke-WebRequest -UseBasicParsing -Uri $Uri -OutFile $OutFile
        }
    }
    function Get-Digest([string]$Path) {
        $s = [IO.File]::OpenRead($Path)
        try { -join ([Security.Cryptography.SHA256]::Create().ComputeHash($s) | ForEach-Object { $_.ToString('x2') }) }
        finally { $s.Dispose() }
    }
    # 已有文件：只接受普通文件，记下摘要（XYZ_FORCE 也记：下载期间它变了就不装）。
    function Get-TargetDigest {
        if (-not (Test-Path -LiteralPath $target)) { return '' }
        $item = Get-Item -LiteralPath $target -Force
        if ($item.PSIsContainer -or ($item.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
            throw "Refusing to replace a link or folder at $target. Choose another XYZ_INSTALL_DIR."
        }
        return Get-Digest $target
    }
    # 只给人看：已有程序 5 秒内 --version 的第一行；报不出就返回空。
    function Get-ExistingVersion([string]$Tmp) {
        $verOut = Join-Path $Tmp 'version.txt'
        try {
            $p = Start-Process -FilePath $target -ArgumentList '--version' -NoNewWindow -PassThru -RedirectStandardOutput $verOut -RedirectStandardError (Join-Path $Tmp 'version.err')
            # 5.1 里不先取一次 Handle，进程结束后 ExitCode 可能是空的。
            $null = $p.Handle
            if (-not $p.WaitForExit(5000)) {
                try { $p.Kill() } catch { }
                return ''
            }
            $line = @(Get-Content -LiteralPath $verOut | Where-Object { $_ -ne '' }) | Select-Object -First 1
            if (-not $line) { return '' }
            $line = ([string]$line) -replace '[\x00-\x1f\x7f]', ''
            if ($line.Length -gt 120) { $line = $line.Substring(0, 120) }
            return $line
        } catch { return '' }
    }

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('xyz-install-' + [guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        # 先记下已有文件；拿到 SHA256SUMS.txt 后再和要装的比。
        $before = Get-TargetDigest

        $osArch = $null
        try { $osArch = [string][Runtime.InteropServices.RuntimeInformation]::OSArchitecture } catch { }
        if (-not $osArch) {
            $osArch = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
        }
        switch -Regex ($osArch) {
            '^(X64|AMD64)$' { $arch = 'amd64' }
            '^(Arm64|ARM64)$' { $arch = 'arm64' }
            default { throw "暂不支持的芯片：$osArch / Unsupported architecture: $osArch" }
        }

        $version = $env:XYZ_VERSION
        if (-not $version) {
            # /releases/latest 不含预发布；目前所有 release 都是预发布，所以取列表第一条。
            $api = if ($env:XYZ_API_URL) { $env:XYZ_API_URL } else { "https://api.github.com/repos/$repo/releases?per_page=1" }
            $rel = Join-Path $tmp 'releases.json'
            try { Get-XyzFile $api $rel } catch {
                throw ('查不到最新版本（GitHub API 不通或限流）。可指定版本重试：$env:XYZ_VERSION = ''v1.0.0-alpha.3'' / ' +
                    'Could not look up the latest release; set XYZ_VERSION.')
            }
            # 先存进变量再进管道：Windows PowerShell 5.1 的 ConvertFrom-Json 把整个数组当一个对象输出。
            $releases = Get-Content -Raw -Encoding UTF8 -LiteralPath $rel | ConvertFrom-Json
            $first = $releases | Select-Object -First 1
            if ($first) { $version = [string]$first.tag_name }
            if (-not $version) { throw "GitHub 上还没有 release。 / No release found for $repo." }
        }
        if ($version -cnotmatch '^v[0-9][0-9A-Za-z.+-]*$') {
            throw "版本号应形如 v1.0.0-alpha.3，收到：$version / Bad version: $version"
        }
        $base = if ($env:XYZ_BASE_URL) { $env:XYZ_BASE_URL } else { "https://github.com/$repo/releases/download" }
        $base = $base.TrimEnd('/') + '/' + $version

        $sums = Join-Path $tmp 'SHA256SUMS.txt'
        try { Get-XyzFile "$base/SHA256SUMS.txt" $sums } catch {
            throw "下载 SHA256SUMS.txt 失败，已中止。 / Failed to download SHA256SUMS.txt: $_"
        }
        $table = @{}
        foreach ($line in Get-Content -LiteralPath $sums) {
            if ($line -match '^([0-9a-fA-F]{64})\s+\*?(\S+)\s*$') { $table[$Matches[2]] = $Matches[1].ToLowerInvariant() }
        }
        $asset = "xyz-memory-windows-$arch.exe"
        if (-not $table.ContainsKey($asset) -and $arch -eq 'arm64' -and $table.ContainsKey('xyz-memory-windows-amd64.exe')) {
            Write-Host '这个版本没有 Windows arm64 的程序，改装 amd64 版（Windows 11 on Arm 可以模拟运行 x64 程序）。'
            $asset = 'xyz-memory-windows-amd64.exe'
        }
        if (-not $table.ContainsKey($asset)) {
            throw ("ERROR: $asset not found in SHA256SUMS.txt. 这个版本没有它。可换版本（XYZ_VERSION），" +
                "或装 Go 后从源码构建：go install github.com/zxx820102-create/xyz-kernel/cmd/xyz-memory@latest")
        }

        $expected = $table[$asset]
        if ($before) {
            if ($before -ceq $expected) {
                Write-Host "已是 ${version}：$target 和要装的文件逐字节相同，没有改动。 / Already installed: $target is identical to $asset ($version)."
                Write-Host '下一步 / Next: xyz-memory start'
                return
            }
            if (-not $force) {
                $current = Get-ExistingVersion $tmp
                if (-not $current) { $current = '认不出版本 / unknown（v1.0.0-alpha.3 及更早的版本还不会报 --version）' }
                throw ("Refusing to replace ${target}: it differs from $asset ($version). Nothing was changed.`n" +
                    "  已有 / existing: $current  sha256 $($before.Substring(0, 12))…`n" +
                    "  将装 / new:      $version  sha256 $($expected.Substring(0, 12))…`n" +
                    "已有的程序和要装的不一样，没有动它（新的可能比它旧）。确定要换：设 `$env:XYZ_FORCE = '1'，原文件会先改名成 xyz-memory.exe.bak-<时间> 留在同一目录。" +
                    "两份都留：用 XYZ_INSTALL_DIR 换一个目录。 / Set XYZ_FORCE=1 to replace it (the old file is kept as .bak-<time>), or set XYZ_INSTALL_DIR.")
            }
        }

        Write-Host "下载 / Downloading $asset ($version) ..."
        $dl = Join-Path $tmp $asset
        try { Get-XyzFile "$base/$asset" $dl } catch {
            throw "下载 $asset 失败，已中止。 / Failed to download ${asset}: $_"
        }
        $actual = Get-Digest $dl
        if ($actual -cne $expected) {
            throw ("ERROR: SHA-256 mismatch! expected=$expected actual=$actual " +
                "校验失败：下载的文件和 SHA256SUMS.txt 对不上，已中止，什么都没装。请稍后重试；一直失败请到 GitHub 提 issue。")
        }

        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        if ((Get-TargetDigest) -ne $before) {
            throw "Refusing to overwrite ${target}: it changed during download. Check it and retry. / 下载期间它变了，请核对后重试。"
        }
        $staged = "$target.tmp"
        Copy-Item -LiteralPath $dl -Destination $staged -Force
        $backup = $null
        if ($before) {
            # 走到这里一定是 XYZ_FORCE：原文件改名留作备份，不覆盖已有的备份。
            $backup = "$target.bak-" + (Get-Date).ToUniversalTime().ToString('yyyyMMddTHHmmssZ')
            if (Test-Path -LiteralPath $backup) { $backup = "$backup.$PID" }
            if (Test-Path -LiteralPath $backup) {
                throw "备份文件名 $backup 已被占用，没有动原文件。 / Backup name taken; nothing was changed."
            }
            try { Move-Item -LiteralPath $target -Destination $backup } catch {
                throw "无法备份 $target（xyz-memory 是不是正在运行？关掉后重试），没有动它。 / Could not back up ${target} (is it running?): $_"
            }
        }
        try { Move-Item -LiteralPath $staged -Destination $target } catch {
            if ($backup) { try { Move-Item -LiteralPath $backup -Destination $target } catch { Write-Host "原文件在 $backup / The old file is at $backup" } }
            throw "无法装到 $target。 / Could not install to ${target}: $_"
        }
        Write-Host "已校验并安装 / Verified & installed: $target"
        if ($backup) {
            Write-Host "原文件已备份 / Previous file kept at: $backup"
            Write-Host "  想换回去 / To restore: Move-Item -Force '$backup' '$target'"
        }

        $onPath = @($env:Path -split ';' | ForEach-Object { $_.TrimEnd('\') }) -contains $dir.TrimEnd('\')
        if (-not $onPath) {
            Write-Host "$dir 还不在 PATH 里。加进当前用户的 PATH（之后新开的窗口生效）： / Add it to your user PATH:"
            Write-Host "  [Environment]::SetEnvironmentVariable('Path', [Environment]::GetEnvironmentVariable('Path', 'User') + ';$dir', 'User')"
            Write-Host '下一步 / Next: xyz-memory start'
            Write-Host "（现在就用 / Or right now: & '$target' start）"
        } else {
            Write-Host '下一步 / Next: xyz-memory start'
        }
    } finally {
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
}

Install-XyzMemory
