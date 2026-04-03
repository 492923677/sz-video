param(
  [ValidateSet("amd64", "arm64")]
  [string]$Arch = "amd64",
  [string]$OutputRoot = ".\release"
)

$ErrorActionPreference = "Stop"

$projectRoot = Split-Path -Parent $PSScriptRoot
$releaseDir = Join-Path $projectRoot $OutputRoot
$targetDir = Join-Path $releaseDir "linux-$Arch"
$binaryName = "video-server"
$binaryPath = Join-Path $targetDir $binaryName

Write-Host "Preparing Linux bundle in $targetDir"

if (Test-Path $targetDir) {
  Remove-Item -LiteralPath $targetDir -Recurse -Force
}

New-Item -ItemType Directory -Path $targetDir | Out-Null
New-Item -ItemType Directory -Path (Join-Path $targetDir "data") | Out-Null

$env:GOOS = "linux"
$env:GOARCH = $Arch
$env:CGO_ENABLED = "0"

Push-Location $projectRoot
try {
  go build -o $binaryPath .\cmd\api
}
finally {
  Pop-Location
}

Copy-Item -LiteralPath (Join-Path $projectRoot ".env.example") -Destination (Join-Path $targetDir ".env.example")
Copy-Item -LiteralPath (Join-Path $projectRoot "README.md") -Destination (Join-Path $targetDir "README.md")
Copy-Item -LiteralPath (Join-Path $projectRoot "deploy\ecosystem.config.cjs") -Destination (Join-Path $targetDir "ecosystem.config.cjs")

if (Test-Path (Join-Path $projectRoot ".env")) {
  Copy-Item -LiteralPath (Join-Path $projectRoot ".env") -Destination (Join-Path $targetDir ".env")
}

if (Test-Path (Join-Path $projectRoot "data\dev.db")) {
  Copy-Item -LiteralPath (Join-Path $projectRoot "data\dev.db") -Destination (Join-Path $targetDir "data\dev.db")
}

Write-Host ""
Write-Host "Build completed:"
Write-Host "  Binary: $binaryPath"
Write-Host "  Bundle: $targetDir"
Write-Host ""
Write-Host "Upload the whole folder to Linux, then run:"
Write-Host "  chmod +x ./$binaryName"
Write-Host "  pm2 start ecosystem.config.cjs"
