<#
.SYNOPSIS
  Updates PHP for Windows (platform-windows\nginx_php-runtime\php) to the latest release of its minor
  version, keeping php.ini, and updates the PECL mongodb extension (php_mongodb.dll) with it.

.DESCRIPTION
  * reads the installed version, thread safety (TS/NTS) and the VS build from php.exe
  * reads https://downloads.php.net/~windows/releases/releases.json: latest release of the installed
    minor version (8.4 -> 8.4.x); -MinorVersion moves to another one (e.g. 8.5)
  * downloads the matching zip (php-<ver>[-nts]-Win32-vsNN-x64.zip) and verifies its SHA-256
  * builds the new php folder in staging: the release files, the existing php.ini, third-party
    extensions (ext\*.dll not in the release; only when the minor version is unchanged, other minors
    need other builds), and php_mongodb.dll from https://github.com/mongodb/mongo-php-driver
    (latest release of the installed extension major version built for the target PHP minor,
    SHA-256 verified; -SkipMongoExtension keeps the old one)
  * runs the staged php.exe with the kept php.ini and fails if an extension does not load
  * swaps the folders (the old one is kept as php.bak-<version> with -KeepBackup) and prints the
    old and new versions

.EXAMPLE
  .\update_php_runtime.ps1
  .\update_php_runtime.ps1 -WhatIf
  .\update_php_runtime.ps1 -MinorVersion 8.5 -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$PhpDir = '',          # default: nginx_php-runtime\php next to this script
    [string]$MinorVersion = '',    # e.g. 8.5; default: the installed one
    [string[]]$KeepFiles = @('php.ini'),   # files (relative to PhpDir) carried over as they are
    [string]$FeedUrl = 'https://downloads.php.net/~windows/releases',
    [string]$MongoRepo = 'mongodb/mongo-php-driver',
    [switch]$SkipMongoExtension,
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$ghHeaders = @{ 'User-Agent' = 'json-scada-updater'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $ghHeaders['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

# Runs php.exe from its folder (extension_dir = "ext" is relative to the working directory).
function Invoke-Php([string]$dir, [string[]]$phpArgs) {
    Push-Location -LiteralPath $dir
    $eap = $ErrorActionPreference; $ErrorActionPreference = 'Continue'   # stderr lines are not errors here
    try { $out = (& (Join-Path $dir 'php.exe') @phpArgs 2>&1 | ForEach-Object { "$_" }) -join "`n"; $code = $LASTEXITCODE }
    finally { $ErrorActionPreference = $eap; Pop-Location }
    @{ code = $code; out = $out }
}

function Get-PhpInfo([string]$dir) {
    # -n: no php.ini, so a broken extension line cannot hide the version
    $r = Invoke-Php $dir @('-n', '-r', "echo PHP_VERSION,' ',(PHP_ZTS?'ts':'nts'),' ',PHP_INT_SIZE*8;")
    if ($r.code -ne 0 -or $r.out -notmatch '(\d+\.\d+\.\d+)\s+(ts|nts)\s+(\d+)') { throw "Cannot run $dir\php.exe:`n$($r.out)" }
    $info = @{ version = [version]$Matches[1]; ts = $Matches[2]; bits = [int]$Matches[3] }
    $v = Invoke-Php $dir @('-n', '-v')
    $info.vs = if ($v.out -match 'Visual C\+\+ (\d{4})') { @{ '2017' = 'vc15'; '2019' = 'vs16'; '2022' = 'vs17' }[$Matches[1]] } else { $null }
    $info
}

function Get-FileVersion([string]$file) {
    if (-not (Test-Path -LiteralPath $file)) { return $null }
    $v = (Get-Item -LiteralPath $file).VersionInfo.ProductVersion
    if ($v -match '^(\d+\.\d+\.\d+)') { [version]$Matches[1] } else { $null }
}

function Test-Sha256([string]$file, [string]$expected) {
    $actual = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLower()
    if ($actual -ne $expected.ToLower()) { throw "SHA-256 mismatch for $(Split-Path $file -Leaf) (expected $expected, got $actual)" }
}

# --- installed version -------------------------------------------------------------------------
if (-not $PhpDir) { $PhpDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'nginx_php-runtime\php' }
$PhpDir = [IO.Path]::GetFullPath($PhpDir).TrimEnd('\')
if (-not (Test-Path -LiteralPath (Join-Path $PhpDir 'php.exe'))) { throw "php.exe not found in $PhpDir" }
$old = Get-PhpInfo $PhpDir
if ($old.bits -ne 64) { throw 'Only x64 PHP builds are supported.' }
$mongoDll = Join-Path $PhpDir 'ext\php_mongodb.dll'
$oldMongo = Get-FileVersion $mongoDll
$useMongo = -not $SkipMongoExtension -and $oldMongo
Write-Host "Installed PHP    : $($old.version) ($($old.ts.ToUpper()) $($old.vs) x64, $PhpDir)"
if ($oldMongo) { Write-Host "Installed mongodb: $oldMongo (ext\php_mongodb.dll)" }

# --- latest PHP release ------------------------------------------------------------------------
if (-not $MinorVersion) { $MinorVersion = "$($old.version.Major).$($old.version.Minor)" }
$feed = Invoke-RestMethod -Uri "$FeedUrl/releases.json" -UseBasicParsing
$line = $feed.$MinorVersion
if (-not $line) { throw "PHP $MinorVersion is not in $FeedUrl/releases.json (available: $(($feed.PSObject.Properties.Name) -join ', '))" }
$buildKey = $line.PSObject.Properties.Name | Where-Object { $_ -match "^$($old.ts)-(v[cs]\d+)-x64$" } | Select-Object -First 1
if (-not $buildKey) { throw "No $($old.ts.ToUpper()) x64 build of PHP $MinorVersion in the feed" }
$newVs = ($buildKey -split '-')[1]
$build = $line.$buildKey
$newVersion = [version]$line.version
Write-Host "Latest PHP       : $newVersion ($($old.ts.ToUpper()) $newVs x64)"
$minorChange = "$($old.version.Major).$($old.version.Minor)" -ne $MinorVersion

# --- latest mongodb extension for the target PHP minor ----------------------------------------
$mongoAsset = $null; $newMongo = $oldMongo
if ($useMongo) {
    $releases = Invoke-RestMethod -Uri "https://api.github.com/repos/$MongoRepo/releases?per_page=30" -Headers $ghHeaders -UseBasicParsing
    foreach ($rel in $releases) {
        if ($rel.prerelease -or $rel.draft -or $rel.tag_name -notmatch '^v?(\d+\.\d+\.\d+)$') { continue }
        $v = [version]$Matches[1]
        if ($v.Major -ne $oldMongo.Major) { continue }   # stay on the installed extension major (API changes)
        $name = "php_mongodb-$v-$MinorVersion-$($old.ts)-$newVs-x86_64.zip"
        $a = $rel.assets | Where-Object { $_.name -eq $name } | Select-Object -First 1
        if ($a -and (-not $mongoAsset -or $v -gt $newMongo)) { $mongoAsset = $a; $newMongo = $v }
    }
    if (-not $mongoAsset -and $minorChange) { throw "No mongodb $($oldMongo.Major).x extension built for PHP $MinorVersion $($old.ts) $newVs; use -SkipMongoExtension to go without it." }
    if ($mongoAsset) { Write-Host "Latest mongodb   : $newMongo (for PHP $MinorVersion)" }
}

$updatePhp = $Force -or $newVersion -gt $old.version
$updateMongo = $useMongo -and $mongoAsset -and ($Force -or $minorChange -or $newMongo -gt $oldMongo)
if ($newVersion -lt $old.version -and -not $Force) { throw "PHP $newVersion is older than the installed $($old.version)." }
if (-not $updatePhp -and -not $updateMongo) {
    Write-Host "PHP is up to date ($($old.version))$(if ($oldMongo) { ", mongodb extension $oldMongo" }). Nothing to do."
    exit 0
}

# --- PHP must not be running from this folder --------------------------------------------------
$busy = Get-Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$PhpDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "PHP is running from $PhpDir. Stop the JSON_SCADA_php service first."
}

$what = @()
if ($updatePhp) { $what += "PHP $($old.version) -> $newVersion" }
if ($updateMongo) { $what += "mongodb $oldMongo -> $newMongo" }
if (-not $PSCmdlet.ShouldProcess($PhpDir, "Update $($what -join ', ') (keeping $($KeepFiles -join ', '))")) { exit 0 }

$work = Join-Path ([IO.Path]::GetTempPath()) ("php-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
$stage = "$PhpDir.new"
try {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }

    if ($updatePhp) {
        # --- download, verify and extract the release ------------------------------------------
        $zip = Join-Path $work $build.zip.path
        $url = "$FeedUrl/$($build.zip.path)"
        Write-Host "Downloading $url ..."
        try { Invoke-WebRequest -Uri $url -OutFile $zip -UseBasicParsing }
        catch { $url = "$FeedUrl/archives/$($build.zip.path)"; Write-Host "Retrying from $url ..."; Invoke-WebRequest -Uri $url -OutFile $zip -UseBasicParsing }
        Test-Sha256 $zip $build.zip.sha256
        Write-Host 'SHA-256 verified.'
        Expand-Archive -LiteralPath $zip -DestinationPath $stage
        if (-not (Test-Path -LiteralPath (Join-Path $stage 'php.exe'))) { throw "php.exe missing from $($build.zip.path)" }

        # carry over php.ini (and other kept files) and third-party extensions
        foreach ($k in $KeepFiles) {
            $src = Join-Path $PhpDir $k
            if (Test-Path -LiteralPath $src) {
                New-Item -ItemType Directory -Path (Split-Path (Join-Path $stage $k) -Parent) -Force | Out-Null
                Copy-Item -LiteralPath $src -Destination (Join-Path $stage $k) -Force
                Write-Host "  keeping $k"
            }
        }
        $thirdParty = @(Get-ChildItem -LiteralPath (Join-Path $PhpDir 'ext') -Filter '*.dll' -ErrorAction SilentlyContinue |
            Where-Object { -not (Test-Path -LiteralPath (Join-Path $stage "ext\$($_.Name)")) })
        foreach ($e in $thirdParty) {
            if ($e.Name -eq 'php_mongodb.dll' -and $updateMongo) { continue }   # replaced below
            if ($minorChange) {
                if (-not $Force) { throw "ext\$($e.Name) is a third-party extension built for PHP $($old.version.Major).$($old.version.Minor); it cannot be loaded by PHP $MinorVersion. Install a matching build after the update and rerun with -Force to drop it." }
                Write-Warning "Dropping ext\$($e.Name) (built for PHP $($old.version.Major).$($old.version.Minor))"
                continue
            }
            Copy-Item -LiteralPath $e.FullName -Destination (Join-Path $stage "ext\$($e.Name)")
            Write-Host "  keeping ext\$($e.Name)"
        }
    }
    else {
        # PHP is current: only the extension changes; stage a copy of the current folder
        Copy-Item -LiteralPath $PhpDir -Destination $stage -Recurse
    }

    if ($updateMongo) {
        # --- mongodb extension -----------------------------------------------------------------
        $mzip = Join-Path $work $mongoAsset.name
        Write-Host "Downloading $($mongoAsset.browser_download_url) ..."
        Invoke-WebRequest -Uri $mongoAsset.browser_download_url -OutFile $mzip -UseBasicParsing -Headers @{ 'User-Agent' = 'json-scada-updater' }
        if ($mongoAsset.digest -notmatch '^sha256:([0-9a-fA-F]{64})$') { throw "GitHub published no SHA-256 digest for $($mongoAsset.name)" }
        Test-Sha256 $mzip $Matches[1]
        Write-Host 'SHA-256 verified.'
        $mx = Join-Path $work 'mongodb'
        Expand-Archive -LiteralPath $mzip -DestinationPath $mx
        $dll = Get-ChildItem -LiteralPath $mx -Recurse -Filter 'php_mongodb*.dll' | Select-Object -First 1
        if (-not $dll) { throw "No php_mongodb dll in $($mongoAsset.name)" }
        Copy-Item -LiteralPath $dll.FullName -Destination (Join-Path $stage 'ext\php_mongodb.dll') -Force
    }

    # --- check the staged PHP with the kept php.ini --------------------------------------------
    $staged = Get-PhpInfo $stage
    if ($staged.version -ne $newVersion -and $updatePhp) { throw "Staged php.exe reports $($staged.version), expected $newVersion" }
    $m = Invoke-Php $stage @('-c', 'php.ini', '-m')
    if ($m.code -ne 0 -or $m.out -match '(?i)(warning|error).*(unable to load|cannot load|startup)') { throw "The new PHP does not start cleanly with php.ini:`n$($m.out)" }
    if ($useMongo) {
        $mv = Invoke-Php $stage @('-c', 'php.ini', '-r', "echo phpversion('mongodb');")
        if ($mv.out.Trim() -ne "$newMongo" -and (Select-String -LiteralPath (Join-Path $stage 'php.ini') -Pattern '^\s*extension\s*=\s*(php_)?mongodb' -Quiet)) {
            throw "The mongodb extension reports '$($mv.out.Trim())', expected $newMongo"
        }
    }
    Write-Host 'The new PHP starts cleanly with the kept php.ini.'

    # --- swap the folders ----------------------------------------------------------------------
    $backupDir = "$PhpDir.bak-$($old.version)"
    if (Test-Path -LiteralPath $backupDir) { Remove-Item -LiteralPath $backupDir -Recurse -Force }
    Rename-Item -LiteralPath $PhpDir -NewName (Split-Path $backupDir -Leaf)   # fails if a file is locked
    try { Rename-Item -LiteralPath $stage -NewName (Split-Path $PhpDir -Leaf) }
    catch {
        Write-Warning "Could not move the new PHP in place, restoring the old one: $_"
        Rename-Item -LiteralPath $backupDir -NewName (Split-Path $PhpDir -Leaf)
        throw
    }
    if ($KeepBackup) { Write-Host "Old PHP kept at $backupDir" }
    else { Remove-Item -LiteralPath $backupDir -Recurse -Force }

    $now = Get-PhpInfo $PhpDir
    $nowMongo = Get-FileVersion $mongoDll
    Write-Host ''
    if ($updatePhp) { Write-Host "PHP updated: $($old.version) -> $($now.version) (php.ini kept)" -ForegroundColor Green }
    else { Write-Host "PHP unchanged: $($now.version) (already the latest $MinorVersion)" -ForegroundColor Green }
    if ($oldMongo) {
        if ($updateMongo) { Write-Host "mongodb extension updated: $oldMongo -> $nowMongo" -ForegroundColor Green }
        else { Write-Host "mongodb extension unchanged: $nowMongo" -ForegroundColor Green }
    }
}
finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue }
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}
