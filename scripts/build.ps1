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
    # Wails loads the window icon from resource ID 3.
    windres --input packaging/FamilyVault.rc --include-dir packaging --output-format=coff --target=pe-x86-64 --output familyvault_windows_amd64.syso
    if ($LASTEXITCODE) { throw 'Windows icon compilation failed' }
    go test ./...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    go build -trimpath -tags desktop,production -ldflags '-s -w -H windowsgui' -o bin/FamilyVault.exe .
    if ($LASTEXITCODE) { throw 'Build failed' }
    Copy-Item -Path native/libsodium.dll,native/e_sqlcipher.dll -Destination bin/
    $manifest = Get-Content -Raw internal/faces/assets.json | ConvertFrom-Json
    $ready = $true
    foreach ($asset in $manifest.assets) {
        $path = Join-Path native $asset.name
        if (!(Test-Path $path) -or (Get-FileHash $path).Hash -ne $asset.sha256) { $ready = $false }
    }
    if ($ready) {
        foreach ($asset in $manifest.assets) { Copy-Item (Join-Path native $asset.name) bin/ }
        Copy-Item internal/faces/assets.json bin/face-assets.json
    } else { Write-Warning 'Optional face assets unavailable. Run scripts/face-assets.ps1 before building to include them.' }
} finally { Pop-Location }
