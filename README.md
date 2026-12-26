# Family Vault

A local Windows 11 x64 photo vault for one household. Go owns the session, encrypted storage and native folder pickers. Wails hosts the bundled React and TypeScript interface.

**Stage A prototype. Use disposable photos and keep independent originals.** The format may change without migration. Source removal is disabled. This build has no security audit or signed installer.

## Build and run

Use Windows x64, PowerShell, Go 1.26.3 with CGO, Node 24 and npm, WebView2, the Microsoft VC++ x64 runtime and a compatible C compiler. MSYS2 UCRT64 GCC 16.1 worked for the race tests.

```powershell
./scripts/build.ps1
./bin/FamilyVault.exe
```

The build downloads pinned dependencies, runs frontend tests, bundles the assets, tests Go and creates the executable. Keep both DLLs in the same directory as the executable. To refresh the native dependencies, run `./scripts/native.ps1`. The app checks DLL hashes at startup. No cloud account or server is needed.

## Try the first workflow

1. Choose **Create a vault** and select an empty local NTFS folder outside sync services. Use a passphrase of at least 15 characters. Choose **Show key**, record the offline recovery key away from this PC and re-enter it, including the hyphens.
2. **Import a folder** copies supported JPEG and PNG files recursively. Each object is decrypted and compared before commit. Duplicate bytes share one object and retain separate source mappings. Malformed images, HEIC and oversized files are skipped. Your source files stay visible outside the vault.
3. **Lock vault** or press Escape. Reopen with the passphrase. A pending verified rename is reconciled when the vault opens. Reselect the import folder to retry after interruption.
4. **Back up vault** requires the recovery key and a separate physical disk. Pick a dedicated folder on local NTFS storage that Windows reports as a fixed drive. The app checks Windows disk numbers before copying and again before publication. A second partition on the same disk is rejected. Unsupported or ambiguous layouts fail closed. Avoid virtual, pooled and synced storage.
5. Wait for the verified photo count and snapshot folder name. Each run creates a new `FamilyVault-…` directory. Keep the entire folder together. A directory without `complete.fv` is incomplete.
6. Lock, choose **Restore from backup**, enter the offline recovery key, select that snapshot, then select an empty local NTFS folder. Restore checks the encrypted copy before publishing the vault header. The app stays locked. Use the passphrase from the time of backup or choose **Use recovery key** and reselect the restored folder to reset the passphrase. Older snapshots keep their own credentials.
7. **Export all originals** writes readable files to an empty folder. Compare relative paths and file bytes against your test inputs. Export stops on conflicting names and never replaces existing files.

Keep import, vault, export and backup folders separate. Both credentials open the entire archive. Losing both means losing access. Do not put keys, vaults, private paths or photos in Git.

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
- Add import preview, job progress, an explicit long-job lock mode, private browsing, a viewer and date filters.
- Add optional offline face search and reviewed family playback.
- Review native dependencies, licenses, privacy and installer packaging before distribution.
