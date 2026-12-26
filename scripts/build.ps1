$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
try {
    if (!(Test-Path native/libsodium.dll) -or !(Test-Path native/e_sqlcipher.dll)) {
        & ./scripts/native.ps1
    }
    Push-Location frontend
    try {
        npm ci --no-audit --no-fund
        if ($LASTEXITCODE) { throw 'Frontend install failed' }
        npm test
        if ($LASTEXITCODE) { throw "Frontend tests failed" }
        npm run build
        if ($LASTEXITCODE) { throw 'Frontend build failed' }
    } finally { Pop-Location }
    $env:CGO_ENABLED = '1'
    go test ./...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    go build -trimpath -tags desktop,production -ldflags '-s -w -H windowsgui' -o bin/FamilyVault.exe .
    if ($LASTEXITCODE) { throw 'Build failed' }
    Copy-Item -Path native/*.dll -Destination bin/
} finally { Pop-Location }
