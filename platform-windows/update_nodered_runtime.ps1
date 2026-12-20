<#
.SYNOPSIS
  Updates the bundled Node-RED (platform-windows\nodered-runtime) and the node-red-contrib-jsonscada
  palette from the npm registry.

.DESCRIPTION
  * reads the installed versions from node_modules\node-red\package.json and
    node_modules\node-red-contrib-jsonscada\package.json
  * looks up the registry (https://registry.npmjs.org): the latest stable node-red of the installed
    major version (-Major picks another, -Latest takes the newest), and the latest node-red-contrib-jsonscada
  * when something is newer, builds a fresh copy in a staging folder with the bundled npm
    (nodejs-runtime\npm.cmd; npm checks every package's integrity hash), verifies it, and swaps it in
    place of the old folder (the old one is removed unless -KeepBackup)
  * prints the old and the new versions

  node-red-contrib-jsonscada is always installed from the registry: a package.json that still points it
  at file:../../src/node-red-contrib-jsonscada (a folder that is not in the repository) is rewritten.
  Flows, credentials and nodes installed from the palette live in the Node-RED userDir
  (conf\node-red, see conf\node-red-settings.js), not in this folder, so they are not touched.

.EXAMPLE
  .\update_nodered_runtime.ps1
  .\update_nodered_runtime.ps1 -WhatIf
  .\update_nodered_runtime.ps1 -Latest -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: nodered-runtime next to this script
    [string]$NodeDir = '',      # default: nodejs-runtime next to this script
    [int]$Major = 0,            # default: the installed node-red major version
    [switch]$Latest,            # take the newest node-red, whatever its major version
    [string]$Registry = 'https://registry.npmjs.org',
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$packages = @('node-red', 'node-red-contrib-jsonscada')

function Get-PkgVersion([string]$root, [string]$name) {
    $pj = Join-Path $root "node_modules\$name\package.json"
    if (-not (Test-Path -LiteralPath $pj)) { return $null }
    $v = (Get-Content -LiteralPath $pj -Raw | ConvertFrom-Json).version
    if ($v -match '^\d+\.\d+\.\d+$') { [version]$v } else { $null }
}

# Latest stable (x.y.z, no pre-release) version of a registry package, optionally limited to one major.
function Get-RegistryLatest([string]$name, [int]$major) {
    $doc = Invoke-RestMethod -Uri "$Registry/$name" -UseBasicParsing -Headers @{ Accept = 'application/vnd.npm.install-v1+json' }
    $vers = $doc.versions.PSObject.Properties.Name | Where-Object { $_ -match '^\d+\.\d+\.\d+$' } | ForEach-Object { [version]$_ }
    if ($major) { $vers = $vers | Where-Object { $_.Major -eq $major } }
    $best = $vers | Sort-Object -Descending | Select-Object -First 1
    if (-not $best) { throw "No stable $name release$(if ($major) { " for major $major" }) in $Registry" }
    $best
}

function Format-V($v) { if ($v) { "$v" } else { 'none' } }

# --- paths and installed versions --------------------------------------------------------------
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $RuntimeDir) { $RuntimeDir = Join-Path $scriptDir 'nodered-runtime' }
if (-not $NodeDir) { $NodeDir = Join-Path $scriptDir 'nodejs-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$NodeDir = [IO.Path]::GetFullPath($NodeDir).TrimEnd('\')
$nodeExe = Join-Path $NodeDir 'node.exe'
$npmCmd = Join-Path $NodeDir 'npm.cmd'
if (-not (Test-Path -LiteralPath $nodeExe) -or -not (Test-Path -LiteralPath $npmCmd)) { throw "node.exe / npm.cmd not found in $NodeDir" }

$old = @{}
foreach ($p in $packages) { $old[$p] = Get-PkgVersion $RuntimeDir $p }
Write-Host "Node-RED runtime: $RuntimeDir (Node.js $((& $nodeExe -v).Trim()))"
Write-Host "Installed node-red                   : $(Format-V $old['node-red'])"
Write-Host "Installed node-red-contrib-jsonscada : $(Format-V $old['node-red-contrib-jsonscada'])"

# a package.json that still links the palette to a source folder needs a rebuild
$linked = $false
$pkgJson = Join-Path $RuntimeDir 'package.json'
if (Test-Path -LiteralPath $pkgJson) {
    $deps = (Get-Content -LiteralPath $pkgJson -Raw | ConvertFrom-Json).dependencies
    if ($deps -and "$($deps.'node-red-contrib-jsonscada')" -match '^(file|link):') {
        $linked = $true
        Write-Host "package.json links node-red-contrib-jsonscada to '$($deps.'node-red-contrib-jsonscada')'; it will be installed from the registry."
    }
}

# --- latest versions ---------------------------------------------------------------------------
if (-not $Latest -and -not $Major -and $old['node-red']) { $Major = $old['node-red'].Major }
$new = @{
    'node-red'                   = Get-RegistryLatest 'node-red' $(if ($Latest) { 0 } else { $Major })
    'node-red-contrib-jsonscada' = Get-RegistryLatest 'node-red-contrib-jsonscada' 0
}
Write-Host "Latest    node-red                   : $($new['node-red'])$(if (-not $Latest -and $Major) { " (major $Major)" })"
Write-Host "Latest    node-red-contrib-jsonscada : $($new['node-red-contrib-jsonscada'])"

$changes = @($packages | Where-Object { -not $old[$_] -or $new[$_] -gt $old[$_] })
if (-not $changes -and -not $linked -and -not $Force) {
    Write-Host 'Node-RED runtime is up to date. Nothing to do.'
    exit 0
}
foreach ($p in $packages) {
    if ($old[$p] -and $new[$p] -lt $old[$p]) { Write-Warning "$p $($new[$p]) is older than the installed $($old[$p]) (forced rebuild)." }
}
if ($old['node-red'] -and $new['node-red'].Major -ne $old['node-red'].Major) {
    Write-Warning "node-red major version change $($old['node-red'].Major) -> $($new['node-red'].Major): check the release notes and your flows."
}

# node-red's own Node.js requirement (simple ">=x[.y]" check)
$engines = (Invoke-RestMethod -Uri "$Registry/node-red/$($new['node-red'])" -UseBasicParsing).engines.node
$nodeVer = [version]((& $nodeExe -v).Trim().TrimStart('v'))
if ($engines -match '>=\s*(\d+(\.\d+){0,2})') {
    $min = $Matches[1]; if ($min -notmatch '\.') { $min += '.0' }
    if ($nodeVer -lt [version]$min) { throw "node-red $($new['node-red']) needs Node.js $engines; the bundled one is $nodeVer (run update_nodejs_runtime.ps1)." }
}

# --- Node-RED must not be running from this folder ---------------------------------------------
$busy = Get-CimInstance Win32_Process -Filter "Name = 'node.exe'" -ErrorAction SilentlyContinue |
    Where-Object { $_.CommandLine -and $_.CommandLine.IndexOf("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) -ge 0 }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.ProcessId) $($_.CommandLine)" }
    throw "Node-RED is running from $RuntimeDir. Stop the JSON_SCADA_nodered_runtime service first."
}

$desc = ($packages | ForEach-Object { "$_ $(Format-V $old[$_]) -> $($new[$_])" }) -join '; '
if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Rebuild Node-RED runtime: $desc")) { exit 0 }

# --- build a fresh copy in a staging folder next to the runtime (same volume for the swap) -----
$stage = "$RuntimeDir.new"
if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
New-Item -ItemType Directory -Path $stage | Out-Null
try {
    $manifest = [ordered]@{
        private      = $true
        dependencies = [ordered]@{
            'node-red'                   = "^$($new['node-red'])"
            'node-red-contrib-jsonscada' = "^$($new['node-red-contrib-jsonscada'])"
        }
    }
    [IO.File]::WriteAllText((Join-Path $stage 'package.json'), ($manifest | ConvertTo-Json -Depth 5), (New-Object Text.UTF8Encoding($false)))

    Write-Host "Installing node-red@$($new['node-red']) node-red-contrib-jsonscada@$($new['node-red-contrib-jsonscada']) with $npmCmd ..."
    $env:PATH = "$NodeDir;$env:PATH"   # install scripts that call "node" use the bundled runtime
    & $npmCmd install --prefix $stage --omit=dev --no-audit --no-fund --registry $Registry `
        "node-red@$($new['node-red'])" "node-red-contrib-jsonscada@$($new['node-red-contrib-jsonscada'])"
    if ($LASTEXITCODE -ne 0) { throw "npm install failed (exit $LASTEXITCODE)" }

    # --- verify the staging copy ---------------------------------------------------------------
    foreach ($p in $packages) {
        $got = Get-PkgVersion $stage $p
        if ($got -ne $new[$p]) { throw "Staging copy has $p $(Format-V $got), expected $($new[$p])" }
    }
    $redJs = Join-Path $stage 'node_modules\node-red\red.js'
    if (-not (Test-Path -LiteralPath $redJs)) { throw 'node_modules\node-red\red.js missing in the staging copy' }
    # load the Node-RED runtime and the palette module without starting a server
    $check = "require(process.argv[1] + '/node_modules/node-red'); require(process.argv[1] + '/node_modules/node-red-contrib-jsonscada/package.json'); console.log('ok')"
    $out = & $nodeExe -e $check $stage 2>&1
    if ($LASTEXITCODE -ne 0 -or "$out" -notmatch 'ok') { throw "The new Node-RED does not load:`n$out" }

    # --- swap the folders ----------------------------------------------------------------------
    $backupDir = "$RuntimeDir.bak-$(Format-V $old['node-red'])"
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
    foreach ($p in $packages) {
        $now = Get-PkgVersion $RuntimeDir $p
        $verb = if ($old[$p] -eq $now) { 'unchanged' } else { 'updated  ' }
        Write-Host ("{0,-26} {1}: {2} -> {3}" -f $p, $verb, (Format-V $old[$p]), $now) -ForegroundColor Green
    }
}
finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue }
}
