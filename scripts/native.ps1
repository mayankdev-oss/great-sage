# Fetch only pinned win-x64 assets. No package scripts run.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem
$destination = Join-Path $PSScriptRoot '../native'
New-Item -ItemType Directory -Force -Path $destination | Out-Null

function Install-VaultLibrary($package, $version, $hash, $library) {
    $archive = [IO.Path]::GetTempFileName()
    try {
        $url = "https://api.nuget.org/v3-flatcontainer/$package/$version/$package.$version.nupkg"
        Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $archive
        if ((Get-FileHash $archive -Algorithm SHA256).Hash -ne $hash) {
            throw "Unexpected archive for $package"
        }
        $zip = [IO.Compression.ZipFile]::OpenRead($archive)
        try {
            $entry = $zip.GetEntry("runtimes/win-x64/native/$library.dll")
            [IO.Compression.ZipFileExtensions]::ExtractToFile($entry, (Join-Path $destination "$library.dll"), $true)
        } finally { $zip.Dispose() }
    } finally { Remove-Item -LiteralPath $archive }
}

Install-VaultLibrary libsodium 1.0.23 A0D6370AA78C7FC5B6C9E791CF74AAA9CDEF2788E3CA0A9B4C1DB43785EC1ECE libsodium
Install-VaultLibrary sqlitepclraw.lib.e_sqlcipher 2.1.11 461EF5DD142784B44B22662F853DD5DE7A2D28E9C98E0165F26733D81A355696 e_sqlcipher
