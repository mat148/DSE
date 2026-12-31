# Dredmor Script Extender (DSE)

**0.40.0-alpha.12 · Public alpha · Lua API 1**

DSE runs Lua mods alongside the original Windows version of Dungeons of Dredmor. Mods can respond to combat, change monster behavior, add interactive objects and interfaces, and keep progress across saves. You supply the game. DSE ships with an empty mod list.

[Download DSE for Windows or Mac](https://github.com/mat148/DSE/releases/tag/v0.40.0-alpha.12) · [Player guide](docs/PLAYERS.md) · [Release notes](CHANGELOG.md) · [Testing status](docs/ACCEPTANCE.md)

> **Before playing**, back up the complete Dredmor profile, DSE Data and Mods together. Use a disposable character and trusted mods. DSE attaches a debugger while you play. A crash can end the game, and gameplay changes can persist in saves. Native content can change recipes across supported saves before character selection. Pause Steam Cloud and test native content on an isolated profile with copied saves. See [risks and recovery](SECURITY.md).

## Install DSE

Use the supported **32-bit Windows build of Dredmor 1.1.4** in windowed mode at 1×. Choose a player ZIP under **Assets** on the release page. GitHub’s source archives are for developers.

| Platform | Download and run |
| --- | --- |
| Windows | Extract the entire `-win-x86.zip` to a writable folder. Open `DSE.exe`. Native Windows validation is pending. |
| Apple silicon Mac | Extract the `-Mac-CrossOver.zip` and open `DSE.app`. Install CrossOver in `~/Applications` and the Windows game in the bottle named `Steam`. |

## Choose a mod

These optional gameplay mods are separate downloads. Keep each mod ZIP intact.

| Mod | What it does | How to start |
| --- | --- | --- |
| [Smarter Monsters 1.3.0](https://github.com/mat148/DSE-Smarter-Monsters/releases/tag/v1.3.0) | Improves pursuit and follower routing, corrects directional vision and lets you adjust random peaceful encounters. | **Launch game** or **Connect** for scripts alone. |
| [Pocket Bookcases 4.0.0-alpha.4](https://github.com/mat148/DSE-Pocket-Bookcases/releases/tag/v4.0.0-alpha.4) | Craft portable 48-slot storage for the Pocket Dimension. Requires Conquest of the Wizardlands. | Always use **Launch game**, including when both mods are enabled. |

## Start and stop a session

1. Close Dredmor. In DSE choose **Add ZIP**, select the mod ZIP, review **Details** and enable it.
2. Choose **Launch game**. DSE starts automatically. Wait for the backup check before loading a character. If you opened Dredmor manually, **Connect** works for script-only mods in the same Windows session or bottle.
3. Save while connected and wait for **Mod data saved**. With native content, quit Dredmor before closing DSE. With scripts alone, choose **Stop DSE** and wait for disconnect.

If a session ends unexpectedly, [review recovery](docs/PLAYERS.md#recover-a-save) before saving again. To disable native content, [check dependencies](docs/CAMPAIGNS.md#removing-native-mods) before removing its ZIP.

## Version checks

Install mods with **Add ZIP**. Close Dredmor and stop monitoring. Click the refresh icon beside the DSE version or a selected mod’s version to check GitHub and install an available update. Checks include prereleases. Reopen DSE after a core update. Review changed mods and enable them again. See [updates and recovery](docs/GITHUB.md).

**Coming from 0.39.1-alpha.3 or earlier?** Install the current build manually once. Preserve Mods, Data and matching game saves. The Mac build requires Apple silicon and CrossOver.

## Existing mods and Steam Workshop

**Keep using Dredmor’s launcher for classic XML mods**, including those installed through Steam Workshop. Enable them before starting the game. You can leave their files unchanged. DSE’s **Add ZIP** currently requires a DSE package containing `dse.json` and `main.lua`.

DSE packages can include [native XML and artwork](docs/MODDING.md#native-content-in-a-dse-package). DSE stages those files and migrates supported crafting recipes before the game opens. Starting directly through Steam skips those steps. See the [campaign guide](docs/CAMPAIGNS.md).

**Steam Workshop integration is experimental. End-to-end gameplay support remains untested.**

In one read-only CrossOver test with [Radiant Wizard](https://steamcommunity.com/sharedfiles/filedetails/?id=74479139), a diagnostic found all 23 spell definitions in Dredmor’s live catalog. Sixteen passed DSE’s casting checks, including helper effects. Seven used unsupported template targeting. A Lua test confirmed that `dse.can_cast_at` accepted Light Dart for a nearby monster. The player cast the spell manually. We have yet to verify a Lua-initiated cast or confirm that DSE attributes the resulting damage to the correct spell in a live Lua event.

Finding a spell in the game’s catalog does not prove that a character has learned it or identify which mod supplied it. The test used local files to identify Radiant Wizard. Lua cannot currently query active Workshop IDs. The [roadmap](ROADMAP.md) covers discovery, unchanged XML imports and dependency checks.

## Companion repositories for mod developers

### [DSE Starter](https://github.com/mat148/DSE-Starter) · 1.1.1

Use this two-file template to create your own Lua mod. Copy the manifest and script, choose a unique ID, then add your own event handlers.

### [The Arcane Workshop](https://github.com/mat148/DSE-Arcane-Workshop) · 1.0.2

Play a short quest that teaches you how to build a more complex DSE mod. Charge runes, raise a ward, forge a sword and summon a guardian. Then follow the [code walkthrough](https://github.com/mat148/DSE-Arcane-Workshop/blob/main/WALKTHROUGH.md) to see how the HUD, hotbar abilities, interactive gate and saved quest progress work together.

## Documentation

| Audience | Guides |
| --- | --- |
| Players | [Install, update and troubleshoot](docs/PLAYERS.md) · [Save recovery](docs/PLAYERS.md#recover-a-save) · [Native campaigns](docs/CAMPAIGNS.md) |
| Mod authors | [Lua API 1, events and permissions](docs/MODDING.md) · [Workshop walkthrough](https://github.com/mat148/DSE-Arcane-Workshop/blob/main/WALKTHROUGH.md) |
| Contributors | [Build](docs/BUILD.md) · [Architecture](docs/ARCHITECTURE.md) · [Contributing](CONTRIBUTING.md) |
| Testers | [Acceptance checklist](docs/ACCEPTANCE.md) · [Workshop results](docs/WORKSHOP-PLAYTEST.md) |

DSE is independent of Gaslamp Games. See [third-party notices](licenses/Notices.txt).

## License

Original code and documentation are available under the [MIT License](LICENSE). Keep the copyright and license notice with copies or substantial portions of the software. Dungeons of Dredmor and third-party materials remain subject to their own terms.
