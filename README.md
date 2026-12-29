# Dredmor Script Extender

DSE 0.38.0-alpha.2 runs Lua mods alongside the original 32-bit Windows game. Bring your own supported copy of Dungeons of Dredmor. This experimental build attaches a debugger and can change saves. Use disposable characters and independent backups.

[Player guide](docs/START%20HERE.txt) · [Lua API and starter](docs/MODDING.md) · [Test checklist](docs/ACCEPTANCE.md)

## Start playing

On Windows extract the complete portable ZIP to a writable directory and run DSE.exe. On Mac use DSE.app with CrossOver in your home Applications folder and the Steam bottle. The Mac wrapper requires macOS 13 or later on the build architecture. The only included example is Trail Counter, an editable starter disabled by default. The Windows binary is unsigned. The Mac app is ad hoc signed.

Use **Add ZIP**, read **Details**, then **Enable**. Start DSE at the main menu. Save while connected and wait for mod data confirmation. Stop DSE before exiting. Keep Data and your installed mods together when upgrading. Confirm dependencies before loading an existing character.

## Optional packages

| Package | What to try |
| --- | --- |
| Smarter Monsters 1.2.0 | Pursuit, directional sight and random peaceful starts |
| Pocket Bookcases 3.5.4 | Craftable 48-slot storage. Install the native PocketBookcases.zip separately in Dredmor and enable Conquest of the Wizardlands |
| The Arcane Workshop 1.0.1 | Standalone developer quest with an interactive HUD, three powers, equipment bonuses, a guardian and a persistent gate |
| DSE Starter 1.0.0 (included) | Trail Counter, a two-file introduction to events and state |

## Build the player package

Use Go 1.25 or newer. Run `DSE_CORE_ONLY=1 go run ./packaging` from the repository root. Compare the SHA-256 file in dist with the built archive. On macOS with the Swift toolchain, follow with `sh packaging/build-mac.sh "$(mktemp -d)"`. This produces a Mac ZIP for the current architecture. No game files are required to compile.

The current release is a local candidate. Native Windows, DLC combinations and an independent install still need testing. Review licensing and asset provenance before publication. DSE is independent of Gaslamp Games.
