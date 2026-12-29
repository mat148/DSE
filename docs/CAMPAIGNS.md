# Native content in Steam campaigns

0.40.0-alpha.3 is a development build. Use an isolated profile with copies of saves. Pause Steam Cloud and keep independent backups of the game profile, Mods and Data together.

1. Close Dredmor. Use the same Windows installation or CrossOver bottle as Steam. The current build checks the supported executable and five expansion3 tables.
2. Enable trusted [DSE content packages](MODDING.md#native-content-in-a-dse-package). Click **Launch game**. Each launch requires approximately 300 MB of scratch space. DSE builds a fresh data directory, checks stock and package conflicts and verifies a local save backup before starting Dredmor.
3. Click **Start DSE** at the main menu. Load a copied character once DSE is ready. Check the appropriate crafting tab and filters. Carry the matching crafting kit and ingredients to make an item.
4. Save while connected. Wait for the checkpoint and stop monitoring before quitting. Keep the manager open until the game exits so it can remove its temporary Native- directory. A forced exit can leave the directory behind.

## Save boundaries

DSE launches the installed executable directly with a separate working directory. No Steam game files or classic mod selections are rewritten by DSE. Dredmor still reads and writes its normal profile. A Steam shortcut, another computer or a different DSE Data folder bypasses this protection.

Data/campaign-content.json records the ordered content fingerprint, the backup path and one digest per existing save slot. A new slot or changed .dat file locks the profile to the native content set. DSE allows recipe additions when every previous recipe remains unchanged in relative order and all other native content stays identical. Keep the original packages and campaign marker. Do not delete the marker to force a launch.

## Existing characters

When upgrading from alpha.2, launch once with the original enabled packages before adding more recipes. **Launch game** checks all supported saves in the profile before the main menu, including characters you do not select. Starting DSE after opening the game through Steam skips migration.

For packages with recipes, DSE checks seven crafting lists on each active floor against the game, DSE packages and embedded mods. It adds public recipes, preserves learned secrets and keeps undiscovered secrets hidden. Existing entries retain their order even when their numbers change. Repeat launches skip current lists. Skills and other unlocks are outside this migration.

DSE checks the whole profile before replacing any floor. It prepares recovery copies for both versions and replaces one active floor file at a time. If interrupted, close Dredmor, pause sync and retry with the same packages. If a save is incomplete or its recipe history is ambiguous, DSE stops. Keep the error and backups for diagnosis. Saves from other installations or older package combinations may be unsupported.

## CrossOver evidence

An isolated bottle used a copy of the Windows Steam executable and data with Cloud and Workshop sync off. Sun Token, Cold Spark and a separate storage package registered together. A plain campaign and a copied campaign with 17 embedded mod files loaded, saved and reloaded. Switching between them via Load Games also worked. The second campaign matched the stock player inventory by name and count, equipment and hotbar, but nine item subtype numbers moved by two. A repeat launch preserved the baseline and the guard rejected removing content after saving.

In alpha.3, a plain save and a save with 17 embedded mods migrated in an isolated bottle. Across multiple package additions, including one inserted before the original package, all 500 prior entries on the modded character matched their original definitions in order. Five public recipes appeared and one hidden recipe stayed hidden. Anvil and grinder crafting worked, and a crafted item survived a save and restart.

Live Steam client handoff, Cloud, active Workshop downloads and conflicts, all floors, native Windows, and skill and monster behavior still need acceptance tests. No DSE package can be assumed compatible solely because its XML loaded.
