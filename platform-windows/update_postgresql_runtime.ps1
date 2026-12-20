<#
.SYNOPSIS
  Updates the bundled PostgreSQL (platform-windows\postgresql-runtime) to the latest minor release of
  its major version and the TimescaleDB extension installed in it.

.DESCRIPTION
  PostgreSQL
  * installed version from bin\postgres.exe -V; latest minor of the same major from
    https://www.postgresql.org/versions.json; binaries from the EnterpriseDB zip
    https://get.enterprisedb.com/postgresql/postgresql-<ver>-<build>-windows-x64-binaries.zip
    (highest build number). EDB publishes no checksums and the binaries are not code-signed, so the
    download is checked by its HTTPS Content-Length, by opening the zip and by the version the
    extracted binaries report.
  * the new runtime is built in <RuntimeDir>.new: the zip's pgsql folder without the top-level folders
    the old runtime did not have (e.g. "pgAdmin 4", "StackBuilder"), plus third-party extensions of the
    old runtime (found through share\extension\*.control files that the release does not have: control,
    SQL scripts and lib\*.dll of the extension)
  * -MajorVersion moves to another major; refused (unless -Force) while platform-windows\postgresql-data
    holds data of the old major, which needs pg_upgrade (upgrade.ps1 keeps the old runtime as
    postgresql-runtime-<major> for such data)

  TimescaleDB
  * installed version from share\extension\timescaledb.control; latest release with a
    timescaledb-postgresql-<major>-windows-amd64.zip asset at https://github.com/timescale/timescaledb
    (SHA-256 verified); its DLLs go to lib\, control/SQL files to share\extension\, timescaledb-tune.exe
    to bin\. Older versioned DLLs (timescaledb-2.x.y.dll) stay: each database keeps using its version
    until "ALTER EXTENSION timescaledb UPDATE" runs in it.

  Before the swap a throw-away cluster is created with the new binaries (initdb), started on a free
  port with shared_preload_libraries = 'timescaledb', and CREATE EXTENSION timescaledb is run
  (skip with -SkipSelfTest). Old and new versions are printed.

.EXAMPLE
  .\update_postgresql_runtime.ps1
  .\update_postgresql_runtime.ps1 -WhatIf
  .\update_postgresql_runtime.ps1 -SkipTimescale -KeepBackup
