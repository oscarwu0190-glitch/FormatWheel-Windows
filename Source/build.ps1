# Requires Go 1.27.5 or compatible later Go SDK; Runtime shipped separately in ZIP.
$ErrorActionPreference = "Stop"
Set-Location -LiteralPath $PSScriptRoot
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
go build -buildvcs=false -trimpath -ldflags "-H windowsgui -s -w" -o "../FormatWheel-Windows.exe" .
if ($LASTEXITCODE -ne 0) { throw "Go build failed." }
