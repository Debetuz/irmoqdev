# IRMOQ Releases uchun tayyor arxiv (B48e, 2026-12-01): dist\irmoq-<versiya>-windows-amd64.zip
#   irmoq.exe      - buyruq qatori (Go va C kompilyatorsiz yig'iladi): irmoq run / pack / unpack / version
#   irmoq-gui.exe  - nativ oyna (WebView2): bazalar ro'yxati; qadoqlangan dasturlar ham oynali bo'ladi
#   LICENSE, README.txt
# Ishga tushirish (repozitoriy ildizidan): powershell -ExecutionPolicy Bypass -File scripts\release.ps1
# irmoq-gui.exe uchun C kompilyator kerak (winget install BrechtSanders.WinLibs.POSIX.UCRT); topilmasa
# faqat irmoq.exe bilan arxiv tuziladi va ogohlantiriladi.
# -InstallDir <papka> (ixtiyoriy): tayyor fayllar shu doimiy papkaga ham ko'chiriladi (kundalik ishlatiladigan
# platforma; konfiguratsiyalar va bazalar o'z joyida qoladi). Masalan: -InstallDir E:\IRMOQ\Configurator
param([string]$InstallDir = "")
$ErrorActionPreference = "Stop"
Set-Location (Split-Path $PSScriptRoot -Parent)

# <fayl>.sha256: "<xeş>  <nom>" va LF. Set-Content CRLF yozadi: Linux'da `sha256sum -c` nom oxiridagi CR sabab faylni topmaydi.
function Write-Sha256([string]$file) {
    $h = (Get-FileHash $file -Algorithm SHA256).Hash.ToLower()
    [IO.File]::WriteAllText("$(Convert-Path $file).sha256", "$h  $(Split-Path $file -Leaf)`n")
    $h
}

$ver = (Select-String -Path version\version.go -Pattern 'const Version = "([^"]+)"').Matches[0].Groups[1].Value
$name = "irmoq-$ver-windows-amd64"
$stage = Join-Path "dist" $name
if (Test-Path $stage) { Remove-Item -Recurse -Force $stage }
New-Item -ItemType Directory -Force $stage | Out-Null

$env:GOOS = "windows"; $env:GOARCH = "amd64"
Write-Host "irmoq.exe ..."
$env:CGO_ENABLED = "0"
& go build -trimpath -ldflags "-s -w" -o (Join-Path $stage "irmoq.exe") ./cmd/irmoq
if ($LASTEXITCODE -ne 0) { throw "irmoq.exe yig'ilmadi" }

$gcc = $env:CC
if (-not $gcc) { $c = Get-Command gcc -ErrorAction SilentlyContinue; if ($c) { $gcc = $c.Source } }
if (-not $gcc -and $env:LOCALAPPDATA) {
    $m = Get-ChildItem -Path (Join-Path $env:LOCALAPPDATA "Microsoft\WinGet\Packages") -Filter gcc.exe -Recurse -ErrorAction SilentlyContinue |
        Where-Object { $_.FullName -like "*BrechtSanders.WinLibs*\mingw64\bin\gcc.exe" } | Select-Object -First 1
    if ($m) { $gcc = $m.FullName }
}
if ($gcc) {
    Write-Host "irmoq-gui.exe ($gcc) ..."
    $env:CGO_ENABLED = "1"; $env:CC = $gcc
    & go build -trimpath -tags webview -ldflags "-s -w -H windowsgui" -o (Join-Path $stage "irmoq-gui.exe") ./cmd/irmoq
    if ($LASTEXITCODE -ne 0) { throw "irmoq-gui.exe yig'ilmadi" }
} else {
    Write-Warning "C kompilyator topilmadi: irmoq-gui.exe arxivga kirmaydi (faqat irmoq.exe)"
}

# B74: imzolangan yangilanish tavsiflari (<fayl>.update.json) - dasturni o'zidan yangilash va oflayn
# almashtirish shu fayl bilan tekshiriladi. Maxfiy kalit repozitoriyda EMAS: IRMOQ_SIGN_KEY yoki
# E:\IRMOQ\keys\irmoq-release-ed25519.key. Kalit topilmasa arxiv imzosiz tuziladi (ogohlantirish).
$signKey = $env:IRMOQ_SIGN_KEY
if (-not $signKey -and (Test-Path "E:\IRMOQ\keys\irmoq-release-ed25519.key")) { $signKey = "E:\IRMOQ\keys\irmoq-release-ed25519.key" }
if ($signKey) {
    foreach ($exe in @("irmoq.exe", "irmoq-gui.exe")) {
        $p = Join-Path $stage $exe
        if (-not (Test-Path $p)) { continue }
        & (Join-Path $stage "irmoq.exe") sign -key $signKey -version $ver -url $exe $p
        if ($LASTEXITCODE -ne 0) { throw "$exe imzolanmadi" }
    }
} else {
    Write-Warning "Imzolash kaliti topilmadi (IRMOQ_SIGN_KEY): .update.json fayllarsiz arxiv"
}

Copy-Item LICENSE $stage
# Konfiguratsiya paketlari (0.39, docs/packages.md): irmoq.exe yonidagi packages\<nom> dan topiladi.
Copy-Item -Recurse -Force packages (Join-Path $stage "packages")
@"
IRMOQ $ver - ochiq biznes-platforma (MIT, FINSOFT XK)

