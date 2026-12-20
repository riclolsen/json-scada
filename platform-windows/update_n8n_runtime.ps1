<#
.SYNOPSIS
  Installs or updates the optional n8n runtime (platform-windows\n8n-runtime) from the npm registry.

.DESCRIPTION
  * checks the system clock against the registry's HTTP Date header first: a clock that is behind or
    ahead makes every TLS request fail (npm: CERT_NOT_YET_VALID / CERT_HAS_EXPIRED), which is common in
    virtual machines restored from a snapshot or suspended for a while. -SyncClock resynchronizes it.
  * reads the installed version from n8n-runtime\node_modules\n8n\package.json
  * looks up the registry dist-tag (-Tag, default 'stable': the release n8n recommends for production;
    'latest' is the newest) and stays on the installed major version (default 2 for a new install)
    unless -Major or -Latest says otherwise
  * when it is newer (never downgrades unless -Force), builds a fresh copy in n8n-runtime.new with the
    bundled npm (nodejs-runtime\npm.cmd; npm checks every package's integrity hash), checks that
    "n8n --version" runs, and swaps it in place of the old folder (removed unless -KeepBackup).
    Extra packages listed in the old package.json (such as community nodes) are installed again.
    Native modules in -NativeOverrides are forced (npm overrides) to the newest release of their major
    version: the one n8n pins may lack a prebuilt binary for the bundled Node.js (for example
    @confluentinc/kafka-javascript 1.9.1 has none for Node.js 26), and compiling it needs Visual Studio.
  * prints the old and the new versions

  Workflows, credentials and settings live in the n8n user folder of the Windows account that runs it
  (%USERPROFILE%\.n8n), not in this folder, so they are not touched. Start n8n with start_n8n.bat.

.EXAMPLE
  .\update_n8n_runtime.ps1
  .\update_n8n_runtime.ps1 -WhatIf
  .\update_n8n_runtime.ps1 -Tag latest
  .\update_n8n_runtime.ps1 -SyncClock          # run elevated when the clock is wrong
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: n8n-runtime next to this script
    [string]$NodeDir = '',      # default: nodejs-runtime next to this script
    [ValidateSet('stable', 'latest')]
    [string]$Tag = 'stable',
    [int]$Major = 0,            # default: the installed major version (2 for a new install)
    [switch]$Latest,            # take the dist-tag version whatever its major version
    [string]$Registry = 'https://registry.npmjs.org',
    # native modules forced (npm overrides) to the newest release of the given major: the version n8n
    # pins may have no prebuilt binary for the bundled Node.js and would need Visual Studio to compile
    [string[]]$NativeOverrides = @('@confluentinc/kafka-javascript@1'),
    [int]$MaxClockSkewMinutes = 5,
    [switch]$SyncClock,         # run "w32tm /resync /force" when the clock is off (needs admin)
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
# load CimCmdlets now: auto-loading it under -WhatIf prints every alias it defines
$wi = $WhatIfPreference; $WhatIfPreference = $false; Import-Module CimCmdlets; $WhatIfPreference = $wi

function Get-N8nVersion([string]$root) {
    $pj = Join-Path $root 'node_modules\n8n\package.json'
    if (-not (Test-Path -LiteralPath $pj)) { return $null }
    $v = (Get-Content -LiteralPath $pj -Raw | ConvertFrom-Json).version
    if ($v -match '^\d+\.\d+\.\d+$') { [version]$v } else { $null }
}

function Format-V($v) { if ($v) { "$v" } else { 'none' } }

# Difference between the registry's clock and this machine's, from the Date header of a plain HTTP
# request (no TLS, so it works even when the certificates look invalid). $null when unreachable.
function Get-ClockSkew {
    $uri = ($Registry -replace '^https:', 'http:').TrimEnd('/') + '/-/ping'
    $req = [Net.HttpWebRequest]::Create($uri)
    $req.Method = 'HEAD'; $req.AllowAutoRedirect = $false; $req.Timeout = 15000
    $resp = $null
    try { $resp = $req.GetResponse() }
    catch [Net.WebException] { $resp = $_.Exception.Response }
    catch { return $null }
    if (-not $resp) { return $null }
    try {
        $date = $resp.Headers['Date']
        if (-not $date) { return $null }
        [DateTime]::Parse($date, [Globalization.CultureInfo]::InvariantCulture,
            [Globalization.DateTimeStyles]::AdjustToUniversal) - [DateTime]::UtcNow
    }
    finally { $resp.Close() }
}

function Assert-Clock {
    $skew = Get-ClockSkew
    if ($null -eq $skew) { Write-Warning 'Could not read the registry clock; skipping the clock check.'; return }
    if ([Math]::Abs($skew.TotalMinutes) -le $MaxClockSkewMinutes) { return }
    $msg = "This computer's clock is {0:N0} minutes {1} (local {2:u}, registry {3:u}). TLS certificates look " -f `
        [Math]::Abs($skew.TotalMinutes), $(if ($skew.TotalMinutes -gt 0) { 'behind' } else { 'ahead' }),
        [DateTime]::UtcNow, [DateTime]::UtcNow.Add($skew)
    $msg += 'invalid until it is fixed (npm: CERT_NOT_YET_VALID / CERT_HAS_EXPIRED).'
    if ($SyncClock) {
        Write-Warning $msg
        Write-Host 'Resynchronizing the clock (w32tm /resync /force) ...'
        $eap = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        try {
            if ((Get-Service w32time -ErrorAction SilentlyContinue).Status -ne 'Running') { & net.exe start w32time 2>&1 | Out-Null }
            & w32tm.exe /resync /force 2>&1 | ForEach-Object { Write-Host "  $_" }
        }
        finally { $ErrorActionPreference = $eap }
        $skew = Get-ClockSkew
        if ($null -ne $skew -and [Math]::Abs($skew.TotalMinutes) -le $MaxClockSkewMinutes) { Write-Host 'Clock synchronized.'; return }
        throw "The clock is still off after w32tm /resync. Run this script elevated, or set the date and time in Windows Settings (in a VMware VM, also turn on 'Synchronize guest time with host' in VMware Tools)."
    }
    throw "$msg`nFix the date and time (Windows Settings > Time & language > Sync now, or in a VMware VM turn on 'Synchronize guest time with host'), or run this script elevated with -SyncClock."
}

# --- paths and installed version ---------------------------------------------------------------
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $RuntimeDir) { $RuntimeDir = Join-Path $scriptDir 'n8n-runtime' }
if (-not $NodeDir) { $NodeDir = Join-Path $scriptDir 'nodejs-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$NodeDir = [IO.Path]::GetFullPath($NodeDir).TrimEnd('\')
$nodeExe = Join-Path $NodeDir 'node.exe'
$npmCmd = Join-Path $NodeDir 'npm.cmd'
if (-not (Test-Path -LiteralPath $nodeExe) -or -not (Test-Path -LiteralPath $npmCmd)) { throw "node.exe / npm.cmd not found in $NodeDir (the bundled Node.js runtime is required)" }

$oldVersion = Get-N8nVersion $RuntimeDir
$nodeVer = [version]((& $nodeExe -v).Trim().TrimStart('v'))
Write-Host "n8n runtime   : $RuntimeDir (Node.js $nodeVer)"
Write-Host "Installed n8n : $(Format-V $oldVersion)"

Assert-Clock

# --- version to install --------------------------------------------------------------------------
if (-not $Latest -and -not $Major) { $Major = if ($oldVersion) { $oldVersion.Major } else { 2 } }
$tags = Invoke-RestMethod -Uri "$Registry/-/package/n8n/dist-tags" -UseBasicParsing
$tagVersion = "$($tags.$Tag)"
if ($tagVersion -notmatch '^\d+\.\d+\.\d+$') { throw "The registry has no n8n '$Tag' release ('$tagVersion')" }
$newVersion = [version]$tagVersion
if (-not $Latest -and $newVersion.Major -ne $Major) {
    # the tag moved to another major: newest stable x.y.z release of the wanted major
    $doc = Invoke-RestMethod -Uri "$Registry/n8n" -UseBasicParsing -Headers @{ Accept = 'application/vnd.npm.install-v1+json' }
    $newVersion = $doc.versions.PSObject.Properties.Name | Where-Object { $_ -match '^\d+\.\d+\.\d+$' } |
        ForEach-Object { [version]$_ } | Where-Object { $_.Major -eq $Major } | Sort-Object -Descending | Select-Object -First 1
    if (-not $newVersion) { throw "No n8n $Major.x release in $Registry" }
    Write-Host "Latest n8n    : $newVersion (major $Major; '$Tag' is $tagVersion, use -Latest to take it)"
}
else { Write-Host "Latest n8n    : $newVersion ('$Tag')" }

if ($oldVersion -and -not $Force -and $newVersion -le $oldVersion) {
    Write-Host "n8n is up to date ($oldVersion). Nothing to do."
    exit 0
}
if ($oldVersion -and $newVersion -lt $oldVersion) { Write-Warning "n8n $newVersion is older than the installed $oldVersion (forced)." }
if ($oldVersion -and $newVersion.Major -ne $oldVersion.Major) {
    Write-Warning "n8n major version change $($oldVersion.Major) -> $($newVersion.Major): check n8n's breaking changes before starting it."
}

# n8n's own Node.js requirement (simple ">=x[.y]" check)
$engines = (Invoke-RestMethod -Uri "$Registry/n8n/$newVersion" -UseBasicParsing).engines.node
if ($engines -match '>=\s*(\d+(\.\d+){0,2})') {
    $min = $Matches[1]; if ($min -notmatch '\.') { $min += '.0' }
    if ($nodeVer -lt [version]$min) { throw "n8n $newVersion needs Node.js $engines; the bundled one is $nodeVer (run update_nodejs_runtime.ps1)." }
}

# --- n8n must not be running from this folder ----------------------------------------------------
$busy = Get-CimInstance Win32_Process -Filter "Name = 'node.exe'" -ErrorAction SilentlyContinue |
    Where-Object { $_.CommandLine -and $_.CommandLine.IndexOf("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) -ge 0 }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.ProcessId) $($_.CommandLine)" }
    throw "n8n is running from $RuntimeDir. Stop it first."
}

if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "$(if ($oldVersion) { 'Update' } else { 'Install' }) n8n $(Format-V $oldVersion) -> $newVersion")) { exit 0 }

