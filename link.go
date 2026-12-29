package main

import "strings"

// The verified player update consumes a short list of self-cast names.
// At both comparisons the game has already read its list. Only a completely
// empty list may yield an extra cast. No list, selection or timer is edited.
const (
	castBegin = 0x4df35c
	castEnd   = 0x4df3bd
	eggSpell  = "It Comes out of Where?!"
	pulseName = "DSE Pulse"
	linkName  = "DSE Link"
)

type statWriter func(uintptr, int32) error

func castSite(h uint32) bool {
	return targetSite(h) || h == castBegin || h == castEnd || h == itemNameSite || h == itemCreated
}

type spellRef struct {
	kind      int32
	name      string
	def, slot uint32
}

func (s spellRef) valid(r reader) bool {
	if !valid(s.slot) || !valid(s.def) || s.name == "" {
		return false
	}
	var bounds [8]byte
	if r(0x60719c, bounds[:]) != nil {
		return false
	}
	lo, hi := uintAt(bounds[:], 0), uintAt(bounds[:], 4)
	if !valid(lo) || hi <= lo || hi-lo > 65536 || s.slot < lo || s.slot >= hi || (s.slot-lo)%4 != 0 {
		return false
	}
	q, err := r.word(uintptr(s.slot))
	if err != nil || q != s.def {
		return false
	}
	var data [0x7c]byte
	if r(uintptr(q), data[:]) != nil || field(data[:], 0x78) != s.kind || (s.kind != 0 && s.kind != 9 && !supportedTarget(s.kind)) {
		return false
	}
	name, err := r.name(data[4:28])
	return err == nil && name == s.name
}

// Resolve names once while the engine is running. Ambiguous names, other
// spell kinds, and definitions that moved since lookup are unavailable.
func (r reader) availableSpells(want map[string]bool) map[string]spellRef {
	var bounds [8]byte
	if r(0x60719c, bounds[:]) != nil {
		return nil
	}
	lo, hi := uintAt(bounds[:], 0), uintAt(bounds[:], 4)
	if !valid(lo) || !valid(hi) || hi <= lo || hi-lo > 65536 || (hi-lo)%4 != 0 {
		return nil
	}
	b := make([]byte, hi-lo)
	if r(uintptr(lo), b) != nil {
		return nil
	}
	found := map[string]spellRef{}
	seen := map[string]bool{}
	for i := 0; i < len(b); i += 4 {
		def := uintAt(b, i)
		var buf [24]byte
		if !valid(def) || r(uintptr(def)+4, buf[:]) != nil {
			continue
		}
		name, e := r.name(buf[:])
		if e != nil || !want[name] {
			continue
		}
		kind, err := r.word(uintptr(def) + 0x78)
		if err != nil {
			continue
		}
		ref := spellRef{kind: int32(kind), name: name, def: def, slot: lo + uint32(i)}
		if !seen[name] && ref.valid(r) {
			found[name] = ref
		} else {
			delete(found, name)
		}
		seen[name] = true
	}
	return found
}

// API 1 uses a logical gift key. The expansion supplies the egg effect.
// Item requests use the registered single-item effect.
func nativeName(key string) string {
	if requestedItem(key) {
		return eggSpell
	}
	if strings.HasPrefix(key, tilePrefix) {
		return strings.TrimPrefix(key, tilePrefix)
	}
	return strings.TrimPrefix(key, targetPrefix)
}

type castWindow struct {
	aim                castAim
	sp, def            uint32
	name               string
	seen, effect       bool
	v                  state
	before             int
	item               itemRef
	factorySP, created uint32
}

// Count only verified item records on the player's tile, including stacks.
func (r reader) groundCount(area uint32, v state, item itemRef, expected uint32) int {
	if item.class() == 0 {
		return -1
	}
	grid, e := r.word(uintptr(area) + 4)
	if e != nil || !valid(grid) {
		return -1
	}
	a := uint64(grid) + uint64(v.Y*v.Width+v.X)*56 + 36
	if a > 0xfffffff7 {
		return -1
	}
	var h [8]byte
	if r(uintptr(a), h[:]) != nil {
		return -1
	}
	root, n := uintAt(h[:], 0), uintAt(h[:], 4)
	if n == 0 || n > 1024 || !valid(root) {
		return -1
	}
	cur, e := r.word(uintptr(root))
	if e != nil {
		return -1
	}
	count := 0
	found := expected == 0
	for i := uint32(0); i < n; i++ {
		var b [12]byte
		if cur == root || !valid(cur) || r(uintptr(cur), b[:]) != nil {
			return -1
		}
		cur = uintAt(b[:], 0)
		obj := uintptr(uintAt(b[:], 8))
		if !valid(uint32(obj)) {
			return -1
		}
		class, e := r.word(obj)
		if e != nil {
			return -1
		}
		if class != item.class() {
			continue
		}
		if r(obj+0x90, h[:]) != nil {
			return -1
		}
		if uintAt(h[:], 0) == item.kind && uintAt(h[:], 4) == item.subtype {
			qty, e := r.word(obj + 0xe8)
			if e != nil || qty < 1 || qty > 10000 || (item.kind == 1 || item.kind == 2 || item.kind == 11) && qty != 1 {
				return -1
			}
			count += int(qty)
			if uint32(obj) == expected {
				found = true
			}
		}
	}
	if cur != root || !found {
		return -1
	}
	return count
}

