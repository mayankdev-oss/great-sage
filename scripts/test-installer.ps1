#requires -Version 7.2
# This test always uses an isolated /D= folder with no Start menu or registry
# changes. Require an existing WebView2 runtime to avoid installing shared software.
[CmdletBinding()]
param([ValidateSet('unsigned','signed','test-signed')][string]$Variant = 'unsigned')
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Push-Location (Join-Path $PSScriptRoot '..')
$oldTest = $env:FV_FACE_TEST
try {
    $config = Get-Content -Raw packaging/windows.json | ConvertFrom-Json
    $base = "FamilyVault-$($config.version)-windows-x64-offline"
    if ($Variant -ne 'unsigned') { $base += "-$Variant" }
    $setup = (Resolve-Path "bin/$base.exe").Path
    $expected = ((Get-Content -Raw "bin/$base.sha256") -split ' ')[0]
    if ((Get-FileHash $setup).Hash -ne $expected) { throw 'Setup hash mismatch' }
    $pin = (Get-FileHash "bin/$base.json").Hash
    $dest = Join-Path (Resolve-Path build/offline).Path "Test install $([guid]::NewGuid())"
    $app = Join-Path $dest 'FamilyVault.exe'
    function Assert-ExitCode([string]$Exe, [string]$Arguments, [int]$ExpectedCode) {
        $process = Start-Process -WindowStyle Hidden -Wait -PassThru -FilePath $Exe -ArgumentList $Arguments
        if ($process.ExitCode -ne $ExpectedCode) { throw "Unexpected exit $($process.ExitCode) from $(Split-Path -Leaf $Exe), expected $ExpectedCode" }
    }
    $runtime = 'Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
    $versions = foreach ($key in @("HKLM:\SOFTWARE\WOW6432Node\$runtime", "HKCU:\Software\$runtime")) {
        Get-ItemPropertyValue -LiteralPath $key -Name pv -ErrorAction SilentlyContinue
    }
    if (!($versions | Where-Object { $_ -and $_ -ne '0.0.0.0' })) {
        throw 'Use a PC with WebView2 already installed for this isolated test.'
    }
    Assert-ExitCode $setup "/S /D=$dest" 0
    Assert-ExitCode $app "--verify-package $pin" 0
    $manifest = Get-Content -Raw "bin/$base.json" | ConvertFrom-Json
    if ($Variant -ne 'unsigned') {
        foreach ($file in $setup, $app) {
            $signature = Get-AuthenticodeSignature -LiteralPath $file
            if ($signature.SignerCertificate.Thumbprint -ne $manifest.signer) { throw 'Unexpected signer' }
            if ($Variant -eq 'signed' -and ($signature.Status -ne 'Valid' -or !$signature.TimeStamperCertificate)) {
                throw 'Release signature verification failed'
            }
        }
    }
    $expectedNames = @($manifest.files.name) + 'release.json','Uninstall.exe'
    $installed = Get-ChildItem -LiteralPath $dest -Force -Name
    if (Compare-Object $expectedNames $installed) { throw 'Unexpected install inventory' }
    Assert-ExitCode $setup "/S /D=$dest" 3
    Assert-ExitCode $app "--verify-package $pin" 0

    # Compile the hidden WebView2 probe alongside the installed DLLs. It uses
    # a temporary encrypted vault and only the models delivered by setup.
    $probe = Join-Path $dest 'Gallery.test.exe'
    $env:CGO_ENABLED = '1'
    $env:FV_FACE_TEST = '1'
    go test -c -tags 'desktop,production,offline,gallerysmoke' -o $probe .
    if ($LASTEXITCODE) { throw 'Cannot build offline integration test' }
    & $probe '-test.run' '^TestNativeGalleryBridge$' '-test.v' '-test.timeout' '60s'
    if ($LASTEXITCODE) { throw 'Installed library and model smoke test failed' }
    Remove-Item -LiteralPath $probe

    $model = (Get-Content -Raw internal/faces/assets.json | ConvertFrom-Json).assets[1].name
    Set-Content -LiteralPath (Join-Path $dest $model) -Value 'deliberately corrupted test copy'
    Assert-ExitCode $app "--verify-package $pin" 11
    $sentinel = Join-Path $dest 'keep-me.txt'
    Set-Content -LiteralPath $sentinel -Value 'not owned by setup'
    Assert-ExitCode (Join-Path $dest 'Uninstall.exe') '/S' 0
    $remaining = @(Get-ChildItem -LiteralPath $dest -Force -Name)
    if ($remaining.Count -ne 1 -or $remaining[0] -ne 'keep-me.txt' -or (Get-Content $sentinel) -ne 'not owned by setup') {
        throw 'Uninstall left product files or removed unrelated data'
    }
    Remove-Item -LiteralPath $sentinel
    [IO.Directory]::Delete($dest, $false)
    Write-Host 'Isolated install, collision handling, native playback, model checks and uninstall passed.'
} finally {
    $env:FV_FACE_TEST = $oldTest
    Pop-Location
}
