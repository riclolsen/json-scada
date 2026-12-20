<#
.SYNOPSIS
  Updates the bundled MongoDB Compass (platform-windows\mongodb-compass-runtime) to a newer win32-x64 release.

.DESCRIPTION
  * reads the installed version from the Compass executable's file version
  * detects the edition from the executable name (MongoDBCompass.exe = full,
    MongoDBCompassReadonly.exe = readonly, MongoDBCompassIsolatedEdition.exe = isolated);
    -Edition overrides it
  * looks up the latest stable release at https://github.com/mongodb-js/compass/releases
  * when a newer version exists, downloads mongodb-compass[-<edition>]-<ver>-win32-x64.zip,
    verifies its SHA-256 against the digest GitHub publishes for the asset, extracts it and
    swaps it in place of the old folder (the old one is removed unless -KeepBackup)
  * prints the old and the new version

  Set $env:GITHUB_TOKEN to avoid the GitHub API limit for anonymous calls (60 per hour).

.EXAMPLE
  .\update_mongodb_compass_runtime.ps1
  .\update_mongodb_compass_runtime.ps1 -WhatIf
  .\update_mongodb_compass_runtime.ps1 -Edition readonly -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: mongodb-compass-runtime next to this script
    [ValidateSet('', 'full', 'readonly', 'isolated')]
    [string]$Edition = '',
    [string]$Repo = 'mongodb-js/compass',
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is very slow with the progress bar
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

$exeByEdition = [ordered]@{
    full     = 'MongoDBCompass.exe'
    readonly = 'MongoDBCompassReadonly.exe'
    isolated = 'MongoDBCompassIsolatedEdition.exe'
}

function Get-CompassVersion([string]$exe) {
    $v = (Get-Item -LiteralPath $exe).VersionInfo.FileVersion
    if (-not $v) { $v = (Get-Item -LiteralPath $exe).VersionInfo.ProductVersion }
    if (-not $v) { throw "Cannot read the version of $exe" }
    [version]($v.Trim() -replace '[^\d\.].*$', '')
}

# --- installed version -------------------------------------------------------------------------
if (-not $RuntimeDir) { $RuntimeDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'mongodb-compass-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')

$oldExe = $null
foreach ($e in $exeByEdition.Keys) {
    $p = Join-Path $RuntimeDir $exeByEdition[$e]
    if (Test-Path -LiteralPath $p) { $oldExe = $p; if (-not $Edition) { $Edition = $e }; break }
}
if (-not $oldExe) { throw "No MongoDB Compass executable found in $RuntimeDir" }
$oldVersion = Get-CompassVersion $oldExe
Write-Host "Installed MongoDB Compass : $oldVersion ($Edition, $RuntimeDir)"

# --- latest release ----------------------------------------------------------------------------
$headers = @{ 'User-Agent' = 'json-scada-updater'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $headers['Authorization'] = "Bearer $env:GITHUB_TOKEN" }
$release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -Headers $headers -UseBasicParsing
if ($release.tag_name -notmatch '^v?(\d+\.\d+\.\d+)$') { throw "Unexpected release tag '$($release.tag_name)'" }
$newVersion = [version]$Matches[1]
Write-Host "Latest MongoDB Compass    : $newVersion"

if ($newVersion -le $oldVersion -and -not $Force) {
    Write-Host "MongoDB Compass is up to date ($oldVersion). Nothing to do."
    exit 0
}

$prefix = if ($Edition -eq 'full') { 'mongodb-compass' } else { "mongodb-compass-$Edition" }
$zipName = "$prefix-$newVersion-win32-x64.zip"
$asset = $release.assets | Where-Object { $_.name -eq $zipName } | Select-Object -First 1
if (-not $asset) { throw "Release $($release.tag_name) has no asset $zipName" }

# --- Compass must not be running from this folder ----------------------------------------------
$busy = Get-Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "Processes are running from $RuntimeDir. Close MongoDB Compass first."
}

if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Replace MongoDB Compass $oldVersion with $newVersion")) { exit 0 }

# --- download and verify -----------------------------------------------------------------------
$work = Join-Path ([IO.Path]::GetTempPath()) ("compass-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    $zipPath = Join-Path $work $zipName
    Write-Host "Downloading $($asset.browser_download_url) ($([math]::Round($asset.size / 1MB)) MB) ..."
    Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $zipPath -UseBasicParsing -Headers @{ 'User-Agent' = 'json-scada-updater' }

    if ((Get-Item -LiteralPath $zipPath).Length -ne $asset.size) { throw "Size mismatch for $zipName" }
    if ($asset.digest -match '^sha256:([0-9a-fA-F]{64})$') {
        $expected = $Matches[1].ToLower()
        $actual = (Get-FileHash -Path $zipPath -Algorithm SHA256).Hash.ToLower()
        if ($expected -ne $actual) { throw "SHA-256 mismatch for $zipName (expected $expected, got $actual)" }
        Write-Host "SHA-256 verified."
    }
    else {
        Write-Warning "GitHub published no SHA-256 digest for $zipName; only the size was checked."
    }

    $extractDir = Join-Path $work 'extract'
    Expand-Archive -Path $zipPath -DestinationPath $extractDir
    # the zip holds the files at its root; accept a single top-level folder as well
    $newDir = $extractDir
    $top = @(Get-ChildItem -LiteralPath $extractDir -Force)
    if ($top.Count -eq 1 -and $top[0].PSIsContainer) { $newDir = $top[0].FullName }
    $newExe = Join-Path $newDir $exeByEdition[$Edition]
    if (-not (Test-Path -LiteralPath $newExe)) { throw "$($exeByEdition[$Edition]) missing from $zipName" }

    # --- swap the folders ----------------------------------------------------------------------
    $backupDir = "$RuntimeDir.bak-$oldVersion"
    if (Test-Path -LiteralPath $backupDir) { Remove-Item -LiteralPath $backupDir -Recurse -Force }
    Rename-Item -LiteralPath $RuntimeDir -NewName (Split-Path $backupDir -Leaf)   # fails if a file is locked
    try {
        Move-Item -LiteralPath $newDir -Destination $RuntimeDir
    }
    catch {
        Write-Warning "Could not move the new version in place, restoring the old one: $_"
        if (Test-Path -LiteralPath $RuntimeDir) { Remove-Item -LiteralPath $RuntimeDir -Recurse -Force }
        Rename-Item -LiteralPath $backupDir -NewName (Split-Path $RuntimeDir -Leaf)
        throw
    }

    $installed = Get-CompassVersion (Join-Path $RuntimeDir $exeByEdition[$Edition])
    if ($installed -ne $newVersion) { throw "Installed executable reports $installed, expected $newVersion (old version kept at $backupDir)" }

    if ($KeepBackup) { Write-Host "Old version kept at $backupDir" }
    else { Remove-Item -LiteralPath $backupDir -Recurse -Force }

    Write-Host ""
    Write-Host "MongoDB Compass updated: $oldVersion -> $installed" -ForegroundColor Green
}
finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}
