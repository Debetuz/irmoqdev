# Shared helpers for new-app.ps1 and build-app.ps1 (dot-sourced). ASCII only: Windows PowerShell 5.1 reads
# scripts without BOM in the ANSI code page.
#
# Get-IrmoqPlatform returns the path to a ready irmoq.exe (with irmoq-gui.exe next to it when available).
# Order: -Irmoq parameter -> cache .irmoq\platform -> latest GitHub release -> build from source (only if Go is
# installed; C compiler optional). No Go and no C/C++ compiler are needed when a release is available.

$ErrorActionPreference = "Stop"
$IrmoqRepo = "Debetuz/irmoqdev"

function Get-IrmoqVersion([string]$exe) {
    $out = & $exe version 2>$null
    if ($out -match "IRMOQ\s+([0-9]+\.[0-9]+\.[0-9]+)") { return [version]$Matches[1] }
    return [version]"0.0.0"
}

# Test-IrmoqStarts - does a freshly downloaded irmoq.exe start at all? An antivirus may hold a new unknown .exe on
# its first start, and it holds the very system call that creates the process: the calling thread does not get the
# control back, so a time limit in the same thread never fires (seen 2026-12-27 with 0.60.0: "Downloading ..." and
# then nothing for ten minutes). The start is therefore tried in a second thread and this one only waits.
function Test-IrmoqStarts([string]$exe, [int]$TimeoutSec = 90) {
    $ps = [powershell]::Create()
    [void]$ps.AddScript({ param($e) (& $e version 2>$null) -join " " }).AddArgument($exe)
    $h = $ps.BeginInvoke()
    if (-not $h.AsyncWaitHandle.WaitOne($TimeoutSec * 1000)) {
        # Best effort: a copy that merely hangs is stopped; one held by an antivirus cannot be stopped.
        Get-Process -Name irmoq -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $exe } | Stop-Process -Force -ErrorAction SilentlyContinue
        return $false
    }
    $out = $ps.EndInvoke($h)
    $ps.Dispose()
    return ("$out" -match "IRMOQ\s+[0-9]+\.[0-9]+\.[0-9]+")
}

function Get-LatestReleaseTag {
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    $req = [Net.HttpWebRequest]::Create("https://github.com/$IrmoqRepo/releases/latest")
    $req.AllowAutoRedirect = $false
    $req.UserAgent = "irmoq-new-app"
    $resp = $req.GetResponse()
    $loc = $resp.Headers["Location"]
    $resp.Close()
    if ($loc -match "/tag/v?([0-9][^/]*)$") { return $Matches[1] }
    throw "No release found on https://github.com/$IrmoqRepo/releases"
}

function Get-ReleasePlatform([string]$dest) {
    $ver = Get-LatestReleaseTag
    $tmp = Join-Path $env:TEMP ("irmoq-" + [guid]::NewGuid().ToString("N") + ".zip")
    $urls = @(
        "https://github.com/$IrmoqRepo/releases/download/v$ver/irmoq-windows-amd64.zip",
        "https://github.com/$IrmoqRepo/releases/download/v$ver/irmoq-$ver-windows-amd64.zip")
    $ok = $false
    foreach ($u in $urls) {
        try {
            Write-Host "Downloading IRMOQ $ver : $u"
            Invoke-WebRequest -Uri $u -OutFile $tmp -UseBasicParsing
            $ok = $true
            break
        } catch { }
    }
    if (-not $ok) { throw "Could not download IRMOQ $ver from GitHub releases" }
    if (Test-Path $dest) { Remove-Item -Recurse -Force $dest }
    New-Item -ItemType Directory -Force $dest | Out-Null
    Expand-Archive -Path $tmp -DestinationPath $dest -Force
    Remove-Item -Force $tmp
    $exe = Get-ChildItem -Path $dest -Filter irmoq.exe -Recurse | Select-Object -First 1
    if (-not $exe) { throw "irmoq.exe not found in the release archive" }
    return $exe.FullName
}

function Build-SourcePlatform([string]$root, [string]$dest) {
    $go = Get-Command go -ErrorAction SilentlyContinue
    if (-not $go) { return $null }
    Write-Host "Building IRMOQ from source (Go found) ..."
    New-Item -ItemType Directory -Force $dest | Out-Null
    $old = Get-Location
    Set-Location $root
    try {
        $env:GOOS = "windows"; $env:GOARCH = "amd64"; $env:CGO_ENABLED = "0"
        # -s -w strips debug tables: ~50 MB instead of ~90 MB.
        & go build -trimpath -ldflags "-s -w" -o (Join-Path $dest "irmoq.exe") ./cmd/irmoq
        if ($LASTEXITCODE -ne 0) { throw "go build failed" }
        $gcc = Get-Command gcc -ErrorAction SilentlyContinue
        if ($gcc) {
            $env:CGO_ENABLED = "1"; $env:CC = $gcc.Source
            & go build -trimpath -tags webview -ldflags "-s -w -H windowsgui" -o (Join-Path $dest "irmoq-gui.exe") ./cmd/irmoq
            if ($LASTEXITCODE -ne 0) { Write-Warning "irmoq-gui.exe was not built: the program will open in the browser" }
        } else {
            Write-Host "No C compiler: the program will open in the web browser instead of its own window (this is fine)."
        }
    } finally {
        $env:CGO_ENABLED = $null; $env:CC = $null
        Set-Location $old
    }
    return (Join-Path $dest "irmoq.exe")
}

