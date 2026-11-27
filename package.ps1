$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
$exe = Join-Path $PSScriptRoot 'dist\xmind-lite.exe'
if (!(Test-Path $exe)) { throw 'Please run build.cmd first.' }
$versionInfo = (& $exe version) | ConvertFrom-Json
if ($LASTEXITCODE -ne 0 -or !$versionInfo.ok) { throw 'Unable to read binary version.' }
$releaseName = 'XMind-Lite-' + $versionInfo.data.version + '-Windows-x64'
$dest = Join-Path $PSScriptRoot ('dist\' + $releaseName)
New-Item -ItemType Directory -Force $dest | Out-Null
Copy-Item $exe (Join-Path $dest 'xmind-lite.exe') -Force
Copy-Item (Join-Path $PSScriptRoot 'internal\server\web\THIRD_PARTY_LICENSES.txt') (Join-Path $dest 'THIRD_PARTY_LICENSES.txt') -Force
Copy-Item (Join-Path $PSScriptRoot 'README.md') (Join-Path $dest '使用说明.md') -Force
Copy-Item (Join-Path $PSScriptRoot 'LICENSE') (Join-Path $dest 'LICENSE') -Force
$docs = Join-Path $dest 'docs'
New-Item -ItemType Directory -Force $docs | Out-Null
Copy-Item (Join-Path $PSScriptRoot 'docs\cli.md') (Join-Path $docs 'cli.md') -Force
Copy-Item (Join-Path $PSScriptRoot 'docs\ai-usage.md') (Join-Path $docs 'ai-usage.md') -Force
Copy-Item (Join-Path $PSScriptRoot 'docs\verification.md') (Join-Path $docs 'verification.md') -Force
$sample = Join-Path $PSScriptRoot 'tests\artifacts\v3-demo.xmind'
if (!(Test-Path $sample)) { $sample = Join-Path $PSScriptRoot 'tests\artifacts\v2-demo.xmind' }
if (Test-Path $sample) { Copy-Item $sample (Join-Path $dest '示例-研发计划.xmind') -Force }
# Windows PowerShell 5 otherwise decodes native UTF-8 stdout using the console
# legacy code page, potentially swallowing JSON escape characters in Chinese.
$start = New-Object System.Diagnostics.ProcessStartInfo
$start.FileName = $exe
$start.Arguments = 'help --json'
$start.UseShellExecute = $false
$start.CreateNoWindow = $true
$start.RedirectStandardOutput = $true
$start.RedirectStandardError = $true
$start.StandardOutputEncoding = New-Object System.Text.UTF8Encoding($false)
$start.StandardErrorEncoding = New-Object System.Text.UTF8Encoding($false)
$process = New-Object System.Diagnostics.Process
$process.StartInfo = $start
[void]$process.Start()
$help = $process.StandardOutput.ReadToEnd()
$helpError = $process.StandardError.ReadToEnd()
$process.WaitForExit()
if ($process.ExitCode -ne 0) { throw ('Unable to export machine-readable help: ' + $helpError) }
[void]($help | ConvertFrom-Json)
$process.Dispose()
[System.IO.File]::WriteAllText((Join-Path $dest 'cli-schema.json'), ($help -join [Environment]::NewLine), (New-Object System.Text.UTF8Encoding($false)))
$hash = Get-FileHash (Join-Path $dest 'xmind-lite.exe') -Algorithm SHA256
[System.IO.File]::WriteAllText((Join-Path $dest 'SHA256.txt'), ($hash.Hash.ToLower() + '  xmind-lite.exe'), (New-Object System.Text.UTF8Encoding($false)))
$archive = Join-Path $PSScriptRoot ('dist\' + $releaseName + '.zip')
Compress-Archive -Path $dest -DestinationPath $archive -Force
Write-Output $dest
Write-Output $archive
