<div align="center">

<img src="docs/assets/logo.svg" width="96" height="96" alt="" />

# Family Vault

**An offline photo vault for Windows 11 x64**

Import photos into an encrypted library, find a familiar face, and choose exactly which photos appear on the family screen.

[![Download the Family Vault offline installer for Windows 11 x64](docs/download-windows.svg)](https://github.com/mayankdev-oss/great-sage/releases/download/v0.1.1/FamilyVault-0.1.1-windows-x64-offline-test-signed.exe)

<sub><a href="https://github.com/mayankdev-oss/great-sage/releases/tag/v0.1.1">v0.1.1 preview</a> &middot; 345 MB &middot; <a href="https://github.com/mayankdev-oss/great-sage/releases/download/v0.1.1/FamilyVault-0.1.1-windows-x64-offline-test-signed.sha256">SHA-256</a> &middot; <a href="https://github.com/mayankdev-oss/great-sage/releases/download/v0.1.1/FamilyVault-0.1.1-windows-x64-offline-test-signed.json">Release manifest</a></sub>

[Website](https://mayankdev-oss.github.io/great-sage/) · [Get started](#get-started) · [Screenshots](#screenshots) · [User guide](docs/guide.md) · [Build and test](docs/development.md)

</div>

![Family Vault gallery showing ten photos from a summer trip, capture dates and controls for person search and slideshows](docs/screenshots/gallery.jpg)

> [!IMPORTANT]
> **Family Vault is a prototype.** Use disposable copies and keep independent originals. The storage format may change, and the app has yet to undergo an independent security audit.

## Get started

### Install on Windows 11 x64

[Download the offline installer](https://github.com/mayankdev-oss/great-sage/releases/download/v0.1.1/FamilyVault-0.1.1-windows-x64-offline-test-signed.exe), run the EXE and open **Family Vault** from Start. You can copy the single installer to a disconnected PC. It includes the face models, native libraries and WebView2 installer.

This preview uses a development certificate. Windows may show an unverified publisher warning. [Check the download](https://github.com/mayankdev-oss/great-sage/releases/tag/v0.1.1) &middot; [Installation guide](docs/guide.md#install-offline-on-windows-11-x64)

### Run from source

Use Windows 11 x64, PowerShell 7, Go 1.26.3 with CGO, Node.js 24, npm, WebView2, the Visual C++ x64 runtime and a compatible C compiler. The first build downloads dependencies. Once built, the app runs locally without a cloud account.

```powershell
git clone https://github.com/mayankdev-oss/great-sage.git
cd great-sage
./scripts/face-assets.ps1
./scripts/build.ps1
./bin/FamilyVault.exe
```

The face assets are optional. Skip `face-assets.ps1` for a smaller build with browsing, backup and playback.

[Build your own offline installer](docs/development.md#build-the-installer)

### Create your first vault

1. Choose **Create a vault** and select an empty local NTFS folder outside synced storage.
2. Set a passphrase of at least 15 characters. Choose **Show key**, save the recovery key away from the PC and re-enter it to confirm. Losing both credentials means losing access.
3. Choose **Import a folder** and select a folder of JPEG or PNG copies. Family Vault verifies each import and keeps the source files in place.
4. Open a photo and choose **Add to slideshow**. Select **Slideshow** in the gallery to review the sequence before you share your screen.

## Screenshots

| Open a vault | Restore a backup |
| --- | --- |
| [![Unlock screen with vault folder and passphrase fields](docs/screenshots/unlock.jpg)](docs/screenshots/unlock.jpg) | [![Restore screen prompting for the offline recovery key and a completed snapshot](docs/screenshots/restore.jpg)](docs/screenshots/restore.jpg) |
| Choose a vault folder and unlock it with your passphrase or recovery key. | Verify a snapshot and restore it into an empty folder. |

| Fullscreen viewer | Private slideshow review |
| --- | --- |
| [![Fullscreen lake photo with navigation, zoom and Add to slideshow controls](docs/screenshots/viewer.jpg)](docs/screenshots/viewer.jpg) | [![Private preview with five selected photos, ordering controls and a five-second interval](docs/screenshots/review.jpg)](docs/screenshots/review.jpg) |
| Zoom, pan and check the whole frame before adding a photo. | Reorder or remove photos, set the timing and confirm the display. |

<sub>Captured from the built desktop interface with a simulated vault and sample landscape photos from [Unsplash](https://unsplash.com/). Select a screenshot to open it at full size.</sub>

## Find and share photos

- **Browse by date.** Filter by the camera’s capture day, including both ends of a date range. **Undated** collects photos with missing or invalid capture dates.
- **Find a person.** Enable local indexing, choose a reference photo and select a face if several appear. YuNet detects faces and SFace ranks likely matches. Results are experimental. **Wrong person** hides a result for the current search. [Person search guide](docs/guide.md#find-a-person-experimental)
- **Play a reviewed slideshow.** The list starts empty. Only photos you explicitly add can play. The show hides filenames, dates and face boxes. It plays once and locks the vault when it ends. [Playback guide](docs/guide.md#family-slideshow)

| Key | Photo viewer | Family slideshow |
| --- | --- | --- |
| <kbd>←</kbd> <kbd>→</kbd> | Previous or next photo | Previous or next slide |
| <kbd>Space</kbd> | — | Pause or resume |
| <kbd>+</kbd> <kbd>−</kbd> <kbd>0</kbd> | Zoom in, zoom out or fit | — |
| <kbd>Esc</kbd> | Return to the gallery | End the show and lock |

## Storage and recovery

Family Vault encrypts photo files with libsodium’s XChaCha20-Poly1305 secretstream and keeps the catalog in SQLCipher. Identical files share one encrypted object while retaining their original source paths for export.

**Back up vault** writes a verified encrypted snapshot to a separate physical disk. A second partition on the same disk does not qualify. **Export all originals** writes readable copies, so choose a private destination. [Backup and recovery instructions](docs/guide.md#create-back-up-and-restore-a-vault)

Face indexing starts off. Enabling it processes every vault photo, including bystanders. Turning it off removes the active index. Older encrypted backups retain the face data and consent setting they contained when created.

## Inside the project

| Component | Responsibility |
| --- | --- |
| [Desktop interface](frontend/src) | React and TypeScript screens hosted by Wails and WebView2 |
| [Vault](internal/vault) | Go services for encryption, imports, photo metadata, backup and recovery |
| [Face search](internal/faces) | CPU inference using ONNX Runtime, YuNet and SFace |
| [Windows packaging](packaging) | NSIS setup, pinned dependencies and offline installation |

[Build and signing instructions](docs/development.md) · [Verification and 1,000-file rehearsal](docs/development.md#verification) · [Remaining work](docs/development.md#remaining-work)
