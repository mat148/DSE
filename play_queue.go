package main

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

const playTTL = 120000 // ms to take a turn
const maxRequests = 8

type proposal struct {
	cmd   modCommand
	frame *gameFrame
	ms    int64
}
type delivery struct {
	use   *sceneItem
	click *panelClick
	row   []string
	event object
	save  string
}
type gameBatch struct {
	events []delivery
	frame  *gameFrame
	ms     int64
}
type playSession struct {
	squad                companionTeam
	barriers             barrierStats
	objects              *objectLink
	permanent            *bool
	guards               map[uint32]monsterGuard
	canGuard             bool
	targets              bool
	track                *tracker
	panels, hud          *panelLink
	regularHUD, inPocket bool
	abilities            *abilityLink
	shield               *playerShield
	canShield            bool
	out                  playOutput
	capture              capturePlan
	chase                pursuitState
	catalog              itemCatalog
	ch                   character
	player               uint32
	grants               map[string]manifest
	writes               bool
	spells               map[string]spellRef
	drops                map[string]itemRef
	cast                 castWindow
	receipt              *dropReceipt
	jobs                 chan gameBatch
	replies              chan proposal
	finished             chan struct{}
	failed               chan error
	events               []delivery
	pending              []proposal
	inflight             *proposal
	last                 *gameFrame
	started              bool
	missed               int
	overflow             bool
	invalidSince         time.Time
	downSince            time.Time
}

func (p *playSession) add(d delivery) {
	if len(p.events) >= 2048 {
		p.overflow = true
		return
	}
	p.events = append(p.events, d)
}
func (p *playSession) emit(ev object) { p.add(delivery{event: ev}) }
func (p *playSession) enqueue(row []string) error {
	if len(row) != 22+resolutionColumns {
		return errors.New("invalid engine event")
	}
	if p.inflight != nil && p.cast.sp != 0 && row[5] == "player" && row[13] == p.cast.name && row[17] == "caster" {
		if row[4] == "dispatch" && p.cast.aim.matches(row) {
			p.cast.seen = true
		}
		if row[4] == "effect" && p.cast.seen {
			p.cast.effect = true
		}
	}
	p.add(delivery{row: row})
	if p.overflow {
		return errors.New("too many events in one observation")
	}
	return nil
}
func (p *playSession) outcome(q proposal, status, why string, value *mutation) {
	c := q.cmd
	ev := object{"type": "action.result", "mod_id": c.mod, "action": c.action, "requested_clock": q.frame.w.clock, "status": status}
	if c.ability != "" {
		ev["ability_id"] = c.ability
		ev["origin"] = q.frame.w.tile()
	}
	if c.spell != "" {
		ev["spell"] = nativeName(c.spell)
		if c.action == "drop_item" {
			ev["item"] = strings.TrimPrefix(c.spell, giftPrefix)
		}
	} else {
		ev["amount"] = c.amount
	}
	if c.action == "cast_tile" {
		ev["tile"] = object{"x": c.tile.x, "y": c.tile.y}
	}
	if c.action == "guard_monster" {
		ev["actor_id"], ev["threshold"], ev["turns"] = c.id, c.amount, c.duration
	}
	if c.action == "shield" {
		ev["turns"] = c.duration
	}
	if c.action == "adjust_monster_hp" || c.action == "cast_at" {
		ev["actor_id"] = c.id
	}
	if c.action == "adjust_stack" {
		for k, v := range slot(c.index) {
			ev[k] = v
		}
	}
	if why != "" {
		ev["reason"] = why
	}
	if value != nil {
		ev["before"], ev["after"] = value.before, value.after
	}
	p.emit(ev)
}
func (p *playSession) rejectAll(why string) {
	p.panels.suspend()
	p.hud.suspend()
	p.endShield(why, 0)
	for ptr := range p.guards {
		p.endGuard(ptr, why, 0)
	}
	for _, q := range p.pending {
		p.outcome(q, "rejected", why, nil)
	}
	p.pending = nil
	if p.receipt != nil {
		p.outcome(p.receipt.q, "uncertain", "item_not_confirmed", nil)
		p.receipt = nil
	}
	if p.inflight != nil {
		p.outcome(*p.inflight, "uncertain", "dispatch_not_observed", nil)
		p.inflight = nil
	}
}
func (p *playSession) reason(q proposal, ms int64) string {
	if q.frame == nil || q.frame.w.player != p.player || p.last == nil || q.frame.w.area != p.last.w.area || q.frame.w.depth != p.last.w.depth || q.frame.w.clock != p.last.w.clock {
		return "world_changed"
	}
	if ms < q.ms || ms-q.ms >= playTTL {
		return "expired"
	}
	if !p.grants[q.cmd.mod].permits(q.cmd) {
		return "permission_denied"
	}
	if len(p.pending) >= maxRequests {
		return "turn_limit"
	}
	for _, queued := range p.pending {
		if queued.cmd.resource() == q.cmd.resource() {
			return "conflict"
		}
	}
	if q.cmd.spell != "" && p.receipt != nil {
		return "conflict"
	}
	if q.cmd.spell != "" && (p.spells[q.cmd.spell].def == 0 || p.inflight != nil) {
		return "spell_unavailable"
	}
	return q.frame.accepts(q.cmd)
}
func (p *playSession) drain(ms int64) {
	for i := 0; i < cap(p.replies); i++ {
		select {
		case q := <-p.replies:
			if q.frame == nil {
				continue
			}
			if why := p.reason(q, ms); why != "" {
				p.outcome(q, "rejected", why, nil)
				continue
			}
			p.pending = append(p.pending, q)
		default:
			return
		}
	}
}

