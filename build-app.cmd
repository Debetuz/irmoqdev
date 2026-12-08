@echo off
rem Check and rebuild an IRMOQ program after editing its configuration. See docs/BUILD_APP.md
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\build-app.ps1" %*
