# Installs Grafana's MCP server (mcp-grafana) release binary into the bundled Grafana runtime's bin folder,
# after checking its SHA-256 against the release checksums. mcp-json-scada-db proxies it as
# its grafana_* tools. Never fails the build: prints a warning instead.
param(
  [string]$Version = '2.10.0',
  [string]$BinPath = 'C:\json-scada\platform-windows\grafana-runtime\bin'
)
$ErrorActionPreference = 'Stop'
$base = "https://github.com/grafana/mcp-grafana/releases/download/v$Version"
$zip = 'mcp-grafana_Windows_x86_64.zip'
$tmp = Join-Path $env:TEMP ('mcp-grafana-' + [guid]::NewGuid())
New-Item -ItemType Directory -Path $tmp | Out-Null
try {
  Invoke-WebRequest -Uri "$base/$zip" -OutFile (Join-Path $tmp $zip) -UseBasicParsing
  $sums = (Invoke-WebRequest -Uri "$base/mcp-grafana_${Version}_checksums.txt" -UseBasicParsing).Content
  if ($sums -is [byte[]]) { $sums = [Text.Encoding]::UTF8.GetString($sums) }
  $line = $sums -split "`n" | Where-Object { $_.Trim() -match " $([regex]::Escape($zip))$" } | Select-Object -First 1
  if (-not $line) { throw "no checksum for $zip" }
  $expected = ($line.Trim() -split '\s+')[0].ToUpper()
  $actual = (Get-FileHash -Path (Join-Path $tmp $zip) -Algorithm SHA256).Hash.ToUpper()
  if ($actual -ne $expected) { throw "checksum mismatch for $zip" }
  Expand-Archive -Path (Join-Path $tmp $zip) -DestinationPath $tmp
  New-Item -ItemType Directory -Path $BinPath -Force | Out-Null
  Copy-Item -Path (Join-Path $tmp 'LICENSE') -Destination (Join-Path $BinPath 'mcp-grafana.LICENSE') -Force -ErrorAction SilentlyContinue
  Copy-Item -Path (Join-Path $tmp 'mcp-grafana.exe') -Destination (Join-Path $BinPath 'mcp-grafana.exe') -Force
  Write-Host "mcp-grafana $Version installed"
} catch {
  Write-Host "WARNING: mcp-grafana not installed: $_ (the MCP server runs without the Grafana tools)"
} finally {
  Remove-Item -Path $tmp -Recurse -Force -ErrorAction SilentlyContinue
}
