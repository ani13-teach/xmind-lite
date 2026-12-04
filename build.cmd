@echo off
setlocal
cd /d "%~dp0"
where npm >nul 2>&1
if errorlevel 1 (echo Node.js and npm are required to build the frontend. & exit /b 1)
if not exist node_modules\esbuild\package.json call npm ci --ignore-scripts --no-audit --no-fund
if errorlevel 1 exit /b 1
call npm run build
if errorlevel 1 exit /b 1
go test ./...
if errorlevel 1 exit /b 1
go vet ./...
if errorlevel 1 exit /b 1
if not exist dist mkdir dist
where go-winres >nul 2>&1
if errorlevel 1 (
  go run github.com/tc-hib/go-winres@v0.3.3 make --in build/windows/winres.json --arch amd64 --out cmd/xmind-lite-desktop/rsrc
) else (
  go-winres make --in build/windows/winres.json --arch amd64 --out cmd/xmind-lite-desktop/rsrc
)
if errorlevel 1 exit /b 1
go build -trimpath -tags production -ldflags="-s -w -H=windowsgui" -o "dist\XMind Lite.exe" ./cmd/xmind-lite-desktop
if errorlevel 1 exit /b 1
go build -trimpath -ldflags="-s -w" -o dist\xmind-lite.exe ./cmd/xmind-lite
if errorlevel 1 exit /b 1
echo Built dist\XMind Lite.exe
echo Built dist\xmind-lite.exe
