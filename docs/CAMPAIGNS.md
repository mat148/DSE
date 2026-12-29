# Native content in Steam campaigns

0.40.0-alpha.2 is a development build. Use an isolated profile with copies of saves. Pause Steam Cloud and keep independent backups of the game profile, Mods and Data together.

1. Close Dredmor. Use the same Windows installation or CrossOver bottle as Steam. The current build checks the supported executable and five expansion3 tables.
2. Enable trusted [DSE content packages](MODDING.md#native-content-in-a-dse-package). Click **Launch game**. Each launch requires approximately 300 MB of scratch space. DSE builds a fresh data directory, checks stock and package conflicts and verifies a local save backup before starting Dredmor.
3. Click **Start DSE** at the main menu. Load a copied character once DSE is ready. The game controls which recipes and skills a character knows. A catalog entry alone does not establish that it has been learned.
4. Save while connected. Wait for the checkpoint and stop monitoring before quitting. Keep the manager open until the game exits so it can remove its temporary Native- directory. A forced exit can leave the directory behind.

## Save boundaries

DSE launches the installed executable directly with a separate working directory. No Steam game files or classic mod selections are rewritten by DSE. Dredmor still reads and writes its normal profile. A Steam shortcut, another computer or a different DSE Data folder bypasses this protection.

Data/campaign-content.json records the ordered content fingerprint, the backup path and one digest per existing save slot. A new slot or changed .dat file locks this profile to the same native set, including on subsequent launches. The guard is deliberately profile-wide. It can also block unrelated native package updates. Keep the original packages or restore every affected slot from its pre-content backup with Dredmor closed. Do not delete the marker to force a launch. There is no automatic migration or proof of compatibility for saves obtained elsewhere.

## CrossOver evidence

An isolated bottle used a copy of the Windows Steam executable and data with Cloud and Workshop sync off. Sun Token, Cold Spark and a separate storage package registered together. A plain campaign and a copied campaign with 17 embedded mod files loaded, saved and reloaded. Switching between them via Load Games also worked. The second campaign matched the stock player inventory by name and count, equipment and hotbar, but nine item subtype numbers moved by two. A repeat launch preserved the baseline and the guard rejected removing content after saving.

These checks cover database loading and observed character state. Live Steam client handoff, Cloud, active Workshop downloads and conflicts, all floors, native Windows, skill and monster behavior and crafting on pre-existing characters still need acceptance tests. No DSE package can be assumed compatible solely because its XML loaded.
