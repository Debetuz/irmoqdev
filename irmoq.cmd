@echo off
rem Run the IRMOQ platform (cached in .irmoq) with any arguments, e.g.: irmoq.cmd langref processor
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\irmoq.ps1" %*
