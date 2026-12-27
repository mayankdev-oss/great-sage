# Build-machine provisioning only. Nothing here runs on the destination PC.
[CmdletBinding()]
param([string]$CrtDirectory = $env:FV_CRT_DIR)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $config = Get-Content -Raw packaging/windows.json | ConvertFrom-Json
    $crt = Get-Content -Raw internal/wincrt/files.json | ConvertFrom-Json
    $cache = New-Item -ItemType Directory -Force build/offline/cache
    function Assert-MicrosoftFile([string]$Path) {
        $signature = Get-AuthenticodeSignature -LiteralPath $Path
        if ($signature.Status -ne 'Valid' -or $signature.SignerCertificate.Subject -notlike 'CN=Microsoft*, O=Microsoft Corporation,*') {
            throw "Expected a Microsoft signature for $(Split-Path -Leaf $Path)"
        }
    }
    foreach ($file in $config.downloads) {
        $path = Join-Path $cache.FullName $file.name
        if (!(Test-Path -LiteralPath $path)) {
            $tmp = "$path.$([guid]::NewGuid()).partial"
            try {
                Invoke-WebRequest -Uri $file.url -OutFile $tmp
                if ((Get-FileHash -LiteralPath $tmp).Hash -ne $file.sha256) { throw "Download mismatch for $($file.name)" }
                Move-Item -LiteralPath $tmp -Destination $path
            } finally {
                if (Test-Path -LiteralPath $tmp) { Remove-Item -LiteralPath $tmp }
            }
        }
        if ((Get-FileHash -LiteralPath $path).Hash -ne $file.sha256) { throw "Cache mismatch for $($file.name)" }
    }
    Assert-MicrosoftFile (Join-Path $cache.FullName 'WebView2.exe')

    if (!$CrtDirectory) {
        $match = Get-Item "C:/Program Files*/Microsoft Visual Studio/*/*/VC/Redist/MSVC/$($crt.version)/x64/$($crt.directory)" -ErrorAction SilentlyContinue | Select-Object -First 1
        if (!$match) { throw "Set FV_CRT_DIR to the licensed x64 $($crt.directory) redistributable directory, version $($crt.version)." }
        $CrtDirectory = $match.FullName
    }
    foreach ($file in $crt.storage + $crt.inference) {
        $source = Join-Path $CrtDirectory $file.name
        if ((Get-FileHash -LiteralPath $source).Hash -ne $file.sha256) { throw "Wrong CRT version for $($file.name)" }
        Assert-MicrosoftFile $source
        Copy-Item -LiteralPath $source -Destination $cache.FullName -Force
    }
    if (!(Test-Path native/libsodium.dll) -or !(Test-Path native/e_sqlcipher.dll)) { & ./scripts/native.ps1 }
    & ./scripts/face-assets.ps1
    $models = Get-Content -Raw internal/faces/assets.json | ConvertFrom-Json
    foreach ($file in $config.storage + $models.assets) {
        if ((Get-FileHash -LiteralPath (Join-Path native $file.name)).Hash -ne $file.sha256) {
            throw "Unexpected native dependency $($file.name)"
        }
    }
    Write-Host 'Verified x64 dependencies, installer tools and offline WebView2 payload.'
} finally { Pop-Location }
