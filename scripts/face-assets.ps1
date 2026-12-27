# Optional build-time provisioning. The desktop has no downloader.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem
$manifest = Get-Content -Raw (Join-Path $PSScriptRoot '../internal/faces/assets.json') | ConvertFrom-Json
$destination = Join-Path $PSScriptRoot '../native'
New-Item -ItemType Directory -Force -Path $destination | Out-Null
$version = $manifest.runtimeVersion
$bundle = "onnxruntime-win-x64-$version"
$archive = [IO.Path]::GetTempFileName()
$zip = $null
try {
    foreach ($asset in $manifest.assets) {
        $target = Join-Path $destination $asset.name
        if ((Test-Path $target) -and (Get-FileHash $target).Hash -eq $asset.sha256) { continue }
        $temp = [IO.Path]::GetTempFileName()
        try {
            if ($asset.PSObject.Properties.Name -contains 'archive') {
                if (!$zip) {
                    Invoke-WebRequest -UseBasicParsing "https://github.com/microsoft/onnxruntime/releases/download/v$version/$bundle.zip" -OutFile $archive
                    if ((Get-FileHash $archive).Hash -ne $manifest.runtimeArchive) { throw 'Unexpected runtime archive' }
                    $zip = [IO.Compression.ZipFile]::OpenRead($archive)
                }
                $entry = $zip.GetEntry("$bundle/$($asset.archive)")
                [IO.Compression.ZipFileExtensions]::ExtractToFile($entry,$temp,$true)
            } else {
                $path = "opencv/opencv_zoo/$($manifest.zooRevision)/models/$($asset.model)"
                $url = if ($asset.name.EndsWith('.onnx')) {
                    "https://media.githubusercontent.com/media/$path/$($asset.name)"
                } else { "https://raw.githubusercontent.com/$path/LICENSE" }
                Invoke-WebRequest -UseBasicParsing $url -OutFile $temp
            }
            if ((Get-FileHash $temp).Hash -ne $asset.sha256) { throw "Checksum mismatch for $($asset.name)" }
            Copy-Item -LiteralPath $temp -Destination $target -Force
        } finally { Remove-Item -LiteralPath $temp }
    }
} finally {
    if ($zip) { $zip.Dispose() }
    Remove-Item -LiteralPath $archive
}
