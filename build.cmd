@echo off
setlocal
cd /d "%~dp0"
go test ./...
if errorlevel 1 exit /b 1
go vet ./...
if errorlevel 1 exit /b 1
if not exist dist mkdir dist
go build -trimpath -ldflags="-s -w" -o dist\xmind-lite.exe ./cmd/xmind-lite
if errorlevel 1 exit /b 1
echo Built dist\xmind-lite.exe
