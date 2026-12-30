# DSE release notes

## 0.40.0-alpha.12

Returning followers now check each object's current collision flag in Dredmor. They can route around solid bookshelves and other obstacles while crossing open chests, passable decorations and loose loot.

DSE checks objects only along proposed routes so nearby loot piles no longer use up the search budget. Mods that enable follower routing get both fixes automatically.

## 0.40.0-alpha.11

Followers returning to the player now route around vending machines on otherwise walkable floor. Loose items still allow passage. Mods that enable follower routing get the fix automatically.

## 0.40.0-alpha.10

Launch game now lets you review an interrupted session before loading native mod content. Choose Yes to back up your current saves, archive the warning and continue. Choose No to inspect backups or Cancel to leave the warning in place. This fixes a loop that blocked launch even after you acknowledged the warning. It does not restore missing characters.

Lua mods can now enable portraits, health displays, stance controls, recall and individual attack orders for player summons. These controls require a compatible mod. The DSE download contains no mods.

## 0.40.0-alpha.9

Fixed a launch failure when an autosave contains the original character’s save filename or references a special floor numbered -1. DSE checks the embedded name against the character metadata and keeps autosave changes separate from manual saves.

The launcher now explains when to use Connect for a manually started game and when enabled mods need Launch game to load items or recipes at startup.

## 0.40.0-alpha.8

Mods can opt into follower and hostile shopkeeper routing with `dse.extend_pursuit`. Confirmed pursuit events now identify the actor’s role. Existing pursuit policies continue to apply to enemies by default.

## 0.40.0-alpha.7

Placed containers now cover floor items behind them. When two containers overlap, the nearer one appears in front. The player can still walk in front of or behind a container. No mod update is required. Native item sparkles may still appear over furniture.

## 0.40.0-alpha.6

Portable storage uses package-defined items, recipes and artwork. Monster preferences follow requested capabilities. The legacy storage API and ingredient markers are retired. Review the [migration notes](docs/MODDING.md#portable-storage) before opening older saves.

## 0.40.0-alpha.5

Launch game starts DSE automatically with enabled mods. Recovery and consent prompts appear before launch. Connect remains available for script-only games and for retrying a native game launched by this manager. DSE waits briefly for a newly launched process to appear and still checks its identity.

## 0.40.0-alpha.4

Disabled native packages can be checked at launch. DSE checks saved item references across all characters and floors, reverses compatible recipe additions and blocks removal when native content may still be needed. Stop DSE and launcher close are guarded while the native game runs. [Removal and recovery instructions](docs/CAMPAIGNS.md#removing-native-mods).

## 0.40.0-alpha.3

Launch game automatically migrates supported existing crafting lists when DSE packages add recipes. DSE preserves learned recipes, remaps embedded mod entries, verifies backups and stops on ambiguous layouts. See [upgrade instructions](docs/CAMPAIGNS.md#existing-characters).

## 0.40.0-alpha.2

Native content mods now show On or Off in the mod list. Launch instructions remain in the details panel. Error and Review labels still take priority. Campaign loading and save handling are unchanged.

## 0.40.0-alpha.1

Launch the installed Steam game with XML and PNG content from multiple DSE packages. The launcher checks for content conflicts, verifies save backups and guards against changing native content after saving. Use copied saves with Steam Cloud paused. See [campaign testing and limitations](docs/CAMPAIGNS.md).

## 0.39.1-alpha.4

Update the DSE core or a ZIP mod from its version icon. The launcher checks published GitHub releases, verifies the download, backs up replaced files and requires review of changed mod code. Close the game before installing. Older launchers need this build installed manually once.

## 0.39.1-alpha.3

Mod manifests now require author and url. Added per-component GitHub tag checks with warning tooltips. Removed sign-in, repository entry, the Activity panel and session logs. Updated the font parser for [GO-2026-4962](https://pkg.go.dev/vuln/GO-2026-4962). Rebuild from this revision before distributing any packages. Lua callbacks and the save format are unchanged.

## 0.39.1-alpha.1

Install or link a mod from a GitHub repository and check versions in Activity. Authors can add an optional repository field. Private sign-in uses GitHub App device authorization with a session-only token. See [setup and test coverage](docs/GITHUB.md). Automatic file replacement remains out of scope for this build.

## 0.39.0-alpha.2

The [offline content loader](docs/PLAYTEST-039.md) combines enabled packages, checks common conflicts and blocks content changes with existing saves. Mods supply portable storage through `dse.container`, including the name and artwork. The player build no longer distributes a mod skin or checks for a particular package digest.

## 0.39.0-alpha.1

The [offline native content preview](docs/PLAYTEST-039.md) loads item data, artwork and an anvil recipe from one DSE ZIP. The launcher checks the package and original tables before starting the dedicated test game. The manager now distinguishes item detection from recipe availability. Use only the prepared disposable profile. Steam campaigns and Windows remain unverified.

# 0.38 release notes

See the [DSE roadmap](ROADMAP.md) for upcoming milestones and release criteria.

## 0.38.0-alpha.3

Fresh Windows and Mac installations start with an empty Mods folder. All templates and gameplay mods are separate downloads. To remove a previously bundled example, stop monitoring, move its folder outside Mods and refresh.

## 0.38.0-alpha.2

This build briefly supplied a disabled example mod. The separate Workshop 1.0.2 fixed a combination of sword, upgrade and quest bonuses that exceeded the shield limit. The upgrade now extends the ward to 20 turns.

## 0.38.0-alpha.1

Separated the player distribution from test scenarios and sample mods. Added the standalone Arcane Workshop quest. The Mac app carries the player runtime and starts the manager directly.
