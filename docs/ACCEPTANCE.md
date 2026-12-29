# 0.38 alpha 3 acceptance

See the [roadmap](../ROADMAP.md) for priorities and release criteria.

Use only disposable characters. Record OS, game build, DLC, enabled mod versions, observed behavior and failures. Remove personal details before sharing any logs.

| Check | Evidence or required result |
| --- | --- |
| Fresh manager | CrossOver window test passed with empty library, Start disabled, Add ZIP available and developer controls hidden |
| Separate ZIPs | Player packages contain no mods. The loader imported each of the four packages, required explicit enable, reopened with matching content and ran a synthetic preview. The native ZIP matched its four source files |
| Mac migration | A temporary update preserved edited, unknown and linked packages. The single local install archived the unchanged examples and retained Data. The updater checks for an empty Mods directory on a fresh install and preserves local files on update |
| Live Workshop | [Quest, equipment, upgrade, guardian, gate, pursuit and save/reload playthrough](WORKSHOP-PLAYTEST.md) passed in the isolated game |
| Workshop remaining | Check actual damage absorption and duration, naturally injured allies and additional resolutions |
| Native Windows pending | Extract on a clean standard account, check empty startup, reject a duplicate ZIP, enable one mod, restart, connect and stop. Verify the game continues and original skills return |
| DLC matrix pending | Test base game alone, each supported expansion combination and all DLC. Confirm missing content fails safely. Test storage with Wizardlands and both required packages |
| Combined mods pending | Enable Smarter Monsters with Pocket Bookcases, fill two cases, transfer stacks, save, restart, check names and counts. Switch characters including two with the same name |
| Recovery pending | In an isolated profile with sync paused, interrupt a disposable save. With game closed restore a complete recovery ZIP and verify slot identity, items and mod state. Check older and mixed saves |
| Performance baseline pending | Record frame times, turn latency and pauses for matched combat, HUD and crowded-room runs with DSE off, attached and active. |
| Release review | Check hashes, supported game and SDL versions, third-party notices, artwork rights, repository history, signing and installation on a second Mac. Publish only reviewed source and release archives |

The automated CrossOver run passed 460 tests. Eight opt-in tests were skipped, covering live awareness, bookcases, HUD, alpha, pursuit, shelf reliability, recorded events and character switching. The live Workshop run was separate. No blanket save safety guarantee is implied.
