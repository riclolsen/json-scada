<#
.SYNOPSIS
  Updates platform-windows\metabase-runtime\metabase.jar to the latest Metabase OSS (open source) release.

.DESCRIPTION
  * reads the installed version from version.properties inside metabase.jar
    (Metabase tags: v0.X.Y = OSS, v1.X.Y = Enterprise; X.Y is the actual release)
  * reads the latest OSS release from https://static.metabase.com/version-info.json
    (or uses -Version to pick one, e.g. -Version v0.66.2)
  * when the OSS release is newer, or the installed jar is the Enterprise build, downloads
    https://downloads.metabase.com/<version>/metabase.jar and replaces the old jar
  * prints the old and the new version

  Metabase publishes no checksums for its jars, so the download is checked by size (Content-Length),
  by opening it as a zip, and by the version tag inside it before it replaces the old jar.

  Metabase migrates its application database (metabaseappdb) forward on the first start of a new
  version and cannot run an older version on it afterwards, so the script refuses to go to a lower
  release than the installed one unless -Force is given. Back up metabaseappdb before big jumps.

.EXAMPLE
  .\update_metabase_runtime.ps1
  .\update_metabase_runtime.ps1 -WhatIf
  .\update_metabase_runtime.ps1 -Version v0.66.2 -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',   # default: metabase-runtime next to this script
    [string]$Version = '',      # OSS tag such as v0.66.2; default: latest
    [string]$JavaExe = '',      # default: ..\jdk-runtime\bin\java.exe (only used to check the Java version)
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'   # Invoke-WebRequest is very slow with the progress bar
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
Add-Type -AssemblyName System.IO.Compression.FileSystem

# Returns @{ tag; edition = 'OSS'|'Enterprise'; release = [version] } from a Metabase tag like v0.66.2 / v1.65.9.1
function ConvertFrom-MetabaseTag([string]$tag) {
    if ($tag -notmatch '^v?([01])\.(\d+(\.\d+){1,2})$') { throw "Unexpected Metabase version tag '$tag'" }
    @{ tag = "v$($Matches[1]).$($Matches[2])"; edition = $(if ($Matches[1] -eq '0') { 'OSS' } else { 'Enterprise' }); release = [version]$Matches[2] }
}

function Get-JarTag([string]$jar) {
    $z = [IO.Compression.ZipFile]::OpenRead($jar)
    try {
        $e = $z.Entries | Where-Object { $_.FullName -eq 'version.properties' } | Select-Object -First 1
        if (-not $e) { throw "version.properties not found in $jar" }
        $r = New-Object IO.StreamReader($e.Open())
        try { $props = $r.ReadToEnd() } finally { $r.Dispose() }
    }
    finally { $z.Dispose() }
    if ($props -notmatch '(?m)^tag=(\S+)') { throw "No tag= line in version.properties of $jar" }
    $Matches[1]
}

function Format-Mb($m) { "$($m.tag) ($($m.edition))" }

