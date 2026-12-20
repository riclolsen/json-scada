<#
.SYNOPSIS
  Updates the bundled Node.js runtime (platform-windows\nodejs-runtime) to a newer win-x64 release.

.DESCRIPTION
  * reads the installed version from nodejs-runtime\node.exe
  * looks up the release list at https://nodejs.org/dist/index.json
  * when a newer win-x64 zip exists, downloads it, verifies its SHA-256 against SHASUMS256.txt,
    extracts it and swaps it in place of the old runtime folder
  * files and globally installed packages (node_modules\<pkg> and their shims) that exist in the
    old folder but not in the new distribution are carried over
  * prints the old and the new version

  -Track selects which releases count as "newer":
    SameMajor (default)  latest release of the installed major line (e.g. 26.x)
    LTS                  latest LTS release
    Current              latest release of any line

.EXAMPLE
  .\update_nodejs_runtime.ps1
  .\update_nodejs_runtime.ps1 -Track LTS -WhatIf
  .\update_nodejs_runtime.ps1 -RuntimeDir C:\json-scada\platform-windows\nodejs-runtime -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: nodejs-runtime next to this script
    [ValidateSet('SameMajor', 'LTS', 'Current')]
    [string]$Track = 'SameMajor',
    [string]$DistUrl = 'https://nodejs.org/dist',
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is very slow with the progress bar
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

function ConvertTo-NodeVersion([string]$v) { [version]($v.TrimStart('v')) }

# --- installed version -------------------------------------------------------------------------
if (-not $RuntimeDir) { $RuntimeDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'nodejs-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$nodeExe = Join-Path $RuntimeDir 'node.exe'
if (-not (Test-Path $nodeExe)) { throw "node.exe not found in $RuntimeDir" }
$oldVersionText = (& $nodeExe -v).Trim()
$oldVersion = ConvertTo-NodeVersion $oldVersionText
Write-Host "Installed Node.js : $oldVersionText ($RuntimeDir)"

# --- available versions ------------------------------------------------------------------------
$releases = Invoke-RestMethod -Uri "$DistUrl/index.json" -UseBasicParsing
$candidates = $releases | Where-Object { $_.version -match '^v\d+\.\d+\.\d+$' -and $_.files -contains 'win-x64-zip' }   # stable releases only
switch ($Track) {
    'SameMajor' { $candidates = $candidates | Where-Object { (ConvertTo-NodeVersion $_.version).Major -eq $oldVersion.Major } }
    'LTS'       { $candidates = $candidates | Where-Object { $_.lts } }
}
$latest = $candidates | Sort-Object { ConvertTo-NodeVersion $_.version } -Descending | Select-Object -First 1
if (-not $latest) { throw "No win-x64 release found for track '$Track'." }
$newVersionText = $latest.version
$newVersion = ConvertTo-NodeVersion $newVersionText
Write-Host "Latest ($Track)   : $newVersionText$(if ($latest.lts) { " (LTS $($latest.lts))" })"

if ($newVersion -le $oldVersion -and -not $Force) {
    Write-Host "Node.js is up to date ($oldVersionText). Nothing to do."
    exit 0
}

# --- the runtime must not be in use ------------------------------------------------------------
$busy = Get-Process -Name node -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith($RuntimeDir, [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "Node.js processes are running from $RuntimeDir. Stop the JSON-SCADA services first."
}

if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Replace Node.js $oldVersionText with $newVersionText")) { exit 0 }

# --- download and verify -----------------------------------------------------------------------
$pkgName = "node-$newVersionText-win-x64"
$zipName = "$pkgName.zip"
$work = Join-Path ([IO.Path]::GetTempPath()) ("nodejs-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    $zipPath = Join-Path $work $zipName
    Write-Host "Downloading $DistUrl/$newVersionText/$zipName ..."
    Invoke-WebRequest -Uri "$DistUrl/$newVersionText/$zipName" -OutFile $zipPath -UseBasicParsing

    $sums = (Invoke-WebRequest -Uri "$DistUrl/$newVersionText/SHASUMS256.txt" -UseBasicParsing).Content
    if ($sums -is [byte[]]) { $sums = [Text.Encoding]::ASCII.GetString($sums) }
    $line = ($sums -split "`n") | Where-Object { $_ -match "\s$([regex]::Escape($zipName))\s*$" } | Select-Object -First 1
    if (-not $line) { throw "$zipName not listed in SHASUMS256.txt" }
    $expected = ($line -split '\s+')[0].ToLower()
    $actual = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash.ToLower()
    if ($expected -ne $actual) { throw "SHA-256 mismatch for $zipName (expected $expected, got $actual)" }
    Write-Host "SHA-256 verified."

    $extractDir = Join-Path $work 'extract'
    Expand-Archive -Path $zipPath -DestinationPath $extractDir
    $newDir = Join-Path $extractDir $pkgName
    if (-not (Test-Path (Join-Path $newDir 'node.exe'))) { throw "node.exe missing from $zipName" }

    # --- carry over files/packages that are not part of the distribution -----------------------
    foreach ($item in Get-ChildItem -LiteralPath $RuntimeDir -Force) {
        if ($item.Name -eq 'node_modules') {
            foreach ($pkg in Get-ChildItem -LiteralPath $item.FullName -Force) {
                $dest = Join-Path $newDir "node_modules\$($pkg.Name)"
                if (-not (Test-Path -LiteralPath $dest)) {
                    Write-Host "  keeping node_modules\$($pkg.Name)"
                    Copy-Item -LiteralPath $pkg.FullName -Destination $dest -Recurse -Force
                }
            }
        }
        elseif (-not (Test-Path -LiteralPath (Join-Path $newDir $item.Name))) {
            Write-Host "  keeping $($item.Name)"
            Copy-Item -LiteralPath $item.FullName -Destination (Join-Path $newDir $item.Name) -Recurse -Force
        }
    }

    # --- swap the folders ----------------------------------------------------------------------
    $backupDir = "$RuntimeDir.bak-$oldVersionText"
    if (Test-Path -LiteralPath $backupDir) { Remove-Item -LiteralPath $backupDir -Recurse -Force }
    Rename-Item -LiteralPath $RuntimeDir -NewName (Split-Path $backupDir -Leaf)   # fails if a file is locked
    try {
        Move-Item -LiteralPath $newDir -Destination $RuntimeDir
    }
    catch {
        Write-Warning "Could not move the new runtime in place, restoring the old one: $_"
        if (Test-Path -LiteralPath $RuntimeDir) { Remove-Item -LiteralPath $RuntimeDir -Recurse -Force }
        Rename-Item -LiteralPath $backupDir -NewName (Split-Path $RuntimeDir -Leaf)
        throw
    }

    $installed = (& (Join-Path $RuntimeDir 'node.exe') -v).Trim()
    if ($installed -ne $newVersionText) { throw "Installed node.exe reports $installed, expected $newVersionText (old runtime kept at $backupDir)" }

    if ($KeepBackup) { Write-Host "Old runtime kept at $backupDir" }
    else { Remove-Item -LiteralPath $backupDir -Recurse -Force }

    Write-Host ""
    Write-Host "Node.js updated: $oldVersionText -> $installed" -ForegroundColor Green
}
finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}
