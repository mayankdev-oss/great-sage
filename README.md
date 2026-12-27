# Family Vault

A local Windows 11 x64 photo vault for one household. Go owns the session, encrypted storage and native folder pickers. Wails hosts the bundled React and TypeScript interface.

**Stage A prototype. Use disposable photos and keep independent originals.** The format may change without migration. Source removal is disabled. This build has no security audit or signed installer.

## Install offline on Windows 11 x64

Use the single **FamilyVault-0.1.0-windows-x64-offline.exe** setup file. The optional companion `.sha256` file records its checksum. Check the SHA-256 against a trusted copy before running. The default setup and application are unsigned prototypes. Test builds use a temporary certificate that Windows treats as an unverified publisher.

1. Close Family Vault. If upgrading, keep your originals and backups, uninstall the previous version and check that the program folder is empty and removed. This prototype refuses to overwrite an existing directory or registration.
2. Run setup from your normal Windows account. It installs under `%LOCALAPPDATA%\Programs\Family Vault`, creates a Start menu shortcut and registers the app in Windows Settings. Setup does not need the model download scripts or development tools on the target PC.
3. Open **Family Vault** from Start. Keep vaults and backups in separate folders outside the program directory. Face indexing remains opt-in. A failed setup check stops installation. If a dependency later goes missing, reinstall using the complete offline setup.
4. Remove the program through **Settings > Apps > Installed apps**. The uninstaller removes named program files and leaves unrelated files, vaults, backups and shared WebView2 intact.

