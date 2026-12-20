<#
.SYNOPSIS
  Updates nginx in platform-windows\nginx_php-runtime to a newer Windows release, keeping conf\nginx.conf.

.DESCRIPTION
  * reads the installed version from nginx.exe -v
  * looks up the releases at https://github.com/nginx/nginx/releases (nginx-<ver>.zip, the same
    Windows build nginx.org publishes; GitHub gives its SHA-256)
  * -Branch selects which releases count as "newer":
      Auto (default)  the branch of the installed version: odd minor = mainline, even minor = stable
      Mainline        latest mainline release (1.odd.x)
      Stable          latest stable release (1.even.x)
  * downloads and verifies the zip, then runs "nginx -t" with the NEW binary against the existing
    conf\nginx.conf before anything is replaced
  * replaces only the files that come from the nginx zip (nginx.exe, conf\*, contrib\, docs\, html\),
    one by one: each old file is moved to <RuntimeDir>.bak-<version> first and moved back if anything
    fails. conf\nginx.conf is never replaced; php\, logs\, temp\ and other files are not touched.
  * runs "nginx -t" again in place and rolls back if it fails
  * prints the old and the new version

.EXAMPLE
  .\update_nginx_runtime.ps1
  .\update_nginx_runtime.ps1 -WhatIf
  .\update_nginx_runtime.ps1 -Branch Stable -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: nginx_php-runtime next to this script
    [ValidateSet('Auto', 'Mainline', 'Stable')]
    [string]$Branch = 'Auto',
    [string[]]$KeepFiles = @('conf\nginx.conf'),   # paths (relative to RuntimeDir) that are never replaced
    [string]$Repo = 'nginx/nginx',
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$ghHeaders = @{ 'User-Agent' = 'json-scada-updater'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $ghHeaders['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

function Get-NginxVersion([string]$exe) {
    $out = (& cmd /c "`"$exe`" -v 2>&1") -join ' '
    if ($out -match 'nginx/(\d+\.\d+\.\d+)') { [version]$Matches[1] } else { throw "Cannot read the nginx version from $exe ('$out')" }
}

# nginx -t with the given binary, prefix and config; returns @{ ok; output }
function Test-NginxConfig([string]$exe, [string]$prefix) {
    $out = (& cmd /c "`"$exe`" -t -p `"$prefix/`" -c conf/nginx.conf 2>&1") -join "`n"
    @{ ok = ($LASTEXITCODE -eq 0); output = $out }
}

# --- installed version -------------------------------------------------------------------------
if (-not $RuntimeDir) { $RuntimeDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'nginx_php-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$nginxExe = Join-Path $RuntimeDir 'nginx.exe'
if (-not (Test-Path -LiteralPath $nginxExe)) { throw "nginx.exe not found in $RuntimeDir" }
$old = Get-NginxVersion $nginxExe
if ($Branch -eq 'Auto') { $Branch = if ($old.Minor % 2) { 'Mainline' } else { 'Stable' } }
Write-Host "Installed nginx : $old ($(if ($old.Minor % 2) { 'mainline' } else { 'stable' }), $RuntimeDir)"

# --- latest release of the branch --------------------------------------------------------------
$releases = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases?per_page=40" -Headers $ghHeaders -UseBasicParsing
$pick = $null
foreach ($rel in $releases) {
    if ($rel.prerelease -or $rel.draft -or $rel.tag_name -notmatch '^release-(\d+\.\d+\.\d+)$') { continue }
    $v = [version]$Matches[1]
    if (($Branch -eq 'Mainline') -ne [bool]($v.Minor % 2)) { continue }
    $asset = $rel.assets | Where-Object { $_.name -eq "nginx-$v.zip" } | Select-Object -First 1
    if (-not $asset) { continue }
    if (-not $pick -or $v -gt $pick.version) { $pick = @{ version = $v; asset = $asset } }
}
if (-not $pick) { throw "No $Branch nginx release with a Windows zip found in $Repo." }
$new = $pick.version
Write-Host "Latest nginx    : $new ($($Branch.ToLower()))"

if ($new -le $old -and -not $Force) {
    Write-Host "nginx is up to date ($old). Nothing to do."
    exit 0
}

# --- nginx must not be running from this folder (a running exe can still be renamed) -----------
$busy = Get-Process -Name nginx -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "nginx is running from $RuntimeDir. Stop the JSON_SCADA_nginx service first."
}

if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Replace nginx $old with $new (keeping $($KeepFiles -join ', '))")) { exit 0 }

$work = Join-Path ([IO.Path]::GetTempPath()) ("nginx-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
$backupDir = "$RuntimeDir.bak-$old"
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
    $newExe = Join-Path $root 'nginx.exe'
    if (-not (Test-Path -LiteralPath $newExe)) { throw "nginx.exe missing from $($asset.name)" }
    if ((Get-NginxVersion $newExe) -ne $new) { throw "nginx.exe in $($asset.name) does not report $new" }

    # --- test the existing configuration with the new binary before touching anything ----------
    # (the new binary runs from the staging folder with the runtime folder as prefix; -t only reads)
    $oldTest = Test-NginxConfig $nginxExe $RuntimeDir
    $newTest = Test-NginxConfig $newExe $RuntimeDir
    if ($oldTest.ok -and -not $newTest.ok) { throw "nginx $new rejects the current conf\nginx.conf:`n$($newTest.output)" }
    if (-not $oldTest.ok) { Write-Warning "The current nginx.conf does not pass 'nginx -t' with the installed nginx either; skipping the config check.`n$($oldTest.output)" }
    else { Write-Host "nginx $new accepts conf\nginx.conf." }

    # --- replace the files (old ones go to the backup folder) -----------------------------------
    $keep = $KeepFiles | ForEach-Object { $_.Trim('\').ToLower() }
    $files = Get-ChildItem -LiteralPath $root -Recurse -File -Force | ForEach-Object {
        @{ rel = $_.FullName.Substring($root.Length + 1); src = $_.FullName }
    } | Where-Object { $keep -notcontains $_.rel.ToLower() }
    Write-Host "Installing $(@($files).Count) files (keeping $($KeepFiles -join ', ')) ..."
    foreach ($f in $files) {
        $dest = Join-Path $RuntimeDir $f.rel
        New-Item -ItemType Directory -Path (Split-Path $dest -Parent) -Force | Out-Null
        if (Test-Path -LiteralPath $dest) {
            $bak = Join-Path $backupDir $f.rel
            New-Item -ItemType Directory -Path (Split-Path $bak -Parent) -Force | Out-Null
            Move-Item -LiteralPath $dest -Destination $bak
            $moved.Add(@{ dest = $dest; backup = $bak })
        }
        else { $added.Add($dest) }
        Copy-Item -LiteralPath $f.src -Destination $dest
    }
    foreach ($d in 'logs', 'temp') { New-Item -ItemType Directory -Path (Join-Path $RuntimeDir $d) -Force | Out-Null }

    # --- verify in place -------------------------------------------------------------------------
    $installed = Get-NginxVersion $nginxExe
    if ($installed -ne $new) { throw "nginx.exe reports $installed after the update, expected $new" }
    if ($oldTest.ok) {
        $t = Test-NginxConfig $nginxExe $RuntimeDir
        if (-not $t.ok) { throw "nginx -t fails after the update:`n$($t.output)" }
    }
}
catch {
    if ($moved.Count -or $added.Count) {
        Write-Warning "Update failed, restoring the previous files: $_"
        foreach ($a in $added) { Remove-Item -LiteralPath $a -Force -ErrorAction SilentlyContinue }
        foreach ($m in $moved) {
            Remove-Item -LiteralPath $m.dest -Force -ErrorAction SilentlyContinue
            Move-Item -LiteralPath $m.backup -Destination $m.dest -Force
        }
        Remove-Item -LiteralPath $backupDir -Recurse -Force -ErrorAction SilentlyContinue
    }
    throw
}
finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}

if (Test-Path -LiteralPath $backupDir) {
    if ($KeepBackup) { Write-Host "Replaced files kept at $backupDir" }
    else { Remove-Item -LiteralPath $backupDir -Recurse -Force }
}
Write-Host ''
Write-Host "nginx updated: $old -> $installed (conf\nginx.conf kept)" -ForegroundColor Green
