param([string]$NsisPath = $env:NSIS_EXE)
$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
[Console]::OutputEncoding = New-Object System.Text.UTF8Encoding($false)
$utf8 = New-Object System.Text.UTF8Encoding($false)
$cli = Join-Path $PSScriptRoot 'dist\xmind-lite.exe'
$desktop = Join-Path $PSScriptRoot 'dist\XMind Lite.exe'
if (!(Test-Path $cli) -or !(Test-Path $desktop)) { throw 'Please run build.cmd first.' }
$versionInfo = (& $cli version) | ConvertFrom-Json
if ($LASTEXITCODE -ne 0 -or !$versionInfo.ok) { throw 'Unable to read binary version.' }
$releaseName = 'XMind-Lite-Desktop-' + $versionInfo.data.version + '-Windows-x64'
$dest = Join-Path $PSScriptRoot ('dist\' + $releaseName)
New-Item -ItemType Directory -Force $dest | Out-Null
Copy-Item $desktop (Join-Path $dest 'XMind Lite.exe') -Force
Copy-Item $cli (Join-Path $dest 'xmind-lite.exe') -Force
Copy-Item (Join-Path $PSScriptRoot 'LICENSE') (Join-Path $dest 'LICENSE') -Force
$licenses = [System.Text.StringBuilder]::new()
[void]$licenses.AppendLine([IO.File]::ReadAllText((Join-Path $PSScriptRoot 'internal\server\web\THIRD_PARTY_LICENSES.txt'), $utf8))
$modules = (& go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' ./cmd/xmind-lite-desktop ./cmd/xmind-lite) | Sort-Object -Unique
if ($LASTEXITCODE -ne 0) { throw 'Unable to enumerate Go dependencies.' }
foreach ($line in $modules) {
    if (!$line) { continue }
    $parts = $line.Split('|')
    $dir = $parts[2]
    if (!$dir) {
        & go mod download ($parts[0] + "@" + $parts[1])
        if ($LASTEXITCODE -ne 0) { throw ("Unable to download license for " + $parts[0]) }
        $dir = (& go list -m -f "{{.Dir}}" $parts[0])
    }
    $legal = @(Get-ChildItem -LiteralPath $dir -File | Where-Object { $_.Name -match '^(LICENSE|LICENCE|COPYING|NOTICE)(\.|$)' })
    if (!$legal.Count) { throw ('Missing license for ' + $parts[0]) }
    [void]$licenses.AppendLine("`n" + $parts[0] + ' ' + $parts[1])
    foreach ($item in $legal) { [void]$licenses.AppendLine([IO.File]::ReadAllText($item.FullName, $utf8)) }
}
$licenseFile = Join-Path $PSScriptRoot 'dist\desktop-third-party-licenses.txt'
[IO.File]::WriteAllText($licenseFile, $licenses.ToString(), $utf8)
Copy-Item $licenseFile (Join-Path $dest 'THIRD_PARTY_LICENSES.txt') -Force
$runtime = Join-Path $PSScriptRoot 'dist\MicrosoftEdgeWebView2RuntimeInstallerX64.exe'
if (Test-Path $runtime) { Copy-Item $runtime $dest -Force }
$docs = Join-Path $dest 'docs'
New-Item -ItemType Directory -Force $docs | Out-Null
foreach ($name in @('cli.md', 'ai-usage.md')) { Copy-Item (Join-Path $PSScriptRoot ('docs\' + $name)) (Join-Path $docs $name) -Force }
$sample = Join-Path $PSScriptRoot 'tests\artifacts\v3-demo.xmind'
if (Test-Path $sample) { Copy-Item $sample (Join-Path $dest '示例-研发计划.xmind') -Force }
$start = New-Object System.Diagnostics.ProcessStartInfo
$start.FileName = $cli
$start.Arguments = 'help --json'
$start.UseShellExecute = $false
$start.CreateNoWindow = $true
$start.RedirectStandardOutput = $true
$start.RedirectStandardError = $true
$start.StandardOutputEncoding = $utf8
$start.StandardErrorEncoding = $utf8
$process = New-Object System.Diagnostics.Process
$process.StartInfo = $start
[void]$process.Start()
$help = $process.StandardOutput.ReadToEnd()
$helpError = $process.StandardError.ReadToEnd()
$process.WaitForExit()
if ($process.ExitCode -ne 0) { throw ('Unable to export machine-readable help: ' + $helpError) }
[void]($help | ConvertFrom-Json)
$process.Dispose()
[IO.File]::WriteAllText((Join-Path $dest 'cli-schema.json'), $help, $utf8)
if (!$NsisPath) {
    $command = Get-Command makensis.exe -ErrorAction SilentlyContinue
    if ($command) { $NsisPath = $command.Source }
}
if (!$NsisPath) {
    $cached = Get-ChildItem (Join-Path $env:LOCALAPPDATA 'electron-builder\Cache\nsis-*\*\makensis.exe') -ErrorAction SilentlyContinue | Select-Object -First 1
    if ($cached) { $NsisPath = $cached.FullName }
}
if (!$NsisPath -or !(Test-Path $NsisPath)) { throw 'NSIS is required. Set NSIS_EXE to makensis.exe or pass -NsisPath.' }
& $NsisPath /INPUTCHARSET UTF8 (Join-Path $PSScriptRoot 'build\windows\installer.nsi')
if ($LASTEXITCODE -ne 0) { throw 'Installer build failed.' }
$hashes = @()
foreach ($name in @('XMind Lite.exe', 'xmind-lite.exe')) {
    $hash = Get-FileHash (Join-Path $dest $name) -Algorithm SHA256
    $hashes += $hash.Hash.ToLower() + '  ' + $name
}
[IO.File]::WriteAllText((Join-Path $dest 'SHA256.txt'), ($hashes -join "`r`n"), $utf8)
$archive = Join-Path $PSScriptRoot ('dist\' + $releaseName + '.zip')
Compress-Archive -Path (Join-Path $dest '*') -DestinationPath $archive -Force
Write-Output $dest
Write-Output $archive
Write-Output (Join-Path $PSScriptRoot 'dist\XMind-Lite-Desktop-Setup.exe')
