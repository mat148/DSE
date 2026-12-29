//go:build events && 386

package main

import (
	"fmt"
	"time"
)

// Floor one is generated before the save and roster are available. Arm
// only the two requested monster decisions at the menu. Loading a save or
// attaching mid-game never entails guessing a monster's original disposition.
func (o playOptions) beforeCharacter(d *session, plan capturePlan) error {
	var sites []gameSite
	for _, s := range gameSites {
		if awarenessSite(s.handler) && plan.wantsAwareness(s.handler) {
			sites = append(sites, s)
		}
	}
	if len(sites) == 0 {
		return nil
	}
	r := reader(d.p.read)
	pre := session{pid: d.pid, p: d.p}
	for {
		if stoppingNow(o.stop) {
			return nil
		}
		if !d.p.alive() {
			return errNextCharacter
		}
		if w, err := r.worldView(); err == nil {
			// Wait outside the debugger until the tombstone clears. Then arm
			// generation rules at the menu or accept a direct reload.
			if w.down {
				if waitStopped(o.stop, 150) {
					return nil
				}
				continue
			}
			return nil
		}
		if teb := gameThread(r, d.pid); teb != 0 {
			if tid, err := r.word(teb + 36); err == nil && tid != 0 {
				pre.tid = tid
				break
			}
		}
		if waitStopped(o.stop, 65) {
			return nil
		}
	}
	var last worldView
	var next time.Time
	pre.probe = &frameProbe{
		sites: sites,
		ready: func() {
			o.out.show(displayState{monsterReady: true, stats: "Start a new game or load a test character."})
			if plan.wantsAwareness(randomPeace) {
				o.out.say("Monster rules ready. Random peaceful starts off for new monsters.")
			} else {
				o.out.say("Monster rules ready. Dredmor keeps its normal peaceful rolls.")
			}
		},
		visit: func(s gameSite, g *[179]uint32) error {
			if !stoppingNow(o.stop) {
				d.awareness.apply(plan, r, s.handler, g)
			}
			return nil
		},
		complete: func() bool {
			// Only between complete decisions. Avoid ending the pre-game
			// phase while Dredmor is still constructing the world.
			if time.Now().Before(next) {
				return false
			}
			next = time.Now().Add(150 * time.Millisecond)
			w, err := r.worldView()
			if err != nil {
				last = worldView{}
				return false
			}
			stable := !w.down && w.equal(last)
			last = w
			return stable
		},
	}
	if e := pre.loop(o.stop); e != nil {
		return e
	}
	d.perf = pre.perf
	if d.awareness.rolls > 0 {
		o.out.say(fmt.Sprintf("Floor generation. Random peaceful starts prevented %d of %d rolls.", d.awareness.prevented, d.awareness.rolls))
	}
	if !d.p.alive() {
		return errNextCharacter
	}
	return nil
}
