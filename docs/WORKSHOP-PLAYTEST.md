# Arcane Workshop 1.0.1 playthrough

The private CrossOver test used the original Windows game, an isolated disposable character and a test host running the DSE game session with full combat detail. No Smarter Monsters, Pocket Bookcases or starter script was active. The player ZIP was checked separately for import and approval.

## Reproduced failure

The 1.0.0 HUD upgrade combined 5 base protection, 2 from wearing an Iron Sword, 3 for finishing the quest and 1 from the upgrade. DSE correctly rejected 11 as outside the supported 1–10 range. This disabled the entire mod. In 1.0.1 the upgrade extends one ward from 12 to 20 turns. A regression test equips the sword after the credited kill and activates the upgrade. The live replay upgraded first, then earned the kill.

## Live replay

1. Walked to charge, raised a ward from slot 5, opened the gate and added a serving. Offal increased from 3 to 4.
2. Forged one Iron Sword from slot 6, picked it up, cast Radiant Aura from slot 7 and equipped the sword. The game reported the aura status and equipped weapon.
3. Crossed the gate, closed it and bought Extend ward. The log reported 7 points before defeating a Diggle and 10 after the player kill. The upgraded ward armed with the sword worn and Master Smith active.
4. Summoned a slime with 32 HP. A test bolt caused 1 damage and a hostility message. Mend guardian dispatched Knitting Tissue and the next sample showed 32 HP. This verifies the health change. DSE identifies ownership separately from hostility. Avoid shooting your guardian in normal play.
5. Saved, detached and restarted the game. The restored character had one slime with the companion marker, the Iron Sword equipped, four servings, the completed quest, one rune, the upgrade and the closed gate with two uses. The provision button did not grant a second serving. The ward could be armed again. Moving into the gate stopped at x=13. Reopening it recorded use three and allowed movement to x=12. Saved again and verified the recovery copy.

The restored HUD showed the upgraded duration. The exact expiry turn and the amount absorbed in a live hit were not measured. The automated test checks the submitted strength and duration. Native Windows testing is pending.

## Adaptive pursuit

In a separate obstacle room neither enemy initiated pursuit during 15 waits. To test an active chase, moved two tiles on the flat test floor before connecting. The Workshop placed its gate at (14, 7). The session confirmed three of three requested detour steps. The Diggle reached the tile directly north of the character within five waits.
