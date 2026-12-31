# Installing and updating DSE

Download the [release](https://github.com/mat148/DSE/releases) for your platform. The Windows ZIP includes DSE.exe, guides and licenses. Extract the whole folder. For a manual Windows upgrade, close DSE and Dredmor and back up the existing installation and saves. Copy Mods and Data together into the new folder. Use only one installation at a time. The Apple silicon ZIP includes DSE.app for CrossOver. Replace the old app while DSE and the game are closed. Builds before 0.39.1-alpha.4 need this manual upgrade once.

## Updating from the launcher

1. Back up saves, DSE Data and matching mod versions together. Close Dredmor and stop DSE monitoring.
2. For DSE use the refresh icon in the header. For a mod, select it and use the icon beside its version. Orange text and a triangle indicate a newer release. Hover for version details. Declining leaves files unchanged. Click again to reconsider.
3. Review the repository and version. Prereleases are included. Confirm only sources you trust. For mods you can inspect the requested permissions before installation. Re-enable changed mods after review. A native content update may require a new profile. Keep old packages with their saves.
4. After a DSE update, reopen the launcher. On Mac the wrapper keeps the updated Windows core in Application Support. Changes to the native wrapper itself require replacing DSE.app manually.

DSE checks up to 100 public GitHub releases on demand. Authors must attach one mod ZIP and use a matching semantic version tag. See [manifest fields](MODDING.md#github-distribution). Editable folders, untagged projects and private sources require manual updates. The ZIP keeps its existing local filename. The version displayed in DSE comes from the manifest.

## Verification and recovery

The launcher checks size and SHA-256 against GitHub release metadata. These checks cannot protect against a compromised publisher. DSE checks the mod ID, repository and version. Core packages come only from mat148/DSE. The Windows executable is unsigned and the Mac wrapper is ad hoc signed.

Find **Update backups** beside Mods. On Mac the normal location is `~/Library/Application Support/DSE/Current/Update backups`. Each replacement uses a new backup folder. For a mod, close DSE and replace the current ZIP with its saved copy. For the core, close DSE and copy the backup files over their matching locations, including Licenses and the hidden .bundled.json on Mac if present. If a backup is incomplete, reinstall a trusted complete package. Restore matching saves and Data separately if needed. A power failure during replacement may require manual recovery.
