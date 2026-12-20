<#
.SYNOPSIS
  Updates the bundled Eclipse Temurin JDK (platform-windows\jdk-runtime) to the latest windows x64 build.

.DESCRIPTION
  * reads the installed version from jdk-runtime\release (FULL_VERSION, e.g. 21.0.13.1+2-LTS)
  * asks the Adoptium API (https://api.adoptium.net) for the latest Temurin JDK build of the same
    feature version (21 -> latest 21.0.x); -FeatureVersion moves to another one (e.g. 25, the next LTS)
  * when a newer build exists, downloads the zip, verifies its SHA-256 (published by the API),
    extracts it and swaps it in place of the old folder (the old one is removed unless -KeepBackup)
  * prints the old and the new version

  The JDK runs Metabase and the PLC4J client; check that they support a new feature version before
  using -FeatureVersion. Local changes to conf\ (java.security, ...) or lib\security\cacerts are not
  carried over; use -KeepBackup to compare.

.EXAMPLE
  .\update_jdk_runtime.ps1
  .\update_jdk_runtime.ps1 -WhatIf
  .\update_jdk_runtime.ps1 -FeatureVersion 25 -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: jdk-runtime next to this script
    [int]$FeatureVersion = 0,   # default: the installed one
    [ValidateSet('jdk', 'jre')]
    [string]$ImageType = 'jdk',
    [string]$ApiUrl = 'https://api.adoptium.net/v3',
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is very slow with the progress bar
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

# "21.0.13.1+2-LTS" -> @{ text = '21.0.13.1+2'; parts = 21,0,13,1; build = 2 }
function ConvertFrom-JavaVersion([string]$v) {
    if ($v -notmatch '^(\d+(?:\.\d+)*)(?:\+(\d+))?') { throw "Unexpected Java version '$v'" }
    $parts = @($Matches[1].Split('.') | ForEach-Object { [int]$_ })
    $build = if ($Matches[2]) { [int]$Matches[2] } else { 0 }
    @{ text = $Matches[0]; parts = $parts; build = $build }
}

# returns -1 / 0 / 1
function Compare-JavaVersion($a, $b) {
    $n = [Math]::Max($a.parts.Count, $b.parts.Count)
    for ($i = 0; $i -lt $n; $i++) {
        $x = if ($i -lt $a.parts.Count) { $a.parts[$i] } else { 0 }
        $y = if ($i -lt $b.parts.Count) { $b.parts[$i] } else { 0 }
        if ($x -ne $y) { return [Math]::Sign($x - $y) }
    }
    [Math]::Sign($a.build - $b.build)
}

function Get-InstalledJava([string]$dir) {
    $rel = Join-Path $dir 'release'
    if (-not (Test-Path -LiteralPath $rel)) { throw "release file not found in $dir" }
    $props = @{}
    foreach ($l in Get-Content -LiteralPath $rel) { if ($l -match '^(\w+)="?(.*?)"?$') { $props[$Matches[1]] = $Matches[2] } }
    $full = if ($props.FULL_VERSION) { $props.FULL_VERSION } elseif ($props.JAVA_RUNTIME_VERSION) { $props.JAVA_RUNTIME_VERSION } else { $props.JAVA_VERSION }
    if (-not $full) { throw "No version in $rel" }
    @{ version = ConvertFrom-JavaVersion $full; implementor = $props.IMPLEMENTOR; image = $props.IMAGE_TYPE }
}

# --- installed version -------------------------------------------------------------------------
if (-not $RuntimeDir) { $RuntimeDir = Join-Path (Split-Path -Parent $MyInvocation.MyCommand.Path) 'jdk-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
if (-not (Test-Path -LiteralPath (Join-Path $RuntimeDir 'bin\java.exe'))) { throw "bin\java.exe not found in $RuntimeDir" }
$old = Get-InstalledJava $RuntimeDir
Write-Host "Installed JDK : $($old.version.text) ($($old.implementor), $($old.image)) ($RuntimeDir)"
if ($old.implementor -and $old.implementor -ne 'Eclipse Adoptium') { Write-Warning "The installed JDK is from '$($old.implementor)'; it will be replaced by Eclipse Temurin." }
if (-not $FeatureVersion) { $FeatureVersion = $old.version.parts[0] }

# --- latest Temurin build ----------------------------------------------------------------------
$assets = Invoke-RestMethod -UseBasicParsing -Uri ("$ApiUrl/assets/latest/$FeatureVersion/hotspot?architecture=x64&image_type=$ImageType&os=windows&vendor=eclipse")
$asset = @($assets) | Where-Object { $_.binary.package.link -match '\.zip$' } | Select-Object -First 1
if (-not $asset) { throw "No Temurin $FeatureVersion $ImageType zip for windows x64 found at $ApiUrl" }
$new = ConvertFrom-JavaVersion $asset.version.openjdk_version
$pkg = $asset.binary.package
Write-Host "Latest JDK    : $($new.text) (Temurin $FeatureVersion, $ImageType)"

$cmp = Compare-JavaVersion $new $old.version
if ($cmp -le 0 -and -not $Force) {
    if ($cmp -lt 0) { Write-Host "The installed JDK is newer than the latest Temurin $FeatureVersion build. Nothing to do." }
    else { Write-Host "JDK is up to date ($($old.version.text)). Nothing to do." }
    exit 0
}
if ($new.parts[0] -ne $old.version.parts[0]) {
    Write-Warning "Feature version change $($old.version.parts[0]) -> $($new.parts[0]): make sure Metabase and the PLC4J client support it."
}

# --- the JDK must not be in use ----------------------------------------------------------------
$busy = Get-Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "Processes are running from $RuntimeDir. Stop the JSON_SCADA_metabase and JSON_SCADA_plc4jclient services first."
}

if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Replace JDK $($old.version.text) with $($new.text)")) { exit 0 }

# --- download, verify, extract -----------------------------------------------------------------
$work = Join-Path ([IO.Path]::GetTempPath()) ("jdk-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
try {
    $zip = Join-Path $work $pkg.name
    Write-Host "Downloading $($pkg.link) ($([math]::Round($pkg.size / 1MB)) MB) ..."
    Invoke-WebRequest -Uri $pkg.link -OutFile $zip -UseBasicParsing
    if ($pkg.size -and (Get-Item -LiteralPath $zip).Length -ne $pkg.size) { throw "Size mismatch for $($pkg.name)" }
    if (-not $pkg.checksum) { throw "The Adoptium API published no checksum for $($pkg.name)" }
    $actual = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash.ToLower()
    if ($actual -ne $pkg.checksum.ToLower()) { throw "SHA-256 mismatch for $($pkg.name) (expected $($pkg.checksum), got $actual)" }
    Write-Host 'SHA-256 verified.'

    $extractDir = Join-Path $work 'extract'
    Expand-Archive -LiteralPath $zip -DestinationPath $extractDir
    $newDir = $extractDir
    $top = @(Get-ChildItem -LiteralPath $extractDir -Force)
    if ($top.Count -eq 1 -and $top[0].PSIsContainer) { $newDir = $top[0].FullName }
    if (-not (Test-Path -LiteralPath (Join-Path $newDir 'bin\java.exe'))) { throw "bin\java.exe missing from $($pkg.name)" }

    # --- swap the folders ----------------------------------------------------------------------
    $backupDir = "$RuntimeDir.bak-$($old.version.text -replace '\+', '_')"
    if (Test-Path -LiteralPath $backupDir) { Remove-Item -LiteralPath $backupDir -Recurse -Force }
    Rename-Item -LiteralPath $RuntimeDir -NewName (Split-Path $backupDir -Leaf)   # fails if a file is locked
    try {
        Move-Item -LiteralPath $newDir -Destination $RuntimeDir
    }
    catch {
        Write-Warning "Could not move the new JDK in place, restoring the old one: $_"
        if (Test-Path -LiteralPath $RuntimeDir) { Remove-Item -LiteralPath $RuntimeDir -Recurse -Force }
        Rename-Item -LiteralPath $backupDir -NewName (Split-Path $RuntimeDir -Leaf)
        throw
    }

    # --- verify --------------------------------------------------------------------------------
    $installed = (Get-InstalledJava $RuntimeDir).version
    $javaOut = (& cmd /c "`"$(Join-Path $RuntimeDir 'bin\java.exe')`" -version 2>&1") -join "`n"
    if ((Compare-JavaVersion $installed $new) -ne 0 -or $LASTEXITCODE -ne 0) {
        throw "The new JDK reports $($installed.text) / exit $LASTEXITCODE, expected $($new.text) (old JDK kept at $backupDir)`n$javaOut"
    }
    if ($KeepBackup) { Write-Host "Old JDK kept at $backupDir" }
    else { Remove-Item -LiteralPath $backupDir -Recurse -Force }

    Write-Host ''
    Write-Host "JDK updated: $($old.version.text) -> $($installed.text)" -ForegroundColor Green
}
finally {
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}