The x64 package includes the Go application with its embedded UI, SQLCipher, libsodium, four application-local Visual C++ libraries, ONNX Runtime CPU, YuNet, SFace, licenses, third-party notices and a release inventory. It carries the [Microsoft WebView2 Evergreen Standalone Installer](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution#offline-deployment) and runs it only if the loader cannot find WebView2. Windows and the shared Evergreen runtime may update independently.

## Build the installer

Use PowerShell 7.2 or later on Windows x64 with the [pinned build tools](packaging/windows.json), CGO enabled and a compatible Visual Studio installation with rights to use its [redistributable files](https://learn.microsoft.com/en-us/cpp/windows/redistributing-visual-cpp-files/). The build finds the [x64 CRT directory](internal/wincrt/files.json) under Visual Studio or accepts its absolute path via `FV_CRT_DIR`. On the build machine only, the first run needs network access to fetch packages, NSIS, Microsoft WebView2, models and licenses. Use a clean checkout to identify the source revision.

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

## Build and run the development version

Use Windows x64, PowerShell, Go 1.26.3 with CGO, Node 24 and npm, WebView2, the Microsoft VC++ x64 runtime and a compatible C compiler. MSYS2 UCRT64 GCC 16.1 worked for the race tests.

```powershell
./scripts/build.ps1
./bin/FamilyVault.exe
```

The build downloads pinned dependencies, runs frontend tests, bundles the assets, tests Go and creates the executable. Keep the packaged DLLs, models and notices beside the executable. To refresh the native dependencies, run `./scripts/native.ps1`. The app checks the vault DLL hashes at startup and the optional face runtime and model hashes before loading them. No cloud account or server is needed.

## Try the first workflow

1. Choose **Create a vault** and select an empty local NTFS folder outside sync services. Use a passphrase of at least 15 characters. Choose **Show key**, record the offline recovery key away from this PC and re-enter it, including the hyphens.
2. **Import a folder** copies supported JPEG and PNG files recursively. Each object is decrypted and compared before commit. Duplicate bytes share one object and retain separate source mappings. Malformed images, HEIC and oversized files are skipped. Your source files stay visible outside the vault.
3. Open any photo in the private gallery. Choose **Vault tools** to return to backup and export, or **Lock vault** to end your session. Reopen with the passphrase. A pending verified rename is reconciled when the vault opens. Reselect the import folder to retry after interruption.
4. **Back up vault** requires the recovery key and a separate physical disk. Pick a dedicated folder on local NTFS storage that Windows reports as a fixed drive. The app checks Windows disk numbers before copying and again before publication. A second partition on the same disk is rejected. Unsupported or ambiguous layouts fail closed. Avoid virtual, pooled and synced storage.
5. Wait for the verified photo count and snapshot folder name. Each run creates a new `FamilyVault-…` directory. Keep the entire folder together. A directory without `complete.fv` is incomplete.
6. Lock, choose **Restore from backup**, enter the offline recovery key, select that snapshot, then select an empty local NTFS folder. Restore checks the encrypted copy before publishing the vault header. The app stays locked. Use the passphrase from the time of backup or choose **Use recovery key** and reselect the restored folder to reset the passphrase. Older snapshots keep their own credentials.
7. **Export all originals** writes readable files to an empty folder. Compare relative paths and file bytes against your test inputs. Export stops on conflicting names and never replaces existing files.

Keep import, vault, export and backup folders separate. Both credentials open the entire archive. Losing both means losing access. Do not put keys, vaults, private paths or photos in Git.

## Private gallery

Unlocking a nonempty vault opens the gallery. A verified object appears once even when several original paths refer to it. Export still includes each mapping. Photos sort by newest capture day, then file name and object ID. The grid loads up to 24 per page.

- **Capture dates** filters by the camera's local calendar day. From and Through are inclusive. Leave either end open or select the same date twice for a single day. Clear **Include undated** for a strict date range. **Undated** shows only photos without a valid EXIF DateTimeOriginal. File modification and import dates are never substituted.
- **Open a tile** for the full-screen viewer. Use the arrow keys or side controls to move through filtered results, including across page boundaries. The percentage button selects actual size. Use +, -, the mouse wheel or double-click to zoom. Drag to pan. Press 0 to fit the frame.
- **Escape** in the viewer returns to the original grid position. Escape in the grid locks the vault. **Lock vault** also works directly from the viewer. Lock discards the current session, image URLs and filter state.
- **Vault tools** opens the backup, import and export controls. **Browse photos** returns to the gallery.

The first browse of an older vault reads capture dates and orientation from verified encrypted objects in batches of 16. The original source folders are unnecessary. Metadata is stored inside SQLCipher. Thumbnails are generated on demand with a 480-pixel maximum edge. Each photo is authenticated before decoding, and display copies omit EXIF. The full viewer keeps the original pixel dimensions. Its 16 MiB transfer limit may require JPEG recompression, including for large PNGs. Only export returns the exact original bytes.

A damaged or missing object shows as unavailable. Retry after restoring the data and reopening the vault. No photo files are written for browsing. Memory, OS paging, screenshots and WebView profile behavior still need privacy review.

## Find a person (experimental)

Face indexing starts **off** for each new vault. For a build with offline search, run these commands from the repository root.

```powershell
./scripts/face-assets.ps1
./scripts/build.ps1
./bin/FamilyVault.exe
```

Provisioning downloads the pinned OpenCV Zoo YuNet and SFace models, Windows x64 ONNX Runtime CPU package and notices. See [the asset manifest](internal/faces/assets.json) for versions, licenses and SHA-256 checksums. The binaries stay outside Git. The desktop runs inference locally and has no model downloader. If the files are absent or fail verification, search is unavailable and ordinary browsing still works.

1. Open **Find a person** in the gallery. **Enable and index** processes all vault photos, including bystanders. Only use test photos you have permission to process. YuNet locates faces and SFace encodes aligned crops. The encrypted catalog stores versioned face vectors, boxes and processing status.
2. **Pause** finishes the current photo. Closing the panel or locking also stops scheduling work. Reopen and choose **Resume** after an interruption or a new import. The five-minute idle lock still applies. Partial results cover only processed photos. **Retry failed** retries processing errors. Tiny or unclear faces may be skipped, and the detector keeps at most 64 faces per photo.
3. Choose a local JPEG or PNG, or select **Use vault photo** and pick a tile. This pauses indexing. Select a numbered box for a group. A single clear face starts the search automatically. The app keeps the query in memory and does not import the external reference. Changing the reference, closing search or locking clears the query.
4. Each photo appears once, ranked by its closest face. Byte-identical copies of the reference are excluded. Use **Capture dates** or **Undated** to narrow results. Open a match and choose **Show match** to see the highlighted face. **Wrong person** hides that photo for this query only.
5. Choose **Turn off** and confirm removal to clear the active index and consent while preserving photos. **Older backups retain the index and opt-in setting** they contained when created. You can turn it off again after restoring.

The provisional cosine cutoff is 0.363, based on the [OpenCV example](https://docs.opencv.org/4.x/d0/dd4/tutorial_dnn_face.html). We have no household accuracy measurements. Expect missed and incorrect matches, especially across ages and between relatives. Review results manually. Faces cannot unlock the vault or authorize actions.

## Family slideshow

1. Review privately before mirroring or sharing a screen. Open a full photo from the gallery, a date range or a person search. Choose **Add to slideshow** for each photo you approve. Nothing is preselected. Selecting **In slideshow** again removes that photo.
2. Return to the gallery and choose **Slideshow**. Preview the sequence with the arrows or select a row. The initial order is oldest capture day first, then undated photos, with ties sorted by file name and object ID. Use **Earlier**, **Later**, **Remove**, **Capture order** or **Clear all**. Additions after manual ordering go to the end. The list lasts only until lock or exit.
3. Choose **Time per photo** (2 to 30 seconds, default 5). **Set up playback** closes the private gallery. Move the confirmation window to the intended display and use **Refresh display** if you moved it. Check the physical screens and any mirroring. Choose **Play on this screen** or **Cancel and lock**.
4. The show fills the current display and fits each entire frame without cropping. Move the pointer to reveal controls. **Space** pauses or resumes, **Left** and **Right** change slides, and **Escape** or **End and lock** ends the show. Moving past the last frame locks the vault. The show runs once, for at most 30 minutes including pauses. A pause restores the five-minute idle timeout.

The Go session blocks library, search, export and review commands while playing. It supplies one approved display image at a time without private captions or face overlays. The app locks on playback errors or detected display changes. Windows display checks are periodic, so a change can take time to detect. Family Vault cannot suppress other apps, system notifications, screenshots or external mirroring. Test with disposable photos first.

## Snapshot format and failure handling

The writer holds an exclusive handle while the catalog is checkpointed and closed. Each generation copies the wrapped header as `wrapped.fv`, the SQLCipher catalog and immutable encrypted objects. Using the recovery key, the verifier authenticates the copied header, opens the copy read-only, checks database integrity and decrypts every object into a hash sink. It compares plaintext byte counts and digests with the catalog and the source inventory.

The final marker is an XChaCha20-Poly1305 encrypted manifest with a separate subkey. It binds the vault, random generation, canonical file names, ciphertext lengths and SHA-256 digests. The live catalog records per-object coverage after publication. No receipt authorizes deletion.

Restore copies only authenticated entries and checks the written files again. A failed restore can leave ciphertext in the destination without a live `header.fv`. Retry in a new empty folder. A failed export can leave earlier verified plaintext files. Lock cancels active work. The five-minute idle timeout applies to long jobs too.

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
