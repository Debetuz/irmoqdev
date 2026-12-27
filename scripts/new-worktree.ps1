# new-worktree.ps1 <nom> - yangi sessiya uchun alohida worktree va shoxcha (AGENTS.md, "One session, one worktree").
# Repo yonida `ishlar` papkasi bo'lsa ishlar\<nom>, bo'lmasa <repo>-<nom> papkasi ochiladi; shoxcha <nom> origin/main dan boshlanadi. Mavjud narsaga tegmaydi.
param(
  [Parameter(Mandatory = $true)][string]$Name,
  [string]$Base = "origin/main",
  [switch]$NoFetch
)
if ($Name -notmatch '^[a-z0-9][a-z0-9-]{0,39}$') { Write-Host "XATO: nom kichik lotin harf, raqam va '-' dan iborat bo'lsin: $Name"; exit 2 }

# Asosiy worktree yo'li: skript boshqa worktree'dan chaqirilsa ham papka asosiy repo yonida ochiladi.
$first = git -C $PSScriptRoot worktree list --porcelain | Select-Object -First 1
if ($LASTEXITCODE -ne 0) { exit 1 }
$main = $first -replace '^worktree ', ''
$parent = Split-Path $main -Parent
$works = Join-Path $parent "ishlar"
if (Test-Path $works -PathType Container) { $dir = Join-Path $works $Name }
else { $dir = Join-Path $parent ((Split-Path $main -Leaf) + "-" + $Name) }
if (Test-Path $dir) { Write-Host "XATO: papka allaqachon bor: $dir"; exit 1 }

if (-not $NoFetch) {
  git -C $main fetch --quiet origin
  if ($LASTEXITCODE -ne 0) { Write-Host "XATO: git fetch bajarilmadi (tarmoqsiz: -NoFetch)"; exit 1 }
}
git -C $main worktree add --no-track -b $Name $dir $Base
if ($LASTEXITCODE -ne 0) { exit 1 }

Write-Host ""
Write-Host "Tayyor: $dir (shoxcha: $Name)"
Write-Host "Ish tugab, main'ga qo'shilgach: git worktree remove `"$dir`"; git branch -d $Name"
exit 0
