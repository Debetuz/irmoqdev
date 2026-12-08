# build-app.ps1 - check, test and pack an IRMOQ configuration into a Windows .exe (no Go, no C compiler).
#
#   build-app.cmd Hisob                          (configuration apps\Hisob\config -> apps\Hisob\Hisob.exe)
#   build-app.cmd Hisob -Schema D:\my\config     (any configuration folder)
#   build-app.cmd Hisob -Overlay apps\Hisob\pro   (layer over the configuration, e.g. a paid edition)
# ASCII only (Windows PowerShell 5.1).
param(
    [Parameter(Mandatory = $true, Position = 0)][string]$Name,
    [string]$Schema = "",
    [string]$Out = "",
    [string]$Overlay = "",
    [string]$Irmoq = "",
    [switch]$Refresh
)
$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent
. (Join-Path $PSScriptRoot "irmoq-platform.ps1")

if (-not $Schema) { $Schema = Join-Path $root "apps\$Name\config" }
if (-not (Test-Path $Schema)) { throw "Configuration folder not found: $Schema (create one with new-app.cmd $Name)" }
if (-not $Out) { $Out = Join-Path (Split-Path (Resolve-Path $Schema).Path -Parent) "$Name.exe" }
$running = Get-Process -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $Out }
if ($running) { throw "$Out is running - close the program and build again." }

$exe = Get-IrmoqPlatform -Root $root -Irmoq $Irmoq -MinVersion (Get-MinPlatform $Schema) -Refresh:$Refresh
Write-Host "Platform: $(& $exe version)"
Invoke-IrmoqBuild -Exe $exe -Schema $Schema -Out $Out -Overlay $Overlay
