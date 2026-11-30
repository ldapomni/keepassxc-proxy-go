@echo off
setlocal
pushd "%~dp0" || exit /b 1

set "CGO_ENABLED=0"
set "GOOS=windows"
if not exist dist mkdir dist
go build -trimpath -o dist\keepassxc-proxy-go.exe ./cmd/keepassxc-proxy-go
set "result=%ERRORLEVEL%"

popd
exit /b %result%
