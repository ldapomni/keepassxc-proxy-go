@echo off
setlocal
if "%~1"=="" (
    >&2 echo Usage: test.bat [get options] "Group/Entry"
    exit /b 1
)
if not exist "%~dp0dist\keepassxc-proxy-go.exe" (
    >&2 echo CLI is missing. Run build.bat first.
    exit /b 1
)

"%~dp0dist\keepassxc-proxy-go.exe" get %* > NUL
set "result=%ERRORLEVEL%"
echo Exit code: %result%
exit /b %result%
