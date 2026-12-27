# Using Family Vault

[Family Vault](../README.md)

## Install offline on Windows 11 x64

Download the [v0.1.0 Windows x64 installer](https://github.com/mayankdev-oss/great-sage/releases/download/v0.1.0/FamilyVault-0.1.0-windows-x64-offline-test-signed.exe). The optional companion `.sha256` file records its checksum. Check the SHA-256 against a trusted copy before running. The default setup and application are unsigned prototypes. Test builds use a temporary certificate that Windows treats as an unverified publisher.

1. Close Family Vault. If upgrading, keep your originals and backups, uninstall the previous version and check that the program folder is empty and removed. This prototype refuses to overwrite an existing directory or registration.
2. Run setup from your normal Windows account. It installs under `%LOCALAPPDATA%\Programs\Family Vault`, creates a Start menu shortcut and registers the app in Windows Settings. Setup does not need the model download scripts or development tools on the target PC.
3. Open **Family Vault** from Start. Keep vaults and backups in separate folders outside the program directory. Face indexing remains opt-in. A failed setup check stops installation. If a dependency later goes missing, reinstall using the complete offline setup.
4. Remove the program through **Settings > Apps > Installed apps**. The uninstaller removes named program files and leaves unrelated files, vaults, backups and shared WebView2 intact.

The x64 package includes the Go application with its embedded UI, SQLCipher, libsodium, four application-local Visual C++ libraries, ONNX Runtime CPU, YuNet, SFace, licenses, third-party notices and a release inventory. It carries the [Microsoft WebView2 Evergreen Standalone Installer](https://learn.microsoft.com/en-us/microsoft-edge/webview2/concepts/distribution#offline-deployment) and runs it only if the loader cannot find WebView2. Windows and the shared Evergreen runtime may update independently.

## Create, back up and restore a vault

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

Provisioning downloads the pinned OpenCV Zoo YuNet and SFace models, Windows x64 ONNX Runtime CPU package and notices. See [the asset manifest](../internal/faces/assets.json) for versions, licenses and SHA-256 checksums. The binaries stay outside Git. The desktop runs inference locally and has no model downloader. If the files are absent or fail verification, search is unavailable and ordinary browsing still works.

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
