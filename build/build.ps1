# Builds the Windows release into dist\ChainReaction.exe.
$ErrorActionPreference = 'Stop'

$saved = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $env:GOOS = 'windows'
    $env:GOARCH = 'amd64'
    $env:CGO_ENABLED = '0'
    go build -trimpath -ldflags '-s -w -H windowsgui' -o dist\ChainReaction.exe ./cmd/chainreaction
    if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
    Write-Host 'Built dist\ChainReaction.exe'
}
finally {
    $env:GOOS, $env:GOARCH, $env:CGO_ENABLED = $saved
    Pop-Location
}
