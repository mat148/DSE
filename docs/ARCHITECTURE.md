# How DSE runs a mod

DSE is a separate Windows process. The optional Mac wrapper prepares the same player files and starts DSE inside CrossOver. The game remains responsible for simulation, rendering and saving.

| Responsibility | Entry points | Invariant to preserve |
| --- | --- | --- |
| Manager and discovery | launcher.go, loader.go, manager_windows.go | Load one approved package per ID. Recheck changed content. |
| Attachment and game sessions | process_windows.go, play_windows.go, trace_windows.go | Reject unknown builds. Disconnect cleanly before replacing a session. |
| Events and observations | events.go, tracking.go, combat.go, world.go | Keep inferred changes distinct from engine events. Actor IDs expire with the session. |
| Lua runtime | script_model.go, script_lua.go | Isolate package state and enforce limits and permissions. |
| Game changes | play_queue.go, mutation.go, actions.go | Recheck live targets. Report results before charging a cost. |
| Interface | hud_windows.go, hotbar_windows.go, panel_windows.go | Keep in-game surfaces separate from the companion window. Restore temporary abilities. |
| Objects and movement | objects.go, object_rays.go, pursuit_live.go | Validate placement and test each supported collision and targeting path. |
| Storage | bookcase_transfer.go, bookcase_carry.go | Keep the identity, contents and location of a case consistent. |
| Persistence | identity.go, storage.go, backup.go, restore.go | Match complete saves and checkpoints. Preserve displaced data during recovery. |

## Follow a request

Trail Counter receives player.moved, updates a mod-local counter and requests one gold every fifth move. The immediate return tells Lua whether the request was accepted. The later action.result tells the mod what happened. For a cost-bearing ability, match both the action and ability ID before spending a resource. An uncertain result needs inspection before retrying.

## Persistence boundary

Use dse.set for small durable values. Local Lua variables reset on reconnect. Never store a live actor handle as a permanent identity. The game saves native inventory and world data. DSE stores matching mod checkpoints separately. Copying one without its counterpart can produce a mismatch. [Recovery](START%20HERE.txt) describes the rollback procedure.
