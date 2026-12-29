# Dredmor Script Extender

**0.40.0-alpha.5 · Experimental prerelease**
DSE runs Lua mods alongside the original Windows version of Dungeons of Dredmor. Mods can respond to combat, add spell-bar abilities and interactive objects, and keep state across saves. You supply the game. A fresh install contains **no mods**.

> DSE temporarily attaches a debugger. A crash can end the game, and changes made during play can persist in saves. Use a disposable character, independent backups and trusted mods. Native Windows acceptance is pending.

[Roadmap](ROADMAP.md) · [Version tags](https://github.com/mat148/DSE/tags) · [Release notes](CHANGELOG.md) · [Testing status](docs/ACCEPTANCE.md)

## Before you download

Review [what DSE changes and sends](SECURITY.md), [build and verify the package](docs/BUILD.md) or check [published releases](https://github.com/mat148/DSE/releases). If no matching player ZIP is listed, that version is source-only. A tag alone does not indicate a tested build. CrossOver results apply to specific tests and builds.

## Start here

1. [Download the Windows or Mac CrossOver player ZIP](https://github.com/mat148/DSE/releases/tag/v0.40.0-alpha.5) or [build from this checkout](docs/BUILD.md). GitHub's source archive contains source code. Windows users should extract the complete player ZIP to a writable folder. On Mac use DSE.app with CrossOver and its Steam bottle.
2. [Check compatibility and back up your saves](docs/PLAYERS.md). The tested game is the 32-bit Windows build of Dredmor 1.1.4. Use windowed mode at 1×.
3. Pick a mod below, choose **Add ZIP**, review **Details** and enable it.
4. In alpha.5, choose **Launch game**. DSE starts automatically with enabled mods. Wait for the backup check before loading a character.
5. Save while connected. Wait for **Mod data saved**. With native mods, quit Dredmor before closing DSE. With scripts alone, use **Stop DSE** and wait for disconnect. See [removing native mods](docs/CAMPAIGNS.md#removing-native-mods).

## Version checks

Install mods with **Add ZIP**. Close Dredmor and stop monitoring. Click the refresh icon beside the DSE version or a selected mod’s version to check GitHub and install an available update. Checks include prereleases. Reopen DSE after a core update. Review changed mods and enable them again. See [updates and recovery](docs/GITHUB.md).

**Coming from 0.39.1-alpha.3 or earlier?** Install the current build manually once. Preserve Mods, Data and matching game saves. The Mac build requires Apple silicon and CrossOver.

Native Windows validation is still pending.

## Existing mods and Steam Workshop

**Keep using Dredmor’s launcher for classic XML mods**, including those installed through Steam Workshop. Enable them before starting the game. You can leave their files unchanged. DSE’s **Add ZIP** currently requires a DSE package containing `dse.json` and `main.lua`.

**Experimental in this checkout** — DSE can start the installed Windows Steam executable with [native XML and artwork](docs/MODDING.md#native-content-in-a-dse-package) from multiple DSE packages. Close Dredmor, enable the packages and choose **Launch game**. In alpha.5 the launcher connects automatically. Use copies of saves with Cloud paused. Starting with alpha.3, Launch game backs up supported existing saves and adds new public crafting recipes automatically, preserving learned recipes. Direct Steam launches skip the staged files and all content checks. See [campaign testing and limitations](docs/CAMPAIGNS.md). The earlier 0.39.1 release still requires the [offline test profile](docs/PLAYTEST-039.md).

**Steam Workshop integration is experimental. End-to-end gameplay support remains untested.**

In one read-only CrossOver test with [Radiant Wizard](https://steamcommunity.com/sharedfiles/filedetails/?id=74479139), a diagnostic found all 23 spell definitions in Dredmor’s live catalog. Sixteen passed DSE’s casting checks, including helper effects. Seven used unsupported template targeting. A Lua test confirmed that `dse.can_cast_at` accepted Light Dart for a nearby monster. The player cast the spell manually. We have yet to verify a Lua-initiated cast or confirm that DSE attributes the resulting damage to the correct spell in a live Lua event.

**Ideas for companion mods, still untested with Workshop content**

- Award a Radiance charge when Light Dart hits and display the charges on a custom HUD.
- Trigger a bonus when the player equips a weapon added by another mod.
- Invoke a compatible Workshop spell from a scripted ability.

Finding a spell in the game’s catalog does not prove that a character has learned it or identify which mod supplied it. The test used local files to identify Radiant Wizard. Lua cannot currently query active Workshop IDs. The [0.39 roadmap](ROADMAP.md#039--mod-installation-and-compatibility) covers discovery, unchanged XML imports and dependency checks.

## Companion repositories for mod developers

### [DSE Starter](https://github.com/mat148/DSE-Starter) · 1.1.1

Use this two-file template to create your own Lua mod. Copy the manifest and script, choose a unique ID, then add your own event handlers.

### [The Arcane Workshop](https://github.com/mat148/DSE-Arcane-Workshop) · 1.0.2

Play a short quest that teaches you how to build a more complex DSE mod. Charge runes, raise a ward, forge a sword and summon a guardian. Then follow the [code walkthrough](https://github.com/mat148/DSE-Arcane-Workshop/blob/main/WALKTHROUGH.md) to see how the HUD, hotbar abilities, interactive gate and saved quest progress work together.

## Personal mods by mat148

These are independent gameplay mods I created with DSE. Both are optional and have their own installation instructions.

- **[Smarter Monsters](https://github.com/mat148/DSE-Smarter-Monsters) · 1.2.1** helps pursuing monsters adjust their routes as you move, corrects directional vision and lets you choose whether monsters can randomly start peaceful.
- **[Pocket Bookcases](https://github.com/mat148/DSE-Pocket-Bookcases) · 4.0.0-alpha.4** lets you craft, name and move 48-slot bookcases in the Pocket Dimension. Requires Conquest of the Wizardlands. Test only on copied saves with the experimental launcher.

## Documentation

| Audience | Guides |
| --- | --- |
| Players | [Install, update and troubleshoot](docs/PLAYERS.md) · [Save recovery](docs/START%20HERE.txt) |
| Mod authors | [Lua API 1, events and permissions](docs/MODDING.md) · [Workshop walkthrough](https://github.com/mat148/DSE-Arcane-Workshop/blob/main/WALKTHROUGH.md) |
| Contributors | [Build](docs/BUILD.md) · [Architecture](docs/ARCHITECTURE.md) · [Contributing](CONTRIBUTING.md) |
| Testers | [Acceptance checklist](docs/ACCEPTANCE.md) · [Workshop results](docs/WORKSHOP-PLAYTEST.md) |

DSE is independent of Gaslamp Games. See [third-party notices](licenses/Notices.txt).

## License

Original code and documentation are available under the [MIT License](LICENSE). Keep the copyright and license notice with copies or substantial portions of the software. Dungeons of Dredmor and third-party materials remain subject to their own terms.