# --- installed version -------------------------------------------------------------------------
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $RuntimeDir) { $RuntimeDir = Join-Path $scriptDir 'metabase-runtime' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$jar = Join-Path $RuntimeDir 'metabase.jar'
$old = $null
if (Test-Path -LiteralPath $jar) { $old = ConvertFrom-MetabaseTag (Get-JarTag $jar) }
Write-Host "Installed Metabase : $(if ($old) { Format-Mb $old } else { 'none' }) ($RuntimeDir)"

# --- latest OSS release ------------------------------------------------------------------------
if ($Version) { $new = ConvertFrom-MetabaseTag $Version }
else {
    $info = Invoke-RestMethod -Uri 'https://static.metabase.com/version-info.json' -UseBasicParsing
    $new = ConvertFrom-MetabaseTag $info.latest.version
}
if ($new.edition -ne 'OSS') { throw "$($new.tag) is not an OSS release (OSS tags start with v0.)" }
Write-Host "$(if ($Version) { 'Requested' } else { 'Latest   ' }) Metabase : $(Format-Mb $new)"

if ($old) {
    $editionChange = $old.edition -ne 'OSS'
    if ($new.release -lt $old.release -and -not $Force) {
        throw "$($new.tag) is older than the installed $($old.tag); Metabase cannot run an older release on an application database that a newer one migrated. Use -Force only if metabaseappdb was restored or rolled back (java -jar metabase.jar migrate down)."
    }
    if ($new.release -eq $old.release -and -not $editionChange -and -not $Force) {
        Write-Host "Metabase is up to date ($($old.tag)). Nothing to do."
        exit 0
    }
    if ($new.release -le $old.release -and -not $editionChange -and $Force) { Write-Warning 'Forced reinstall/downgrade.' }
    if ($editionChange) { Write-Host "The installed jar is the $($old.edition) build; it will be replaced by the OSS build." }
}

# --- Java version check (Metabase 0.47+ needs Java 21 for current releases, 11/17 for older) -----
if (-not $JavaExe) { $JavaExe = Join-Path $scriptDir 'jdk-runtime\bin\java.exe' }
if (Test-Path -LiteralPath $JavaExe) {
    $jv = (& cmd /c "`"$JavaExe`" -version 2>&1" | Select-Object -First 1)
    if ($jv -match 'version "(\d+)' -and [int]$Matches[1] -lt 21 -and $new.release -ge [version]'50.0') {
        Write-Warning "Java $($Matches[1]) found at $JavaExe; recent Metabase releases require Java 21 or newer."
    }
}

# --- Metabase must not be running from this folder ---------------------------------------------
$busy = Get-CimInstance Win32_Process -Filter "Name = 'java.exe' OR Name = 'javaw.exe'" -ErrorAction SilentlyContinue |
    Where-Object { $_.CommandLine -and $_.CommandLine.IndexOf($jar, [StringComparison]::OrdinalIgnoreCase) -ge 0 }
if ($busy) {
    $busy | ForEach-Object { Write-Host "  in use: PID $($_.ProcessId) $($_.CommandLine)" }
    throw "Metabase is running from $jar. Stop the JSON_SCADA_metabase service first."
}

if (-not $PSCmdlet.ShouldProcess($jar, "Replace Metabase $(if ($old) { Format-Mb $old } else { 'none' }) with $(Format-Mb $new)")) { exit 0 }

# --- download and check (next to the jar, so the swap is a rename on the same volume) ----------
New-Item -ItemType Directory -Path $RuntimeDir -Force | Out-Null
$url = "https://downloads.metabase.com/$($new.tag)/metabase.jar"
$tmp = Join-Path $RuntimeDir "metabase.jar.download-$($new.tag)"
try {
    $expectedSize = [long](Invoke-WebRequest -Uri $url -Method Head -UseBasicParsing).Headers['Content-Length']
    Write-Host "Downloading $url ($([math]::Round($expectedSize / 1MB)) MB) ..."
    Invoke-WebRequest -Uri $url -OutFile $tmp -UseBasicParsing
    $size = (Get-Item -LiteralPath $tmp).Length
    if ($expectedSize -and $size -ne $expectedSize) { throw "Size mismatch for $url (expected $expectedSize, got $size)" }
    $gotTag = Get-JarTag $tmp   # also proves the file is a readable zip/jar
    if ((ConvertFrom-MetabaseTag $gotTag).tag -ne $new.tag) { throw "Downloaded jar reports $gotTag, expected $($new.tag)" }
    Write-Host "Download checked: size $size bytes, version.properties tag=$gotTag."

    # --- swap ------------------------------------------------------------------------------------
    $backup = $null
    if ($old) {
        $backup = Join-Path $RuntimeDir "metabase.jar.bak-$($old.tag)"
        if (Test-Path -LiteralPath $backup) { Remove-Item -LiteralPath $backup -Force }
        Move-Item -LiteralPath $jar -Destination $backup   # fails if the jar is locked
    }
    try { Move-Item -LiteralPath $tmp -Destination $jar }
    catch {
        Write-Warning "Could not move the new jar in place, restoring the old one: $_"
        if ($backup) { Move-Item -LiteralPath $backup -Destination $jar -Force }
        throw
    }

    $installed = ConvertFrom-MetabaseTag (Get-JarTag $jar)
    if ($backup) {
        if ($KeepBackup) { Write-Host "Old jar kept as $backup" }
        else { Remove-Item -LiteralPath $backup -Force }
    }

    Write-Host ''
    Write-Host "Metabase updated: $(if ($old) { Format-Mb $old } else { 'none' }) -> $(Format-Mb $installed)" -ForegroundColor Green
    Write-Host 'The application database (metabaseappdb) is migrated on the next start of JSON_SCADA_metabase.'
}
finally {
    if (Test-Path -LiteralPath $tmp) { Remove-Item -LiteralPath $tmp -Force -ErrorAction SilentlyContinue }
}
