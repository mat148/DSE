package main

import "fmt"

// The verified queue builds dispatch arguments in order (target then origin).
// Reuse only the two target pushes. Coordinates are never stored in game data.
// The extra sites are inactive unless a declared target spell resolved.
const (
	targetPrefix = "DSE Target - "
	castLookup   = 0x4df397
	castTarget   = 0x4df3ac
	castOrigin   = 0x4df3ae
)

func targetSite(h uint32) bool        { return h == castLookup || h == castTarget || h == castOrigin }
func supportedTarget(kind int32) bool { return kind == 8 || kind == 1 }

type castAim struct {
	floor                                 bool
	actor                                 actor
	approved, redirected, sent, cancelled bool
}

func (a castAim) matches(row []string) bool {
	return (!a.floor && a.actor.ptr == 0) || a.sent && row[15] == fmt.Sprint(a.actor.X) && row[16] == fmt.Sprint(a.actor.Y)
}
func withinCastRange(v state, a actor) bool {
	dx, dy := int64(a.X)-int64(v.X), int64(a.Y)-int64(v.Y)
	return a.X >= 0 && a.Y >= 0 && a.X < v.Width && a.Y < v.Height && (dx != 0 || dy != 0) && dx >= -6 && dx <= 6 && dy >= -6 && dy <= 6
}
func (p *playSession) checkTarget(r reader, q proposal, w worldView, v state) (actor, string) {
	if q.cmd.action == "cast_tile" {
		if !q.frame.canPlace(q.cmd.tile) || !r.emptyFloor(w.area, v, q.cmd.tile) {
			return actor{}, "tile_unavailable"
		}
		return actor{X: q.cmd.tile.x, Y: q.cmd.tile.y}, ""
	}
	old, ok := q.frame.actor(q.cmd.id)
	if !ok {
		return actor{}, "invalid_actor"
	}
	a, why := r.verifiedMonster(old, p.track, w, v)
	if why != "" {
		return actor{}, why
	}
	if a.X != old.X || a.Y != old.Y || !withinCastRange(v, a) {
		return actor{}, "target_moved"
	}
	cell := v
	cell.X, cell.Y = a.X, a.Y
	if !r.actorOnTile(a.ptr, w.area, cell) {
		return actor{}, "target_missing"
	}
	return a, ""
}
func (p *playSession) aimCast(r reader, h uint32, regs *[179]uint32, stopping bool) {
	c := &p.cast
	aim := &c.aim
	if c.sp == 0 || (!aim.floor && aim.actor.ptr == 0) || aim.cancelled || aim.sent {
		return
	}
	switch h {
	case castLookup:
		if regs[49] != c.sp || regs[39] != c.def {
			return
		}
		// A failed lookup follows the native null check and skips dispatch.
		if stopping || regs[44] != c.def || p.inflight == nil || !p.stillTargeted(r) {
			regs[44] = 0
			aim.cancelled = true
			return
		}
		aim.approved = true
	case castTarget:
		if !aim.approved || regs[49]+12 != c.sp || regs[39] != c.def || regs[44] != c.def || regs[43] != p.player || int32(regs[40]) != c.v.X || int32(regs[42]) != c.v.Y {
			return
		}
		regs[40], regs[42] = uint32(aim.actor.X), uint32(aim.actor.Y)
		aim.redirected = true
	case castOrigin:
		if !aim.redirected || regs[49]+20 != c.sp {
			return
		}
		// Always finish this pair, even if a stop was requested during it.
		regs[40], regs[42] = uint32(c.v.X), uint32(c.v.Y)
		aim.sent = true
	}
}

// The name resolver runs between the empty-list check and the argument
// pushes. Recheck at its null branch so a lost target cancels the cast.
func (p *playSession) stillTargeted(r reader) bool {
	q := p.inflight
	if q == nil || !q.cmd.aimed() || p.cast.def != p.spells[q.cmd.spell].def {
		return false
	}
	w, v, e := p.live(r, q.frame.w, 0)
	if e != nil || v.X != p.cast.v.X || v.Y != p.cast.v.Y {
		return false
	}
	a, why := p.checkTarget(r, *q, w, v)
	return why == "" && a == p.cast.aim.actor
}
