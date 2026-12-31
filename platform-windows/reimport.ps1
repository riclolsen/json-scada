# Imports into a collection that the running processes write to (called by
# import_project.bat for processInstances and realtimeData).
#
# The running processes recreate their own records (process instances, system
# tags) right after the collections are emptied. The records of the project are
# deleted by their unique keys immediately before importing them, so that the
# import does not fail with duplicate keys. A process can still recreate a
# record between the delete and the import, so both are tried up to 30 times.
# The file is imported in small parts, the system tags first: a long file takes
# seconds to import, enough for some process to recreate a tag every time.
# If a part fails 30 times, the others are still imported and the exit code is 1.
param(
  [Parameter(Mandatory)][string]$MongoImport,
  [Parameter(Mandatory)][string]$Uri,
  [Parameter(Mandatory)][string]$Database,
  [Parameter(Mandatory)][string]$Collection,
  [Parameter(Mandatory)][string]$File,
  [Parameter(Mandatory)][string]$Keys
)
$ErrorActionPreference = 'Stop'

$system = New-Object System.Collections.Generic.List[string]
$others = New-Object System.Collections.Generic.List[string]
foreach ($line in [IO.File]::ReadLines((Resolve-Path -LiteralPath $File).Path)) {
  if ($line.Contains('"tag":"_System.')) { $system.Add($line) }
  elseif ($line.Trim()) { $others.Add($line) }
}

$part = Join-Path (Get-Location).Path "$Collection.part"
$ErrorActionPreference = 'Continue' # mongoimport logs to stderr
$failed = $false
try {
  foreach ($group in @(@{ lines = $system; size = 20 }, @{ lines = $others; size = 500 })) {
    for ($i = 0; $i -lt $group.lines.Count; $i += $group.size) {
      $n = [Math]::Min($group.size, $group.lines.Count - $i)
      # UTF-8 without BOM
      [IO.File]::WriteAllLines($part, $group.lines.GetRange($i, $n))
      $done = $false
      for ($try = 0; $try -lt 30 -and -not $done; $try++) {
        & $MongoImport --uri $Uri --db $Database --collection $Collection --mode=delete "--upsertFields=$Keys" --file $part
        & $MongoImport --uri $Uri --db $Database --collection $Collection --mode=upsert --file $part
        $done = $LASTEXITCODE -eq 0
      }
      if (-not $done) { $failed = $true }
    }
  }
} finally {
  Remove-Item -LiteralPath $part -ErrorAction SilentlyContinue
}
if ($failed) { exit 1 }
exit 0
