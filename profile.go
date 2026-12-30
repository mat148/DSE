package main

import (
	"fmt"
	"io"
	"time"
)

// From processing our breakpoint through resuming after single-step.
// This includes the step round-trip, but excludes the wait for a breakpoint.
type timing struct {
	count       int
	total, peak time.Duration
}
type profile [19]timing

var profileGroups = [len(profile{})]string{"dispatch", "effect", "monster_damage", "player_damage", "death_flag", "spell_calculation", "attack_calculation", "action_turn", "cast_queue", "item_creation", "save", "spell_bar", "hud_present", "hud_input", "pursuit_search", "pursuit_step", "monster_vision", "random_peace", "storage"}

var profileIndex = map[uint32]int{dispatch: 0, applyEffect: 1, hurtMonster: 2, hurtPlayer: 3, deathFlag: 4, spellCalc: 5, attackCalc: 6, turnWrite: 7, castLookup: 8, castTarget: 8, castOrigin: 8, castBegin: 8, castEnd: 8, itemNameSite: 9, itemCreated: 9, saveDone: 10, barChoose: 11, barCommit: 11, barDestroy: 11, barDraw: 11, barLearn: 11, barReplace: 11, barReturn: 11, barSave: 11, barSaved: 11, pickerDraw: 11, pickerClick: 11, hudPresent: 12, hudInput: 13, pursuitFound: 14, companionStart: 15, companionCandidate: 15, followX: 15, followY: 15, pursuitX: 15, pursuitY: 15, objectAmmo: 0, objectShot: 0, objectArea: 1, objectRelay: 16, objectFlight: 0, objectFlightAlt: 0, objectCast: 0, objectEffect: 1, objectPathStep: 15, objectGroundCheck: 15, objectSightCheck: 16, sightFacing: 16, randomPeace: 17, storageQueue: 18, storageDraw: 18, storageHover: 18, storageWorldTip: 18, storageCategory: 18, storageCaption: 18, storageFront: 18, storageName: 18, storageWalk: 18}

func (p *profile) add(site gameSite, elapsed time.Duration) {
	index, ok := profileIndex[site.handler]
	if !ok {
		return
	}
	t := &p[index]
	t.count++
	t.total += elapsed
	t.peak = max(t.peak, elapsed)
}
func (p profile) report(w io.Writer) error {
	if _, e := fmt.Fprintln(w, "group,steps,total_ms,mean_ms,max_ms"); e != nil {
		return e
	}
	for i, t := range p {
		if t.count == 0 {
			continue
		}
		if _, e := fmt.Fprintf(w, "%s,%d,%.3f,%.3f,%.3f\n", profileGroups[i], t.count, float64(t.total)/1e6, float64(t.total)/1e6/float64(t.count), float64(t.peak)/1e6); e != nil {
			return e
		}
	}
	return nil
}

// Only measured engine stops. The elapsed time between turns, Lua work
// and the rest of the game's frame time are intentionally excluded.
func (p profile) summary() string {
	var count int
	var total, peak time.Duration
	for _, t := range p {
		count += t.count
		total += t.total
		peak = max(peak, t.peak)
	}
	if count == 0 {
		return ""
	}
	return fmt.Sprintf("Capture timing. %d steps, %.2f ms average, %.2f ms longest.", count, float64(total)/float64(count)/1e6, float64(peak)/1e6)
}
