# Stage an explicit list in a fresh directory. Never package bin/ recursively.
[CmdletBinding()]
param(
    [Parameter(Mandatory)][string]$Stage,
    [Security.Cryptography.X509Certificates.X509Certificate2]$Certificate,
    [switch]$TestSigning,
    [string]$TimestampServer
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $env:CGO_ENABLED = '1'
    if (!$env:CC) { $env:CC = 'gcc' }
    $config = Get-Content -Raw packaging/windows.json | ConvertFrom-Json
    $crt = Get-Content -Raw internal/wincrt/files.json | ConvertFrom-Json
    $models = Get-Content -Raw internal/faces/assets.json | ConvertFrom-Json
    $cache = (Resolve-Path build/offline/cache).Path
    if ((go env GOVERSION) -ne $config.go -or (node --version) -ne $config.node -or
        (npm --version) -ne $config.npm -or (& $env:CC -dumpfullversion) -ne $config.gcc -or
        (go env GOARCH) -ne 'amd64') { throw 'Use the pinned Windows x64 toolchain in packaging/windows.json.' }
    if ((Get-Content -Raw frontend/package.json | ConvertFrom-Json).version -ne $config.version) { throw 'Release version mismatch' }
    $stageDir = New-Item -ItemType Directory -Path $Stage
    $Stage = $stageDir.FullName
    $tags = 'desktop,production,offline'
    $app = Join-Path $Stage 'FamilyVault.exe'
    go build -trimpath -tags $tags -ldflags '-s -w -H windowsgui' -o $app .
    if ($LASTEXITCODE) { throw 'Offline build failed' }

    $buildInfo = go version -m $app
    $revision = git rev-parse HEAD
    if ($LASTEXITCODE -or !($buildInfo -match "vcs.revision=$revision") -or !($buildInfo -match 'vcs.modified=false')) {
        throw 'The staged executable must identify the clean checkout being packaged.'
    }
    $signer = $null
    if ($Certificate) {
        . ./scripts/sign.ps1
        Set-VaultSignature -Path $app -Certificate $Certificate -TestSigning:$TestSigning -TimestampServer $TimestampServer
        $signer = $Certificate.Thumbprint
    }

    function Copy-PinnedFile($File, $From) {
        if ($File.name -notmatch '^[A-Za-z0-9_-]+[.][A-Za-z0-9]+$') { throw 'Invalid asset name' }
        $dest = Join-Path $Stage $File.name
        Copy-Item -LiteralPath (Join-Path $From $File.name) -Destination $dest
        if ((Get-FileHash -LiteralPath $dest).Hash -ne $File.sha256) { throw "Mismatch for $($File.name)" }
    }
    foreach ($file in $config.storage + $models.assets) { Copy-PinnedFile $file native }
    foreach ($file in $crt.storage + $crt.inference) { Copy-PinnedFile $file $cache }
    Copy-Item internal/faces/assets.json (Join-Path $Stage 'face-assets.json')

    $notices = Join-Path $Stage 'NOTICES.txt'
    'Family Vault | Third-party notices' | Set-Content -LiteralPath $notices -Encoding utf8NoBOM
    function Add-Notice($Label, $Path) {
        $text = Get-Content -LiteralPath $Path -Raw
        if (!$text.Trim()) { throw "Missing license for $Label" }
        "`n--- $Label ---`n$text" | Add-Content -LiteralPath $notices -Encoding utf8NoBOM
    }
    Add-Notice "Go $($config.go)" (Join-Path (go env GOROOT) 'LICENSE')
    $modules = go list -deps -tags $tags -f '{{if .Module}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}' .
    if ($LASTEXITCODE) { throw 'Cannot list production modules' }
    foreach ($line in ($modules | Sort-Object -Unique)) {
        $module, $version, $dir = $line.Split('|')
        if (!$version) { continue }
        $license = Get-ChildItem -LiteralPath $dir -File | Where-Object Name -Match '^LICENSE(\.txt)?$' | Select-Object -First 1
        if (!$license) { throw "Missing license for $module" }
        Add-Notice "$module $version" $license.FullName
        if ($module -eq 'github.com/wailsapp/go-webview2') { Add-Notice 'WebView loader' (Join-Path $dir 'webviewloader/LICENSE') }
    }
    foreach ($lib in 'react','react-dom','scheduler','lucide-react','@fontsource-variable/manrope','@fontsource-variable/newsreader') {
        $dir = "frontend/node_modules/$lib"
        $version = (Get-Content -Raw "$dir/package.json" | ConvertFrom-Json).version
        Add-Notice "$lib $version" "$dir/LICENSE"
    }
    $zip = [IO.Compression.ZipFile]::OpenRead((Join-Path $cache 'libsodium.zip'))
    try {
        $reader = [IO.StreamReader]::new($zip.GetEntry('LICENSE').Open())
        try { "`n--- libsodium 1.0.23 ---`n$($reader.ReadToEnd())" | Add-Content -LiteralPath $notices } finally { $reader.Dispose() }
    } finally { $zip.Dispose() }
    Add-Notice 'SQLCipher 4.5.2' (Join-Path $cache 'SQLCipher-LICENSE.txt')
    Add-Notice 'LibTomCrypt' (Join-Path $cache 'LibTomCrypt-LICENSE.txt')
    Add-Notice 'SQLitePCLRaw.lib.e_sqlcipher 2.1.11 | Copyright 2014-2024 SourceGear, LLC' 'native/face_recognition_sface-LICENSE.txt'
    Add-Notice "NSIS $($config.nsis)" (Join-Path (Split-Path $Stage) "nsis-$($config.nsis)/COPYING")
    @(
        'See the adjacent license files and third-party notices for ONNX Runtime, YuNet and SFace.'
        'Microsoft Visual C++ runtime components and Microsoft Edge WebView2 Runtime are subject to their respective Microsoft terms.'
    ) | Add-Content -LiteralPath $notices

    $files = @(foreach ($file in Get-ChildItem -LiteralPath $Stage -File | Sort-Object Name) {
        [ordered]@{ name = $file.Name; bytes = $file.Length; sha256 = (Get-FileHash -LiteralPath $file.FullName).Hash }
    })
    [ordered]@{
        product = 'Family Vault'; version = $config.version; target = 'windows-amd64'
        signer = $signer; testSigning = [bool]$TestSigning
        revision = $revision; modelPipeline = $models.pipeline; crt = $crt.version
        webView2InstallerSHA256 = ($config.downloads | Where-Object name -EQ 'WebView2.exe').sha256
        files = $files
    } | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath (Join-Path $Stage 'release.json') -Encoding utf8NoBOM
} finally { Pop-Location }
