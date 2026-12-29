package main

import "fmt"

// A one-use threshold allows Lua to react at the next stable observation.
// The hit still belongs to the original attacker. No resurrection or second
// health write is involved, and further hits resolve normally.
type monsterGuard struct {
	mod                               string
	target                            tracked
	area                              uint32
	depth, start, threshold, duration int32
}

func (g monsterGuard) left(clock int32) int32 {
	if clock < g.start {
		return 0
	}
	return max(0, g.duration-(clock-g.start))
}
func (p *playSession) armGuard(r reader, tr *tracker, q proposal, w worldView, v state) {
	cmd := q.cmd
	old, ok := q.frame.actor(cmd.id)
	if !ok || cmd.action != "guard_monster" || !cmd.allowed() {
		p.outcome(q, "rejected", "invalid_actor", nil)
		return
	}
	a, why := r.verifiedMonster(old, tr, w, v)
	if why == "" {
		switch {
		case p.guards[old.ptr].target.id != 0:
			why = "guard_active"
		case a.HP <= cmd.amount:
			why = "threshold_reached"
		case len(p.guards) >= 8:
			why = "guard_limit"
		}
	}
	if why != "" {
		p.outcome(q, "rejected", why, nil)
		return
	}
	if p.guards == nil {
		p.guards = make(map[uint32]monsterGuard)
	}
	p.guards[old.ptr] = monsterGuard{mod: cmd.mod, target: old, area: w.area, depth: w.depth, start: w.clock, threshold: cmd.amount, duration: cmd.duration}
	p.outcome(q, "armed", "", nil)
}
func (p *playSession) endGuard(ptr uint32, why string, absorbed int32) {
	g, ok := p.guards[ptr]
	if !ok {
		return
	}
	delete(p.guards, ptr)
	p.emit(object{"type": "monster.guard_ended", "mod_id": g.mod, "actor_id": g.target.id, "threshold": g.threshold, "reason": why, "absorbed": absorbed, "armed_clock": g.start})
}
func (p *playSession) pruneGuards(w worldView, tr *tracker) {
	for ptr, g := range p.guards {
		now, ok := tr.prev[ptr]
		switch {
		case w.area != g.area || w.depth != g.depth:
			p.endGuard(ptr, "floor_changed", 0)
		case g.left(w.clock) == 0:
			p.endGuard(ptr, "expired", 0)
		case !ok || now.id != g.target.id || now.def != g.target.def || now.Dead || now.HP <= g.threshold:
			p.endGuard(ptr, "actor_changed", 0)
		}
	}
}
func (p *playSession) protectMonster(r reader, teb uintptr, hit *hitStep, regs *[179]uint32) {
	g, ok := p.guards[hit.victim]
	if !ok || !hit.valid || hit.amount <= 0 || regs[40] != hit.victim || int32(regs[43]) != hit.amount {
		return
	}
	v, e := r.sample()
	area, err := r.word(mapSlot)
	if e != nil || err != nil || g.depth != v.Depth || area != g.area || !p.ownsPlayer(r) {
		p.endGuard(hit.victim, "world_changed", 0)
		return
	}
	if g.left(v.Clock) == 0 {
		p.endGuard(hit.victim, "expired", 0)
		return
	}
	a, why := r.verifiedMonster(g.target, p.track, worldView{area: area, player: p.player, depth: v.Depth}, v)
	if why != "" || a.HP != hit.hp || hit.hp <= g.threshold {
		p.endGuard(hit.victim, "actor_changed", 0)
		return
	}
	allowed := hit.hp - g.threshold
	if hit.amount < allowed {
		return
	}
	calls, valid := r.chain(teb, false)
	if !valid || len(calls) == 0 || calls[0].handler != hurtMonster || calls[0].amount != hit.amount || calls[0].victim != hit.victim {
		return
	}
	hit.guarded = true
	hit.absorbed = hit.amount - allowed
	regs[43] = uint32(allowed)
}
func (p *playSession) guardResult(hit hitStep, first int) {
	g, ok := p.guards[hit.victim]
	if !ok || !hit.guarded {
		return
	}
	if len(p.events) == first+1 {
		d := &p.events[first]
		if len(d.row) == 22+resolutionColumns && d.row[4] == "monster_damage" && d.row[9] == fmt.Sprint(g.target.id) && d.row[12] == fmt.Sprint(g.threshold) && d.row[11] == fmt.Sprint(hit.amount-hit.absorbed) {
			d.event = object{"guard_mod": g.mod, "threshold": g.threshold, "absorbed": hit.absorbed, "original_amount": hit.amount}
			p.endGuard(hit.victim, "triggered", hit.absorbed)
			return
		}
	}
	p.endGuard(hit.victim, "unconfirmed", 0)
}