# --- build a fresh copy in a staging folder next to the runtime (same volume for the swap) -------
# other dependencies of the old package.json (community nodes, helpers) are installed again
$deps = [ordered]@{ n8n = "$newVersion" }   # exact: a ^range would pull a newer, non-stable release
$pkgJson = Join-Path $RuntimeDir 'package.json'
if (Test-Path -LiteralPath $pkgJson) {
    $oldDeps = (Get-Content -LiteralPath $pkgJson -Raw | ConvertFrom-Json).dependencies
    if ($oldDeps) {
        foreach ($d in $oldDeps.PSObject.Properties) {
            if ($d.Name -eq 'n8n') { continue }
            if ("$($d.Value)" -match '^(file|link):') { Write-Warning "Skipping $($d.Name) ($($d.Value)): local packages are not carried over."; continue }
            $deps[$d.Name] = "$($d.Value)"
        }
    }
}

$overrides = [ordered]@{}
foreach ($spec in $NativeOverrides) {
    if ($spec -notmatch '^(@?[^@]+)@(\d+)$') { throw "Bad -NativeOverrides entry '$spec' (expected name@major)" }
    $name = $Matches[1]; $om = [int]$Matches[2]
    $doc = Invoke-RestMethod -Uri "$Registry/$($name -replace '/', '%2F')" -UseBasicParsing -Headers @{ Accept = 'application/vnd.npm.install-v1+json' }
    $best = $doc.versions.PSObject.Properties.Name | Where-Object { $_ -match '^\d+\.\d+\.\d+$' } |
        ForEach-Object { [version]$_ } | Where-Object { $_.Major -eq $om } | Sort-Object -Descending | Select-Object -First 1
    if ($best) { $overrides[$name] = "$best"; Write-Host "Override      : $name@$best" }
    else { Write-Warning "No $name $om.x release found; not overriding it." }
}

