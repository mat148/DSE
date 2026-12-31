# Archived CrossOver content test for 0.39.1

> This page records an older development setup. For current releases use the [player guide](PLAYERS.md) and [campaign instructions](CAMPAIGNS.md). The current launcher connects automatically.

This is an offline development profile for the supported Windows build with Wizardlands. The app does not supply the game or provision a bottle. A prepared Mac needs a separate DSEContent bottle with local Documents, an offline game copy in C:\ContentGame, a pristine copy of its expansion3 directory in C:\ContentBase and an empty native mods directory. Turn off Steam Cloud and Workshop in this copy. Never point either directory at Steam or a campaign.

1. Put trusted mod folders or ZIPs in ~/Library/Application Support/DSE/Current/ContentPreview/Mods. DSE.app opens the Steam manager directly. With DSE closed, run `open ~/Applications/DSE.app --args --content-preview` in Terminal to launch this isolated profile.
2. Review and enable packages. Choose **Launch game**, then **Start DSE** at the main menu. Start a disposable character.
3. After saving, wait for confirmation. Stop DSE before quitting the game. Keep the exact native content with the save. If the profile has saves, changing the content fingerprint or losing the profile marker blocks staging.
4. To change a test set, use a fresh offline profile. Never delete a game's saves to bypass a warning.

See the [package format](MODDING.md#native-content-in-a-dse-package). DSE appends supported records in mod ID order to a fresh copy of the last expansion, checks common collisions, then swaps the prepared directory into the offline clone. The launcher checks the executable and original tables. It never needs to approve a particular mod ID. Native XML can still cause game failures. Use trusted packages only.

## Evidence for alpha 2

- The packaged launcher opened the isolated game, started three mods together and stopped cleanly. The live catalog contained a new item from a wrapped ZIP, a spell from a folder and a storage item. No native launcher mod was enabled.
- In a separate fresh run with those tables and starting ingredients provided by a test room, one anvil craft consumed one stick and one ingot and added one storage item. The stock room file was restored afterward.
- A different portable storage package loaded alone. Its catalog entry replaced the previous additions. The earlier spell, item and PNG were absent.
- Automated tests cover deterministic merges, conflicting records, malformed input, content review, save mismatch refusal and custom skin dimensions. Live skill and monster definitions, spell casting, full storage transfer and reload cycles on this path, native Windows and Steam campaigns remain unverified.
