# DSE roadmap

**Current build — 0.39.1-alpha.4 · Unreleased preview · Lua API 1**

The goal is to let mod authors add mechanics to the original Dungeons of Dredmor without needing a custom DSE build for each mod. Windows is the primary player platform. CrossOver is the day-to-day test environment on Mac.

**Next decision — can we invite outside testers?** Complete the current platform and recovery checks in the acceptance checklist before widening the alpha. Later milestones are proposals in priority order. The numbers indicate sequence, not release dates.

[Current API](docs/MODDING.md) · [Acceptance checklist](docs/ACCEPTANCE.md) · [Workshop playthrough](docs/WORKSHOP-PLAYTEST.md) · [Release notes](CHANGELOG.md)

## What works today

0.39.1 adds on-demand GitHub release checks and installation for the launcher and mods. Private mods use local ZIP installation. Next update work includes compatibility checks, one-click rollback and signed self-updates. The original Workshop milestones below remain open.

The [0.39 content preview](docs/PLAYTEST-039.md) combines multiple DSE packages in a prepared offline profile. Windows, Steam deployment, existing saves and unchanged classic imports remain open.

The [Arcane Workshop](https://github.com/mat148/DSE-Arcane-Workshop) playthrough demonstrated a scripted resource, three hotbar abilities, equipment bonuses, a quest, an animated gate, a summon and saved progress in the original game under CrossOver. A separate chase confirmed three redirected steps around a gate.

There are limits. Scripts can invoke supported native effects and items. A scripted quest can track its own objectives. The current API cannot freely define native skill trees, rewrite the game's quest journal or regenerate a floor. Custom objects occupy existing tiles.

## 0.38 · Prepare a private beta

Use disposable characters and independent backups. Record the build, platform, DLC, steps, expected result and actual outcome for each test in the [acceptance checklist](docs/ACCEPTANCE.md).

| Priority | Test | Evidence needed to pass |
| --- | --- | --- |
| 1 | Clean Windows install | On a standard account, start with an empty mod list, import a package, reject a duplicate, restart, connect and disconnect. Continue playing with the original controls and spell bar restored. |
| 2 | Save integrity | Interrupt a transfer and a save in an isolated profile. Restore a complete matching checkpoint with sync paused. Compare item counts and character identity. Check older saves and mixed cloud files separately. |
| 3 | Character isolation | Reload after a non-permadeath death. Then lose a permadeath character carrying a full case and create another with the same name without restarting. Only the original surviving character recovers its items. |
| 4 | Mod compatibility | Run pursuit and storage together through combat, floor changes and repeated saves with two full cases. Account for every stack. Test the base game and DLC combinations, including a missing dependency. |
| 5 | CrossOver and gameplay | Verify a second Mac install and upgrade, the previously tested 1280×720 and 1280×800 window sizes, natural companion injury and healing, actual ward absorption, and expiry at 12 and 20 turns. |
| 6 | Performance | Record frame times, turn latency and pauses with DSE off, attached, and running the same combat, HUD and crowded-room scenarios. Keep the results as the baseline for later releases. |

**Stop the release** for unexplained loss or duplication, state crossing characters, a failed restore, or a disconnect that leaves the game unstable. Fix and repeat the affected test. Record unverified configurations explicitly.

The player installation stays empty. [DSE Starter](https://github.com/mat148/DSE-Starter) and the Workshop are optional developer resources. Personal gameplay mods remain independent projects. None is required to launch DSE.

## Proposed development milestones

For each milestone, build one small playable example first. Test it in the original game with the feature enabled and disabled. If the example needs an exception for one particular mod, revise the API or defer the feature. Keep new demonstrations outside the player installation.

### 0.39 · Mod installation and compatibility

**Player goal** — Manage classic XML mods and Lua mods together. Keep existing mods unchanged and let authors add optional scripting later.

Today Dredmor loads XML content separately. DSE scripts can respond to supported content in the running game, but DSE cannot identify its Workshop source. These steps are proposed for 0.39.

| Milestone ID | Milestone | How to verify it |
| --- | --- | --- |
| Workshop 1 | Discover local and Steam Workshop mods | Compare the list with Dredmor’s launcher. Distinguish installed, enabled and confirmed active mods. Show unknown when activation cannot be verified. |
| Workshop 2 | Import classic XML ZIPs unchanged | Install an existing archive through DSE without adding Lua or a manifest. Confirm Dredmor loads its content once and the original archive stays unchanged. |
| Workshop 3 | Manage classic, scripted and hybrid mods in one list | Show source, dependencies, conflicts and load order. Verify enable and disable changes after restart. If Dredmor requires manual activation, direct the player to its launcher. Leave Workshop files and updates under Steam’s control. |
| Workshop 4 | Support hybrid mods | Pair a native mod with optional Lua behavior. Disable the script and verify the original content still works. Prevent duplicate installation when Steam already supplies the native mod. |
| Workshop 5 | Expose mod status and dependencies to Lua | Let authors query active mods by stable ID and declare required or optional dependencies. Test missing, disabled and incompatible versions. Skip optional features safely and explain blocked starts. |
| Workshop 6 | Test real third-party Workshop mods | On Windows and CrossOver, compare the same save copy with DSE off, attached and running a Lua companion. Verify a modded item triggers the expected event once, then repeat after a Workshop update and reload. Record tested versions and limitations. |

**Installation and recovery** — Keep these checks throughout the series.

- Show required API versions, game content, native companion packages, permission changes and conflicts before launch.
- Support replacing a mod while preserving the previous package and its matching saved state. Explain when rollback requires restoring a save.
- Give authors useful file and line information for script errors. Provide a diagnostic summary that omits personal data by default.

**Playtest** — Install two compatible mods, try a conflicting version, remove a required companion and introduce a Lua error. The launcher identifies each affected package, leaves the known-good installation recoverable and explains how to proceed.

### 0.40 · Custom abilities, resources and equipment

**Author goal** — Build a character archetype without adding special cases to DSE.

- Prototype Lua-defined abilities with targeting, costs, cooldowns, icons and clear failure feedback. Preserve player hotbar choices where possible.
- Connect custom resources to equipment and combat events. Explore grants from native XML items and skills before attempting deeper character creation changes.
- Establish how two mods can modify the same effect without charging twice or leaving bonuses behind.

**Playtest** — Equip a relic that grants a targeted power. Miss, cancel, cast, unequip and reload. Only a confirmed action spends the resource. The bonus and ability disappear when the relic is removed. Test a second mod using the same API.

### 0.41 · In-game interfaces and quality of life

**Author goal** — Create a usable in-game panel without writing a custom renderer for each mod.

- Add reusable windows, lists, grids, tooltips, keyboard navigation and focus rules. Keep the cursor above mod UI and prevent input from reaching covered controls.
- Test one reversible change to an existing game screen, such as adding a filter to inventory. Investigate main-menu integration separately.

**Playtest** — Open a custom equipment browser alongside inventory and crafting. Drag it, inspect overlapping items, switch focus and close it. One click produces one action. Disconnect restores the original UI.

### 0.42 · Monster behavior, companions and bosses

**Author goal** — Give individual creatures distinct decisions and reactions.

- Explore per-creature targeting, retreat, pursuit and species-specific disposition. Treat follower navigation as a separate behavior to verify.
- Add encounter phases driven by verified damage and health thresholds. Distinguish ownership, friendliness and hostility when targeting companions.

**Playtest** — A boss retreats at half health and summons help once. A follower navigates around water to rejoin the player. An enemy behind a wall stays unaware until it has a valid reason to engage. Reload mid-encounter and verify that the phase does not replay.

### 0.43 · Quests and dungeon encounters

**Author goal** — Connect multiple rooms and floors into a persistent, branching encounter.

- Prototype named objectives, branching choices, a scripted journal and one-time rewards. Carry stable quest references across floor changes and reloads.
- Connect switches, traps, gates and other existing object capabilities. Keep terrain editing separate.

**Playtest** — Complete a two-floor quest by fighting or negotiating. Revisit the first room, reload before and after the reward, and verify the chosen branch and object states. A second same-name character starts fresh.

## Beyond these milestones

| Direction | First question to answer |
| --- | --- |
| Dungeon editing and generation — deferred | Can a single reversible tile change keep drawing, collision, pathfinding, sight, minimap and saved geometry consistent? Only then consider room placement or generator changes. |
| Native character creation and main menu — research | Can one custom choice survive save and reload and leave the original menus usable when the mod is absent? |
| Game performance — ongoing investigation | Which slowdowns come from DSE and which occur in the unmodified game? Profile before changing engine behavior. |
| Multiplayer — exploratory | Can two isolated sessions replay the same short sequence of turns and agree on state? No networking or multiplayer release is scheduled. |

## What earns a 1.0 release

A stable release depends on reliability and a documented API. The research projects above are optional.

- Publish a supported game, DLC and platform matrix with known limitations. Repeat the critical tests on native Windows and CrossOver.
- Document API compatibility, deprecation, migration and rollback. Verify that an existing API 1 mod still works or has an explicit migration path.
- Have an independent developer build a mod from the template and a tester install, update and remove it using only the published guides.
- Resolve outstanding save and disconnect failures. Compare performance with the 0.38 baseline and document accepted limits.
- Before any public distribution, review repository history, licenses, artwork, third-party notices, signing and release checksums. Make a separate decision about public visibility.
