param(
  [string]$AppName = "DocBridge"
)

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $root "dist"
$manifestSource = Join-Path $root "app.manifest"

function Resolve-GoExe {
  $command = Get-Command go -ErrorAction SilentlyContinue
  if ($command) {
    return $command.Source
  }

  $commonPath = "C:\Program Files\Go\bin\go.exe"
  if (Test-Path $commonPath) {
    return $commonPath
  }

  throw "Go not found. Install Go 1.22+ or add go.exe to PATH."
}

function Resolve-PandocExe {
  $command = Get-Command pandoc -ErrorAction SilentlyContinue
  if ($command) {
    return $command.Source
  }

  $commonPath = "C:\Program Files\Pandoc\pandoc.exe"
  if (Test-Path $commonPath) {
    return $commonPath
  }

  return $null
}

$goExe = Resolve-GoExe
$pandocExe = Resolve-PandocExe
$env:GOCACHE = Join-Path $root ".cache\go-build"
$env:GOMODCACHE = Join-Path $root ".cache\gomod"
$env:GOPATH = Join-Path $root ".cache\gopath"
New-Item -ItemType Directory -Force -Path $env:GOCACHE,$env:GOMODCACHE,$env:GOPATH | Out-Null

Write-Host "==> Clean output directory"
if (-not (Test-Path $dist)) {
  New-Item -ItemType Directory -Path $dist | Out-Null
}

Write-Host "==> Restore dependencies"
& $goExe mod tidy

Write-Host "==> Build application"
& $goExe build -ldflags "-H windowsgui -s -w" -o (Join-Path $dist "$AppName.exe") $root

if (Test-Path $manifestSource) {
  Write-Host "==> Copy app manifest"
  Copy-Item $manifestSource (Join-Path $dist "$AppName.exe.manifest") -Force
}

$bundledPandoc = Join-Path $root "tools\pandoc\pandoc.exe"
if (Test-Path $bundledPandoc) {
  Write-Host "==> Copy bundled pandoc"
  Copy-Item $bundledPandoc (Join-Path $dist "pandoc.exe") -Force
} elseif ($pandocExe) {
  Write-Host "==> Copy system pandoc"
  Copy-Item $pandocExe (Join-Path $dist "pandoc.exe") -Force
}

Write-Host "==> Done: $dist"