irmoq-gui.exe            bazalar ro'yxati (nativ oyna)
irmoq.exe run -schema <papka> -backend sqlite -db <fayl>.db -apply-ddl
                         konfiguratsiyani papkadan ishga tushirish; brauzerda http://127.0.0.1:8080/configurator
irmoq.exe pack -schema <papka> -out <Dastur>.exe [-lock]
                         tayyor dasturni yig'ish (Go kerak emas; yonida irmoq-gui.exe bo'lsa - oynali dastur)
irmoq.exe unpack <Dastur>.exe -out <papka>
irmoq.exe version
packages\                kassa, fiscal - app.yaml: packages: [kassa] (docs/packages.md, docs/kassa.md)

Hujjatlar: https://github.com/Debetuz/irmoqdev
"@ | Set-Content -Encoding utf8 (Join-Path $stage "README.txt")

$zip = Join-Path "dist" "$name.zip"
if (Test-Path $zip) { Remove-Item -Force $zip }
Compress-Archive -Path (Join-Path $stage "*") -DestinationPath $zip
$hash = Write-Sha256 $zip
# Doimiy nomli nusxa (0.33): new-app.cmd uni releases/latest/download/irmoq-windows-amd64.zip orqali topadi.
Copy-Item -Force $zip (Join-Path "dist" "irmoq-windows-amd64.zip")
Write-Host "Tayyor: $zip"
Write-Host "SHA256: $hash"

# Savdo (bepul naşr): tayyor dastur arxivi - Savdo.exe, imzosi va OQING.txt. Foydalanuvçiga platforma ham, repozitoriy ham kerak
# emas. Oynasiz (irmoq-gui.exe'siz) platformadan Savdo yiğilmaydi: bunday arxiv relizga çiqmasin.
if ($gcc) {
    $sver = (Select-String -Path configs\savdo\app.yaml -Pattern '^version: "([^"]+)"').Matches[0].Groups[1].Value
    $sname = "Savdo-$sver-windows-amd64"
    $sstage = Join-Path "dist" $sname
    if (Test-Path $sstage) { Remove-Item -Recurse -Force $sstage }
    New-Item -ItemType Directory -Force $sstage | Out-Null
    $sexe = Join-Path $sstage "Savdo.exe"
    & (Join-Path $stage "irmoq.exe") pack -schema configs\savdo -out $sexe
    if ($LASTEXITCODE -ne 0) { throw "Savdo.exe yig'ilmadi" }
    if ($signKey) {
        & (Join-Path $stage "irmoq.exe") sign -key $signKey -url "Savdo.exe" $sexe
        if ($LASTEXITCODE -ne 0) { throw "Savdo.exe imzolanmadi" }
    }
    Copy-Item scripts\savdo-oqing.txt (Join-Path $sstage "OQING.txt")
    $szip = Join-Path "dist" "$sname.zip"
    if (Test-Path $szip) { Remove-Item -Force $szip }
    Compress-Archive -Path (Join-Path $sstage "*") -DestinationPath $szip
    Write-Sha256 $szip | Out-Null
    # Doimiy nomli nusxa: README'dagi havola releases/latest/download/Savdo-windows-amd64.zip.
    Copy-Item -Force $szip (Join-Path "dist" "Savdo-windows-amd64.zip")
    Write-Host "Tayyor: $szip"
} else {
    Write-Warning "irmoq-gui.exe yo'q: Savdo arxivi tuzilmadi"
}

# B83: Linux (VPS, mini-PK, Raspberry, Android/Termux) - bitta fayl, CGO'siz. Nativ oyna yo'q: brauzer orqali.
# Doimiy nomli nusxa (irmoq-linux-<arch>) scripts/install-linux.sh uçun (releases/latest/download/...).
foreach ($arch in @("amd64", "arm64")) {
    $env:GOOS = "linux"; $env:GOARCH = $arch; $env:CGO_ENABLED = "0"
    $bin = Join-Path "dist" "irmoq-$ver-linux-$arch"
    & go build -trimpath -ldflags "-s -w" -o $bin ./cmd/irmoq
    if ($LASTEXITCODE -ne 0) { throw "irmoq (linux/$arch) yig'ilmadi" }
    Write-Sha256 $bin | Out-Null
    Copy-Item -Force $bin (Join-Path "dist" "irmoq-linux-$arch")
    Write-Host "Tayyor: $bin"
}
$env:GOOS = "windows"; $env:GOARCH = "amd64"

if ($InstallDir) {
    New-Item -ItemType Directory -Force $InstallDir | Out-Null
    foreach ($f in Get-ChildItem $stage) {
        $dest = Join-Path $InstallDir $f.Name
        if ($f.PSIsContainer -and (Test-Path $dest)) { Remove-Item -Recurse -Force $dest } # paketlar: eski nusxa almashtiriladi
        try { Copy-Item $f.FullName $dest -Force -Recurse }
        catch { throw "$($f.Name) ko'chirilmadi ($InstallDir): dastur ochiq bo'lishi mumkin - yopib, qayta urinib ko'ring" }
    }
    Write-Host "O'rnatildi: $InstallDir (IRMOQ $ver)"
}
