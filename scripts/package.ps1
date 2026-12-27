#requires -Version 7.2
[CmdletBinding(DefaultParameterSetName='Unsigned')]
param(
    [Parameter(Mandatory,ParameterSetName='Test')][switch]$TestSigning,
    [Parameter(Mandatory,ParameterSetName='Release')][ValidatePattern('^[0-9a-fA-F]{40}$')][string]$Thumbprint,
    [Parameter(Mandatory,ParameterSetName='Release')][string]$TimestampServer
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Push-Location (Join-Path $PSScriptRoot '..')
$certificate = $null
try {
    . ./scripts/sign.ps1
    $suffix = ''
    if ($TestSigning) {
        $certificate = New-TestSigner
        $suffix = '-test-signed'
    } elseif ($Thumbprint) {
        $certificate = Get-Item -LiteralPath "Cert:/CurrentUser/My/$Thumbprint"
        if (!$certificate.HasPrivateKey) { throw 'The signing certificate requires an accessible private key.' }
        $suffix = '-signed'
    }
    $signing = @{ Certificate = $certificate; TestSigning = $TestSigning; TimestampServer = $TimestampServer }
    $dirty = git status --porcelain --untracked-files=normal
    if ($LASTEXITCODE -or $dirty) { throw 'Build the release from a clean commit so the embedded revision identifies the sources.' }
    & ./scripts/installer-assets.ps1
    & ./scripts/build.ps1
    $config = Get-Content -Raw packaging/windows.json | ConvertFrom-Json
    $cache = (Resolve-Path build/offline/cache).Path
    $work = (New-Item -ItemType Directory -Path "build/offline/$([guid]::NewGuid())").FullName
    Expand-Archive -LiteralPath (Join-Path $cache 'nsis.zip') -DestinationPath $work
    $compiler = Join-Path $work "nsis-$($config.nsis)/Bin/makensis.exe"
    $stage = Join-Path $work 'payload'
    & ./scripts/stage-release.ps1 -Stage $stage @signing
    $release = Join-Path $stage 'release.json'
    $pin = (Get-FileHash $release).Hash
    $manifest = Get-Content -Raw $release | ConvertFrom-Json
    $names = @($manifest.files.name) + 'release.json'
    $list = Join-Path $work 'files.nsh'
    $lines = @(
        '!macro InstallPayload'
        foreach ($name in $names) {
            if ($name -notmatch '^[A-Za-z0-9_-]+[.][A-Za-z0-9]+$') { throw "Invalid filename $name" }
            'File "' + (Join-Path $stage $name) + '"'
        }
        '!macroend'
        '!macro RemovePayload'
        foreach ($name in $names) { 'Delete "$INSTDIR\' + $name + '"' }
        '!macroend'
    )
    $lines | Set-Content -LiteralPath $list -Encoding utf8BOM
    $size = [math]::Ceiling(($manifest.files | Measure-Object -Property bytes -Sum).Sum / 1KB)
    $webView = Join-Path $cache 'WebView2.exe'
    if ((Get-FileHash $webView).Hash -ne $manifest.webView2InstallerSHA256) { throw 'WebView2 changed during build' }
    $base = "FamilyVault-$($config.version)-windows-x64-offline$suffix"
    $setup = Join-Path $work "$base.exe"
    & $compiler /V2 /WX "/DOUTPUT=$setup" "/DFILE_LIST=$list" "/DVERSION=$($config.version)" "/DSIZE_KB=$size" "/DPIN=$pin" "/DWEBVIEW=$webView" packaging/FamilyVault.nsi
    if ($LASTEXITCODE -or !(Test-Path -LiteralPath $setup)) { throw 'Setup compilation failed' }
    if ($certificate) { Set-VaultSignature -Path $setup @signing }
    $hash = (Get-FileHash $setup).Hash
    Copy-Item -LiteralPath $setup -Destination "bin/$base.exe" -Force
    Copy-Item -LiteralPath $release -Destination "bin/$base.json" -Force
    "$hash  $base.exe" | Set-Content "bin/$base.sha256" -Encoding ascii
    Write-Host "Built bin/$base.exe ($hash)"
} finally {
    if ($certificate) { $certificate.Dispose() }
    Pop-Location
}
