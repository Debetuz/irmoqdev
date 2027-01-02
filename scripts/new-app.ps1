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
    [string]$Category = "",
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
# The configuration is prepared in config.new and renamed when it is complete: an error leaves no half-made folder,
# and with -Force the old configuration stays until the new one is ready.
$final = $cfg
$hadOut = Test-Path $OutDir
$cfg = "$final.new"
if (Test-Path $cfg) { Remove-Item -Recurse -Force $cfg }
try {
    New-Item -ItemType Directory -Force $cfg | Out-Null
    Copy-Item -Path (Join-Path $src "*") -Destination $cfg -Recurse
    $rel = Join-Path $cfg "releases"
    if (Test-Path $rel) { Remove-Item -Recurse -Force $rel }

    # app.yaml: program title in all languages, own product name and version (UTF-8 without BOM).
    $appFile = Join-Path $cfg "app.yaml"
    $utf8 = New-Object System.Text.UTF8Encoding($false)
    $text = [IO.File]::ReadAllText($appFile, $utf8)
    # Get-YamlText - a YAML string in double quotes. Get-RegexText - text for the right side of [regex]::Replace, where "$1" and "$&" are special.
    function Get-YamlText([string]$v) { '"' + $v.Replace('\', '\\').Replace('"', "'") + '"' }
    function Get-RegexText([string]$v) { $v.Replace('$', '$$') }
    $t = Get-RegexText (Get-YamlText $Title)
    # synonyms may be one line ({...}) or a block of indented lines: replace the whole value.
    $text = [regex]::Replace($text, '(?m)^synonyms:.*(\r?\n[ \t]+.*)*', "synonyms: {ru: $t, uz-Cyrl: $t, uz-Latn: $t, en: $t}")
    $text = [regex]::Replace($text, '(?m)^version:.*$', 'version: "1.0.0"')
    $text = [regex]::Replace($text, '(?m)^(\s+product:).*$', "`$1 $($Name.ToLower())")
    # Template vendor branding is not the new program's: remove it (and comments that mention the vendor).
    $text = [regex]::Replace($text, '(?m)^(vendor|copyright|support|edition|logo|icon|exe_icon):.*(\r?\n|$)', '')
    $text = [regex]::Replace($text, '(?m)^#.*(FINSOFT|"Dastur haqida").*(\r?\n|$)', '')
    $assets = Join-Path $cfg "assets"
    if (Test-Path $assets) { Remove-Item -Recurse -Force $assets }
    $extra = @()
    if ($Vendor) { $extra += "vendor: $(Get-YamlText $Vendor)"; $extra += "copyright: $(Get-YamlText ("(c) " + $Vendor + ", " + (Get-Date).Year))" }
    if ($Support) { $extra += "support: $(Get-YamlText $Support)" }
    foreach ($pair in @(@("logo", $Logo), @("icon", $Logo), @("exe_icon", $ExeIcon))) {
        $key = $pair[0]; $file = $pair[1]
        if (-not $file) { continue }
        if (-not (Test-Path $file)) { throw "Not found: $file" }
        New-Item -ItemType Directory -Force $assets | Out-Null
        $dst = Join-Path $assets ((Split-Path $file -Leaf))
        Copy-Item -Force $file $dst
        $extra += "${key}: $(Get-YamlText ("assets/" + (Split-Path $file -Leaf)))"
    }
    if ($extra.Count) { $text = [regex]::Replace($text, '(?m)^(version:.*)$', "`$1`n" + (Get-RegexText ($extra -join "`n"))) }
    # Business area (category) for the usage statistics; needs IRMOQ 0.36+.
    if (-not $Category) {
        $m = [regex]::Match($text, '(?m)^category:\s*([a-z0-9_]+)')
        if ($m.Success) { $Category = $m.Groups[1].Value }
        else {
            $map = @{ savdo = "savdo"; korxona = "boshqaruv"; hosting = "xizmat" }
            if ($map.ContainsKey($Template)) { $Category = $map[$Template] }
            elseif ($Template -like "uymulk*") { $Category = "kochmas_mulk" }
            elseif ($Template -like "bulut*") { $Category = "xizmat" }
        }
    }
    if ($Category) {
        if ($Category -notmatch '^[a-z][a-z0-9_]{1,31}$') { throw "Category must be lowercase Latin letters, digits and _ (e.g. savdo, kochmas_mulk)" }
        if ($text -match '(?m)^category:') { $text = [regex]::Replace($text, '(?m)^category:.*$', "category: $Category") }
        else { $text = ([regex]'(?m)^(kind:\s*app)[ \t]*$').Replace($text, "`$1`ncategory: $Category", 1) }
        $mp = [regex]::Match($text, '(?m)^min_platform:\s*["'']?([0-9.]+)')
        if (-not $mp.Success) { $text = ([regex]'(?m)^(category:[^\r\n]*)').Replace($text, "`$1`nmin_platform: `"0.36`"", 1) }
        else {
            $v = $mp.Groups[1].Value; if ($v -notmatch '\.\d+\.') { $v += ".0" }
            if ([version]$v -lt [version]"0.36.0") { $text = [regex]::Replace($text, '(?m)^min_platform:.*$', 'min_platform: "0.36"') }
        }
    }
    if ($text -notmatch '(?m)^ui:') { $text = $text.TrimEnd() + "`nui:`n  nav_style: popover`n" }
    [IO.File]::WriteAllText($appFile, $text, $utf8)
} catch {
    if (Test-Path $cfg) { Remove-Item -Recurse -Force $cfg }
    if (-not $hadOut -and (Test-Path $OutDir) -and -not (Get-ChildItem -Force $OutDir)) { Remove-Item -Force $OutDir }
    throw
}
if (Test-Path $final) { Remove-Item -Recurse -Force $final }
Rename-Item -Path $cfg -NewName (Split-Path $final -Leaf)
$cfg = $final
# From here on the folder is ready and stays: build-app.cmd continues with it.

$exe = Get-IrmoqPlatform -Root $root -Irmoq $Irmoq -MinVersion (Get-MinPlatform $cfg) -Refresh:$Refresh
Write-Host "Platform: $(& $exe version)"
Invoke-IrmoqBuild -Exe $exe -Schema $cfg -Out (Join-Path $OutDir "$Name.exe")
Write-Host "Configuration to edit: $cfg"
Write-Host "Rebuild after changes: build-app.cmd $Name"
