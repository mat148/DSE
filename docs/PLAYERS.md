# Install and maintain DSE

[Download DSE 0.40.0-alpha.12](https://github.com/mat148/DSE/releases/tag/v0.40.0-alpha.12) and choose a player ZIP under **Assets**. Use Dredmor 1.1.4 in windowed mode at 1×.

## Before the first run

Use a separate test character with permadeath off. For native content, use a separate profile with copies of saves. A new character alone does not isolate other slots. With Dredmor and DSE closed, copy the whole game save directory and any existing DSE Data folder to a different location. Keep the versions of the mods needed by those saves. A mod can change a character even if you later disable it.

| Platform | Setup | Where DSE stores files |
| --- | --- | --- |
| Windows | Extract the player ZIP to a user-writable directory. Open DSE.exe as a regular user. | Mods and Data beside DSE.exe |
| macOS 13+ | The published Mac ZIP requires Apple silicon. Put CrossOver.app in ~/Applications and the Windows game in the bottle named Steam. Open DSE.app. | ~/Library/Application Support/DSE/Current |

The Mac app starts the Windows manager through CrossOver. Use the Windows Documents directory inside the **same bottle** for Dredmor saves and native mods. On both platforms look under Documents/Gaslamp Games/Dungeons of Dredmor. The Windows executable is unsigned. The Mac wrapper is ad hoc signed and has no notarization. Stop if you cannot establish the origin of a build.

DSE checks the exact game executable. A matching version label alone is insufficient. Use one game instance and the original SDL.dll. For a diagnostic comparison the supported executable’s SHA-256 is `3db6daf54a415227c1a554490382753a850533fa7a71e4a8820774ef75ae297f`. Do not bypass a mismatch.

Use **Open folder** to locate Mods. On Mac you can also use Finder’s **Go → Go to Folder** and enter `~/Library/Application Support/DSE/Current/Mods`. Data sits beside Mods.

## Try a mod

Download a [gameplay mod](../README.md#choose-a-mod). In DSE choose **Add ZIP**, select the unopened mod ZIP, review **Details** and enable it. For packages that add native items or recipes, pause Steam Cloud and review the [campaign guide](CAMPAIGNS.md) first. DSE checks the whole profile before character selection.

For an editable mod, place its folder directly under Mods with dse.json and main.lua side by side. Select **Refresh** after changing files. Install each ID once. Use Dredmor’s own launcher for classic XML mods. Leave native content inside a DSE package in its ZIP.

Choose **Launch game** with mods enabled. DSE starts automatically after you accept the launch prompts. **Connect** can attach to an open game for scripts alone or retry the same native game launched by this manager. Launching directly from Steam skips native content. Wait for the backup check before loading a disposable character. Check the connection status in the header. Follow the installed mod’s README to verify its behavior.

## Upgrade or remove

1. Save while connected and wait for **Mod data saved**. For native content, quit Dredmor first and keep DSE open until the game exits. For scripts alone, choose **Stop DSE**, wait for disconnect and close the game.
2. Back up the profile, Mods and Data together. With the game closed and monitoring stopped, use the icon beside the DSE or mod version. Check the source, confirm the update and review changed mods before enabling them again. Reopen DSE after a core update. See [manual updates and rollback](GITHUB.md).
3. To remove a script-only mod, disable it. Its past effects can remain in saves. For native content, **keep the disabled ZIP installed** and follow the [removal procedure](CAMPAIGNS.md#removing-native-mods). Removing a dependency prematurely can block launch.

## Troubleshooting

| Symptom | What to check |
| --- | --- |
| Connect disabled | The fresh list is empty. Install and enable a valid package. |
| Duplicate ID or changed package | Remove duplicate ZIP or folder copies. Refresh, review and enable again. |
| Missing recipe | Close Dredmor, enable the package and choose **Launch game**. Check crafting filters and [existing save requirements](CAMPAIGNS.md#existing-characters). |
| Waiting for game | Check the Windows build, single running instance, Steam bottle and account. |
| No HUD or missing powers | Try windowed 1× with original SDL.dll and free spell slots. |
| Stale state after switching characters | Wait for connection and character identification. If a checkpoint mismatch appears, stop before saving. |
| Unexpected shutdown or Steam Cloud conflict | Pause sync, copy both versions and DSE Data, then follow the recovery instructions below. |

## Recover a save

If **Launch game** reports an interrupted session, close Dredmor and pause sync. Check the named character before continuing. Choose **Yes** to keep current files. DSE verifies a backup of the current profile and moves the warning into a Reviewed-session folder under Backups. Normal campaign and recipe checks still apply. Choose **No** to inspect Backups or **Cancel** to stop. Both keep the warning active. If a save is missing unexpectedly, check for a matching recovery ZIP before continuing.

Close the game and stop monitoring. Preserve the current files first. In DSE use **Backups** to locate a complete recovery ZIP and **Restore** to select the matching character, slot and date. Restoration rolls the entire slot and its checkpoint back together. Never combine individual levels, inventory files or checkpoints. Keep sync paused until you verify the result. Review the [full recovery procedure](START%20HERE.txt) before acting, especially after an interrupted restore.

When reporting a problem, share the exact message and redacted log excerpt. Keep saves, recovery archives, account names and personal paths private.
