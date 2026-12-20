<#
.SYNOPSIS
  Updates the MongoDB server, MongoDB Shell (mongosh) and MongoDB Database Tools in
  platform-windows\mongodb-runtime to newer windows x86_64 releases.

.DESCRIPTION
  Components (all by default, pick with -Component):
    server  mongod/mongos + docs  https://downloads.mongodb.org/full.json   (community "base" zip, SHA-256 from the feed)
    shell   mongosh               https://github.com/mongodb-js/mongosh    (latest release, SHA-256 digest from GitHub)
    tools   mongodump & co.       https://downloads.mongodb.org/tools/db/release.json (SHA-256 from the feed)

  -ServerTrack selects which server releases count as "newer":
    Patch (default)  latest patch of the installed major.minor line (e.g. 9.0.x): same data format, always safe
    Minor            latest release of the installed major version
    Latest           latest production release
  When major.minor changes, the old mongod.exe is kept as bin\mongod-prev.exe (as the installer's upgrade.ps1
  does) and the featureCompatibilityVersion must be raised after the new server starts.

  The folder holds several products, so files are replaced one by one: every file that gets overwritten is
  first moved to <RuntimeDir>.bak-<timestamp> and moved back if anything fails. Files that are not part of
  the new packages (the legacy mongo.exe shell, mongosync, Install-Compass.ps1, vc_redist.x64.exe, ...) are
  left alone. *.pdb debug symbols are only updated where they already exist (the installers leave them out),
  unless -IncludePdb or -ExcludePdb is given.

  Everything is downloaded and verified before the first file is touched. Old and new versions are printed.
  Set $env:GITHUB_TOKEN to avoid the GitHub API limit for anonymous calls (60 per hour).

