# Family Vault

A Windows 11 x64 photo vault for one household. The Go core owns credentials, encrypted storage and file operations. The desktop target is Wails with React and TypeScript.

**Stage A · development only.** Use generated or disposable images. Keep an independent copy. The file format can change without migration. Source deletion is disabled.

## Roadmap

1. Prove creation, recovery, interrupted imports, encrypted snapshots, restore and exact export.
2. Add private browsing, a viewer and date filters. Gate any future source removal on a verified independent backup.
3. Add optional offline face indexing and search with explicit consent.
4. Show only reviewed frames, then lock.

No telemetry, cloud service or account is required at runtime. Do not commit photos, vaults, recovery material or local paths.

## Development

Use Go 1.26.3 with CGO enabled and a Windows x64 C compiler, PowerShell and the Microsoft VC++ x64 runtime. Run `./scripts/native.ps1` to stage pinned Windows libraries. This step needs internet access. Native dependencies are excluded from Git. Check licenses and update the dependency pins before packaging for distribution.
