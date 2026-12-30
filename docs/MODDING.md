# DSE modding guide for API 1

DSE 0.40.0-alpha.12 runs Lua source next to the original Windows game. The public API uses copied values and temporary actor IDs. It exposes no game pointers, filesystem, native calls or generic memory access. Use trusted mods. Runtime limits reduce the impact of mistakes and do not guarantee security against hostile code.

## Developer template and playable example

- **[DSE Starter](https://github.com/mat148/DSE-Starter)** is a template for creating your own mod. Copy the two files shown below, choose a unique ID and replace the sample behavior.
- **[The Arcane Workshop](https://github.com/mat148/DSE-Arcane-Workshop)** is a playable quest and a worked example. Follow the [walkthrough](https://github.com/mat148/DSE-Arcane-Workshop/blob/main/WALKTHROUGH.md) to connect a custom resource, spell-bar abilities, a guardian and an interactive gate to persistent quest progress.

A fresh installation contains no mods. Use **Add ZIP** to play a packaged mod. For an editable copy, use **Open folder** and extract the mod under Mods. Keep only one copy per ID.

Each detected character change or game restart creates new Lua runtimes. Queued changes and actor IDs expire. A matching save can restore stored values, so reset per-connection flags on session.start. Stop DSE before editing or changing the enabled set.

## GitHub distribution

Every dse.json requires `author` (public display name, up to 72 characters) and `url` (the full HTTPS GitHub repository URL). Replace the example values before distributing a mod. Keep one mod per repository. Older manifests must add both fields.

Version your manifest with semantic versions such as `1.2.1` or `1.2.1-alpha.10`. Match the tag to the manifest, optionally prefixing the tag with `v`. Attach one mod ZIP (up to 2 MiB) to a public GitHub release. Keep the mod ID and repository URL stable. DSE compares up to 100 packaged releases, includes prereleases and picks the highest semantic version. Tags remain visible independently of release drafts. Version checks compare version numbers and cannot detect changes published under the same version.

Put dse.json and main.lua at the ZIP root or inside one enclosing folder. Distribute the ZIP independently.

The package uses the existing DSE validator and starts disabled. Review changes to native content carefully. Steam Workshop files and existing installations are left in place. Network access belongs to the launcher only. Use Add ZIP for private packages.

## Make a mod

Create `Mods/dse-starter` and put these two UTF-8 files inside it. Refresh DSE, enable **DSE Starter** and start monitoring at the main menu. Load a disposable character. The starter runs silently. Add a visible effect to verify your event handler.

**dse.json**

```json
{
  "api": 1,
  "id": "dse-starter",
  "name": "DSE Starter",
  "version": "1.1.1",
  "author": "mat148",
  "url": "https://github.com/mat148/DSE-Starter",
  "description": "A starting point for your own Lua mod. Logs a message when a character connects.",
  "permissions": []
}
```

**main.lua**

```lua
dse.on("session.start", function()
    dse.log("DSE Starter loaded.")
end)
```

To start from an example, copy its folder or extract its ZIP. Give the copy a new ID and name, then move the folder into Mods. DSE blocks every copy of a duplicate ID. Names, permissions, versions, artwork and code changes affect approval. Review the package and re-enable it. Reconnect for edits to take effect.

The ID starts with a lower-case letter and uses up to 48 lower-case letters, digits, underscores or hyphens. Name, version, author and url are required. Description, permissions, self_spells, target_spells, tile_spells, pngs and drops are optional. Keep the manifest under 16 KiB, Lua under 64 KiB and the ZIP under 2 MiB with at most 128 entries. DSE loads only dse.json, main.lua and declared PNGs. DSE reads ZIPs in memory. XML game mods still use Dredmor's launcher.

## Mod lifecycle

Register handlers during initialization with `dse.on(eventName, function(e) ... end)`. Register at least one handler or a monster policy. Use runtime functions inside callbacks. DSE loads enabled packages by lexical ID, then calls up to four handlers per event in registration order. Up to 32 packages can run. A script error disables that mod for this connection and discards its pending changes from the failed event. Other mods keep running.

Each mod has a private GoLua v0.4.1 runtime. Use ordinary Lua syntax, basic functions, math, string and table. File, OS, network, module, metatable, debugger, coroutine and dynamic loaders are unavailable. DSE restricts some standard functions. The public constants are `dse.api`, `dse.version` and `dse.mod_id`.

Initialization has limits of 1.5 million interpreter CPU units, 5 MiB and 300 ms. An event's handlers share 250,000 units, 2 MiB and 75 ms. The interpreter checks elapsed time periodically. The runtime may be rebuilt between events after 32 MiB of cumulative accounted allocations, including temporary objects. Keep durable counters in `dse.set`. Avoid side effects at initialization.

## Read the world

Each call gives a copy of the latest stable observation. Event values describe the captured event, which may precede the snapshot. Several events can share one snapshot. An absent or unknown value is nil.

| Call | Result |
| --- | --- |
| `dse.player()` | name, x, y, floor, clock, hp, max_hp, mp, max_mp, gold, level, xp, xp_total, next_xp and optional shield with strength, turns_left, mod_id |
| `dse.monsters()` | Array of living monsters on this floor in ID order, including unseen ones. Shopkeepers are excluded. |
| `dse.actor(id)` | Actor record if tracked, including a shopkeeper or a retained corpse, otherwise nil |
| `dse.inventory()` | Occupied belt and backpack slots with container, slot, kind, subtype, count and optional name |
| `dse.item(name)` | Unique catalog record with name, kind and subtype, or nil. A lookup alone does not guarantee placement support. |
| `dse.equipment()` | Table keyed by worn slot. Empty slots are absent. An unverified sample returns nil. |
| `dse.open_tiles()` | Adjacent regular floor tiles with an empty object list. Fields x, y, dx and dy. Snapshot only. |
| `dse.statuses()` | Active effects with icon and observed timer. Some timer fields stay zero. |
| `dse.linked()` | Compatibility flag for native casting on this connection. Check each name separately |
| `dse.can_cast(name)` | Whether your declared self spell is available |
| `dse.can_drop(name)` | Whether the declared item and the native item effect are available |
| `dse.can_cast_at(name, id)` | Whether a declared direct or missile spell and a nearby actor are eligible |
| `dse.can_cast_tile(name, x, y)` | Whether a declared floor spell and the adjacent destination are eligible |
| `dse.log(text)` | Accepted for compatibility. The launcher does not display or save mod log messages. |

Actor fields include id, name, display, x, y, hp, max_hp, dead, shopkeeper and optional owner. A confirmed player companion has owner equal to "player". Unconfirmed ownership stays nil. IDs are local to the current observation session. Re-resolve after changing floors or a gap. Never store an actor ID as a permanent identity. Tiles use engine coordinates. Floor, player level, arrays and slot numbers start at one. Clock can reset on reload.

Equipment keys are `left_hand`, `right_hand`, `chest`, `lower_ring`, `upper_ring`, `feet`, `head`, `neck`, `ranged`, `waist`, `hands` and `legs`. Left and right refer to the character screen. Each occupied slot has kind, subtype, count and a name if known. The name is the base definition. Artifacts of the same type can have different effects. A guard on a monster appears as `actor.guard` with threshold, turns_left and mod_id.

## Put an ability on Dredmor's spell bar

Use `dse.ui.ability(id, spec)` with `ui.hotbar` and the permission for its action. For this example, put `"permissions": ["ui.hotbar", "player.shield"]` in the manifest. It gives the player a one-hit shield that can be recast after the shield ends.

```lua
local function showWard()
    dse.ui.ability("ward", {
        name = "Stone Ward", icon = "ward",
        description = "Block up to 4 damage from one hit in the next 8 turns.",
        enabled = dse.player().shield == nil,
        action = "shield", amount = 4, turns = 8
    })
end
dse.on("session.start", showWard)
dse.on("turn.advanced", showWard)
dse.on("shield.ended", showWard)
dse.on("action.result", function(e)
    if e.ability_id == "ward" then
        if e.status == "armed" then dse.log("Stone Ward is active.") end
        showWard()
    end
end)
```

Declare up to six abilities per mod during `session.start`. Use a data key for the ID. Other callbacks can update a declared power by supplying its full table again. Name, icon, action and spell or item stay fixed. Count all panel and ability edits against the same 12-call budget per event. Invalid declarations can disable the mod.

- Supply a name of 1–30 characters, a description of 1–190 and a Boolean enabled flag. All text in an ability table uses printable ASCII without percent signs. Choose a built-in icon from `ward`, `forge`, `aura`, `slime` and `mend`.
- For marks on the icon, supply both `capacity` (1–6) and `charges` (0 through capacity). Your script controls availability with `enabled` and accounts for costs on confirmed results. Charge marks only display the value.
- Choose one action and include only its applicable fields. The same spell and drop lists used by direct calls are required. Permission to show an ability grants no permission to change game state by itself.

| action | Required permission | Additional fields and target |
| --- | --- | --- |
| shield | player.shield | amount 1–10 and turns 1–20 |
| heal | player.health | amount 1–10 |
| restore_mana | player.mana | amount 1–10 |
| adjust_gold | player.gold | nonzero amount from −100 to 100 |
| drop_item | item.drop | item from drops, placed at the player |
| cast_self | spell.self | spell from self_spells |
| cast_tile | spell.tile | spell from tile_spells, right-click an open adjacent tile |
| cast_at | spell.target | spell from target_spells, right-click a living non-shopkeeper monster in range. Optional actor_id limits it to one current target. |

The game renders the icons and tooltips. Selection by number or mouse is free. A right-click commits the prepared action during the game's casting turn. DSE checks the frame, slot, permission and target again. With an invalid target or stale observation the request can be declined before activation. A successful activation emits a private `ability.used` event. This is a notification. Do not issue the action again. Wait for `action.result` with the same `ability_id` before spending resources. See Rune Warden for `armed`, `placed` and `dispatched`.

While connected, hover over a spell slot and click its gold plus. The **Mod skills** column beside the learned skills lists assigned abilities with their current page and key. Click a name to move it into the chosen slot. An occupied slot trades places with the ability. This also moves a learned spell if it occupied the destination. Normal game saves can retain changes to learned spell positions. DSE assignments last for the current connection. A disabled ability can be moved but still requires its usual resources to cast. The column needs a supported display, space to the left and an open native picker.

DSE borrows empty spell slots on the three nine-key pages, preferring visible positions from the current page onward. A newly learned spell takes priority. The temporary entries are removed for game serialization and on clean disconnect. Recreate them on every connection. The assignments are temporary, and the game keeps its own learned skill list. Live abilities do not require a companion panel.

## Build an in-game HUD

Declare `"permissions": ["ui.hud"]`. Use the controls below to draw a page on Dredmor’s own screen. See The Arcane Workshop for a complete example. The controls use the same IDs and `ui.clicked` events as the companion panel. Choose one of `ui.hud` and `ui.panel` per mod. Either can coexist with `ui.hotbar`. Other mods can use different surfaces in the same session.

Use the supported Windows build with its original SDL.dll, windowed at 1×. DSE reads the actual resolution and row pitch. Tested at 1280 × 720 and 1280 × 800. If screen validation fails, DSE skips the HUD and keeps the session running. The page appears near the upper left. Click the title to cycle through mods. The game handles input outside the panel. A left press inside consumes that click, including on disabled controls. Release over the original enabled button to trigger it. Stale controls and clicks that cross a turn or floor boundary are discarded. Inventory temporarily hides the HUD. Other dialogs are unverified. Launcher preview still uses a sample panel.

Use short ASCII labels (29 characters for text and buttons, fewer for meters). The bitmap font has limited glyph coverage. DSE draws a cached image each frame and delivers input on the script worker. Enabling a HUD adds per-frame overhead even when its controls are unchanged. Disable all HUD mods to avoid those capture points. This API has no arbitrary drawing, native menu editing or access to the game's memory.

## Controls shared with the companion panel

For a separate floating panel, declare `"permissions": ["ui.panel"]`. Each package can maintain one page of up to six controls. Updating an existing ID keeps its position. Use up to 12 calls per event across all handlers. Use data-key syntax for IDs and short, plain UTF-8 labels of 1–128 bytes. Long labels are clipped. An invalid call can disable the mod. The page is published only when the callback succeeds.

| Call | Effect |
| --- | --- |
| `dse.ui.text(id, label)` | Display a line of text |
| `dse.ui.meter(id, label, value, maximum)` | Show whole numbers from zero to the maximum. Maximum is 1–1,000,000. |
| `dse.ui.button(id, label, enabled)` | Create a clickable control. The last argument must be a boolean. |
| `dse.ui.remove(id)` | Remove a control, ignoring absent IDs |

This example changes only its own panel. A button can also ask for a game action when its manifest separately authorizes that action.

```lua
local function draw()
    local charges = dse.get("charges") or 0
    dse.ui.meter("energy", "Charges", charges, 3)
    dse.ui.button("use", "Spend one", charges > 0)
end
dse.on("session.start", draw)
dse.on("player.moved", function()
    dse.set("charges", math.min(3, (dse.get("charges") or 0) + 1))
    draw()
end)
dse.on("ui.clicked", function(e)
    if e.id == "use" then
        dse.set("charges", math.max(0, (dse.get("charges") or 0) - 1))
        draw()
    end
end)
```

The live companion panel is a separate window. It follows windowed Dredmor and hides when you switch to the launcher. Use **Move** to change corners, the page count to switch mods and the minus sign to fold it. **Hide panels** in DSE affects visibility only. Input is limited to enabled buttons on the displayed page. A click is dropped if the view, session or observed turn changes before delivery. Recheck actor IDs and resources in the handler. Controls are rebuilt for each new character. Native game menus, arbitrary drawing and game-key bindings are outside this interface.

## Subscribe to events

Every handler receives one table with `type`. Captured rows also include seq, elapsed_ms, evidence and often floor and clock. DSE-generated lifecycle and result events have fewer fields. The recorder's JSON event format and the Lua API have distinct versions.

| Event | Main fields and interpretation |
| --- | --- |
| session.start, session.stop | One connection. Start includes version. Stop is best effort during teardown. |
| world.snapshot | tile, gold, inventory, equipment when readable, statuses. Replaces the baseline after a gap or transition. |
| capture.gap | observed and evidence. Some sampled gaps include reason. Do not interpolate missed events. |
| turn.advanced | from, to, delta. Fast turns may be grouped. |
| player.moved | from and to tiles with x and y. Can include teleports. |
| floor.changed | from, to, tile, after_gap |
| gold.changed | before and after |
| inventory.changed | container, slot, before and after item tables or nil. Items have kind, subtype, count and optional name. |
| equipment.changed | slot key, before and after item tables or nil. A swap can happen without advancing a turn. Unreadable samples do not fire unequip events. |
| ui.clicked | Private to the owning mod. id is the enabled button ID. |
| ability.used | Private activation for the owning mod. id, mod_id, action, clock, origin with x and y, and tile or actor_id for aimed casts. This event accepts no additional game actions. |
| status.changed | before and after arrays of icon and timer records |
| spell.dispatch, spell.effect | spell, outer_spell, source, tile and links when available |
| damage.applied | source, victim, hp_before, amount, hp_after, optional spell, outer_spell, dispatch_seq, effect_seq, resolution and detail |
| damage.prevented | A player ward fully absorbed a hit. Same fields as damage.applied with amount zero, absorbed, original_amount and shield_mod. |
| shield.ended | Private. reason, strength, armed_clock and absorbed. A guard expires on use, timeout or a discontinuity. |
| monster.guard_ended | Private. actor_id, reason, threshold, armed_clock and absorbed. Check reason for triggered, expired or a cancellation. |
| damage.zero | A computed zero total. Requires Combat details. |
| monster.death | victim and, when linked, damage_seq and source. A missing monster alone never proves a death. |
| monster.pursuit_step | actor_id, role (enemy, follower or shopkeeper), floor, clock, from, to, adjusted. Confirms a requested step on the next stable turn. This event accepts no game actions. |
| link.ready, link.lost | API 1 compatibility. A ready event fires at connection if any native casting capability is available. The lost event is reserved. |
| action.result | Private to the requesting mod. Fields below. |
| game.saved | A native save was matched to a completed DSE checkpoint. autosave is true for the automatic slot. |

A source or victim is nil, a table with kind "player", or a table with kind "actor", id, name and optional owner. For direct player credit, check both damage_seq and a player source. Count a companion separately. Unresolved sources must stay unknown. Full combat can include typed damage, critical, block, resistance, Haywire and mitigation fields. Check the resolution and allow missing detail.

Movement, inventory, equipment, statuses and floor changes require two matching samples in debugger idle time, typically at least 70 ms. Combat hooks capture individual engine events on the supported main thread. Capture can have gaps. DSE uses a bounded queue and stops if it cannot keep up.

## Request a change

Use ui.clicked, player.moved, turn.advanced, floor.changed, inventory.changed, equipment.changed, status.changed, gold.changed, spell.dispatch, spell.effect, damage.applied, damage.prevented, damage.zero, monster.death or link.ready. A request returns true when accepted for consideration, or false and a reason. Wait for `action.result` before awarding credit. An action from the final event before closing may receive no result. Calling from a lifecycle, gap, snapshot, saved or result handler returns false and event_read_only. Invalid argument types can disable the mod.

| Call | Required permission | Limits |
| --- | --- | --- |
| `dse.adjust_gold(delta)` | player.gold | Nonzero integer from -100 to 100. Cannot make the balance negative. |
| `dse.heal(amount)` | player.health | 1 to 10, up to maximum HP. Cannot revive. |
| `dse.restore_mana(amount)` | player.mana | 1 to 10, up to maximum MP |
| `dse.shield(amount, turns)` | player.shield | Protect the player against one qualifying hit. Strength 1–10 for 1–20 turns. |
| `dse.guard_monster(id, threshold, turns)` | monster.guard | A one-use positive HP threshold below current HP for 1–50 turns. Up to eight guarded actors. |
| `dse.adjust_monster_hp(id, delta)` | monster.health | Nonzero integer from -10 to 10, clamped to 1 through max HP. Living standard monsters only. Does not perform an attack or confer kill credit. |
| `dse.adjust_stack(container, slot, delta)` | inventory.stack | +1 or -1 to a verified food stack already holding at least two. Maximum 99. Use "belt" 1 through 9 or "backpack" 1 through 48. |
| `dse.cast_self(name)` | spell.self | A unique registered self spell listed in self_spells |
| `dse.cast_at(name, id)` | spell.target | A direct target or missile spell in target_spells. Living non-shopkeeper actor within six tiles on each axis, excluding the player's tile. |
| `dse.cast_tile(name, x, y)` | spell.tile | A native floor spell in tile_spells. Use a coordinate from open_tiles. |
| `dse.drop_item(name)` | item.drop | A supported item name in drops. Places one on the player's tile. |

A mod can propose up to four changes per event. A connection accepts up to eight per turn. The first request for a particular player stat, actor, inventory slot or the shared spell opportunity wins. Processing follows event order, then lexical mod ID, then handler order. Conflicts can be reported asynchronously.

Ordinary changes run at the next verified clock increment within 120 seconds. DSE rechecks the player, floor, target and previous value. A spell or item drop uses an empty native cast slot before that increment. A busy queue takes priority and the request is rejected. A transition, delay or competing request can reject a change. Changes caused by mods can themselves generate events. Use guards to avoid loops.

Results carry mod_id, requested_clock, action, status and amount or spell. Hotbar results also include ability_id and the player’s origin with x and y. Actor and stack actions identify their target. Applied scalar writes include before and after. Status is applied, armed, dispatched, placed, rejected or uncertain. Item results include item as well as the underlying spell. Only placed confirms the created object was observed on the intended tile. A dispatch confirms engine execution was observed. The game may still resist a spell or fail to place an item. Rejections can include conflict, expired, unavailable, no_capacity or world_changed. Inspect reason and avoid blindly retrying an uncertain action.

## Monster vision and disposition

These independent rules work on the original game. Call either once at the top of `main.lua` with its matching permission in `dse.json`.

| Registration | Permission | Effect |
| --- | --- | --- |
| `dse.correct_facing()` | `monster.vision` | Give an unambiguous left or right facing the correct sector in the game's sight check. The game still checks range, visibility and stealth, then rolls for detection. |
| `dse.prevent_random_peace()` | `monster.random_peace` | Skip only the random peaceful outcome during generation. Dredmor still consumes the original roll and rolls separately for sleep. |

Select a mod with the second permission in DSE to see **Allow random peaceful monsters**. This launcher preference starts unchecked and applies to all mods requesting this rule. Checking it lets the game keep its original roll even if a mod registers prevention. It has no effect on vision or pursuit. Stop DSE to change it.

Use **Launch game** and wait for **Monster rules ready** before generating the first floor. Starting later leaves existing monsters alone. Neither rule changes how a monster species is defined, wakes sleeping monsters or clears pacification. The rules end with the mod.

## Companion orders

Declare both `"companion.orders"` and `"ui.hud"` and call `dse.companion_controls("defensive", true)` once at load time. The first argument sets the initial stance for each independently tracked player summon. Accepted values are `"aggressive"`, `"defensive"` and `"passive"`. The second toggles markers on the standard minimap. Only one controller can be enabled at a time.

The built-in panel offers individual stance changes, hover highlighting, one-shot attack selection and group recall. Defensive allows automatic combat against enemies with active player pursuit. Direct orders can override Defensive. Passive blocks targeting. DSE can clear an invalid retained target and filter candidate choices. Dredmor still decides eligibility, movement and combat. The controller enables follower detours without changing enemy or shopkeeper routing.

Only confirmed player summons on the current dungeon floor are eligible. Stances and orders last for that tracked actor in the current session. No new save data or game artwork is distributed. The API requires a compatible in-game HUD. Available since 0.40.0-alpha.10.

## Monster pursuit

Add `"monster.pursuit"` to the permissions in `dse.json` and register one policy at the top of `main.lua`. For example, this mod counts confirmed steps that followed a change of target tile.

```lua
dse.pursuit("adaptive")

dse.on("monster.pursuit_step", function(e)
    if e.adjusted then
        dse.set("adjustments", (dse.get("adjustments") or 0) + 1)
    end
end)
```

| Policy | When the player moves |
| --- | --- |
| `fixed` | Forget the route. |
| `adaptive` | Recalculate the shortest clear cardinal route after each one-tile move. Prefer the previous direction on a tie. |
| `intercept` | Apply adaptive routing and look for a repeated chase around a closed loop. |

Dredmor handles detection, the initial path search, the first move and combat. Each later suggestion requires the same living monster on the expected tile, an active player chase, a consecutive turn and an open next tile. This policy applies to ordinary enemies by default. Teleports, diagonal moves, missed turns and floor changes invalidate the route. A stationary player normally requires only a check of the next tile.

Both moving policies check terrain, blocking flags and living actors. The search covers all routes within the previous remaining length plus one step, up to a 64 by 64 window and 256 path coordinates. If reads fail, the window would be incomplete or no clear route fits, DSE drops the suggestion. The game decides whether to accept each move.

`intercept` also remembers up to 32 consecutive pairs of positions per active chase. When the player and monster repeat the same simple circuit of 8–32 steps in the same direction at a fixed gap, it can double back along the observed loop to meet the moving player. This can temporarily take a longer path to the current tile. Each step rechecks the prediction. A pause, course change or obstruction cancels it. The regular shortest path takes over once the two routes meet in cost.

If multiple mods register policies, `intercept` takes precedence over `adaptive`, then `fixed`. Only live registrations count. DSE keeps at most 64 routes for the current connection. Nothing about the paths or recent positions is saved. Lua cannot write positions or read native paths.

To include other actors, opt in separately at load time under the same permission. Older DSE builds can still use the base policy.

```lua
dse.pursuit("intercept")
if dse.extend_pursuit then
    dse.extend_pursuit("followers")
    dse.extend_pursuit("shopkeepers")
end
```

- Followers use a fresh shortest ground route when Dredmor directs a confirmed player companion back to the player. They never predict the player's movement. On candidate routes, DSE checks each occupant’s current movement-blocking flag, including native objects created by mods. A passable decoration or loose item can share a tile with a solid object. The solid object still blocks movement. Invalid lists or more than 64 object checks in one decision return control to the game. The search covers a Manhattan distance of up to 24 tiles with up to 12 extra steps around obstacles. If the player is adjacent, a target changes, or the search fails, Dredmor handles movement.
- Shopkeepers use the requested chase policy only during an active hostile pursuit of the player. Shop duties, theft detection and aggression stay under game control.
- Each group can be registered once per mod after `dse.pursuit`. The strongest policy among mods that opt into shopkeepers applies to them. Stopping a mod revokes its requests.

The read-only event fires only if DSE observes the same living actor at the suggested destination on the next stable turn. `from` and `to` contain x and y. A true `adjusted` means the route changed to follow a one-tile player move. A missed sample produces no confirmation. Listening alone never enables pursuit.

## Prepare a shield or encounter phase

A rule begins when the game accepts it at a verified turn boundary. Wait for `action.result` with status `armed`. One player shield can be active at a time. For example, `dse.shield(5, 12)` absorbs up to five damage on the first verified positive player hit during those turns. A partial block produces damage.applied with the actual HP loss, original_amount, absorbed and shield_mod. A full block produces damage.prevented instead. The separate damage.zero event refers to an engine calculation and requires Combat details.

Use `dse.guard_monster(id, 5, 20)` on a living monster above five HP. The first verified hit that would reach or pass five HP leaves it at five. The damage.applied event includes guard_mod, threshold, original_amount and absorbed. React there for the next phase. The guard is spent even on an exact-threshold hit. A later hit in the same turn can still kill the actor. See Developer Demo for a conditional heal and confirmed kill tracking.

Both rules operate on a verified HP subtraction, preserving the original source. They do not suppress spell side effects or cover every cause of death. Unverified hits may pass through. No Lua runs during the subtraction. Rules expire on use, timeout, disconnection or floor changes. Recheck the actor after a gap. Guard end events are read-only.

## Native spells and items

No Spell Link setup or companion XML is required. Dredmor must already have the chosen definitions loaded. Game content mods can supply new definitions through XML. DSE maps unique names in the live catalogs and does not create new definitions at runtime. Reconnect after content changes.

Use one list per permission. Spell names must be unique across spell lists. Up to 32 spell and drop names are allowed in total. Names are exact and case sensitive. Self spell names can use 128 UTF-8 bytes. The other entries must leave space for DSE's internal prefix within 128 bytes. Reserved names include DSE Link, DSE Pulse and names starting with DSE Gift -, DSE Target - or DSE Tile -.

| Permission | Example list | Call after checking availability |
| --- | --- | --- |
| spell.self | `"self_spells": ["Radiant Aura"]` | `dse.cast_self("Radiant Aura")` |
| spell.target | `"target_spells": ["Knitting Tissue"]` | `dse.cast_at("Knitting Tissue", ally.id)` |
| spell.tile | `"tile_spells": ["Summon Slime"]` | `dse.cast_tile("Summon Slime", t.x, t.y)` |
| item.drop | `"drops": ["Iron Sword"]` | `dse.drop_item("Iron Sword")` |

Targeted spells and tile spells share one native opportunity with self casts and item placement. A dispatch confirms the observed player spell and, for an aimed cast, the destination. Look for actor_id or tile in the relevant results. Targets that disappear or move before the final check can cause rejection. Nearby does not establish line of sight or faction. Missiles can be intercepted, and hazards, friendly fire and delayed triggers remain possible. A triggered spell does not necessarily spend mana, use a learned skill or apply a normal cooldown. Implement resource costs in your mod. Avoid unconditionally casting in response to a cast.

Known item families are weapons, armor including accessories, potions, food, gems, mushrooms, materials and crafting tools. Examples include Iron Sword, Leather Cuirass, Potion of Healing, Apple, Amber, Night Cap, Malachite and Modular Alchemy Box. A known family does not guarantee every variant works. Wands and traps remain excluded. The native item effect requires the Werediggle egg spell `It Comes out of Where?!` in the catalog. No Werediggle skill selection is needed.

Only a `placed` result confirms that DSE saw the specific returned item on the intended tile. The check lasts up to two seconds and stops at another turn or map change. Fast pickup can produce uncertainty. Check the tile and inventory before retrying. Only food stacks support quantity edits. Equipment is observed and can affect scripted behavior, with no API for forcing a slot change.

## Store data

Use `dse.get(key)` and `dse.set(key, value)`. Set nil to delete. A mod can keep 64 keys of up to 48 characters, starting with a letter and using ASCII letters, numbers, underscores, dots and hyphens. Values can be booleans, UTF-8 strings up to 512 bytes or finite numbers from -(2^53 - 1) to 2^53 - 1. A missing key returns nil. The mod ID defines its namespace.

Save and Continue while connected and wait for the confirmation. DSE writes a separate JSON file under Data/Saves after a recognized game save. Its filename fingerprints the game's metadata, savegame and every referenced level file. DSE also compares live room geometry and the permadeath setting before accepting a saved run ID. An unsaved ID can change on reconnect. The ID belongs to DSE and is never written to game files. An older matching set restores the older data. A same-name character with different saved content starts fresh. Identical native files share a checkpoint. Changes after the last checkpoint are in memory only and disappear on disconnect. Saves made outside DSE, Steam Cloud changes, unusual slot names, unrecognized save paths and interrupted saves can prevent a match. The game.saved handler runs after writing the checkpoint.

## Test before sharing

Test a disposable run with only your package enabled, then with others. Reconnect after changing files. Never ship the game, save files, user logs or the Data directory with a mod.

## Native content in a DSE package

For the experimental [campaign launcher](CAMPAIGNS.md) or the isolated test profile, put a content directory next to dse.json and main.lua. A comment in main.lua is enough for a content-only mod. A folder or ZIP works. A ZIP may have one enclosing directory. Each enabled package contributes files at Launch game. DSE rebuilds from a clean copy in ascending mod ID order. Restart the game after changes. Standard Steam launches cannot stage these files.

Existing characters receive public recipes from `content/craftDB.xml` automatically at campaign launch. No Lua callback is required. Use `hidden="1"` for recipes players must discover. For compatible updates add new entries and retain every existing recipe verbatim in order. Keep other native files unchanged. See [migration limits](CAMPAIGNS.md#existing-characters).

For [item removal](CAMPAIGNS.md#removing-native-mods), give each item a unique stable ASCII name. DSE reads the original itemDB names directly. Changes to other native databases remain subject to the campaign lock. DSE cannot infer dependencies from arbitrary Lua code.

| File below content/ | Root and supported records |
| --- | --- |
| itemDB.xml | itemDB with item |
| craftDB.xml | craftDB with craft, output, tool and inputs |
| spellDB.xml | spellDB with spell |
| skillDB.xml | skillDB with skill and ability |
| monDB.xml | monDB with monster |

The mod/ subdirectory is optional for tables. Use original PNGs under items/, skills/, sprites/, dungeon/ or ui/. Use unique names and paths. Keep the entire expanded content within 2 MiB, 96 files, 1024 × 1024 per PNG. ZIPs have a separate 2 MiB and 128-entry limit. DSE checks structure and common conflicts. Dredmor interprets the records directly, outside Lua's sandbox. Trust the author and use disposable saves. Schema correctness, references and gameplay behavior still require testing. The first three tables have live evidence. Skill and monster records have parser coverage only.

For example, put the following in content/spellDB.xml to register a spell in the catalog. Learning it is a separate game action.

```xml
<spellDB>
  <spell name="Cold Spark" type="self" icon="skills/spells/radiant_aura32.png">
    <effect type="heal" amount="2"/>
  </spell>
</spellDB>
```

## Portable storage

Request `storage.container` and call `dse.container("Locker", "ui/locker.png", "dungeon/locker.png")` once at load time. Supply a unique nonstacking item named `Locker (Unlabeled)` with `<armour level="1" type="sleeve"/>`. The label takes 4–8 bytes to fit the native tooltip buffer. Use a 320×310 panel and 32×64 world PNG from the same package. The world sprite can also reference an installed four-frame 32×64 dungeon SPR. Pass empty strings for default artwork. The mod chooses its own item, recipe, label and artwork. One storage provider may be active at a time.

Players place containers in the Pocket Dimension and move stacks through the 48-slot interface. Contents remain in the game save. Alpha.6 removes the legacy storage permission, label-only registration and ingredient-based crafting fallback. Upgrade older packages to declare their own item and recipe before loading a campaign. Keep an independent backup and use the previous compatible build for saves with legacy ingredient markers. No automatic marker conversion is provided.

The engine uses signed depth -2 for this room. Lua reports floor -1 because the API adds one to depth. Scripts expecting only positive dungeon floors should skip special areas. The storage interface is independent of `ui.hud` and the standard crafting menu. Test transfers in a live game.

## Interactive dungeon objects (0.37 alpha 5)

Request `world.objects` in dse.json. See the Arcane Workshop main.lua for a complete example. No filesystem or memory API is exposed. Objects are attached to the current character's DSE checkpoint and a numeric dungeon depth. They are drawn inside the game in the floor pass, beneath creatures and native windows.

| Lua call | Behavior |
| --- | --- |
| `dse.sprite_png(id, filename)` | At load time, register a PNG listed in the manifest. Each 32 source pixels cover one tile. Art is centered along the bottom of the base. |
| `dse.place_wide_object(id, x, y, frames, ms, solid, width)` | Place a horizontal base spanning 1–3 tiles eastward including x,y. Every tile must be open and adjacent to the player. Click from beside any part of the base. |
| `dse.object_info(id, tooltip, radius)` | Set saved hover text (up to 64 UTF-8 bytes, empty to clear) and proximity radius (0 disables, 1–8 tiles). Returns true or false and a reason. |
| `dse.on("object.enter", fn)` and `dse.on("object.leave", fn)` | On player movement, fire once per boundary crossing for the owning mod. The event includes the object fields, mod_id and distance to the nearest base tile, counting diagonals as one. |
| `dse.sprite(id, palette, pixels)` | At script load, register a 16 by 16 image. Concatenate 1–16 six-digit RGB hex colors. Supply 16 whitespace-separated rows, each with 16 characters. A dot is transparent and lowercase 0–f index the palette from zero. |
| `dse.place_object(id, x, y, frames, ms, solid)` | In a callback, create or replace your object on an empty neighboring tile from `dse.open_tiles()`. Use 1–8 sprite IDs separated by commas, an integer 100–10000 milliseconds per frame and a boolean. Returns true or false and a reason. |
| `dse.object(id)` | Read your saved object or nil. The returned copy has id, x, y, floor (same numbering as dse.player), frames, ms, solid, width, tooltip and radius. |
| `dse.remove_object(id)` | Delete your object by ID. Returns whether it existed. |
| `dse.on("object.used", fn)` | An adjacent empty-hand left click sends id, mod_id, x, y and floor to the owning mod. The callback can use normal action APIs with their own permissions. |

Put PNG files beside main.lua, including inside a mod ZIP. Add e.g. `"pngs": ["arch.png", "glow.png"]` to dse.json. Use lowercase names starting with a letter, followed by lowercase letters, digits, underscores or hyphens (48 characters before .png). Up to 16 PNGs, 96×96 pixels and 128 KiB each, 1 MiB combined. Re-enable a mod after changing its artwork. Transparent pixels above or beyond the base pass clicks through. The base remains interactive even when transparent. A wide illustration alone does not widen collision.

Placement, session start, floor changes and capture gaps establish a silent proximity baseline. Check dse.player() during setup if you need initial behavior. Entry requires at least one base tile within radius and in direct view. A wall, a closed barrier or another solid object can block the segment. At an exact diagonal corner either opaque side blocks it. The target can itself be solid. A player standing on an open base is inside. Leaving range or losing sight on movement sends one object.leave. Regaining sight in range sends object.enter. A stationary change of state establishes a new baseline without firing a movement trigger. Calling place_object again resets width to one and retains tooltip and radius. All fields together must fit a 512-byte JSON record.

Use IDs starting with an ASCII letter followed by letters, digits, periods, hyphens or underscores, at most 32 characters. IDs belong to one mod. A placement with an existing ID moves or updates it. Handle failures such as occupied, not_open_adjacent_floor and invalid_sprite_or_arguments. Native open tiles can still be claimed by another script. Placement and removal are read-only during capture gaps, session stop and game.saved. Sprites are rebuilt on VM reload. Avoid renaming referenced sprites in an update.

Limits are 16 sprites, eight saved objects and 64 object operations per callback per mod, with up to 32 objects drawn on one floor. Each placement uses one of the mod's 64 data keys. The DSE.object. prefix is reserved. Use dse.set for other persistent values. Failed callbacks discard their edits. Animation uses real time and does not consume turns. Phase is not saved.

A solid base blocks ordinary ground movement and idle monsters’ direct sight checks while DSE is active. Opening the object (solid=false) clears both effects. Only the base matters, regardless of the PNG. A monster already chasing the player can detour. These checks work independently of monster AI mods. The launcher offers player overrides according to the permissions a package requests.

DSE checks nearby active ground pursuits against the current object scene. A bounded four-direction search can add up to 12 steps for a detour within 24 Manhattan tiles of the player. It considers objects within 12 tiles of the monster. Dredmor still resolves movement and combat.

Solid bases intercept supported native missile travel checks, targeted casts and actor-linked effects. A ray from origin to target includes the target and both sides of a diagonal corner. The source tile and self casts are exempt. A monster passing its alert to a nearby ally checks the intervening bases separately for each recipient. This does not clear existing alerts or stop an ally from spotting the player independently.

Player ammunition checks use the native tile and monster targeting paths for thrown weapons and bolts (types 5 and 6). A rejected shot keeps the ammunition. For template spells, DSE checks each translated cell before native effects run. Anchored patterns use the cast origin. Other patterns use the impact tile, which also needs a clear cast path. Opening the gate allows the next shot or cast through. This is automatic for solid objects. The Lua casting allowlist is unchanged.

A dispatched action records an attempt. Dredmor may still spend mana or a turn. The cursor can still select a blocked tile. Unknown callers, untracked effects and stale scenes fall back to vanilla behavior. Do not assume protection from reflected shots, traps, ongoing effects or area spells that use other routines. Saved terrain and player fog of war remain unchanged. Expect slower turns in crowded rooms under CrossOver. One numeric depth cannot distinguish multiple maps that reuse it. A sprite can be obscured by an actor. Script-only edits can leave native save bytes unchanged. Restore the exact paired recovery ZIP to roll back those edits.