#>
[CmdletBinding(SupportsShouldProcess = $true)]
param(
    [string]$RuntimeDir = '',     # default: postgresql-runtime next to this script
    [string]$DataDir = '',        # default: postgresql-data next to this script (only read: PG_VERSION)
    [int]$MajorVersion = 0,       # default: the installed major
    [switch]$SkipTimescale,
    [switch]$SkipSelfTest,
    [string]$TimescaleRepo = 'timescale/timescaledb',
    [switch]$KeepBackup,
    [switch]$Force
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$ghHeaders = @{ 'User-Agent' = 'json-scada-updater'; 'Accept' = 'application/vnd.github+json' }
if ($env:GITHUB_TOKEN) { $ghHeaders['Authorization'] = "Bearer $env:GITHUB_TOKEN" }

function Get-PgVersion([string]$dir) {
    $exe = Join-Path $dir 'bin\postgres.exe'
    if (-not (Test-Path -LiteralPath $exe)) { throw "bin\postgres.exe not found in $dir" }
    $out = (& $exe -V) -join ' '
    if ($out -match 'PostgreSQL\)\s+(\d+)\.(\d+)') { [version]"$($Matches[1]).$($Matches[2])" } else { throw "Cannot read the PostgreSQL version ('$out')" }
}

function Get-TsVersion([string]$dir) {
    $ctl = Join-Path $dir 'share\extension\timescaledb.control'
    if (-not (Test-Path -LiteralPath $ctl)) { return $null }
    $m = Select-String -LiteralPath $ctl -Pattern "^\s*default_version\s*=\s*'(\d+\.\d+\.\d+)'" | Select-Object -First 1
    if ($m) { [version]$m.Matches[0].Groups[1].Value } else { $null }
}

function Test-Sha256([string]$file, [string]$expected) {
    $actual = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLower()
    if ($actual -ne $expected.ToLower()) { throw "SHA-256 mismatch for $(Split-Path $file -Leaf) (expected $expected, got $actual)" }
}

# Copies the TimescaleDB release files into a PostgreSQL tree. With $log set, overwritten files are
# moved to $backupDir first and recorded for rollback.
function Install-Timescale([string]$tsRoot, [string]$pgDir, $log) {
    foreach ($f in Get-ChildItem -LiteralPath $tsRoot -File) {
        $sub = switch -Regex ($f.Name) {
            '\.dll$' { 'lib' }
            '\.(control|sql)$' { 'share\extension' }
            '^timescaledb-tune\.exe$' { 'bin' }
            default { $null }   # setup.exe is the interactive installer; not needed
        }
        if (-not $sub) { continue }
        $dest = Join-Path $pgDir "$sub\$($f.Name)"
        if ($log) {
            if (Test-Path -LiteralPath $dest) {
                $bak = Join-Path $backupDir "$sub\$($f.Name)"
                New-Item -ItemType Directory -Path (Split-Path $bak -Parent) -Force | Out-Null
                Move-Item -LiteralPath $dest -Destination $bak
                $log.moved.Add(@{ dest = $dest; backup = $bak })
            }
            else { $log.added.Add($dest) }
        }
        Copy-Item -LiteralPath $f.FullName -Destination $dest -Force
    }
}

# initdb + start + CREATE EXTENSION in a temporary cluster; throws on failure.
function Test-PgCluster([string]$pgDir, [bool]$withTs) {
    $ErrorActionPreference = 'Continue'   # initdb/pg_ctl write progress to stderr; exit codes are checked
    $tmp = Join-Path $work 'selftest'
    $data = Join-Path $tmp 'data'
    New-Item -ItemType Directory -Path $tmp -Force | Out-Null
    $bin = Join-Path $pgDir 'bin'
    $out = & "$bin\initdb.exe" -D $data -U postgres -A trust -E UTF8 --no-locale 2>&1 | Out-String
    if ($LASTEXITCODE -ne 0) { throw "initdb failed:`n$out" }
    $l = New-Object Net.Sockets.TcpListener([Net.IPAddress]::Loopback, 0); $l.Start(); $port = $l.LocalEndpoint.Port; $l.Stop()
    $opts = "-p $port -c listen_addresses=127.0.0.1"
    if ($withTs) { $opts += " -c shared_preload_libraries=timescaledb -c timescaledb.telemetry_level=off" }
    # pg_ctl hands every inheritable handle to the server it starts, so it must not run on a pipe of
    # this process: Start-Process with file redirection, and wait for pg_ctl only (not its children)
    $ctlLog = Join-Path $tmp 'pg_ctl.log'
    $ctl = { param($ctlArgs, $outFile)
        $p = Start-Process -FilePath "$bin\pg_ctl.exe" -ArgumentList $ctlArgs -NoNewWindow -PassThru `
            -RedirectStandardOutput $outFile -RedirectStandardError "$outFile.err"
        [void]$p.Handle   # keep the handle so ExitCode is available after the process exits
        if (-not $p.WaitForExit(90000)) { try { $p.Kill() } catch {}; return 1 }
        $p.ExitCode
    }
    $code = & $ctl "-D `"$data`" -o `"$opts`" -l `"$(Join-Path $tmp 'pg.log')`" -w -t 60 start" $ctlLog
    if ($code -ne 0) {
        [void](& $ctl "-D `"$data`" -m immediate -w -t 30 stop" "$ctlLog.stop")
        throw "The new PostgreSQL did not start:`n$(Get-Content $ctlLog -Raw -ErrorAction SilentlyContinue)`n$(Get-Content (Join-Path $tmp 'pg.log') -Raw -ErrorAction SilentlyContinue)" }
    try {
        $sql = 'SELECT version();'
        if ($withTs) { $sql = "CREATE EXTENSION timescaledb; SELECT extversion FROM pg_extension WHERE extname = 'timescaledb';" }
        $res = & "$bin\psql.exe" -X -w -h 127.0.0.1 -p $port -U postgres -d postgres -At -c $sql 2>&1 | Out-String
        if ($LASTEXITCODE -ne 0) { throw "Self-test query failed:`n$res" }
        ($res.Trim() -split "`r?`n")[-1]
    }
    finally {
        [void](& $ctl "-D `"$data`" -m fast -w -t 60 stop" "$ctlLog.stop")
        Start-Sleep -Milliseconds 500
        Remove-Item -LiteralPath $tmp -Recurse -Force -ErrorAction SilentlyContinue
    }
}

# --- installed versions ------------------------------------------------------------------------
$scriptDir = Split-Path -Parent $MyInvocation.MyCommand.Path
if (-not $RuntimeDir) { $RuntimeDir = Join-Path $scriptDir 'postgresql-runtime' }
if (-not $DataDir) { $DataDir = Join-Path $scriptDir 'postgresql-data' }
$RuntimeDir = [IO.Path]::GetFullPath($RuntimeDir).TrimEnd('\')
$old = Get-PgVersion $RuntimeDir
$oldTs = Get-TsVersion $RuntimeDir
$useTs = -not $SkipTimescale -and $oldTs
Write-Host "Installed PostgreSQL  : $old ($RuntimeDir)"
Write-Host "Installed TimescaleDB : $(if ($oldTs) { $oldTs } else { 'none' })"
if (-not $MajorVersion) { $MajorVersion = $old.Major }

# --- latest PostgreSQL minor and EDB build -----------------------------------------------------
$pgVersions = Invoke-RestMethod -Uri 'https://www.postgresql.org/versions.json' -UseBasicParsing
$line = $pgVersions | Where-Object { "$($_.major)" -eq "$MajorVersion" } | Select-Object -First 1
if (-not $line) { throw "PostgreSQL $MajorVersion is not listed in versions.json" }
$new = [version]"$MajorVersion.$($line.latestMinor)"
Write-Host "Latest PostgreSQL     : $new$(if (-not $line.supported) { ' (no longer supported upstream)' })"

$dataMajor = $null
$pgv = Join-Path $DataDir 'PG_VERSION'
if (Test-Path -LiteralPath $pgv) { $dataMajor = [int](Get-Content -LiteralPath $pgv -Raw).Trim() }
if ($new.Major -ne $old.Major) {
    if ($dataMajor -and $dataMajor -ne $new.Major -and -not $Force) {
        throw "$DataDir holds PostgreSQL $dataMajor data; PostgreSQL $($new.Major) cannot open it without pg_upgrade. Migrate the data first or use -Force."
    }
    Write-Warning "Major version change $($old.Major) -> $($new.Major)."
}

$updatePg = $Force -or $new -gt $old
$edb = $null
if ($updatePg) {
    for ($b = 1; $b -le 9; $b++) {
        $u = "https://get.enterprisedb.com/postgresql/postgresql-$new-$b-windows-x64-binaries.zip"
        try { $h = Invoke-WebRequest -Uri $u -Method Head -UseBasicParsing; $edb = @{ url = $u; size = [long]$h.Headers['Content-Length'] } }
        catch { if ($b -gt 1) { break } }
    }
    if (-not $edb) { throw "No EnterpriseDB binaries zip found for PostgreSQL $new (https://get.enterprisedb.com/postgresql/postgresql-$new-<n>-windows-x64-binaries.zip)" }
}

# --- latest TimescaleDB for the target major ---------------------------------------------------
$tsAsset = $null; $newTs = $oldTs
if ($useTs) {
    $rels = Invoke-RestMethod -Uri "https://api.github.com/repos/$TimescaleRepo/releases?per_page=30" -Headers $ghHeaders -UseBasicParsing
    foreach ($rel in $rels) {
        if ($rel.prerelease -or $rel.draft -or $rel.tag_name -notmatch '^v?(\d+\.\d+\.\d+)$') { continue }
        $v = [version]$Matches[1]
        $a = $rel.assets | Where-Object { $_.name -eq "timescaledb-postgresql-$($new.Major)-windows-amd64.zip" } | Select-Object -First 1
        if ($a -and (-not $tsAsset -or $v -gt $newTs)) { $tsAsset = $a; $newTs = $v }
    }
    if (-not $tsAsset) { throw "No TimescaleDB Windows build for PostgreSQL $($new.Major) in $TimescaleRepo; use -SkipTimescale to update PostgreSQL alone." }
    Write-Host "Latest TimescaleDB    : $newTs"
}
$updateTs = $useTs -and ($Force -or $newTs -gt $oldTs -or ($updatePg -and $new.Major -ne $old.Major))

if (-not $updatePg -and -not $updateTs) {
    Write-Host "PostgreSQL is up to date ($old)$(if ($oldTs) { ", TimescaleDB $oldTs" }). Nothing to do."
    exit 0
}

# --- nothing may run from this folder ----------------------------------------------------------
$busy = Get-Process -ErrorAction SilentlyContinue |
    Where-Object { $_.Path -and $_.Path.StartsWith("$RuntimeDir\", [StringComparison]::OrdinalIgnoreCase) }
if ($busy) {
    $busy | Select-Object -First 5 | ForEach-Object { Write-Host "  in use: PID $($_.Id) $($_.Path)" }
    throw "PostgreSQL is running from $RuntimeDir. Stop the JSON_SCADA_postgresql service (and other tools using it) first."
}

$what = @()
if ($updatePg) { $what += "PostgreSQL $old -> $new" }
if ($updateTs) { $what += "TimescaleDB $oldTs -> $newTs" }
if (-not $PSCmdlet.ShouldProcess($RuntimeDir, "Update $($what -join ', ')")) { exit 0 }

$work = Join-Path ([IO.Path]::GetTempPath()) ("pg-update-" + [guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $work | Out-Null
$stage = "$RuntimeDir.new"
$backupDir = "$RuntimeDir.bak-$old"
$log = @{ moved = [Collections.Generic.List[object]]::new(); added = [Collections.Generic.List[string]]::new() }
try {
    # --- TimescaleDB download ----------------------------------------------------------------------
    $tsRoot = $null
    if ($updateTs) {
        $tzip = Join-Path $work $tsAsset.name
        Write-Host "Downloading $($tsAsset.browser_download_url) ..."
        Invoke-WebRequest -Uri $tsAsset.browser_download_url -OutFile $tzip -UseBasicParsing -Headers @{ 'User-Agent' = 'json-scada-updater' }
        if ($tsAsset.digest -notmatch '^sha256:([0-9a-fA-F]{64})$') { throw "GitHub published no SHA-256 digest for $($tsAsset.name)" }
        Test-Sha256 $tzip $Matches[1]
        Write-Host 'SHA-256 verified.'
        $tx = Join-Path $work 'timescaledb'
        Expand-Archive -LiteralPath $tzip -DestinationPath $tx
        $tsRoot = (Get-ChildItem -LiteralPath $tx -Recurse -Filter 'timescaledb.control' | Select-Object -First 1).DirectoryName
        if (-not $tsRoot -or -not (Test-Path -LiteralPath (Join-Path $tsRoot "timescaledb-$newTs.dll"))) { throw "$($tsAsset.name) does not contain timescaledb-$newTs.dll" }
    }

    if ($updatePg) {
        # --- PostgreSQL download and staging -----------------------------------------------------
        $zip = Join-Path $work (Split-Path $edb.url -Leaf)
        Write-Host "Downloading $($edb.url) ($([math]::Round($edb.size / 1MB)) MB) ..."
        Invoke-WebRequest -Uri $edb.url -OutFile $zip -UseBasicParsing
        if ($edb.size -and (Get-Item -LiteralPath $zip).Length -ne $edb.size) { throw "Size mismatch for $(Split-Path $zip -Leaf)" }
        Write-Host 'Download size checked (EDB publishes no checksums).'
        $x = Join-Path $work 'pgsql'
        Expand-Archive -LiteralPath $zip -DestinationPath $x
        $pgRoot = (Get-ChildItem -LiteralPath $x -Recurse -Filter 'postgres.exe' | Where-Object { $_.Directory.Name -eq 'bin' } | Select-Object -First 1).Directory.Parent.FullName
        if (-not $pgRoot) { throw "bin\postgres.exe missing from $(Split-Path $zip -Leaf)" }

        if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
        Move-Item -LiteralPath $pgRoot -Destination $stage
        if ((Get-PgVersion $stage) -ne $new) { throw "The downloaded binaries report $(Get-PgVersion $stage), expected $new" }

        # same top-level layout as before (installed systems usually have no pgAdmin 4 / StackBuilder)
        foreach ($d in Get-ChildItem -LiteralPath $stage -Directory) {
            if (-not (Test-Path -LiteralPath (Join-Path $RuntimeDir $d.Name))) {
                Write-Host "  leaving out $($d.Name) (not in the current runtime)"
                Remove-Item -LiteralPath $d.FullName -Recurse -Force
            }
        }

        # third-party extensions of the old runtime (TimescaleDB included; same major only)
        if ($new.Major -eq $old.Major) {
            $extOld = Join-Path $RuntimeDir 'share\extension'
            foreach ($ctl in Get-ChildItem -LiteralPath $extOld -Filter '*.control') {
                if (Test-Path -LiteralPath (Join-Path $stage "share\extension\$($ctl.Name)")) { continue }
                $name = $ctl.BaseName
                $mod = (Select-String -LiteralPath $ctl.FullName -Pattern "module_pathname\s*=\s*'\`$libdir/([^']+)'" | Select-Object -First 1)
                $prefixes = @($name) + $(if ($mod) { ($mod.Matches[0].Groups[1].Value -replace '-\d+(\.\d+)*$', '') } else { @() }) | Select-Object -Unique
                $n = 0
                foreach ($f in Get-ChildItem -LiteralPath $extOld -File | Where-Object { $_.Name -eq $ctl.Name -or $_.Name -like "$name--*.sql" }) {
                    Copy-Item -LiteralPath $f.FullName -Destination (Join-Path $stage "share\extension\$($f.Name)") -Force; $n++
                }
                foreach ($p in $prefixes) {
                    foreach ($f in Get-ChildItem -LiteralPath (Join-Path $RuntimeDir 'lib') -File -Filter "$p*.dll") {
                        if (-not (Test-Path -LiteralPath (Join-Path $stage "lib\$($f.Name)"))) { Copy-Item -LiteralPath $f.FullName -Destination (Join-Path $stage "lib\$($f.Name)"); $n++ }
                    }
                    foreach ($f in Get-ChildItem -LiteralPath (Join-Path $RuntimeDir 'bin') -File -Filter "$p*.exe") {
                        if (-not (Test-Path -LiteralPath (Join-Path $stage "bin\$($f.Name)"))) { Copy-Item -LiteralPath $f.FullName -Destination (Join-Path $stage "bin\$($f.Name)"); $n++ }
                    }
                }
                Write-Host "  keeping extension $name ($n files)"
            }
        }
        elseif ($useTs -eq $false -and $oldTs) { Write-Warning 'TimescaleDB is not carried over to a new major version without a matching build.' }

        if ($updateTs) { Install-Timescale $tsRoot $stage $null }

        if (-not $SkipSelfTest) {
            Write-Host 'Self-test: initdb + start + CREATE EXTENSION with the new runtime ...'
            $r = Test-PgCluster $stage ([bool](Get-TsVersion $stage))
            Write-Host "Self-test passed ($r)."
        }

        # --- swap the folders ------------------------------------------------------------------
        if (Test-Path -LiteralPath $backupDir) { Remove-Item -LiteralPath $backupDir -Recurse -Force }
        Rename-Item -LiteralPath $RuntimeDir -NewName (Split-Path $backupDir -Leaf)   # fails if a file is locked
        try { Rename-Item -LiteralPath $stage -NewName (Split-Path $RuntimeDir -Leaf) }
        catch {
            Write-Warning "Could not move the new runtime in place, restoring the old one: $_"
            Rename-Item -LiteralPath $backupDir -NewName (Split-Path $RuntimeDir -Leaf)
            throw
        }
    }
    else {
        # --- PostgreSQL is current: add the new TimescaleDB in place ----------------------------
        Install-Timescale $tsRoot $RuntimeDir $log
        if (-not $SkipSelfTest) {
            Write-Host 'Self-test: initdb + start + CREATE EXTENSION timescaledb ...'
            $r = Test-PgCluster $RuntimeDir $true
            Write-Host "Self-test passed (timescaledb $r)."
        }
    }
}
catch {
    if ($log.moved.Count -or $log.added.Count) {
        Write-Warning "Update failed, restoring the previous files: $_"
        foreach ($a in $log.added) { Remove-Item -LiteralPath $a -Force -ErrorAction SilentlyContinue }
        foreach ($m in $log.moved) { Remove-Item -LiteralPath $m.dest -Force -ErrorAction SilentlyContinue; Move-Item -LiteralPath $m.backup -Destination $m.dest -Force }
        Remove-Item -LiteralPath $backupDir -Recurse -Force -ErrorAction SilentlyContinue
    }
    throw
}
finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force -ErrorAction SilentlyContinue }
    if (Test-Path -LiteralPath $work) { Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue }
}

if (Test-Path -LiteralPath $backupDir) {
    if ($KeepBackup) { Write-Host "Previous files kept at $backupDir" }
    else { Remove-Item -LiteralPath $backupDir -Recurse -Force }
}

$nowPg = Get-PgVersion $RuntimeDir
$nowTs = Get-TsVersion $RuntimeDir
Write-Host ''
if ($updatePg) { Write-Host "PostgreSQL updated: $old -> $nowPg" -ForegroundColor Green } else { Write-Host "PostgreSQL unchanged: $nowPg (already the latest $MajorVersion.x)" -ForegroundColor Green }
if ($oldTs -or $nowTs) {
    if ($updateTs) { Write-Host "TimescaleDB updated: $oldTs -> $nowTs" -ForegroundColor Green } else { Write-Host "TimescaleDB unchanged: $nowTs" -ForegroundColor Green }
}
if ($updateTs) {
    Write-Host ''
    Write-Host 'After JSON_SCADA_postgresql starts, update the extension in each database that uses it, e.g.:' -ForegroundColor Yellow
    Write-Host "  `"$RuntimeDir\bin\psql.exe`" -X -h 127.0.0.1 -U postgres -d json_scada -c `"ALTER EXTENSION timescaledb UPDATE;`"" -ForegroundColor Yellow
}
