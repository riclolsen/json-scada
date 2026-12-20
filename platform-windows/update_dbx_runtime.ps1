<#
.SYNOPSIS
  Updates the portable DBX database client (platform-windows\dbx-runtime) to a newer Windows x64 release.

.DESCRIPTION
  * reads the installed version from DBX.exe (file version)
  * looks up https://github.com/t8y2/dbx/releases: the latest stable release by default,
    -Prerelease also considers beta builds
  * downloads DBX_<version>_x64-portable.zip, verifies its SHA-256 (GitHub asset digest) and checks
    DBX.exe against the executable_sha256 listed in the zip's portable-update.json
  * replaces only the files that come from the zip (DBX.exe, portable-update.json, portable.dbx,
    LICENSE, NOTICE, README.md), one by one: each old file is moved to <RuntimeDir>.bak-<version> and
    moved back if anything fails. data\ (saved connections in dbx.db, backups) is never touched; a copy
    of data\dbx.db goes into the backup folder in case the new version upgrades it.
  * prints the old and the new version

  Set $env:GITHUB_TOKEN to avoid the GitHub API limit for anonymous calls (60 per hour).

.EXAMPLE
  .\update_dbx_runtime.ps1
  .\update_dbx_runtime.ps1 -WhatIf
  .\update_dbx_runtime.ps1 -Prerelease -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: dbx-runtime next to this script
    [switch]$Prerelease,
    [string]$Repo = 't8y2/dbx',
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$ghHeaders = @{ 'User-Agent' = 'json-scada-updater'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $ghHeaders['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

function Get-ExeVersion([string]$exe) {
    if (-not (Test-Path -LiteralPath $exe)) { return $null }
    $v = (Get-Item -LiteralPath $exe).VersionInfo.ProductVersion
    if ($v -match '^(\d+\.\d+\.\d+)') { [version]$Matches[1] } else { $null }
}

# --- installed version -------------------------------------------------------------------------
if (-not $RuntimeDir) { $RuntimeDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'dbx-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$exe = Join-Path $RuntimeDir 'DBX.exe'
$old = Get-ExeVersion $exe
Write-Host "Installed DBX : $(if ($old) { $old } else { 'none' }) ($RuntimeDir)"

# --- latest release with a Windows x64 portable zip --------------------------------------------
$releases = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases?per_page=30" -Headers $ghHeaders -UseBasicParsing
$pick = $null
foreach ($rel in $releases) {
    if ($rel.draft -or ($rel.prerelease -and -not $Prerelease)) { continue }
    if ($rel.tag_name -notmatch '^v?(\d+\.\d+\.\d+)') { continue }
    $v = [version]$Matches[1]
    $asset = $rel.assets | Where-Object { $_.name -match '^DBX_[^_]+_x64-portable\.zip$' } | Select-Object -First 1
    if (-not $asset) { continue }
    # newest base version wins; for the same base a final release beats its betas
    if (-not $pick -or $v -gt $pick.version -or ($v -eq $pick.version -and $pick.pre -and -not $rel.prerelease)) {
        $pick = @{ version = $v; tag = $rel.tag_name; pre = [bool]$rel.prerelease; asset = $asset }
    }
}
if (-not $pick) { throw "No DBX release with an x64 portable zip found in $Repo." }
$new = $pick.version
Write-Host "Latest DBX    : $new ($($pick.tag)$(if ($pick.pre) { ', pre-release' }))"

if ($old -and $new -le $old -and -not $Force) {
    Write-Host "DBX is up to date ($old). Nothing to do."
    exit 0
}

# --- DBX must not be running from this folder --------------------------------------------------
$busy = Get-Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "DBX is running from $RuntimeDir. Close it first."
}

if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Replace DBX $(if ($old) { $old } else { 'none' }) with $new (data\ kept)")) { exit 0 }

$work = Join-Path ([IO.Path]::GetTempPath()) ("dbx-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
$backupDir = "$RuntimeDir.bak-$(if ($old) { $old } else { 'none' })"
$moved = [Collections.Generic.List[object]]::new()
$added = [Collections.Generic.List[string]]::new()
try {
    # --- download and verify ---------------------------------------------------------------------
    $asset = $pick.asset
    $zip = Join-Path $work $asset.name
    Write-Host "Downloading $($asset.browser_download_url) ..."
    Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $zip -UseBasicParsing -Headers @{ 'User-Agent' = 'json-scada-updater' }
    if ((Get-Item -LiteralPath $zip).Length -ne $asset.size) { throw "Size mismatch for $($asset.name)" }
    if ($asset.digest -notmatch '^sha256:([0-9a-fA-F]{64})$') { throw "GitHub published no SHA-256 digest for $($asset.name)" }
    $actual = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLower()
    if ($actual -ne $Matches[1].ToLower()) { throw "SHA-256 mismatch for $($asset.name) (expected $($Matches[1]), got $actual)" }
    Write-Host 'SHA-256 verified.'

    $x = Join-Path $work 'extract'
    Expand-Archive -LiteralPath $zip -DestinationPath $x
    $root = $x
    $top = @(Get-ChildItem -LiteralPath $x -Force)
    if ($top.Count -eq 1 -and $top[0].PSIsContainer) { $root = $top[0].FullName }
    $newExe = Join-Path $root 'DBX.exe'
    if (-not (Test-Path -LiteralPath $newExe)) { throw "DBX.exe missing from $($asset.name)" }
    $manifest = Join-Path $root 'portable-update.json'
    if (Test-Path -LiteralPath $manifest) {
        $m = Get-Content -LiteralPath $manifest -Raw | ConvertFrom-Json
        if ($m.executable_sha256 -and (Get-FileHash -LiteralPath $newExe -Algorithm SHA256).Hash.ToLower() -ne $m.executable_sha256.ToLower()) {
            throw "DBX.exe does not match the executable_sha256 in portable-update.json"
        }
    }
    if ((Get-ExeVersion $newExe) -ne $new) { throw "DBX.exe in $($asset.name) reports $(Get-ExeVersion $newExe), expected $new" }

    # --- keep a copy of the settings database (a newer DBX may upgrade it) ----------------------
    $db = Join-Path $RuntimeDir 'data\dbx.db'
    if (Test-Path -LiteralPath $db) {
        New-Item -ItemType Directory -Path (Join-Path $backupDir 'data') -Force | Out-Null
        Copy-Item -LiteralPath $db -Destination (Join-Path $backupDir 'data\dbx.db')
    }

    # --- replace the files (old ones go to the backup folder; data\ is never in the zip) --------
    $files = Get-ChildItem -LiteralPath $root -Recurse -File -Force |
        ForEach-Object { @{ rel = $_.FullName.Substring($root.Length + 1); src = $_.FullName } } |
        Where-Object { $_.rel -notmatch '^data\\' }
    New-Item -ItemType Directory -Path $RuntimeDir -Force | Out-Null
    foreach ($f in $files) {
        $dest = Join-Path $RuntimeDir $f.rel
        New-Item -ItemType Directory -Path (Split-Path $dest -Parent) -Force | Out-Null
        if (Test-Path -LiteralPath $dest) {
            $bak = Join-Path $backupDir $f.rel
            New-Item -ItemType Directory -Path (Split-Path $bak -Parent) -Force | Out-Null
            Move-Item -LiteralPath $dest -Destination $bak   # fails if the file is locked
            $moved.Add(@{ dest = $dest; backup = $bak })
        }
        else { $added.Add($dest) }
        Copy-Item -LiteralPath $f.src -Destination $dest
    }

    $installed = Get-ExeVersion $exe
    if ($installed -ne $new) { throw "DBX.exe reports $installed after the update, expected $new" }
}
catch {
    if ($moved.Count -or $added.Count) {
        Write-Warning "Update failed, restoring the previous files: $_"
        foreach ($a in $added) { Remove-Item -LiteralPath $a -Force -ErrorAction SilentlyContinue }
        foreach ($mv in $moved) {
            Remove-Item -LiteralPath $mv.dest -Force -ErrorAction SilentlyContinue
            Move-Item -LiteralPath $mv.backup -Destination $mv.dest -Force
        }
    }
    Remove-Item -LiteralPath $backupDir -Recurse -Force -ErrorAction SilentlyContinue
    throw
}
finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}

if (Test-Path -LiteralPath $backupDir) {
    if ($KeepBackup) { Write-Host "Replaced files and a copy of data\dbx.db kept at $backupDir" }
    else { Remove-Item -LiteralPath $backupDir -Recurse -Force }
}
Write-Host ''
Write-Host "DBX updated: $(if ($old) { $old } else { 'none' }) -> $installed (data\ kept)" -ForegroundColor Green