// A new character may reuse the old player allocation. Check the game’s
// character and save slot at the actual action or checkpoint, even when
// both pointers and the clock still match the last sampled world.
func (p *playSession) ownsPlayer(r reader) bool {
	player, e := r.word(playerSlot)
	if e != nil || player != p.player {
		return false
	}
	class, e := r.word(uintptr(player))
	if e != nil || class != 0x5bf19c {
		return false
	}
	if p.permanent != nil {
		v, err := r.permadeath(player)
		if err != nil || v != *p.permanent {
			return false
		}
	}
	ch, e := r.character(player)
	return e == nil && ch == p.ch
}
func (p *playSession) live(r reader, b worldView, advance int32) (worldView, state, error) {
	w, err := r.worldView()
	if err != nil || w.player != p.player || w.player != b.player || w.area != b.area || w.depth != b.depth || int64(w.clock) != int64(b.clock)+int64(advance) {
		return w, state{}, unstable
	}
	v, e := r.sample()
	if e != nil || !p.ownsPlayer(r) || v.Clock != w.clock || v.HP < 1 || v.HP > v.MaxHP {
		return w, v, unstable
	}
	return w, v, nil
}
func planAtTurn(r reader, tr *tracker, q proposal, w worldView, v state) (mutation, string) {
	c := q.cmd
	switch c.action {
	case "adjust_monster_hp":
		a, ok := q.frame.actor(c.id)
		if !ok {
			return mutation{}, "invalid_actor"
		}
		return r.monsterChange(c, a, tr, w, v)
	case "adjust_stack":
		return r.stackChange(c, q.frame.w, w)
	case "cast_self", "drop_item", "cast_at", "cast_tile":
		return mutation{}, "missed_cast_window"
	default:
		off, a, b, why := (actionRequest{Action: c.action, Amount: c.amount}).plan(v)
		return mutation{uintptr(w.player) + off, a, b}, why
	}
}
func (p *playSession) turn(r reader, write statWriter, tr *tracker, ms int64) error {
	if p.shield != nil {
		if c, err := r.word(clockSlot); err == nil {
			p.expireShield(int32(c))
		} else {
			p.endShield("world_changed", 0)
		}
	}
	p.drain(ms)
	if p.inflight != nil {
		p.outcome(*p.inflight, "uncertain", "dispatch_not_observed", nil)
		p.inflight = nil
	}
	if len(p.pending) == 0 {
		return nil
	}
	w, v, e := p.live(r, p.pending[0].frame.w, 1)
	if e != nil {
		p.rejectAll("world_changed")
		return nil
	}
	for len(p.pending) > 0 {
		q := p.pending[0]
		p.pending = p.pending[1:]
		if ms-q.ms >= playTTL {
			p.outcome(q, "rejected", "expired", nil)
			continue
		}
		if q.cmd.action == "guard_monster" {
			p.armGuard(r, tr, q, w, v)
			continue
		}
		if q.cmd.action == "shield" {
			p.armShield(q, w)
			continue
		}
		m, why := planAtTurn(r, tr, q, w, v)
		if why != "" {
			p.outcome(q, "rejected", why, nil)
			continue
		}
		why, e = m.apply(r, write)
		if e != nil {
			p.outcome(q, "uncertain", why, nil)
			p.rejectAll("write_failed")
			return e
		}
		if why != "" {
			p.outcome(q, "rejected", why, nil)
			continue
		}
		p.outcome(q, "applied", "", &m)
	}
	return nil
}
func (p *playSession) before(r reader, write statWriter, site gameSite, regs *[179]uint32, ms int64, stopping bool) error {
	switch site.handler {
	case saveDone:
		if slot := r.savedSlot(regs, p.ch); slot != "" && p.ownsPlayer(r) {
			// An autosave can beat the next idle sample. Deliver a verified
			// placement before the checkpoint so the mod can spend its cost.
			if p.receipt != nil {
				if w, err := r.worldView(); err == nil {
					p.checkDrop(r, w, ms)
				}
			}
			p.add(delivery{save: slot})
		}
	case itemNameSite, itemCreated:
		p.itemEffect(r, site.handler, regs)
	case castBegin:
		if !stopping {
			p.beginCast(r, regs, ms)
		}
	case castLookup, castTarget, castOrigin:
		p.aimCast(r, site.handler, regs, stopping)
	case castEnd:
		p.endCast(regs, ms)
	}
	return nil
}
func (p *playSession) after(r reader, write statWriter, tr *tracker, site gameSite, ms int64, stopping bool) error {
	switch site.handler {
	case turnWrite:
		if stopping {
			p.rejectAll("stopped")
			return nil
		}
		return p.turn(r, write, tr, ms)
	}
	return nil
}
func (p *playSession) send(ms int64) error {
	if p.overflow {
		return errors.New("too many buffered events, DSE is stopping")
	}
	if len(p.events) == 0 {
		return nil
	}
	if p.last == nil {
		return fmt.Errorf("missing stable observation")
	}
	select {
	case p.jobs <- gameBatch{p.events, p.last, ms}:
		p.events = nil
		return nil
	default:
		return errors.New("mods could not keep up with the game, DSE is stopping")
	}
}