$stage = "$RuntimeDir.new"
if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
New-Item -ItemType Directory -Path $stage | Out-Null
try {
    $manifest = [ordered]@{ name = 'n8n-runtime'; private = $true; dependencies = $deps }
    if ($overrides.Count) { $manifest['overrides'] = $overrides }
    [IO.File]::WriteAllText((Join-Path $stage 'package.json'), ($manifest | ConvertTo-Json -Depth 5), (New-Object Text.UTF8Encoding($false)))

    Write-Host "Installing n8n@$newVersion$(if ($deps.Count -gt 1) { ' and ' + (@($deps.Keys | Where-Object { $_ -ne 'n8n' }) -join ', ') }) with $npmCmd (this takes several minutes) ..."
    $env:PATH = "$NodeDir;$env:PATH"   # install scripts that call "node" use the bundled runtime
    & $npmCmd install --prefix $stage --omit=dev --no-audit --no-fund --registry $Registry
    if ($LASTEXITCODE -ne 0) { throw "npm install failed (exit $LASTEXITCODE)" }

    # --- verify the staging copy -----------------------------------------------------------------
    $got = Get-N8nVersion $stage
    if ($got -ne $newVersion) { throw "Staging copy has n8n $(Format-V $got), expected $newVersion" }
    $cli = Join-Path $stage 'node_modules\n8n\bin\n8n'
    $eap = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = (& $nodeExe $cli --version 2>&1 | Out-String).Trim() } finally { $ErrorActionPreference = $eap }
    if ($LASTEXITCODE -ne 0 -or $out -notmatch [regex]::Escape("$newVersion")) { throw "The new n8n does not run:`n$out" }
    foreach ($name in $overrides.Keys) {   # the native binary must load in the bundled Node.js
        $eap = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
        try { $out = (& $nodeExe -e "require(require('path').join(process.argv[1], 'node_modules', process.argv[2])); console.log('ok')" $stage $name 2>&1 | Out-String).Trim() }
        finally { $ErrorActionPreference = $eap }
        if ($LASTEXITCODE -ne 0 -or $out -notmatch 'ok$') { throw "$name does not load in Node.js ${nodeVer}:`n$out" }
    }

    # --- swap the folders ------------------------------------------------------------------------
    $backupDir = "$RuntimeDir.bak-$(Format-V $oldVersion)"
    if (Test-Path -LiteralPath $backupDir) { Remove-Item -LiteralPath $backupDir -Recurse -Force }
    if (Test-Path -LiteralPath $RuntimeDir) { Rename-Item -LiteralPath $RuntimeDir -NewName (Split-Path $backupDir -Leaf) }   # fails if a file is locked
    try { Rename-Item -LiteralPath $stage -NewName (Split-Path $RuntimeDir -Leaf) }
    catch {
        Write-Warning "Could not move the new runtime in place, restoring the old one: $_"
        if (Test-Path -LiteralPath $backupDir) { Rename-Item -LiteralPath $backupDir -NewName (Split-Path $RuntimeDir -Leaf) }
        throw
    }
    if (Test-Path -LiteralPath $backupDir) {
        if ($KeepBackup) { Write-Host "Old runtime kept at $backupDir" }
        else { Remove-Item -LiteralPath $backupDir -Recurse -Force }
    }

    Write-Host ''
    Write-Host "n8n $(if ($oldVersion) { 'updated' } else { 'installed' }): $(Format-V $oldVersion) -> $(Get-N8nVersion $RuntimeDir)" -ForegroundColor Green
    Write-Host "Start it with $(Join-Path $scriptDir 'start_n8n.bat') under the Windows account that owns the workflows."
}
finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue }
}
