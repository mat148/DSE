//go:build events && 386

package main

import "errors"

// These changes use the same verified sites and restore path as the other
// play features. Work only at an existing pause on Dredmor's game thread.
func (d *session) pursuitSwitch(id uint32, armed bool) error {
	for i, s := range gameSites {
		if s.handler == id {
			if d.installed[i] == armed {
				return nil
			}
			return d.change(i, armed)
		}
	}
	return errors.New("unknown pursuit site")
}

// Called after Dredmor advances the clock. Only the original game's
// pause at the turn boundary can arm movement checks for the next turn.
func (d *session) pursuitTurn(stop bool) error {
	p := d.play
	if len(p.capture.pursuits) == 0 {
		return nil
	}
	if stop || p.capture.pursuitMode() == pursuitOff {
		p.chase.clear()
	} else if len(p.chase.routes) > 0 {
		now, e := reader(d.p.read).word(clockSlot)
		if e != nil || int32(now) < 0 || p.track == nil {
			p.chase.clear()
		} else {
			p.chase.turn = int32(now)
			p.chase.prune(p.track.world, p.track.depth, p.chase.turn)
		}
	}
	return d.pursuitSwitch(pursuitX, p.objects != nil || p.chase.due())
}

func (d *session) handlePursuit(id uint32, g *[179]uint32, stop bool) error {
	p := d.play
	// Complete a started comparison pair even when Stop arrives in between.
	if id == pursuitY || id == followY {
		p.chase.pursueY(d.p.read, g)
		return nil
	}
	mode := p.capture.pursuitMode()
	if stop {
		p.chase.clear()
		return nil
	}
	if barrierSite(id) {
		p.barrierCheck(d.p.read, id, g)
		return nil
	}
	switch id {
	case companionStart, companionCandidate:
		return d.companionDecision(id, g)
	case pursuitFound:
		if mode == pursuitOff {
			return nil
		}
		p.rememberPursuit(d.p.read, g)
		if len(p.chase.routes) > 0 {
			return d.pursuitSwitch(turnWrite, true)
		}
	case pursuitX, followX:
		original := g[44]
		second := uint32(pursuitY)
		if id == followX {
			second = followY
			p.followPlayer(d.p.read, g)
		} else if !p.barrierDetour(d.p.read, g) && mode != pursuitOff {
			p.pursueX(d.p.read, g, mode)
		}
		if p.chase.pending.ptr != 0 {
			// Secure the second comparison before committing the first.
			if e := d.pursuitSwitch(second, true); e != nil {
				p.chase.pending = pursuitStep{}
				g[44] = original
				return e
			}
		}
	}
	return nil
}
