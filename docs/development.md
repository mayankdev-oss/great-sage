# Building and testing Family Vault

[Family Vault](../README.md)

Run all commands from the repository root.

## Branding assets

The desktop interface, website and README share [logo.svg](assets/logo.svg). Windows uses [FamilyVault.ico](../packaging/FamilyVault.ico) at 16, 20, 24, 32, 40, 48, 64, 96, 128 and 256 pixels. When changing the SVG, refresh those sizes and the [164 × 314 setup artwork](../packaging/sidebar.bmp). Run the build script before packaging or launching a local build so Wails can load the updated icon from resource 3.

## Build and run the development version

Use Windows x64, PowerShell, Go 1.26.3 with CGO, Node 24 and npm, WebView2, the Microsoft VC++ x64 runtime and a compatible C compiler with GNU windres on PATH. MSYS2 UCRT64 GCC 16.1 worked for the race tests.

```powershell
./scripts/build.ps1
./bin/FamilyVault.exe
```

The build downloads pinned dependencies, runs frontend tests, bundles the assets, tests Go and creates the executable. Keep the packaged DLLs, models and notices beside the executable. To include face search, run `./scripts/face-assets.ps1` before building. To refresh the native dependencies, run `./scripts/native.ps1`. The app checks the vault DLL hashes at startup and the optional face runtime and model hashes before loading them. No cloud account or server is needed.

## Build the installer

Use PowerShell 7.2 or later on Windows x64 with the [pinned build tools](../packaging/windows.json), CGO enabled and a compatible Visual Studio installation with rights to use its [redistributable files](https://learn.microsoft.com/en-us/cpp/windows/redistributing-visual-cpp-files/). The build finds the [x64 CRT directory](../internal/wincrt/files.json) under Visual Studio or accepts its absolute path via `FV_CRT_DIR`. On the build machine only, the first run needs network access to fetch packages, NSIS, Microsoft WebView2, models and licenses. Use a clean checkout to identify the source revision.

```powershell
$env:CC = 'C:\msys64\ucrt64\bin\gcc.exe'
$env:Path = (Split-Path $env:CC) + ';' + $env:Path
./scripts/package.ps1
./scripts/test-installer.ps1
```

The build writes the installer, checksum and release JSON to `bin/`. The cache and staging folders are under `build/offline/`. Binaries stay out of Git. A checksum mismatch stops the build. Refresh pins only after reviewing the source, signatures, licenses and affected tests. Setup verifies the manifest and payload, then loads the native dependencies without opening a vault.

The installer test needs WebView2 already installed. It uses a fresh, isolated `/S /D=...` destination where setup skips shortcuts and registration. It verifies the installed files, collision handling, native app integration, detection of a corrupted model and removal with an unrelated file present. Set `FV_OPENCV_TEST=1` with the optional Python dependencies below for the full face-search fixture. Before distribution, test the normal wizard and Start menu entry, a clean disconnected PC without WebView2, uninstall and reinstall, and complete signing and licensing review.

### Signing and offline testing

Run `./scripts/package.ps1 -TestSigning` to sign the application and installer using one temporary development key. The key lives only in the build process. Run `./scripts/test-installer.ps1 -Variant test-signed` to check the installed files and the two signer thumbprints. Test builds use the `-test-signed` suffix. The NSIS uninstaller is unsigned.

For publisher signing, use `./scripts/package.ps1 -Thumbprint <certificate-thumbprint> -TimestampServer <timestamp-url>` with a code-signing certificate in the current user's Personal store. The build requires a trusted signature and timestamp for both files. Run `./scripts/test-installer.ps1 -Variant signed` on this variant. Keep credentials outside the repository.

For first-time WebView2 testing, use a fresh, disconnected Windows 11 x64 VM snapshot with no WebView2. Copy one setup EXE, its matching JSON and SHA256 files, and `scripts/test-clean-windows.ps1` to a writable guest directory. From that directory, run `./test-clean-windows.ps1 -Install` in non-elevated 64-bit Windows PowerShell. The script checks the environment, runs the default installer, verifies runtime availability, models, shortcut and registration, uninstalls the application and writes `offline-result.json` on success. Revert the snapshot before repeating. Omit `-Install` for preflight alone.

## Verification

After the first build, run the normal checks from the repository root.

```powershell
go vet ./...
go test -race ./...
npm --prefix frontend test
./scripts/test-gallery.ps1
```

The gallery script uses the built frontend and launches a hidden WebView2 test with a temporary encrypted vault. It checks the native session, an undated query, thumbnail and full-resolution image decoding, and denial of reads after lock. It also verifies full-photo approval, rejection of outdated confirmations, real Windows topology queries, playback isolation, stepping and lock on completion. The hidden test simulates fullscreen geometry so it can run without taking over the desktop.

For optional UI regression tests, install Python Playwright and Microsoft Edge and run `python scripts/test-playback.py` after building. Headless Edge loads local assets and a simulated desktop bridge with synthetic photos. It exercises approval, ordering, timing, pausing, automatic completion, Escape, decode failure and display URL cleanup.

To check the real models after provisioning and building, use Python with OpenCV, NumPy and scikit-image installed. The optional tests use a public sample image supplied by scikit-image, a dimmed variant and a mirrored pair. They compare detection and embedding outputs against OpenCV, exercise encrypted indexing and restore, and run a search through the Windows bridge. They do not measure accuracy across different people.

```powershell
$env:FV_FACE_TEST = '1'
$env:FV_OPENCV_TEST = '1'
try {
    go test -count=1 -v ./internal/faces ./internal/vault
    if ($LASTEXITCODE) { throw 'Face tests failed' }
    ./scripts/test-gallery.ps1
} finally {
    Remove-Item Env:FV_FACE_TEST, Env:FV_OPENCV_TEST
}
```

For the opt-in 1,000-file rehearsal, use a fixed local NTFS temporary directory with at least 1 GiB free for the import reserve.

```powershell
$env:FV_BATCH_TEST = '1'
go test -count=1 -timeout 6m -run '^TestThousandFiles$' -v ./internal/vault
```

The default rehearsal substitutes disk topology in test code only. It runs the real file writes, encryption, recovery, verification, restore and export. It expects all 1,000 sources unchanged, 900 unique images, 80 duplicate paths, 10 malformed PNGs, 10 unsupported files and 980 byte-identical exports.

To exercise physical disk checks, set `FV_BATCH_BACKUP_ROOT` to an existing dedicated folder on a second physical disk before the same test. The test leaves one new encrypted snapshot of synthetic images there. Its generated recovery key is discarded. Clear both test variables after the run.

## Remaining work

- Rehearse a real drive disconnect, disk-full recovery, crash boundaries, Windows session changes and a restore on a fresh PC. Verify WebView and OS privacy behavior before using personal data.
- Add import preview, job progress and an explicit long-job lock mode. Profile browsing performance with a large real-world vault.
- Calibrate face search on consented, held-out household examples and profile larger indexes. Rehearse fullscreen playback on physical secondary displays, including unplugging a mirrored display during a slide.
- Review native dependencies, licenses and privacy. Sign the app and installer and rehearse setup on a clean offline Windows 11 x64 machine.
