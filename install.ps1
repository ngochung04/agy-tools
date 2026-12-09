$ErrorActionPreference = "Stop"

# If running from a cloned repository, build/use local binary.
$LocalRoot = ""
if ($PSScriptRoot -and (Test-Path (Join-Path $PSScriptRoot "go.mod")) -and (Test-Path (Join-Path $PSScriptRoot "cmd\agy-composer"))) {
  $LocalRoot = $PSScriptRoot
}

if ($LocalRoot) {
  $Bin = Join-Path $LocalRoot "bin\agy-composer.exe"
  if (-not (Test-Path $Bin)) {
    $GoCmd = Get-Command go -ErrorAction SilentlyContinue
    if (-not $GoCmd) {
      Write-Error "bin\agy-composer.exe not found and 'go' is not installed."
      exit 1
    }
    Write-Host "Building agy-composer Go binary..."
    Push-Location $LocalRoot
    try {
      & $GoCmd.Source build -trimpath -ldflags="-s -w" -o $Bin ./cmd/agy-composer
      if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
    } finally {
      Pop-Location
    }
  }
  & $Bin install @args
  exit $LASTEXITCODE
}

$ArchRaw = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString().ToLowerInvariant()
switch ($ArchRaw) {
  "x64"   { $Arch = "amd64" }
  "arm64" { $Arch = "arm64" }
  default {
    Write-Error "Unsupported Windows architecture: $ArchRaw (expected amd64 or arm64)."
    exit 1
  }
}

$Repo = if ($env:AGY_COMPOSER_REPO) { $env:AGY_COMPOSER_REPO } else { "ngochung04/agy-tools" }
$Asset = "agy-composer-windows-$Arch.exe"
$Url = if ($env:AGY_COMPOSER_VERSION) {
  "https://github.com/$Repo/releases/download/$($env:AGY_COMPOSER_VERSION)/$Asset"
} else {
  "https://github.com/$Repo/releases/latest/download/$Asset"
}

$TmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("agy-composer-" + [System.Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Force -Path $TmpDir | Out-Null
$TmpBin = Join-Path $TmpDir $Asset

try {
  Write-Host "Downloading $Asset from $Url..."
  Invoke-WebRequest -Uri $Url -OutFile $TmpBin -UseBasicParsing
  & $TmpBin install @args
  if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
  Remove-Item -Recurse -Force -ErrorAction SilentlyContinue $TmpDir
}