func (p *playSession) beginCast(r reader, regs *[179]uint32, ms int64) {
	if p.cast.sp != 0 || p.inflight != nil || regs[41] != p.player {
		return
	}
	p.drain(ms)
	for i, q := range p.pending {
		if q.cmd.spell == "" {
			continue
		}
		reject := func(reason string) {
			p.pending = append(p.pending[:i], p.pending[i+1:]...)
			p.outcome(q, "rejected", reason, nil)
		}
		if ms < q.ms || ms-q.ms >= playTTL {
			reject("expired")
			return
		}
		w, v, e := p.live(r, q.frame.w, 0)
		if e != nil {
			reject("world_changed")
			return
		}
		ref := p.spells[q.cmd.spell]
		if !p.grants[q.cmd.mod].permits(q.cmd) || ref.name != nativeName(q.cmd.spell) || !ref.valid(r) || !spellMatches(q.cmd.spell, ref.kind) {
			reject("spell_unavailable")
			return
		}
		sp := regs[49]
		if !valid(sp) || sp%4 != 0 || regs[39] != 0 || regs[44] != 0 {
			reject("native_queue_busy")
			return
		}
		pl, e := r.word(uintptr(sp) + 20)
		var list [12]byte
		if e != nil || pl != p.player || r(uintptr(sp)+40, list[:]) != nil || list != [12]byte{} {
			reject("native_queue_busy")
			return
		}
		win := castWindow{sp: sp, def: ref.def, name: ref.name, v: v, before: -1}
		if q.cmd.aimed() {
			a, why := p.checkTarget(r, q, w, v)
			if why != "" {
				reject(why)
				return
			}
			win.aim = castAim{actor: a, floor: q.cmd.action == "cast_tile"}
		}
		if q.cmd.action == "drop_item" && ref.name == eggSpell {
			win.item = p.drops[q.cmd.spell]
			if !win.item.valid(r) || giftPrefix+win.item.name != q.cmd.spell {
				reject("item_unavailable")
				return
			}
			win.before = r.groundCount(w.area, v, win.item, 0)
			if win.before < 0 {
				reject("tile_unavailable")
				return
			}
		}
		p.cast = win
		p.inflight = &q
		p.pending = append(p.pending[:i], p.pending[i+1:]...)
		// The catalog definition begins with its 28-byte name object. Borrow
		// that immutable range for the game's existing self-cast iterator.
		regs[39], regs[44] = ref.def, ref.def+28
		return
	}
}
func (p *playSession) endCast(regs *[179]uint32, ms int64) {
	c := p.cast
	if c.sp == 0 || regs[49] != c.sp {
		return
	}
	// The loop reloads the upper bound after dispatch. Let it finish exactly
	// this element even if the user requested Stop while the cast ran.
	regs[44] = c.def + 28
	p.cast = castWindow{}
	if p.inflight == nil {
		return
	} // The result can already be uncertain after a nested turn.
	q := *p.inflight
	p.inflight = nil
	if c.aim.cancelled {
		p.outcome(q, "rejected", "target_cancelled", nil)
		return
	}
	if regs[39] != c.def || !c.seen || (q.cmd.aimed() && !c.aim.sent) {
		p.outcome(q, "uncertain", "dispatch_not_observed", nil)
		return
	}
	if c.before >= 0 {
		if !c.effect || c.created == 0 {
			p.outcome(q, "uncertain", "item_not_confirmed", nil)
			return
		}
		p.receipt = &dropReceipt{q, c.v, c.before, ms + 2000, c.created}
		return
	}
	p.outcome(q, "dispatched", "", nil)
}

// Creation can finish after the turn counter advances. Never turn an
// unconfirmed dispatch into a saved success or automatically retry it.
type dropReceipt struct {
	q        proposal
	tile     state
	before   int
	deadline int64
	created  uint32
}

func (p *playSession) checkDrop(r reader, w worldView, ms int64) {
	d := p.receipt
	if d == nil {
		return
	}
	b := d.q.frame.w
	if w.area == b.area && w.depth == b.depth && w.player == b.player && ms < d.deadline && p.ownsPlayer(r) {
		if w.clock == b.clock {
			return
		}
		if int64(w.clock) == int64(b.clock)+1 {
			if r.groundCount(b.area, d.tile, p.drops[d.q.cmd.spell], d.created) != d.before+1 {
				return
			}
			p.outcome(d.q, "placed", "", nil)
			p.receipt = nil
			return
		}
	}
	p.outcome(d.q, "uncertain", "item_not_confirmed", nil)
	p.receipt = nil
}
