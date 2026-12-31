# Release acceptance

## 0.40.0-alpha.12

**Public alpha. Native Windows acceptance is pending.** These checks cover the supported Windows executable under CrossOver. Live scenarios ran during development of this release. The automated suite ran again on the release build.

| Check | Result |
| --- | --- |
| Release packages | Verified Windows x86 and Apple silicon CrossOver ZIP checksums, Mac wrapper installation and launch through CrossOver. |
| Automated tests | 51 passed in CrossOver, including mixed piles, changing collision flags, alternate routes, sealed exits and off-route loot. |
| Content audit | An isolated room contained all 751 loose items from the base game and three expansions. All were passable. Matching decorative objects with different collision settings behaved differently. |
| Live movement | With both pursuit and companion controls enabled on a copied save, the follower walked around shelves and over open chests. All five requested steps were confirmed. DSE detached cleanly. |

The item audit checked collision flags. It did not walk a follower over every item or validate every third-party mod. See [campaign evidence](CAMPAIGNS.md#crossover-evidence) for earlier migration and removal checks.

## Checks before recommending everyday use

- [ ] On native Windows and a second Mac, install from release assets, add a mod, launch, save, disconnect and reload. Check rollback after an interrupted update.
- [ ] With pursuit and storage together, fill and move containers, transfer stacks, restart and verify names, counts and character isolation. Test interrupted saves and recovery on copies.
- [ ] Check real Steam Cloud conflicts and active Workshop downloads separately from local file tests.

Record the exact build, OS, DLC, enabled packages and results for each run. Use isolated profiles and keep saves private.

## Historical checklist for 0.39.1-alpha.4

CrossOver downloaded all four companion packages and verified ZIP replacements, retained backups and renewed approval requirements on test installations. Simulated failures exercised file rollback. Native Windows and sudden power loss during replacement remain unverified.

Record a separate result for each platform and build. Preserve failures and skipped checks. Unit tests and synthetic mod previews do not exercise a running game.

- [ ] On a clean Windows account and a second Mac, verify package hashes, startup, empty library, attach, stop and game exit. Verify ordinary play after detach.
- [ ] Test anonymous checks against a tagged public mod and compare the installed version. Verify cancellation and private repository handling.
- [ ] Test text and tooltips at 1× after updating the font decoder. Replay the developer quest alone. Test pursuit and vision separately.
- [ ] In the isolated Wizardlands Content test, craft from the single storage ZIP, fill two cases, move and transfer stacks, save and reload. Repeat with pursuit enabled. Verify recovery and character isolation before recommending storage for campaigns.

## Historical results from 0.38 alpha 3

The older storage setup below used two packages. Use the [campaign guide](CAMPAIGNS.md) for current single-package installations.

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
| Combined mods pending | Enable an AI mod alongside a storage provider, fill two containers, transfer stacks, save, restart, check names and counts. Switch characters including two with the same name |
| Recovery pending | In an isolated profile with sync paused, interrupt a disposable save. With game closed restore a complete recovery ZIP and verify slot identity, items and mod state. Check older and mixed saves |
| Performance baseline pending | Record frame times, turn latency and pauses for matched combat, HUD and crowded-room runs with DSE off, attached and active. |
| Release review | Check hashes, supported game and SDL versions, third-party notices, artwork rights, repository history, signing and installation on a second Mac. Publish only reviewed source and release archives |

The automated CrossOver run passed 460 tests. Eight opt-in tests were skipped, covering live awareness, containers, HUD, alpha, pursuit, storage reliability, recorded events and character switching. The live Workshop run was separate. No blanket save safety guarantee is implied.
