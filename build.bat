@echo off
REM Rebuild dusting.exe (console subsystem, keeps the window alive)
REM -s -w strips symbol table & DWARF debug info to shrink the exe
REM Usage: build.bat
chcp 65001 >nul
cd /d "%~dp0"
go build -ldflags "-s -w" -trimpath -o dusting.exe .
if %errorlevel% neq 0 (
    echo [error] go build failed
    exit /b %errorlevel%
)
echo [ok] dusting.exe updated
