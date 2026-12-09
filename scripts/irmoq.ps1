# irmoq.ps1 - run the IRMOQ platform (downloaded or cached by new-app / build-app) with any arguments.
#   irmoq.cmd langref processor        script API reference (message, reply, telegram.*, catalogs, documents ...)
#   irmoq.cmd check -schema apps\Hisob\config
#   irmoq.cmd version
# ASCII only (Windows PowerShell 5.1).
$ErrorActionPreference = "Stop"
$root = Split-Path $PSScriptRoot -Parent
. (Join-Path $PSScriptRoot "irmoq-platform.ps1")
$exe = Get-IrmoqPlatform -Root $root -MinVersion "0.34.0"
& $exe @args
exit $LASTEXITCODE
