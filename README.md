# Dredmor Script Extender

**0.38.0-alpha.3 · Private testing**
DSE runs Lua mods alongside the original Windows version of Dungeons of Dredmor. Mods can respond to combat, add spell-bar abilities and interactive objects, and keep state across saves. You supply the game. A fresh install contains **no mods**.

> DSE temporarily attaches a debugger. A crash can end the game, and changes made during play can persist in saves. Use a disposable character, independent backups and trusted mods. Native Windows acceptance is pending.

## Start here

1. Get a trusted player build or [build from this checkout](docs/BUILD.md). GitHub's source archive contains source code. Windows users should extract the complete player ZIP to a writable folder. On Mac use DSE.app with CrossOver and its Steam bottle.
2. [Check compatibility and back up your saves](docs/PLAYERS.md). The tested game is the 32-bit Windows build of Dredmor 1.1.4. Use windowed mode at 1×.
3. Pick a mod below. Use **Add ZIP** for its DSE package, review **Details**, then select **Enable**. Start DSE at the game’s main menu and wait for the backup check before loading a character.
4. Save while connected. Wait for **Mod data saved**, then use **Stop DSE** and wait for disconnect before exiting.

## Companion repositories for mod developers

### [DSE Starter](https://github.com/mat148/DSE-Starter) · 1.0.0

Use this template to create your own Lua mod. Copy the manifest and script, give your mod a unique ID, then replace the sample reward with your own behavior. The included Trail Counter example shows how to listen for movement, save progress and request a change to the game.

### [The Arcane Workshop](https://github.com/mat148/DSE-Arcane-Workshop) · 1.0.1

Play a short quest that teaches you how to build a more complex DSE mod. Charge runes, raise a ward, forge a sword and summon a guardian. Then follow the [code walkthrough](https://github.com/mat148/DSE-Arcane-Workshop/blob/main/WALKTHROUGH.md) to see how the HUD, hotbar abilities, interactive gate and saved quest progress work together.

## Personal mods by mat148

These are independent gameplay mods I created with DSE. Both are optional and have their own installation instructions.

- **[Smarter Monsters](https://github.com/mat148/DSE-Smarter-Monsters) · 1.2.0** helps pursuing monsters adjust their routes as you move, corrects directional vision and lets you choose whether monsters can randomly start peaceful.
- **[Pocket Bookcases](https://github.com/mat148/DSE-Pocket-Bookcases) · 3.5.4** lets you craft, name and move 48-slot bookcases in the Pocket Dimension. It requires Conquest of the Wizardlands and a separate native mod.

## Documentation

| Audience | Guides |
| --- | --- |
| Players | [Install, update and troubleshoot](docs/PLAYERS.md) · [Save recovery](docs/START%20HERE.txt) |
| Mod authors | [Lua API 1, events and permissions](docs/MODDING.md) · [Workshop walkthrough](https://github.com/mat148/DSE-Arcane-Workshop/blob/main/WALKTHROUGH.md) |
| Contributors | [Build](docs/BUILD.md) · [Architecture](docs/ARCHITECTURE.md) · [Contributing](CONTRIBUTING.md) |
| Testers | [Acceptance checklist](docs/ACCEPTANCE.md) · [Workshop results](docs/WORKSHOP-PLAYTEST.md) · [Release notes and roadmap](CHANGELOG.md) |

DSE is independent of Gaslamp Games. See [third-party notices](licenses/Notices.txt). Keep the source and builds private pending license and artwork review.