# Get-IrmoqPlatform -Root <repo> [-Irmoq <path>] [-MinVersion 0.26.0] [-Refresh]
function Get-IrmoqPlatform([string]$Root, [string]$Irmoq = "", [version]$MinVersion = "0.0.0", [switch]$Refresh) {
    if ($Irmoq) {
        if (-not (Test-Path $Irmoq)) { throw "Not found: $Irmoq" }
        return (Resolve-Path $Irmoq).Path
    }
    $cache = Join-Path $Root ".irmoq\platform"
    $cached = Get-ChildItem -Path $cache -Filter irmoq.exe -Recurse -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cached -and -not $Refresh -and (Get-IrmoqVersion $cached.FullName) -ge $MinVersion) {
        Write-Host "Using the IRMOQ platform downloaded earlier (.irmoq\platform). To get the latest release add -Refresh."
        return $cached.FullName
    }
    # Platform built from this repository earlier: reuse while the sources have the same version.
    $srcDir = Join-Path $Root ".irmoq\platform-src"
    $srcExe = Join-Path $srcDir "irmoq.exe"
    $repoVer = [version]"0.0.0"
    $vf = Join-Path (Join-Path $Root "version") "version.go"
    if (Test-Path $vf) {
        $m = Select-String -Path $vf -Pattern 'const Version = "([0-9.]+)"' | Select-Object -First 1
        if ($m) { $repoVer = [version]$m.Matches[0].Groups[1].Value }
    }
    if (-not $Refresh -and (Test-Path $srcExe)) {
        $sv = Get-IrmoqVersion $srcExe
        if ($sv -ge $MinVersion -and $sv -eq $repoVer) { return $srcExe }
    }
    $exe = $null
    try { $exe = Get-ReleasePlatform $cache } catch { Write-Warning $_.Exception.Message }
    if ($exe) {
        # Said BEFORE the first start: an antivirus can freeze this whole script together with the new irmoq.exe,
        # and then nothing more can be printed (seen 2026-12-27; the time limit below covers other hangs).
        Write-Host "Checking the downloaded platform. An antivirus may scan the new irmoq.exe on its first start."
        Write-Host "If nothing happens for two minutes: allow irmoq.exe in the antivirus (answer its question),"
        Write-Host "close this window and run build-app.cmd <Name> - the download is not repeated."
        if (-not (Test-IrmoqStarts $exe)) {
            # Not "throw": the held thread would keep PowerShell from printing the error and ending.
            Write-Host ""
            Write-Host "ERROR: IRMOQ was downloaded to $cache but did not start within 90 seconds."
            Write-Host "Most likely an antivirus is checking the new irmoq.exe. If it shows a question, allow the program."
            Write-Host "Then close this window and run build-app.cmd <Name>: the download is not repeated."
            [Console]::Out.Flush()
            [Environment]::Exit(1)
        }
    }
    if ($exe -and (Get-IrmoqVersion $exe) -ge $MinVersion) { return $exe }
    if ($exe) { Write-Warning "Latest release is $(Get-IrmoqVersion $exe), this configuration needs $MinVersion or newer" }
    $src = Build-SourcePlatform $Root $srcDir
    if ($src) { return $src }
    throw "IRMOQ $MinVersion+ is not available: no suitable GitHub release and Go is not installed. Install Go from https://go.dev/dl (C compiler NOT required) and run again."
}

function Get-MinPlatform([string]$schema) {
    $app = Get-ChildItem -Path $schema -Filter *.yaml -Recurse | Where-Object { (Get-Content $_.FullName -TotalCount 3) -match "^kind:\s*app" } | Select-Object -First 1
    if ($app) {
        $m = Select-String -Path $app.FullName -Pattern '^min_platform:\s*["'']?([0-9.]+)' | Select-Object -First 1
        if ($m) {
            $v = $m.Matches[0].Groups[1].Value
            if ($v -notmatch "\.\d+\.") { $v += ".0" }
            return [version]$v
        }
    }
    return [version]"0.0.0"
}

# Invoke-IrmoqBuild - check, test and pack a configuration into a Windows program.
function Invoke-IrmoqBuild([string]$Exe, [string]$Schema, [string]$Out, [string]$Overlay = "") {
    $ov = @()
    if ($Overlay) { $ov = @("-overlay", $Overlay) }
    $hasCheck = (Get-IrmoqVersion $Exe) -ge [version]"0.33.0"
    if ($hasCheck) {
        & $Exe check -schema $Schema @ov
        if ($LASTEXITCODE -ne 0) { throw "Configuration has errors (see above). Fix the YAML files and run build-app again." }
    }
    # The layer is a part of the program: its own tests and the base tests run together with it.
    $layers = @($Overlay -split "," | ForEach-Object { $_.Trim() } | Where-Object { $_ })
    $testOv = $ov
    if ($Overlay -and (Get-IrmoqVersion $Exe) -lt [version]"0.58.0") {
        Write-Warning "This platform is older than 0.58: the tests run without the layer. Update it: build-app.cmd <Name> -Refresh"
        $testOv = @(); $layers = @()
    }
    if (@(@($Schema) + $layers | Where-Object { Test-Path (Join-Path $_ "tests") }).Count) {
        & $Exe test -schema $Schema @testOv
        if ($LASTEXITCODE -ne 0) { throw "Configuration tests failed (see above)." }
    }
    New-Item -ItemType Directory -Force (Split-Path $Out -Parent) | Out-Null
    & $Exe pack -schema $Schema @ov -out $Out
    if ($LASTEXITCODE -ne 0) { throw "irmoq pack failed (see above)." }
    $mb = [math]::Round((Get-Item $Out).Length / 1MB, 1)
    Write-Host ""
    Write-Host "READY: $Out ($mb MB). Double-click it to start; the database file is created next to it."
    if (-not (Test-Path (Join-Path (Split-Path $Exe -Parent) "irmoq-gui.exe"))) {
        Write-Host "Note: built without irmoq-gui.exe - the program opens in the web browser."
    }
}