.EXAMPLE
  .\update_mongodb_runtime.ps1
  .\update_mongodb_runtime.ps1 -WhatIf
  .\update_mongodb_runtime.ps1 -Component tools,shell
  .\update_mongodb_runtime.ps1 -ServerTrack Latest -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: mongodb-runtime next to this script
    [string[]]$Component = @('server', 'shell', 'tools'),   # any of server, shell, tools
    [ValidateSet('Patch', 'Minor', 'Latest')]
    [string]$ServerTrack = 'Patch',
    [switch]$IncludePdb,
    [switch]$ExcludePdb,
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is very slow with the progress bar
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$ghHeaders = @{ 'User-Agent' = 'json-scada-updater'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $ghHeaders['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

function Get-ExeVersion([string]$exe, [string]$pattern) {
    if (-not (Test-Path -LiteralPath $exe)) { return $null }
    $out = (& $exe --version 2>&1 | Out-String)
    if ($out -match $pattern) { [version]$Matches[1] } else { $null }
}

function Get-Versions {
    @{
        server = Get-ExeVersion (Join-Path $bin 'mongod.exe') 'db version v(\d+\.\d+\.\d+)'
        shell  = Get-ExeVersion (Join-Path $bin 'mongosh.exe') '^\s*(\d+\.\d+\.\d+)'
        tools  = Get-ExeVersion (Join-Path $bin 'mongodump.exe') 'version:\s*(\d+\.\d+\.\d+)'
    }
}

function Format-Version($v) { if ($v) { "$v" } else { 'none' } }

# "-Component shell,tools" arrives as one string through powershell -File
$Component = @($Component | ForEach-Object { $_ -split '[,\s]+' } | Where-Object { $_ } | ForEach-Object { $_.ToLower() } | Select-Object -Unique)
$bad = $Component | Where-Object { @('server', 'shell', 'tools') -notcontains $_ }
if ($bad -or -not $Component) { throw "Invalid -Component '$($bad -join ',')'. Use any of: server, shell, tools." }

# --- installed versions ------------------------------------------------------------------------
if (-not $RuntimeDir) { $RuntimeDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'mongodb-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$bin = Join-Path $RuntimeDir 'bin'
if (-not (Test-Path -LiteralPath $bin)) { throw "bin folder not found in $RuntimeDir" }
$old = Get-Versions
$labels = @{ server = 'MongoDB server'.PadRight(22); shell = 'MongoDB Shell'.PadRight(22); tools = 'MongoDB Database Tools' }
Write-Host "MongoDB runtime: $RuntimeDir"
foreach ($c in $Component) { Write-Host "Installed $($labels[$c]) : $(Format-Version $old[$c])" }

# --- latest versions (url, sha256, which archive files to install) -----------------------------
$plan = [ordered]@{}

if ($Component -contains 'server') {
    $feed = Invoke-RestMethod -Uri 'https://downloads.mongodb.org/full.json' -UseBasicParsing
    $cands = $feed.versions | Where-Object { $_.production_release -and $_.version -match '^\d+\.\d+\.\d+$' }
    if ($old.server -and $ServerTrack -ne 'Latest') {
        $cands = $cands | Where-Object {
            $v = [version]$_.version
            $v.Major -eq $old.server.Major -and ($ServerTrack -eq 'Minor' -or $v.Minor -eq $old.server.Minor)
        }
    }
    foreach ($rel in ($cands | Sort-Object { [version]$_.version } -Descending)) {
        $dl = $rel.downloads | Where-Object { $_.target -eq 'windows' -and $_.arch -eq 'x86_64' -and $_.edition -eq 'base' -and $_.archive.url -match '\.zip$' } | Select-Object -First 1
        if ($dl) { $plan.server = @{ version = [version]$rel.version; url = $dl.archive.url; sha256 = $dl.archive.sha256; files = 'all' }; break }
    }
    if (-not $plan.server) { throw "No windows x86_64 server release found for track '$ServerTrack'." }
    Write-Host "Latest    $($labels.server) : $($plan.server.version) ($ServerTrack)"
}

if ($Component -contains 'shell') {
    $rel = Invoke-RestMethod -Uri 'https://api.github.com/repos/mongodb-js/mongosh/releases/latest' -Headers $ghHeaders -UseBasicParsing
    if ($rel.tag_name -notmatch '^v?(\d+\.\d+\.\d+)$') { throw "Unexpected mongosh release tag '$($rel.tag_name)'" }
    $v = [version]$Matches[1]
    $asset = $rel.assets | Where-Object { $_.name -eq "mongosh-$v-win32-x64.zip" } | Select-Object -First 1
    if (-not $asset) { throw "mongosh release $($rel.tag_name) has no asset mongosh-$v-win32-x64.zip" }
    $sha = if ($asset.digest -match '^sha256:([0-9a-fA-F]{64})$') { $Matches[1] } else { $null }
    $plan.shell = @{ version = $v; url = $asset.browser_download_url; sha256 = $sha; size = $asset.size; files = 'bin' }
    Write-Host "Latest    $($labels.shell) : $v"
}

if ($Component -contains 'tools') {
    $feed = Invoke-RestMethod -Uri 'https://downloads.mongodb.org/tools/db/release.json' -UseBasicParsing
    foreach ($rel in ($feed.versions | Where-Object { $_.version -match '^\d+\.\d+\.\d+$' } | Sort-Object { [version]$_.version } -Descending)) {
        $dl = $rel.downloads | Where-Object { $_.name -eq 'windows' -and $_.arch -eq 'x86_64' -and $_.archive.url -match '\.zip$' } | Select-Object -First 1
        if ($dl) { $plan.tools = @{ version = [version]$rel.version; url = $dl.archive.url; sha256 = $dl.archive.sha256; files = 'bin' }; break }
    }
    if (-not $plan.tools) { throw 'No windows x86_64 database tools release found.' }
    Write-Host "Latest    $($labels.tools) : $($plan.tools.version)"
}

$todo = @($plan.Keys | Where-Object { $Force -or -not $old[$_] -or $plan[$_].version -gt $old[$_] })
if ($todo.Count -eq 0) {
    Write-Host 'MongoDB runtime is up to date. Nothing to do.'
    exit 0
}

# --- nothing may run from this folder ----------------------------------------------------------
$busy = Get-Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "Processes are running from $RuntimeDir. Stop the JSON_SCADA_mongodb service (and other MongoDB tools) first."
}

$desc = ($todo | ForEach-Object { "$_ $(Format-Version $old[$_]) -> $($plan[$_].version)" }) -join '; '
if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Update MongoDB: $desc")) { exit 0 }

$work = Join-Path ([IO.Path]::GetTempPath()) ("mongodb-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
$backupDir = "$RuntimeDir.bak-$(Get-Date -Format 'yyyyMMdd-HHmmss')"
$moved = [Collections.Generic.List[object]]::new()   # @{ dest; backup } for rollback
$added = [Collections.Generic.List[string]]::new()   # new files that had no previous version
try {
    # --- download, verify, extract, and list the files to install (before touching anything) ----
    $install = [ordered]@{}   # relative path in RuntimeDir -> source file
    foreach ($c in $todo) {
        $p = $plan[$c]
        $zip = Join-Path $work (Split-Path $p.url -Leaf)
        Write-Host "Downloading $($p.url) ..."
        Invoke-WebRequest -Uri $p.url -OutFile $zip -UseBasicParsing -Headers @{ 'User-Agent' = 'json-scada-updater' }
        if ($p.size -and (Get-Item -LiteralPath $zip).Length -ne $p.size) { throw "Size mismatch for $(Split-Path $zip -Leaf)" }
        if ($p.sha256) {
            $actual = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLower()
            if ($actual -ne $p.sha256.ToLower()) { throw "SHA-256 mismatch for $(Split-Path $zip -Leaf) (expected $($p.sha256), got $actual)" }
            Write-Host 'SHA-256 verified.'
        }
        else { Write-Warning "No SHA-256 published for $(Split-Path $zip -Leaf); only the size was checked." }

        $x = Join-Path $work "x-$c"
        Expand-Archive -LiteralPath $zip -DestinationPath $x
        $root = $x
        $top = @(Get-ChildItem -LiteralPath $x -Force)
        if ($top.Count -eq 1 -and $top[0].PSIsContainer) { $root = $top[0].FullName }
        $srcBase = if ($p.files -eq 'bin') { Join-Path $root 'bin' } else { $root }
        if (-not (Test-Path -LiteralPath $srcBase)) { throw "$(Split-Path $zip -Leaf) has no $($p.files) folder" }

        foreach ($f in Get-ChildItem -LiteralPath $srcBase -Recurse -File -Force) {
            $rel = $f.FullName.Substring($srcBase.Length + 1)
            if ($p.files -eq 'bin') { $rel = "bin\$rel" }
            if ($f.Extension -eq '.pdb') {
                $havePdb = Test-Path -LiteralPath (Join-Path $RuntimeDir $rel)
                if ($ExcludePdb -or (-not $IncludePdb -and -not $havePdb)) { continue }
            }
            $install[$rel] = $f.FullName
        }
        $exe = @{ server = 'bin\mongod.exe'; shell = 'bin\mongosh.exe'; tools = 'bin\mongodump.exe' }[$c]
        if (-not $install.Contains($exe)) { throw "$exe missing from $(Split-Path $zip -Leaf)" }
    }

    # --- replace the files (old ones go to the backup folder) -----------------------------------
    Write-Host "Installing $($install.Count) files ..."
    foreach ($rel in $install.Keys) {
        $dest = Join-Path $RuntimeDir $rel
        New-Item -ItemType Directory -Path (Split-Path $dest -Parent) -Force | Out-Null
        if (Test-Path -LiteralPath $dest) {
            $bak = Join-Path $backupDir $rel
            New-Item -ItemType Directory -Path (Split-Path $bak -Parent) -Force | Out-Null
            Move-Item -LiteralPath $dest -Destination $bak   # fails if the file is locked
            $moved.Add(@{ dest = $dest; backup = $bak })
        }
        else { $added.Add($dest) }
        Copy-Item -LiteralPath $install[$rel] -Destination $dest
    }

    # keep the previous server for data with an older featureCompatibilityVersion
    $serverLineChanged = $todo -contains 'server' -and $old.server -and
        ($plan.server.version.Major -ne $old.server.Major -or $plan.server.version.Minor -ne $old.server.Minor)
    if ($serverLineChanged) {
        $prev = Join-Path $bin 'mongod-prev.exe'
        if (Test-Path -LiteralPath $prev) {
            $bak = Join-Path $backupDir 'bin\mongod-prev.exe'
            Move-Item -LiteralPath $prev -Destination $bak
            $moved.Add(@{ dest = $prev; backup = $bak })
        }
        else { $added.Add($prev) }
        Copy-Item -LiteralPath (Join-Path $backupDir 'bin\mongod.exe') -Destination $prev
    }

    # --- verify --------------------------------------------------------------------------------
    $new = Get-Versions
    foreach ($c in $todo) {
        if ($new[$c] -ne $plan[$c].version) { throw "$($labels[$c].Trim()) reports $(Format-Version $new[$c]) after the update, expected $($plan[$c].version)" }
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
foreach ($c in $plan.Keys) {
    if ($todo -contains $c) { Write-Host "$($labels[$c]) updated  : $(Format-Version $old[$c]) -> $($new[$c])" -ForegroundColor Green }
    else { Write-Host "$($labels[$c]) unchanged: $($new[$c]) (already the latest)" -ForegroundColor Green }
}
if ($serverLineChanged) {
    Write-Host ''
    Write-Host "The server moved from $($old.server.Major).$($old.server.Minor) to $($plan.server.version.Major).$($plan.server.version.Minor); the old mongod.exe is kept as bin\mongod-prev.exe." -ForegroundColor Yellow
    Write-Host "After the new server starts, raise the data format with:" -ForegroundColor Yellow
    Write-Host "  mongosh --eval `"db.adminCommand({ setFeatureCompatibilityVersion: '$($plan.server.version.Major).$($plan.server.version.Minor)', confirm: true })`"" -ForegroundColor Yellow
}
