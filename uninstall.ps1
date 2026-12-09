$ErrorActionPreference = "Stop"

$LocalBin = if ($PSScriptRoot) { Join-Path $PSScriptRoot "bin\agy-composer.exe" } else { "" }
$InstalledBin = Join-Path $env:LOCALAPPDATA "agy-composer\bin\agy-composer.exe"

if ($LocalBin -and (Test-Path $LocalBin)) {
  & $LocalBin uninstall @args
} elseif (Test-Path $InstalledBin) {
  & $InstalledBin uninstall @args
} elseif (Get-Command agy-composer -ErrorAction SilentlyContinue) {
  & agy-composer uninstall @args
} else {
  Write-Error "agy-composer.exe not found."
  exit 1
}
