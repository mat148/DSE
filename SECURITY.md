# Security and privacy in the experimental alpha

## What runs on your computer

Run DSE as a regular user. The Windows launcher checks the game build, attaches a debugger and reads and writes game memory. This includes temporary breakpoints, interface drawing and gameplay changes. Review [attachment](events_windows.go), [the Lua host](script_lua.go) and [the subsystem map](docs/ARCHITECTURE.md). With native content, quit Dredmor before closing DSE. For scripts alone, use **Stop DSE** and wait for disconnect. An interrupted session can end the game or leave persistent save changes.

The experimental [campaign launcher](docs/CAMPAIGNS.md) uses the installed executable with a temporary working directory and the regular Documents profile. DSE can update active floor files during recipe migration and replace a slot during recovery. The game can also write to existing saves. Keep Cloud paused and test on copies. The older [0.39 content test](docs/PLAYTEST-039.md) stages files in an offline copy. Keep it away from Steam campaigns. Use trusted Lua, XML, artwork and game files. Permission prompts and parser limits cannot guarantee safety. A mod can change inventory, health, world state and saves. Disabling it may leave those changes in place.

## Data and network access

- Keep backups of the game save directory, DSE Data and matching mods together. Recovery archives and logs can identify characters, paths and installed content. Follow [recovery instructions](docs/PLAYERS.md#recover-a-save) before reloading after a crash or sync conflict.
- Requested version checks and downloads send repository names and the DSE version to GitHub. The [launcher](github.go) makes anonymous requests. Downloads are checked against the SHA-256 digest returned by the GitHub release API. Anyone controlling the source repository can publish changed code and a matching digest. DSE core downloads are restricted to mat148/DSE. Mod downloads require matching repository, ID and version.
- Obtain builds from a trusted source. Windows binaries are unsigned and Mac builds are ad hoc signed. Compare against a trusted checksum or [build locally](docs/BUILD.md). Stop if a check fails. Leave platform protections enabled.

## Reporting

Use a private vulnerability report in the repository Security tab if available. Otherwise ask the maintainer for a private channel without describing the sensitive details publicly. Include the affected tag, platform, expected result and a minimal reproduction with synthetic data. Never post authorization codes, credentials, raw logs, save archives, memory dumps or proprietary game files. No alpha has a long-term support commitment.
