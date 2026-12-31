# Build a portable x64 Windows package with a verified local runtime.
# Run from a clean checkout with official Go and regular Python 3.13 x64.
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$version = (Get-Content -LiteralPath (Join-Path $root 'VERSION') -Raw).Trim()
if ($version -notmatch '^\d+\.\d+(\.\d+)?$') { throw 'Invalid VERSION format' }
$dist = Join-Path $root 'dist'
$stage = Join-Path $dist "FormatWheel-Windows-v$version"
$runtime = Join-Path $stage 'Runtime'
$package = Join-Path $dist "FormatWheel-Windows-v$version-Portable.zip"
if ((Test-Path -LiteralPath $stage) -or (Test-Path -LiteralPath $package)) { throw 'Build output already exists; use a fresh checkout.' }
New-Item -ItemType Directory -Path $runtime -Force | Out-Null
function Require-Hash([string]$path, [string]$expected) {
  if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash.ToLowerInvariant() -ne $expected) {
    throw "SHA-256 mismatch: $path"
  }
}

# Python.org 3.13.17 Windows embeddable x64 official release checksum:
# https://www.python.org/downloads/release/python-31317/
$embed = Join-Path $dist 'python-3.13.17-embed-amd64.zip'
Invoke-WebRequest -Uri 'https://www.python.org/ftp/python/3.13.17/python-3.13.17-embed-amd64.zip' -OutFile $embed
Require-Hash $embed '9e35319bffedab8b36ad44d8f377cb4f1733bcec257a0b6d04d94f01486ddb38'
Expand-Archive -LiteralPath $embed -DestinationPath $runtime
@('python313.zip','.','Lib/site-packages','import site') | Set-Content -LiteralPath (Join-Path $runtime 'python313._pth') -Encoding ascii
python -m pip install --disable-pip-version-check --no-deps --require-hashes --only-binary=:all: --index-url https://pypi.org/simple --target (Join-Path $runtime 'Lib/site-packages') -r (Join-Path $root 'requirements-runtime-win64.lock')
if ($LASTEXITCODE -ne 0) { throw 'Pinned Python wheel installation failed' }
$source = Join-Path $root 'Source'
foreach ($name in @('helper.py','more_helper.py','v07_helper.py','v09_helper.py','install_heic.py')) {
  Copy-Item -LiteralPath (Join-Path $source $name) -Destination $runtime
}
$model = Join-Path $runtime 'u2netp.onnx'
Invoke-WebRequest -Uri 'https://github.com/danielgatis/rembg/releases/download/v0.0.0/u2netp.onnx' -OutFile $model
Require-Hash $model '309c8469258dda742793dce0ebea8e6dd393174f89934733ecc8b14c76f4ddd8'
& (Join-Path $runtime 'python.exe') -c 'import PIL, onnxruntime, numpy, pypdf, pypdfium2, openpyxl, yaml, tomli_w, zxingcpp, pdfplumber, pptx'
if ($LASTEXITCODE -ne 0) { throw 'Embedded Python runtime imports failed' }

# Test on a real Windows runner, with an integration test executable placed next
# to Runtime so the actual model and converters are exercised.
$testexe = Join-Path $stage 'FormatWheel.Tests.exe'
$app = Join-Path $stage 'FormatWheel-Windows.exe'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
Push-Location $source
try {
  go test -buildvcs=false ./...
  if ($LASTEXITCODE -ne 0) { throw 'Go tests failed' }
  go test -buildvcs=false -c -o $testexe
  if ($LASTEXITCODE -ne 0) { throw 'Integration test build failed' }
  $testOutput = & $testexe '-test.run' 'TestWorkflowRealRuntimeIfAvailable|TestStructuredWorkflowRealRuntimeIfAvailable' '-test.v' 2>&1
  $testExit = $LASTEXITCODE
  $testOutput | Write-Output
  if ($testExit -ne 0 -or ($testOutput -match '--- SKIP:')) { throw 'Real Runtime integration tests failed or were skipped' }
  go build -buildvcs=false -trimpath -ldflags '-H windowsgui -s -w' -o $app .
  if ($LASTEXITCODE -ne 0) { throw 'Windows build failed' }
} finally { Pop-Location }
Remove-Item -LiteralPath $testexe
Copy-Item -LiteralPath (Join-Path $root 'Licenses') -Destination $stage -Recurse
Copy-Item -LiteralPath $source -Destination $stage -Recurse
foreach ($name in @('README.md','README.zh-TW.md','RUNTIME.md','LICENSE','CHANGELOG.md','requirements-runtime.txt','requirements-runtime-win64.lock','VERSION')) {
  Copy-Item -LiteralPath (Join-Path $root $name) -Destination $stage
}
Copy-Item -LiteralPath (Join-Path $source 'Install-HEIC.cmd') -Destination $stage
"$((Get-FileHash -LiteralPath $app -Algorithm SHA256).Hash.ToLowerInvariant())  FormatWheel-Windows.exe" | Set-Content -LiteralPath (Join-Path $stage 'SHA256.txt') -Encoding ascii
Compress-Archive -Path (Join-Path $stage '*') -DestinationPath $package -CompressionLevel Optimal
"$((Get-FileHash -LiteralPath $package -Algorithm SHA256).Hash.ToLowerInvariant())  $([IO.Path]::GetFileName($package))" | Set-Content -LiteralPath "$package.sha256" -Encoding ascii
