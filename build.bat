@echo off
setlocal

set "target=%~1"
if not defined target (
    cd /d "%~dp0"
    go run ./cmd/tools/build win
    exit /b %errorlevel%
)

if /I "%target%"=="both" goto build_both
if /I "%target%"=="linux" goto build_linux

cd /d "%~dp0"
if "%target:~0,1%"=="-" (
    go run ./cmd/tools/build win %*
) else (
    go run ./cmd/tools/build %*
)
exit /b %errorlevel%

:build_both
cd /d "%~dp0"
echo === Building Windows package ===
go run ./cmd/tools/build win
if errorlevel 1 exit /b %errorlevel%
goto build_linux

:build_linux
echo === Building Linux package through WSL ===
where wsl.exe >nul 2>&1
if errorlevel 1 (
    echo WSL is required for the Linux build. Install WSL and a Linux distribution first.
    exit /b 1
)

set "wsl_root="
if defined UTAUTTS_WSL_DISTRO (
    for /f "usebackq delims=" %%I in (`wsl.exe -d "%UTAUTTS_WSL_DISTRO%" wslpath -a "%~dp0." 2^>nul`) do set "wsl_root=%%I"
) else (
    for /f "usebackq delims=" %%I in (`wsl.exe wslpath -a "%~dp0." 2^>nul`) do set "wsl_root=%%I"
)
if not defined wsl_root (
    echo WSL could not translate the project path. Ensure a default Linux distribution is installed.
    exit /b 1
)

if defined UTAUTTS_WSL_DISTRO (
    wsl.exe -d "%UTAUTTS_WSL_DISTRO%" --cd "%wsl_root%" -- bash -lc "exec ./build.sh linux"
) else (
    wsl.exe --cd "%wsl_root%" -- bash -lc "exec ./build.sh linux"
)
exit /b %errorlevel%
