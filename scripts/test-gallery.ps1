# Run after build.ps1. Go's test executable needs the verified DLLs beside it.
$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try {
    go test -c -tags 'desktop,production,gallerysmoke' -o bin/Gallery.test.exe .
    if ($LASTEXITCODE) { throw 'Gallery test build failed' }
    & ./bin/Gallery.test.exe '-test.run' '^TestNativeGalleryBridge$' '-test.v' '-test.timeout' '45s'
    if ($LASTEXITCODE) { throw 'Gallery bridge test failed' }
} finally { Pop-Location }
