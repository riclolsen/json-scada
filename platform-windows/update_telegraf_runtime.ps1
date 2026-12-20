<#
.SYNOPSIS
  Updates Telegraf (platform-windows\telegraf-runtime) to the latest Windows x64 release, keeping the conf files.

.DESCRIPTION
  * reads the installed version from telegraf.exe version
  * reads the latest release from https://github.com/influxdata/telegraf/releases (-Version picks one,
    e.g. -Version 1.40.2); the zip comes from https://dl.influxdata.com/telegraf/releases/ and its SHA-256
    is taken from the checksum table in the GitHub release notes
  * before anything is replaced, the NEW telegraf.exe runs "config check" on the configurations in use
    (conf\telegraf.conf of the JSON-SCADA root, which the JSON_SCADA_telegraf_runtime service loads, and
    the runtime's telegraf.conf); if the installed telegraf accepts a file that the new one rejects, the
    update stops (-SkipConfigCheck skips this; -ConfigFiles names other files)
  * replaces telegraf.exe only; the configuration files (telegraf.conf, telegraf-dist.conf) are kept as
    they are. The old exe goes to <RuntimeDir>.bak-<version> and is restored if anything fails.
    A fresh sample config can be printed with: telegraf.exe config create
  * prints the old and the new version

  Set $env:GITHUB_TOKEN to avoid the GitHub API limit for anonymous calls (60 per hour).

.EXAMPLE
  .\update_telegraf_runtime.ps1
  .\update_telegraf_runtime.ps1 -WhatIf
  .\update_telegraf_runtime.ps1 -Version 1.40.2 -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',     # default: telegraf-runtime next to this script
    [string]$Version = '',        # default: latest release
    [string[]]$ConfigFiles = @(), # default: <root>\conf\telegraf.conf and <RuntimeDir>\telegraf.conf (those that exist)
    [switch]$SkipConfigCheck,
    [string]$Repo = 'influxdata/telegraf',
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$ghHeaders = @{ 'User-Agent' = 'json-scada-updater'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $ghHeaders['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

# Runs telegraf.exe; stderr (Telegraf logs there) is captured, not treated as an error.
function Invoke-Telegraf([string]$exe, [string[]]$tArgs) {
    $eap = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = (& $exe @tArgs 2>&1 | ForEach-Object { "$_" }) -join "`n"; $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $eap }
    @{ code = $code; out = $out }
}

function Get-TelegrafVersion([string]$exe) {
    if (-not (Test-Path -LiteralPath $exe)) { return $null }
    $r = Invoke-Telegraf $exe @('version')
    if ($r.out -match 'Telegraf\s+v?(\d+\.\d+\.\d+)') { [version]$Matches[1] } else { throw "Cannot read the version of $exe ('$($r.out)')" }
}

# --- installed version -------------------------------------------------------------------------
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $RuntimeDir) { $RuntimeDir = Join-Path $scriptDir 'telegraf-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$exe = Join-Path $RuntimeDir 'telegraf.exe'
$old = Get-TelegrafVersion $exe
Write-Host "Installed Telegraf : $(if ($old) { $old } else { 'none' }) ($RuntimeDir)"

# --- release (version + checksum from the release notes) ---------------------------------------
$relUrl = if ($Version) { "https://api.github.com/repos/$Repo/releases/tags/v$($Version.TrimStart('v'))" } else { "https://api.github.com/repos/$Repo/releases/latest" }
$rel = Invoke-RestMethod -Uri $relUrl -Headers $ghHeaders -UseBasicParsing
if ($rel.tag_name -notmatch '^v?(\d+\.\d+\.\d+)$') { throw "Unexpected Telegraf release tag '$($rel.tag_name)'" }
$new = [version]$Matches[1]
$zipName = "telegraf-$($new)_windows_amd64.zip"
$url = "https://dl.influxdata.com/telegraf/releases/$zipName"
$shaLine = ($rel.body -split "`n") | Where-Object { $_ -match [regex]::Escape($zipName) -and $_ -match '\b([0-9a-f]{64})\b' } | Select-Object -First 1
if (-not $shaLine -or $shaLine -notmatch '\b([0-9a-f]{64})\b') { throw "No SHA-256 for $zipName in the release notes of $($rel.tag_name)" }
$sha = $Matches[1]
Write-Host "$(if ($Version) { 'Requested' } else { 'Latest   ' }) Telegraf : $new"

if ($old -and $new -le $old -and -not $Force) {
    Write-Host "Telegraf is up to date ($old). Nothing to do."
    exit 0
}

# --- Telegraf must not be running from this folder ---------------------------------------------
$busy = Get-Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "Telegraf is running from $RuntimeDir. Stop the JSON_SCADA_telegraf_runtime service first."
}

if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Replace telegraf.exe $(if ($old) { $old } else { 'none' }) with $new (configuration files kept)")) { exit 0 }

$work = Join-Path ([IO.Path]::GetTempPath()) ("telegraf-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
$backupDir = "$RuntimeDir.bak-$(if ($old) { $old } else { 'none' })"
$moved = [Collections.Generic.List[object]]::new()
$added = [Collections.Generic.List[string]]::new()
try {
    # --- download and verify ---------------------------------------------------------------------
    $zip = Join-Path $work $zipName
    Write-Host "Downloading $url ..."
    Invoke-WebRequest -Uri $url -OutFile $zip -UseBasicParsing
    $actual = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLower()
    if ($actual -ne $sha) { throw "SHA-256 mismatch for $zipName (expected $sha, got $actual)" }
    Write-Host 'SHA-256 verified.'
    $x = Join-Path $work 'extract'
    Expand-Archive -LiteralPath $zip -DestinationPath $x
    $newExe = (Get-ChildItem -LiteralPath $x -Recurse -Filter 'telegraf.exe' | Select-Object -First 1).FullName
    if (-not $newExe) { throw "telegraf.exe missing from $zipName" }
    if ((Get-TelegrafVersion $newExe) -ne $new) { throw "telegraf.exe in $zipName does not report $new" }

    # --- check the configurations in use with the new binary -------------------------------------
    if (-not $SkipConfigCheck) {
        if (-not $ConfigFiles) {
            $ConfigFiles = @(
                (Join-Path (Split-Path $scriptDir -Parent) 'conf\telegraf.conf'),
                (Join-Path $RuntimeDir 'telegraf.conf')
            ) | Where-Object { Test-Path -LiteralPath $_ }
        }
        foreach ($c in $ConfigFiles) {
            $n = Invoke-Telegraf $newExe @('config', 'check', '--config', $c)
            if ($n.code -eq 0) { Write-Host "Telegraf $new accepts $c"; continue }
            $o = if ($old) { Invoke-Telegraf $exe @('config', 'check', '--config', $c) } else { @{ code = 1 } }
            if ($o.code -eq 0) { throw "Telegraf $new rejects $c (the installed $old accepts it); run 'telegraf config migrate' or fix it first:`n$($n.out)" }
            Write-Warning "$c fails 'config check' with the installed Telegraf too; not blocking the update.`n$($n.out)"
        }
    }

    # --- replace telegraf.exe only; every *.conf in the folder is kept as it is ---------------------
    $files = @(@{ rel = 'telegraf.exe'; src = $newExe })
    foreach ($f in $files) {
        $dest = Join-Path $RuntimeDir $f.rel
        if (Test-Path -LiteralPath $dest) {
            $bak = Join-Path $backupDir $f.rel
            New-Item -ItemType Directory -Path $backupDir -Force | Out-Null
            Move-Item -LiteralPath $dest -Destination $bak   # fails if the file is locked
            $moved.Add(@{ dest = $dest; backup = $bak })
        }
        else { $added.Add($dest) }
        Copy-Item -LiteralPath $f.src -Destination $dest
    }
    $installed = Get-TelegrafVersion $exe
    if ($installed -ne $new) { throw "telegraf.exe reports $installed after the update, expected $new" }
}
catch {
    if ($moved.Count -or $added.Count) {
        Write-Warning "Update failed, restoring the previous files: $_"
        foreach ($a in $added) { Remove-Item -LiteralPath $a -Force -ErrorAction SilentlyContinue }
        foreach ($m in $moved) { Remove-Item -LiteralPath $m.dest -Force -ErrorAction SilentlyContinue; Move-Item -LiteralPath $m.backup -Destination $m.dest -Force }
        Remove-Item -LiteralPath $backupDir -Recurse -Force -ErrorAction SilentlyContinue
    }
    throw
}
finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}

if (Test-Path -LiteralPath $backupDir) {
    if ($KeepBackup) { Write-Host "Old telegraf.exe kept at $backupDir" }
    else { Remove-Item -LiteralPath $backupDir -Recurse -Force }
}
Write-Host ''
Write-Host "Telegraf updated: $(if ($old) { $old } else { 'none' }) -> $installed (configuration files kept)" -ForegroundColor Green
