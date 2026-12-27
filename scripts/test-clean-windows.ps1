#requires -Version 5.1
# Run in a disposable Windows 11 x64 guest from a local folder containing
# this script and the setup .exe, .json and .sha256 from the same build.
[CmdletBinding()]
param([switch]$Install)

$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$os = Get-CimInstance Win32_OperatingSystem
if ($os.ProductType -ne 1 -or [int]$os.BuildNumber -lt 22000 -or
    $env:PROCESSOR_ARCHITECTURE -ne 'AMD64') { throw 'Requires Windows 11 x64 and 64-bit PowerShell.' }
$principal = [Security.Principal.WindowsPrincipal]::new([Security.Principal.WindowsIdentity]::GetCurrent())
if ($principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'Use a non-elevated account.' }
function Assert-Disconnected {
    $active = Get-CimInstance Win32_NetworkAdapter -Filter 'NetConnectionStatus=2'
    $addressed = Get-CimInstance Win32_NetworkAdapterConfiguration -Filter 'IPEnabled=True'
    if ($active -or ($addressed | Where-Object { $_.IPAddress })) { throw 'Disconnect all guest network adapters first.' }
}
function Get-WebViewVersion {
    $subkey = 'Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
    foreach ($path in "HKLM:\SOFTWARE\WOW6432Node\$subkey", "HKCU:\Software\$subkey") {
        $version = Get-ItemPropertyValue -LiteralPath $path -Name pv -ErrorAction SilentlyContinue
        if ($version -and $version -ne '0.0.0.0') { return $version }
    }
}
function Invoke-CheckedProgram($Path, $Arguments) {
    $process = Start-Process -FilePath $Path -ArgumentList $Arguments -WindowStyle Hidden -Wait -PassThru
    if ($process.ExitCode -ne 0) { throw "Failed with exit code $($process.ExitCode)" }
}
$problems = @()
if (Get-WebViewVersion) { $problems += 'WebView2 is registered' }
foreach ($root in $env:ProgramFiles, ${env:ProgramFiles(x86)}, $env:LOCALAPPDATA) {
    if (Test-Path "$root\Microsoft\EdgeWebView\Application\*\msedgewebview2.exe") {
        $problems += 'WebView2 runtime files already exist'
        break
    }
}
try { Assert-Disconnected } catch { $problems += $_.Exception.Message }
$dest = Join-Path $env:LOCALAPPDATA 'Programs\Family Vault'
$shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'Family Vault.lnk'
$registration = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\GreatSage.FamilyVault'
if ((Test-Path $dest) -or (Test-Path $shortcut) -or (Test-Path $registration)) { $problems += 'Existing Family Vault installation' }
if ($problems.Count) { throw ($problems -join '. ') }
if (!$Install) { Write-Host 'Preflight passed. Use -Install in this disposable guest to run the test.'; return }

$setups = @(Get-ChildItem -LiteralPath $PSScriptRoot -Filter 'FamilyVault-*-windows-x64-offline*.exe' -File)
if ($setups.Count -ne 1) { throw 'Place exactly one setup build beside this script.' }
$setup = $setups[0]
$base = Join-Path $PSScriptRoot $setup.BaseName
$actual = (Get-FileHash -LiteralPath $setup.FullName).Hash
if ($actual -ne ((Get-Content -LiteralPath "$base.sha256" -Raw) -split '\s+')[0]) { throw 'Installer checksum mismatch' }
$pin = (Get-FileHash -LiteralPath "$base.json").Hash
$manifest = Get-Content -Raw -LiteralPath "$base.json" | ConvertFrom-Json
Assert-Disconnected
Invoke-CheckedProgram $setup.FullName '/S'
Assert-Disconnected
$version = Get-WebViewVersion
if (!$version) { throw 'WebView2 registration missing after setup' }
$app = Join-Path $dest 'FamilyVault.exe'
Invoke-CheckedProgram $app '--check-webview'
Invoke-CheckedProgram $app "--verify-package $pin"
if ((Get-ItemPropertyValue -LiteralPath $registration -Name InstallLocation) -ne $dest) { throw 'Wrong installation directory' }
$link = (New-Object -ComObject WScript.Shell).CreateShortcut($shortcut)
if ($link.TargetPath -ne $app) { throw 'Start menu shortcut failed' }
if ($manifest.PSObject.Properties['signer'] -and $manifest.signer) {
    foreach ($file in $app,$setup.FullName) {
        if ((Get-AuthenticodeSignature -LiteralPath $file).SignerCertificate.Thumbprint -ne $manifest.signer) { throw 'Signer mismatch' }
    }
}
Invoke-CheckedProgram (Join-Path $dest 'Uninstall.exe') '/S'
Assert-Disconnected
if ((Test-Path $dest) -or (Test-Path $registration) -or (Test-Path $shortcut) -or !(Get-WebViewVersion)) { throw 'Unexpected uninstall result' }
[ordered]@{
    passed = $true
    build = $os.BuildNumber
    revision = $manifest.revision
    setupSHA256 = $actual
    webViewBefore = 'absent'
    webViewAfter = $version
    completedUtc = [DateTime]::UtcNow.ToString('o')
} | ConvertTo-Json | Tee-Object -FilePath (Join-Path $PSScriptRoot 'offline-result.json')
