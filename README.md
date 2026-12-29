# Dredmor Script Extender

**0.38.0-alpha.3 · Private testing**
DSE runs Lua mods alongside the original Windows version of Dungeons of Dredmor. Mods can respond to combat, add spell-bar abilities and interactive objects, and keep state across saves. You supply the game. A fresh install contains **no mods**.

> DSE temporarily attaches a debugger. A crash can end the game, and changes made during play can persist in saves. Use a disposable character, independent backups and trusted mods. Native Windows acceptance is pending.

## Start here

1. Get a trusted player build or [build from this checkout](docs/BUILD.md). GitHub's source archive contains source code. Windows users should extract the complete player ZIP to a writable folder. On Mac use DSE.app with CrossOver and its Steam bottle.
2. [Check compatibility and back up your saves](docs/PLAYERS.md). The tested game is the 32-bit Windows build of Dredmor 1.1.4. Use windowed mode at 1×.
3. Pick a mod below. Use **Add ZIP** for its DSE package, review **Details**, then select **Enable**. Start DSE at the game’s main menu and wait for the backup check before loading a character.
4. Save while connected. Wait for **Mod data saved**, then use **Stop DSE** and wait for disconnect before exiting.

## Companion repositories

Each project has its own version and installation instructions. Access to each private repository is separate.

| Project | Start here if you want to… |
| --- | --- |
| [DSE Starter 1.0.0](https://github.com/mat148/DSE-Starter) | Learn Lua events with Trail Counter, a five-move gold reward |
| [The Arcane Workshop 1.0.1](https://github.com/mat148/DSE-Arcane-Workshop) | Play a short quest with three powers, a guardian, an upgrade and an animated gate |
| [Smarter Monsters 1.2.0](https://github.com/mat148/DSE-Smarter-Monsters) | Change pursuit, directional sight and random peaceful starts |
| [Pocket Bookcases 3.5.4](https://github.com/mat148/DSE-Pocket-Bookcases) | Craft movable storage with Wizardlands and a separate native mod |

## Documentation

| Audience | Guides |
| --- | --- |
| Players | [Install, update and troubleshoot](docs/PLAYERS.md) · [Save recovery](docs/START%20HERE.txt) |
| Mod authors | [Lua API 1, events and permissions](docs/MODDING.md) · [Workshop walkthrough](https://github.com/mat148/DSE-Arcane-Workshop/blob/main/WALKTHROUGH.md) |
| Contributors | [Build](docs/BUILD.md) · [Architecture](docs/ARCHITECTURE.md) · [Contributing](CONTRIBUTING.md) |
| Testers | [Acceptance checklist](docs/ACCEPTANCE.md) · [Workshop results](docs/WORKSHOP-PLAYTEST.md) · [Release notes and roadmap](CHANGELOG.md) |

DSE is independent of Gaslamp Games. See [third-party notices](licenses/Notices.txt). Keep the source and builds private pending license and artwork review.
