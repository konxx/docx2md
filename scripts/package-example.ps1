param(
  [string]$PandocPath
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $root "dist"

if (-not (Test-Path $dist)) {
  throw "dist folder not found. Run scripts/build.ps1 first."
}

if ($PandocPath -and (Test-Path $PandocPath)) {
  Copy-Item $PandocPath (Join-Path $dist "pandoc.exe") -Force
  Write-Host "Copied pandoc.exe into dist."
} else {
  Write-Host "PandocPath not provided. Skip copying pandoc."
}

Write-Host "Files ready for distribution:"
Get-ChildItem $dist | Select-Object Name, Length
