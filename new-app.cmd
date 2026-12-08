@echo off
rem Create a new IRMOQ program and build it into a Windows .exe. See docs/BUILD_APP.md
powershell -NoProfile -ExecutionPolicy Bypass -File "%~dp0scripts\new-app.ps1" %*
