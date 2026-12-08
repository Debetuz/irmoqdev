# new-app.ps1 - create a new IRMOQ program from a ready template and build it into a Windows .exe.
# No Go, no C/C++ compiler: the IRMOQ platform is downloaded from GitHub releases.
#
#   new-app.cmd Hisob
#   new-app.cmd Hisob -Title "Hisob-kitob" -Template savdo
#   new-app.cmd Hisob -Vendor "My Company LLC" -Support "+998 90 000 00 00" -Logo D:\logo.svg -ExeIcon D:\app.ico
#
# The template's vendor branding (name, phone, logo, icon, edition) is removed; the "About" window shows only
# what is given in -Vendor / -Support / -Logo / -ExeIcon.
#
# Result: apps\<Name>\config  (YAML configuration - edit it)
#         apps\<Name>\<Name>.exe (ready program, ~50 MB)
# After editing the configuration: build-app.cmd <Name>
# ASCII only (Windows PowerShell 5.1).
param(
    [Parameter(Mandatory = $true, Position = 0)][string]$Name,
    [string]$Title = "",
    [string]$Template = "savdo",
    [string]$OutDir = "",
    [string]$Vendor = "",
    [string]$Support = "",
    [string]$Logo = "",
    [string]$ExeIcon = "",
    [string]$Irmoq = "",
    [switch]$Refresh,
    [switch]$Force
)
$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent
. (Join-Path $PSScriptRoot "irmoq-platform.ps1")

if ($Name -notmatch '^[A-Za-z][A-Za-z0-9_-]{0,40}$') { throw "Name must be Latin letters/digits (file name of the program), e.g. Hisob" }
if (-not $Title) { $Title = $Name }
$src = Join-Path $root "configs\$Template"
if (-not (Test-Path (Join-Path $src "app.yaml"))) {
    $list = (Get-ChildItem (Join-Path $root "configs") -Directory | Where-Object { Test-Path (Join-Path $_.FullName "app.yaml") } | ForEach-Object Name) -join ", "
    throw "Template '$Template' not found. Available: $list"
}
if (-not $OutDir) { $OutDir = Join-Path $root "apps\$Name" }
$cfg = Join-Path $OutDir "config"
if ((Test-Path $cfg) -and -not $Force) { throw "$cfg already exists. Edit it and run build-app.cmd $Name, or pass -Force to start over." }
if (Test-Path $cfg) { Remove-Item -Recurse -Force $cfg }
New-Item -ItemType Directory -Force $cfg | Out-Null
Copy-Item -Path (Join-Path $src "*") -Destination $cfg -Recurse
$rel = Join-Path $cfg "releases"
if (Test-Path $rel) { Remove-Item -Recurse -Force $rel }

# app.yaml: program title in all languages, own product name and version (UTF-8 without BOM).
$appFile = Join-Path $cfg "app.yaml"
$utf8 = New-Object System.Text.UTF8Encoding($false)
$text = [IO.File]::ReadAllText($appFile, $utf8)
$t = $Title.Replace('"', "'")
$text = [regex]::Replace($text, '(?m)^synonyms:.*$', "synonyms: {ru: `"$t`", uz-Cyrl: `"$t`", uz-Latn: `"$t`", en: `"$t`"}")
$text = [regex]::Replace($text, '(?m)^version:.*$', 'version: "1.0.0"')
$text = [regex]::Replace($text, '(?m)^(\s+product:).*$', "`$1 $($Name.ToLower())")
# Template vendor branding is not the new program's: remove it (and comments that mention the vendor).
$text = [regex]::Replace($text, '(?m)^(vendor|copyright|support|edition|logo|icon|exe_icon):.*(\r?\n|$)', '')
$text = [regex]::Replace($text, '(?m)^#.*(FINSOFT|"Dastur haqida").*(\r?\n|$)', '')
$assets = Join-Path $cfg "assets"
if (Test-Path $assets) { Remove-Item -Recurse -Force $assets }
$extra = @()
function Q([string]$v) { '"' + $v.Replace('"', "'") + '"' }
if ($Vendor) { $extra += "vendor: $(Q $Vendor)"; $extra += "copyright: $(Q ("(c) " + $Vendor + ", " + (Get-Date).Year))" }
if ($Support) { $extra += "support: $(Q $Support)" }
foreach ($pair in @(@("logo", $Logo), @("icon", $Logo), @("exe_icon", $ExeIcon))) {
    $key = $pair[0]; $file = $pair[1]
    if (-not $file) { continue }
    if (-not (Test-Path $file)) { throw "Not found: $file" }
    New-Item -ItemType Directory -Force $assets | Out-Null
    $dst = Join-Path $assets ((Split-Path $file -Leaf))
    Copy-Item -Force $file $dst
    $extra += "${key}: assets/$((Split-Path $file -Leaf))"
}
if ($extra.Count) { $text = [regex]::Replace($text, '(?m)^(version:.*)$', "`$1`n" + ($extra -join "`n")) }
if ($text -notmatch '(?m)^ui:') { $text = $text.TrimEnd() + "`nui:`n  nav_style: popover`n" }
[IO.File]::WriteAllText($appFile, $text, $utf8)

$exe = Get-IrmoqPlatform -Root $root -Irmoq $Irmoq -MinVersion (Get-MinPlatform $cfg) -Refresh:$Refresh
Write-Host "Platform: $(& $exe version)"
Invoke-IrmoqBuild -Exe $exe -Schema $cfg -Out (Join-Path $OutDir "$Name.exe")
Write-Host "Configuration to edit: $cfg"
Write-Host "Rebuild after changes: build-app.cmd $Name"
