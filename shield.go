package main

// A shield is a one-hit rule installed at the normal turn boundary.
// The engine loop never waits for Lua during hit resolution.
type playerShield struct {
	mod                              string
	area                             uint32
	depth, start, duration, strength int32
}

func (s *playerShield) left(clock int32) int32 {
	if s == nil || clock < s.start {
		return 0
	}
	return max(0, s.duration-(clock-s.start))
}

func (p *playSession) armShield(q proposal, w worldView) {
	c := q.cmd
	if p.shield != nil {
		p.outcome(q, "rejected", "shield_active", nil)
		return
	}
	p.shield = &playerShield{mod: c.mod, area: w.area, depth: w.depth, start: w.clock, duration: c.duration, strength: c.amount}
	p.outcome(q, "armed", "", nil)
}

func (p *playSession) endShield(reason string, absorbed int32) {
	if s := p.shield; s != nil {
		p.shield = nil
		p.emit(object{"type": "shield.ended", "mod_id": s.mod, "reason": reason, "absorbed": absorbed, "strength": s.strength, "armed_clock": s.start})
	}
}

func (p *playSession) expireShield(clock int32) {
	if p.shield != nil && p.shield.left(clock) == 0 {
		p.endShield("expired", 0)
	}
}

// A stale rule must never cross a character, floor or time discontinuity.
// Decline hits without an independently verified, matching player call.
// The original amount remains intact for attribution and consistency checks.
func (p *playSession) protect(r reader, teb uintptr, hit *hitStep, regs *[179]uint32) {
	s := p.shield
	if s == nil || !hit.valid || hit.amount <= 0 || hit.hp <= 0 || hit.victim != p.player || regs[39] != hit.victim || regs[44] != uint32(hit.amount) {
		return
	}
	v, e := r.sample()
	m, err := r.word(mapSlot)
	if e != nil || err != nil || m != s.area || v.Depth != s.depth || v.HP != hit.hp || !p.ownsPlayer(r) {
		p.endShield("world_changed", 0)
		return
	}
	p.expireShield(v.Clock)
	if p.shield == nil {
		return
	}
	chain, ok := r.chain(teb, false)
	if !ok || len(chain) == 0 || chain[0].handler != hurtPlayer || chain[0].amount != hit.amount || chain[0].victim != p.player {
		return
	}
	hit.absorbed = min(hit.amount, s.strength)
	regs[44] = uint32(hit.amount - hit.absorbed)
}

// Only decorate the verified damage row from this very step. Even a failed
// verification consumes the rule so the same protection cannot fire twice.
func (p *playSession) shieldResult(hit hitStep, first int) {
	if hit.absorbed == 0 || p.shield == nil {
		return
	}
	if len(p.events) == first+1 {
		d := &p.events[first]
		if len(d.row) == 22+resolutionColumns && d.row[4] == "player_damage" && d.row[9] == "" && d.row[8] == "player" && d.row[11] != "" && d.row[12] != "" {
			d.event = object{"absorbed": hit.absorbed, "original_amount": hit.amount, "shield_mod": p.shield.mod}
			if hit.absorbed == hit.amount {
				d.event["type"] = "damage.prevented"
			}
			p.endShield("spent", hit.absorbed)
			return
		}
	}
	p.endShield("unconfirmed", 0)
}
