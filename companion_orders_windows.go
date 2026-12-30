//go:build events && 386

package main

// Filter the native retained target and native candidate checks. Never set a
// target pointer or bypass Dredmor's sight, range, attack or movement checks.
func (d *session) companionDecision(site uint32, g *[179]uint32) error {
	p := d.play
	rule := p.capture.party
	tr := p.track
	if d.hud.disabled || !rule.active() || p.hud == nil || tr == nil || tr.gap || tr.player != p.player || d.bar.saving {
		return nil
	}
	ptr := g[40]
	a, ok := tr.prev[ptr]

	r := reader(d.p.read)
	o := p.squad.orders[a.id]
	if site == companionCandidate {
		if p.squad.deciding != ptr || g[44]&0x4100 != 0 {
			return nil
		}
		if o == nil || !ok || a.owner != "player" {
			o = &p.squad.initial
		}
		// Reject a visible candidate using the native distance comparison result.
		if !tr.allowedCompanionTarget(r, o, g[39]) {
			g[44] |= 0x100
		}
		return nil
	}
	p.squad.deciding = 0
	if g[45] != 0 || !p.ownsPlayer(r) {
		return nil
	}
	v, e := r.sample()
	if e != nil || v.Depth != tr.depth || v.HP < 1 {
		return nil
	}
	ro, e := r.collect(v, false)
	if e != nil || !ro.membersOK || ro.world != tr.world || ro.player != p.player {
		return nil
	}
	var self actor
	targetAlive := false
	for _, live := range ro.actors {
		if live.ptr == ptr {
			self = live
		}
		if o != nil && o.target != 0 && !live.Dead && live.HP > 0 && live.owner == "" && live.kind == monsterClass {
			old := tr.prev[live.ptr]
			if old.id == o.target && old.def == live.def {
				targetAlive = true
			}
		}
	}
	if self.owner != "player" || self.HP <= 0 || self.Dead {
		return nil
	}
	p.squad.deciding = ptr
	p.squad.initial = companionOrder{mode: rule.mode}
	if !ok || a.def != self.def || a.owner != "player" || a.Dead {
		o = &p.squad.initial
	}
	if o == nil {
		p.squad.sync(tr.prev, rule.mode)
		o = p.squad.orders[a.id]
		if o == nil {
			return nil
		}
	}
	focus, e := r.word(uintptr(ptr) + 0x3d8)
	if e != nil {
		return nil
	}
	o.advance(focus != 0, targetAlive, pursuitDistance(mapTile{self.X, self.Y}, mapTile{v.X, v.Y}) <= 1)
	if focus == 0 {
		return nil
	}
	if tr.allowedCompanionTarget(r, o, focus) {
		o.engaged = true
		return nil
	}
	if o.engaged {
		o.recall()
	}
	return d.writeStat(uintptr(ptr)+0x3d8, 0)
}

func (t *tracker) allowedCompanionTarget(r reader, o *companionOrder, ptr uint32) bool {
	a, ok := t.prev[ptr]
	if !ok || a.Dead || a.kind != monsterClass || a.owner != "" || !valid(ptr) {
		return false
	}
	var b [0x4e8]byte
	if r(uintptr(ptr), b[:]) != nil || uintAt(b[:], 0) != a.kind || uintAt(b[:], 0x3d0) != a.def || field(b[:], 0x12c) < 1 || uintAt(b[:], 0x42c) != 0 || uintAt(b[:], 0x474) != 0 || uintAt(b[:], 0x468) != 0 {
		return false
	}
	focus := uintAt(b[:], 0x3d8)
	return o.allow(a.id, uintAt(b[:], 0x4e4) == 1 && (focus == 0 || focus == t.player))
}
