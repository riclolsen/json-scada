<#
.SYNOPSIS
  Updates the bundled Grafana OSS (platform-windows\grafana-runtime) to a newer windows-amd64 release,
  keeps only the PostgreSQL bundled data source and installs a free MongoDB data source plugin.

.DESCRIPTION
  * reads the installed version from grafana-runtime\VERSION (or bin\grafana.exe -v)
  * looks up the latest stable release at https://grafana.com/api/grafana/versions
  * when a newer version exists, downloads grafana_<ver>_<build>_windows_amd64.tar.gz, verifies its
    SHA-256 (published by grafana.com), extracts it and swaps it in place of the old folder.
    Files of conf\ and data\ that the new distribution does not have (custom.ini, provisioning files,
    grafana.db, plugins installed by the user, ...) are carried over.
  * removes every bundled plugin from data\plugins-bundled except grafana-postgresql-datasource
    (the same pruning the Linux Docker images do)
  * installs or updates the MongoDB data source plugin haohanyang-mongodb-datasource
    (Apache-2.0, https://github.com/haohanyang/mongodb-datasource) into data\plugins, verified with the
    SHA-256 GitHub publishes for the release asset. Grafana Labs' own MongoDB plugin needs an Enterprise
    license, so it is not used. The plugin is not signed, so conf\custom.ini gets
    [plugins] allow_loading_unsigned_plugins = haohanyang-mongodb-datasource
  * installs or updates Grafana's MCP server (mcp-grafana, Apache-2.0, https://github.com/grafana/mcp-grafana)
    as bin\mcp-grafana.exe (+ bin\mcp-grafana.LICENSE) from the Windows x86_64 release zip, verified with
    the SHA-256 GitHub publishes for the asset (or the release checksums file)
  * prints the old and the new versions

  Pruning, plugin and mcp-grafana installs and custom.ini are applied even when Grafana itself is already
  up to date. A Grafana swap carries the installed mcp-grafana over to the new folder.
  Set $env:GITHUB_TOKEN to avoid the GitHub API limit for anonymous calls (60 per hour).

.EXAMPLE
  .\update_grafana_runtime.ps1
  .\update_grafana_runtime.ps1 -WhatIf
  .\update_grafana_runtime.ps1 -KeepBackup
  .\update_grafana_runtime.ps1 -SkipMongoPlugin
  .\update_grafana_runtime.ps1 -SkipMcpGrafana
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: grafana-runtime next to this script
    [string[]]$KeepBundledPlugins = @('grafana-postgresql-datasource'),
    [string]$MongoPluginRepo = 'haohanyang/mongodb-datasource',
    [string]$MongoPluginId = 'haohanyang-mongodb-datasource',
    [switch]$SkipMongoPlugin,
    [string]$McpGrafanaRepo = 'grafana/mcp-grafana',
    [switch]$SkipMcpGrafana,
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is very slow with the progress bar
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$tarExe = Join-Path $env:SystemRoot 'System32\tar.exe'   # bsdtar; Git's tar mangles C:\ paths
$ghHeaders = @{ 'User-Agent' = 'json-scada-updater'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $ghHeaders['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

function Get-GrafanaVersion([string]$dir) {
    $vf = Join-Path $dir 'VERSION'
    if (Test-Path -LiteralPath $vf) { $v = (Get-Content -LiteralPath $vf -Raw).Trim() }
    else { $v = ((& (Join-Path $dir 'bin\grafana.exe') -v) -replace '^.*version\s+', '').Trim() }
    if ($v -notmatch '^\d+\.\d+\.\d+') { throw "Cannot read the Grafana version in $dir ('$v')" }
    [version]$Matches[0]
}

function Get-PluginVersion([string]$pluginDir) {
    $pj = Join-Path $pluginDir 'plugin.json'
    if (-not (Test-Path -LiteralPath $pj)) { return $null }
    $v = (Get-Content -LiteralPath $pj -Raw | ConvertFrom-Json).info.version
    if ($v -match '^\d+\.\d+\.\d+') { [version]$Matches[0] } else { $null }
}

function Test-Sha256([string]$file, [string]$expected) {
    $actual = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLower()
    if ($actual -ne $expected.ToLower()) { throw "SHA-256 mismatch for $(Split-Path $file -Leaf) (expected $expected, got $actual)" }
}

# Removes data\plugins-bundled\* except the plugins to keep; returns the names removed.
function Remove-BundledPlugins([string]$grafanaDir) {
    $bundled = Join-Path $grafanaDir 'data\plugins-bundled'
    if (-not (Test-Path -LiteralPath $bundled)) { return @() }
    foreach ($k in $KeepBundledPlugins) {
        if (-not (Test-Path -LiteralPath (Join-Path $bundled "$k\plugin.json"))) { throw "Bundled plugin $k not found in $bundled" }
    }
    $removed = @()
    foreach ($p in Get-ChildItem -LiteralPath $bundled -Force) {
        if ($KeepBundledPlugins -notcontains $p.Name) {
            Remove-Item -LiteralPath $p.FullName -Recurse -Force
            $removed += $p.Name
        }
    }
    , $removed
}

# Downloads the MongoDB plugin release asset, verifies it and installs it into <grafanaDir>\data\plugins.
function Install-MongoPlugin([string]$grafanaDir, $asset, [string]$work) {
    $zip = Join-Path $work $asset.name
    Write-Host "Downloading $($asset.browser_download_url) ..."
    Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $zip -UseBasicParsing -Headers @{ 'User-Agent' = 'json-scada-updater' }
    if ((Get-Item -LiteralPath $zip).Length -ne $asset.size) { throw "Size mismatch for $($asset.name)" }
    if ($asset.digest -match '^sha256:([0-9a-fA-F]{64})$') { Test-Sha256 $zip $Matches[1]; Write-Host "SHA-256 verified." }
    else { Write-Warning "GitHub published no SHA-256 digest for $($asset.name); only the size was checked." }

    $x = Join-Path $work 'mongo-plugin'
    if (Test-Path -LiteralPath $x) { Remove-Item -LiteralPath $x -Recurse -Force }
    Expand-Archive -LiteralPath $zip -DestinationPath $x
    $src = Join-Path $x $MongoPluginId
    if (-not (Test-Path -LiteralPath (Join-Path $src 'plugin.json'))) { throw "$($asset.name) does not contain $MongoPluginId\plugin.json" }
    if (-not (Get-ChildItem -LiteralPath $src -Filter '*_windows_amd64.exe')) { throw "$($asset.name) has no windows_amd64 backend binary" }

    $plugins = Join-Path $grafanaDir 'data\plugins'
    New-Item -ItemType Directory -Path $plugins -Force | Out-Null
    $dest = Join-Path $plugins $MongoPluginId
    if (Test-Path -LiteralPath $dest) { Remove-Item -LiteralPath $dest -Recurse -Force }
    Move-Item -LiteralPath $src -Destination $dest
}

function Get-McpGrafanaVersion([string]$grafanaDir) {
    $exe = Join-Path $grafanaDir 'bin\mcp-grafana.exe'
    if (-not (Test-Path -LiteralPath $exe)) { return $null }
    $eap = $ErrorActionPreference; $ErrorActionPreference = 'Continue'
    try { $out = (& $exe --version 2>&1 | Out-String).Trim() } finally { $ErrorActionPreference = $eap }
    if ($out -match '(\d+\.\d+\.\d+)') { [version]$Matches[1] } else { throw "Cannot read the mcp-grafana version of $exe ('$out')" }
}

# Downloads the mcp-grafana Windows x86_64 zip, verifies it and installs bin\mcp-grafana.exe into <grafanaDir>.
function Install-McpGrafana([string]$grafanaDir, $asset, [string]$expectedSha, [string]$work) {
    $zip = Join-Path $work $asset.name
    Write-Host "Downloading $($asset.browser_download_url) ..."
    Invoke-WebRequest -Uri $asset.browser_download_url -OutFile $zip -UseBasicParsing -Headers @{ 'User-Agent' = 'json-scada-updater' }
    if ((Get-Item -LiteralPath $zip).Length -ne $asset.size) { throw "Size mismatch for $($asset.name)" }
    Test-Sha256 $zip $expectedSha
    Write-Host "SHA-256 verified."

    $x = Join-Path $work 'mcp-grafana'
    if (Test-Path -LiteralPath $x) { Remove-Item -LiteralPath $x -Recurse -Force }
    Expand-Archive -LiteralPath $zip -DestinationPath $x
    $exe = Join-Path $x 'mcp-grafana.exe'
    if (-not (Test-Path -LiteralPath $exe)) { throw "$($asset.name) does not contain mcp-grafana.exe" }

    $bin = Join-Path $grafanaDir 'bin'
    Copy-Item -LiteralPath $exe -Destination (Join-Path $bin 'mcp-grafana.exe') -Force
    $lic = Join-Path $x 'LICENSE'
    if (Test-Path -LiteralPath $lic) { Copy-Item -LiteralPath $lic -Destination (Join-Path $bin 'mcp-grafana.LICENSE') -Force }
}

# Makes sure conf\custom.ini lets Grafana load the (unsigned) plugin; returns $true when the file changed.
function Set-UnsignedPluginAllowed([string]$grafanaDir, [string]$pluginId) {
    $ini = Join-Path $grafanaDir 'conf\custom.ini'
    $lines = [Collections.Generic.List[string]]::new()
    if (Test-Path -LiteralPath $ini) { (Get-Content -LiteralPath $ini) | ForEach-Object { $lines.Add($_) } }

    $section = ''; $pluginsAt = -1; $keyAt = -1
    for ($i = 0; $i -lt $lines.Count; $i++) {
        if ($lines[$i] -match '^\s*\[([^\]]+)\]') { $section = $Matches[1].Trim().ToLower(); if ($section -eq 'plugins') { $pluginsAt = $i }; continue }
        if ($section -eq 'plugins' -and $lines[$i] -match '^\s*allow_loading_unsigned_plugins\s*=(.*)$') { $keyAt = $i }
    }
    if ($keyAt -ge 0) {
        $ids = @($lines[$keyAt].Split('=', 2)[1].Split(',') | ForEach-Object { $_.Trim() } | Where-Object { $_ })
        if ($ids -contains $pluginId) { return $false }
        $lines[$keyAt] = 'allow_loading_unsigned_plugins = ' + (($ids + $pluginId) -join ',')
    }
    elseif ($pluginsAt -ge 0) {
        $lines.Insert($pluginsAt + 1, "allow_loading_unsigned_plugins = $pluginId")
    }
    else {
        if ($lines.Count -gt 0 -and $lines[$lines.Count - 1].Trim()) { $lines.Add('') }
        $lines.Add('# JSON-SCADA: MongoDB data source plugin (unsigned community build)')
        $lines.Add('[plugins]')
        $lines.Add("allow_loading_unsigned_plugins = $pluginId")
    }
    [IO.File]::WriteAllLines($ini, $lines, (New-Object Text.UTF8Encoding($false)))
    $true
}

# Copies files of <old>\<sub> that do not exist in <new>\<sub> (user config and data), skipping excluded dirs.
function Copy-MissingFiles([string]$oldRoot, [string]$newRoot, [string]$sub, [string[]]$excludeDirs) {
    $from = Join-Path $oldRoot $sub
    if (-not (Test-Path -LiteralPath $from)) { return }
    $excl = $excludeDirs | ForEach-Object { (Join-Path $oldRoot $_).TrimEnd('\') + '\' }
    foreach ($f in Get-ChildItem -LiteralPath $from -Recurse -File -Force) {
        if ($excl | Where-Object { $f.FullName.StartsWith($_, [StringComparison]::OrdinalIgnoreCase) }) { continue }
        $rel = $f.FullName.Substring($oldRoot.Length + 1)
        $dest = Join-Path $newRoot $rel
        if (-not (Test-Path -LiteralPath $dest)) {
            Write-Host "  keeping $rel"
            New-Item -ItemType Directory -Path (Split-Path $dest -Parent) -Force | Out-Null
            Copy-Item -LiteralPath $f.FullName -Destination $dest -Force
        }
    }
}

# --- installed versions ------------------------------------------------------------------------
if (-not $RuntimeDir) { $RuntimeDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'grafana-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
if (-not (Test-Path -LiteralPath (Join-Path $RuntimeDir 'bin\grafana.exe'))) { throw "bin\grafana.exe not found in $RuntimeDir" }
$oldVersion = Get-GrafanaVersion $RuntimeDir
$mongoDir = Join-Path $RuntimeDir "data\plugins\$MongoPluginId"
$oldMongo = Get-PluginVersion $mongoDir
Write-Host "Installed Grafana        : $oldVersion ($RuntimeDir)"
if (-not $SkipMongoPlugin) { Write-Host "Installed MongoDB plugin : $(if ($oldMongo) { $oldMongo } else { 'none' })" }
$oldMcp = Get-McpGrafanaVersion $RuntimeDir
if (-not $SkipMcpGrafana) { Write-Host "Installed mcp-grafana    : $(if ($oldMcp) { $oldMcp } else { 'none' })" }

# --- latest versions ---------------------------------------------------------------------------
$versions = Invoke-RestMethod -Uri 'https://grafana.com/api/grafana/versions' -UseBasicParsing
$latest = $versions.items |
    Where-Object { $_.channels.stable -and $_.version -match '^\d+\.\d+\.\d+$' } |
    Sort-Object { [version]$_.version } -Descending | Select-Object -First 1
if (-not $latest) { throw 'No stable Grafana release found at grafana.com.' }
$newVersion = [version]$latest.version
Write-Host "Latest Grafana           : $newVersion"
$updateGrafana = $Force -or ($newVersion -gt $oldVersion)

$mongoAsset = $null; $newMongo = $null; $updateMongo = $false
if (-not $SkipMongoPlugin) {
    $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$MongoPluginRepo/releases/latest" -Headers $ghHeaders -UseBasicParsing
    if ($rel.tag_name -notmatch '^v?(\d+\.\d+\.\d+)$') { throw "Unexpected MongoDB plugin release tag '$($rel.tag_name)'" }
    $newMongo = [version]$Matches[1]
    $mongoAsset = $rel.assets | Where-Object { $_.name -eq "$MongoPluginId-$newMongo.zip" } | Select-Object -First 1
    if (-not $mongoAsset) { throw "Release $($rel.tag_name) of $MongoPluginRepo has no asset $MongoPluginId-$newMongo.zip" }
    Write-Host "Latest MongoDB plugin    : $newMongo"
    # a Grafana swap starts from a clean distribution, so the plugin is installed again then
    $updateMongo = $updateGrafana -or $Force -or -not $oldMongo -or ($newMongo -gt $oldMongo)
}

$mcpAsset = $null; $mcpSha = $null; $newMcp = $null; $updateMcp = $false
if (-not $SkipMcpGrafana) {
    $rel = Invoke-RestMethod -Uri "https://api.github.com/repos/$McpGrafanaRepo/releases/latest" -Headers $ghHeaders -UseBasicParsing
    if ($rel.tag_name -notmatch '^v?(\d+\.\d+\.\d+)$') { throw "Unexpected mcp-grafana release tag '$($rel.tag_name)'" }
    $newMcp = [version]$Matches[1]
    Write-Host "Latest mcp-grafana       : $newMcp"
    # a Grafana swap copies the installed binary over, so only the version decides
    $updateMcp = $Force -or -not $oldMcp -or ($newMcp -gt $oldMcp)
    if ($updateMcp) {
        $mcpAsset = $rel.assets | Where-Object { $_.name -eq 'mcp-grafana_Windows_x86_64.zip' } | Select-Object -First 1
        if (-not $mcpAsset) { throw "Release $($rel.tag_name) of $McpGrafanaRepo has no asset mcp-grafana_Windows_x86_64.zip" }
        if ($mcpAsset.digest -match '^sha256:([0-9a-fA-F]{64})$') { $mcpSha = $Matches[1] }
        else {
            $sumAsset = $rel.assets | Where-Object { $_.name -like '*_checksums.txt' } | Select-Object -First 1
            if (-not $sumAsset) { throw "Release $($rel.tag_name) of $McpGrafanaRepo publishes no SHA-256 for $($mcpAsset.name)" }
            $sums = (Invoke-WebRequest -Uri $sumAsset.browser_download_url -UseBasicParsing -Headers @{ 'User-Agent' = 'json-scada-updater' }).Content
            if ($sums -is [byte[]]) { $sums = [Text.Encoding]::UTF8.GetString($sums) }
            $pattern = '^([0-9a-fA-F]{64})\s+\*?' + [regex]::Escape($mcpAsset.name) + '\s*$'
            $line = $sums -split "`n" | Where-Object { $_ -match $pattern } | Select-Object -First 1
            if (-not $line -or $line -notmatch $pattern) { throw "$($sumAsset.name) has no entry for $($mcpAsset.name)" }
            $mcpSha = $Matches[1]
        }
    }
}

$bundledDir = Join-Path $RuntimeDir 'data\plugins-bundled'
$extraBundled = @(Get-ChildItem -LiteralPath $bundledDir -Force -ErrorAction SilentlyContinue | Where-Object { $KeepBundledPlugins -notcontains $_.Name })

if (-not $updateGrafana -and -not $updateMongo -and -not $updateMcp -and $extraBundled.Count -eq 0) {
    if (-not $SkipMongoPlugin -and (Set-UnsignedPluginAllowed $RuntimeDir $MongoPluginId)) { Write-Host 'conf\custom.ini updated.' }
    Write-Host "Grafana is up to date ($oldVersion)$(if (-not $SkipMongoPlugin) { ", MongoDB plugin $oldMongo" })$(if (-not $SkipMcpGrafana) { ", mcp-grafana $oldMcp" }). Nothing to do."
    exit 0
}

# --- Grafana must not be running from this folder ----------------------------------------------
$busy = Get-Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "Processes are running from $RuntimeDir. Stop the JSON_SCADA_grafana service first."
}

$what = @()
if ($updateGrafana) { $what += "replace Grafana $oldVersion with $newVersion" }
if ($updateMongo) { $what += "install MongoDB plugin $newMongo" }
if ($updateMcp) { $what += "install mcp-grafana $newMcp" }
if ($extraBundled.Count) { $what += "remove bundled plugins $($extraBundled.Name -join ', ')" }
if (-not $PSCmdlet.ShouldProcess($RuntimeDir, ($what -join '; '))) { exit 0 }

$work = Join-Path ([IO.Path]::GetTempPath()) ("grafana-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    if ($updateGrafana) {
        # --- download, verify and extract Grafana ----------------------------------------------
        $pkgs = Invoke-RestMethod -Uri "https://grafana.com/api/grafana/versions/$newVersion/packages" -UseBasicParsing
        $pkg = $pkgs.items | Where-Object { $_.os -eq 'win' -and $_.arch -eq 'amd64' -and $_.url -match '\.(tar\.gz|zip)$' } | Select-Object -First 1
        if (-not $pkg) { throw "No windows amd64 archive listed for Grafana $newVersion" }
        $archive = Join-Path $work (Split-Path $pkg.url -Leaf)
        Write-Host "Downloading $($pkg.url) ..."
        Invoke-WebRequest -Uri $pkg.url -OutFile $archive -UseBasicParsing
        Test-Sha256 $archive $pkg.sha256
        Write-Host "SHA-256 verified."

        $extractDir = Join-Path $work 'extract'
        New-Item -ItemType Directory -Path $extractDir | Out-Null
        & $tarExe -xf $archive -C $extractDir
        if ($LASTEXITCODE -ne 0) { throw "tar failed to extract $archive (exit $LASTEXITCODE)" }
        $newDir = $extractDir
        $top = @(Get-ChildItem -LiteralPath $extractDir -Force)
        if ($top.Count -eq 1 -and $top[0].PSIsContainer) { $newDir = $top[0].FullName }
        if (-not (Test-Path -LiteralPath (Join-Path $newDir 'bin\grafana.exe'))) { throw "bin\grafana.exe missing from $(Split-Path $archive -Leaf)" }

        $removed = Remove-BundledPlugins $newDir
        Write-Host "Removed bundled plugins: $($removed -join ', ')"
        if ($updateMongo) { Install-MongoPlugin $newDir $mongoAsset $work }

        # user files of conf\ and data\ (custom.ini, provisioning, grafana.db, user plugins, ...)
        Copy-MissingFiles $RuntimeDir $newDir 'conf' @()
        Copy-MissingFiles $RuntimeDir $newDir 'data' @('data\plugins-bundled', "data\plugins\$MongoPluginId")
        if (-not $updateMongo -and $oldMongo) { Copy-Item -LiteralPath $mongoDir -Destination (Join-Path $newDir "data\plugins\$MongoPluginId") -Recurse -Force }
        if (-not $SkipMongoPlugin) { [void](Set-UnsignedPluginAllowed $newDir $MongoPluginId) }
        if ($updateMcp) { Install-McpGrafana $newDir $mcpAsset $mcpSha $work }
        elseif ($oldMcp) {
            # keep the installed mcp-grafana (also with -SkipMcpGrafana)
            foreach ($f in 'mcp-grafana.exe', 'mcp-grafana.LICENSE') {
                $src = Join-Path $RuntimeDir "bin\$f"
                if (Test-Path -LiteralPath $src) { Copy-Item -LiteralPath $src -Destination (Join-Path $newDir "bin\$f") -Force }
            }
        }

        # --- swap the folders ------------------------------------------------------------------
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
        $installed = Get-GrafanaVersion $RuntimeDir
        if ($installed -ne $newVersion) { throw "Installed Grafana reports $installed, expected $newVersion (old version kept at $backupDir)" }
        if ($KeepBackup) { Write-Host "Old version kept at $backupDir" }
        else { Remove-Item -LiteralPath $backupDir -Recurse -Force }
    }
    else {
        # --- Grafana is current: prune and install the plugin in place -------------------------
        $removed = Remove-BundledPlugins $RuntimeDir
        if ($removed.Count) { Write-Host "Removed bundled plugins: $($removed -join ', ')" }
        if ($updateMongo) { Install-MongoPlugin $RuntimeDir $mongoAsset $work }
        if (-not $SkipMongoPlugin -and (Set-UnsignedPluginAllowed $RuntimeDir $MongoPluginId)) { Write-Host 'conf\custom.ini updated.' }
        if ($updateMcp) { Install-McpGrafana $RuntimeDir $mcpAsset $mcpSha $work }
    }

    Write-Host ''
    $gfNow = Get-GrafanaVersion $RuntimeDir
    if ($updateGrafana) { Write-Host "Grafana updated: $oldVersion -> $gfNow" -ForegroundColor Green }
    else { Write-Host "Grafana unchanged: $gfNow (already the latest)" -ForegroundColor Green }
    if (-not $SkipMongoPlugin) {
        $mNow = Get-PluginVersion $mongoDir
        if ($updateMongo) { Write-Host "MongoDB plugin ($MongoPluginId) updated: $(if ($oldMongo) { $oldMongo } else { 'none' }) -> $mNow" -ForegroundColor Green }
        else { Write-Host "MongoDB plugin ($MongoPluginId) unchanged: $mNow" -ForegroundColor Green }
    }
    if (-not $SkipMcpGrafana) {
        $mcpNow = Get-McpGrafanaVersion $RuntimeDir
        if ($updateMcp) { Write-Host "mcp-grafana updated: $(if ($oldMcp) { $oldMcp } else { 'none' }) -> $mcpNow" -ForegroundColor Green }
        else { Write-Host "mcp-grafana unchanged: $mcpNow" -ForegroundColor Green }
    }
}
finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}
