package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"time"
)

// x86 registration records for the one supported executable.
const (
	dispatch    = 0x5a03b2
	applyEffect = 0x5a0342
	hurtMonster = 0x59abc5
	hurtPlayer  = 0x59b4ce

	gameEntry = 0x579040
)
const traceHeader = "elapsed_ms,clock_candidate,floor,event,source,source_id,owner,victim,victim_id,amount,route,spell,outer_spell,x,y"

type activeCall struct {
	node, handler, caller, source, victim, spell uint32
	amount, x, y                                 int32
}
type engineTrace struct {
	damage        damageReport
	teb           uintptr
	out           io.Writer
	prev          map[activeCall]bool
	world, player uint32
	names         map[uint32]string
}

// Only follow live, upward-linked registrations within this thread's
// committed stack. No unrelated frame contents are retained.
func (r reader) chain(teb uintptr, discover bool) ([]activeCall, bool) {
	var bounds [12]byte
	if teb == 0 || r(teb, bounds[:]) != nil {
		return nil, false
	}
	first, hi, lo := uintAt(bounds[:], 0), uintAt(bounds[:], 4), uintAt(bounds[:], 8)
	if !valid(lo) || !valid(hi) || hi <= lo || hi-lo > 32<<20 {
		return nil, false
	}
	node := first
	var calls []activeCall
	for i := 0; i < 80; i++ {
		if node < lo || node%4 != 0 || node > hi-8 {
			return nil, false
		}
		var link [8]byte
		if r(uintptr(node), link[:]) != nil {
			return nil, false
		}
		next, h := uintAt(link[:], 0), uintAt(link[:], 4)
		if h == gameEntry {
			return calls, true
		}
		if next <= node || next >= hi {
			return nil, false
		}
		if !discover && node >= lo+0xa0 && node <= hi-64 {
			switch h {
			case dispatch, applyEffect, hurtMonster, hurtPlayer:
				c, ok := r.decodeCall(node, h)
				if !ok {
					return nil, false
				}
				calls = append(calls, c)
			}
		}
		node = next
	}
	return nil, false
}
func (r reader) mainChain(teb uintptr) bool { _, ok := r.chain(teb, true); return ok }

func (r reader) decodeCall(node, h uint32) (activeCall, bool) {
	var b [44]byte
	c := activeCall{node: node, handler: h}
	if r(uintptr(node)+12, b[:]) != nil {
		return c, false
	}
	switch h {
	case dispatch, applyEffect:
		// Dynamic eight-byte alignment leaves one of two possible return slots.
		off := 4
		if spellSites[uintAt(b[:], off)] != h {
			off = 8
		}
		c.caller = uintAt(b[:], off)
		if spellSites[c.caller] != h {
			return c, false
		}
		c.spell = uintAt(b[:], off+4)
		if h == dispatch {
			off += 8
		}
		c.x, c.y = field(b[:], off+8), field(b[:], off+12)
		c.source = uintAt(b[:], off+16)
	case hurtMonster, hurtPlayer:
		c.caller, c.source, c.amount = uintAt(b[:], 0), uintAt(b[:], 4), field(b[:], 8)
		if h == hurtPlayer {
			// The player method takes amount followed by a reason string.
			c.source, c.amount = 0, field(b[:], 4)
		}
		if c.amount < 0 || c.amount > 10000000 {
			return c, false
		}
		// The two verified callers pass the victim in ESI and EDI respectively.
		// Only use these saved registers for their exact return addresses.
		if h == hurtMonster {
			switch c.caller {
			case 0x4397d1:
				c.victim, _ = r.word(uintptr(node) - 0x98)
			case 0x43c956:
				c.victim, _ = r.word(uintptr(node) - 0x9c)
			}
		} else {
			c.victim, _ = r.word(uintptr(node) - 0x24)
		}

	}
	again, e := r.word(uintptr(node) + 4)
	return c, e == nil && again == h
}

func (r reader) traceCatalog() map[uint32]string {
	var h [8]byte
	if r(0x60719c, h[:]) != nil {
		return nil
	}
	lo, hi := uintAt(h[:], 0), uintAt(h[:], 4)
	if !valid(lo) || hi <= lo || hi-lo > 65536 || (hi-lo)%4 != 0 {
		return nil
	}
	b := make([]byte, hi-lo)
	if r(uintptr(lo), b) != nil {
		return nil
	}
	names := map[uint32]string{}
	for i := 0; i < len(b); i += 4 {
		names[uintAt(b, i)] = ""
	}
	return names
}
func (t *engineTrace) spellName(r reader, q uint32) string {
	if !valid(q) {
		return ""
	}
	n, ok := t.names[q]
	if !ok {
		return ""
	}
	if n == "" {
		var b [24]byte
		if r(uintptr(q)+4, b[:]) != nil {
			return ""
		}
		n, _ = r.name(b[:])
		t.names[q] = n
	}
	return safeName(n)
}
func traceActor(q uint32, tr *tracker) (string, string, string) {
	if q != 0 && q == tr.player {
		return "player", "", ""
	}
	if a, ok := tr.prev[q]; ok && q != 0 {
		return safeName(a.Display), fmt.Sprint(a.id), a.owner
	}
	return "unknown", "", ""
}
func (t *engineTrace) poll(r reader, tr *tracker, ms int64) error {
	if tr.prev == nil || tr.gap {
		t.prev = nil
		t.world = 0
		return nil
	}
	if t.world != tr.world || t.player != tr.player {
		t.world, t.player = tr.world, tr.player
		t.names = r.traceCatalog()
		t.prev = nil
	}
	calls, ok := r.chain(t.teb, false)
	if !ok {
		return nil
	}
	if len(calls) == 0 {
		t.prev = nil
		return nil
	}
	if len(calls) == len(t.prev) {
		same := true
		for _, c := range calls {
			if !t.prev[c] {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}
	world, e := r.word(mapSlot)
	if e != nil || world != t.world {
		return nil
	}
	player, e := r.word(playerSlot)
	if e != nil || player != t.player {
		return nil
	}
	clock, e := r.word(clockSlot)
	if e != nil {
		return nil
	}
	return t.record(r, tr, ms, clock, calls)
}
func (t *engineTrace) record(r reader, tr *tracker, ms int64, clock uint32, calls []activeCall) error {
	now := map[activeCall]bool{}
	var outer, spell string
	var effectSource uint32
	var x, y string
	w := csv.NewWriter(t.out)
	for i := len(calls) - 1; i >= 0; i-- {
		c := calls[i]
		if c.handler == dispatch || c.handler == applyEffect {
			effectSource = 0
			// A frame can unwind during the read. Reject out-of-map
			// arguments and clear the context for any nested calls.
			v := tr.combat.previous
			if c.x < 0 || c.y < 0 || c.x >= v.Width || c.y >= v.Height {
				spell, x, y = "", "", ""
				now[c] = true
				continue
			}
			if c.handler == applyEffect {
				effectSource = c.source
			}
			spell = t.spellName(r, c.spell)
			if c.handler == dispatch && outer == "" {
				outer = spell
			}
			x, y = fmt.Sprint(c.x), fmt.Sprint(c.y)
		}
		now[c] = true
		if t.prev[c] {
			continue
		}
		event, route, amount := "", "", ""
		if c.handler == hurtPlayer && c.caller == 0x4d2c85 {
			c.source = effectSource
		}
		src, id, owner := traceActor(c.source, tr)
		victim, vid := "", ""
		switch c.handler {
		case dispatch, applyEffect:
			if spell == "" {
				continue
			}
			event = "dispatch"
			if c.handler == applyEffect {
				event = "effect"
			}
		case hurtMonster, hurtPlayer:
			event = "damage_call"

			amount = fmt.Sprint(c.amount)
			victim, vid, _ = traceActor(c.victim, tr)
			if c.handler == hurtPlayer && c.victim != tr.player {
				continue
			}
			if c.handler == hurtMonster && c.victim == tr.player {
				continue
			}
			switch c.caller {
			case 0x4d2c85:
				route = "player_damage"
				if effectSource != 0 {
					route = "spell_context"
				}
			case 0x4397d1:
				route = "effect_damage"
			case 0x43c956:
				route = "attack_damage"
			default:
				route = "unclassified"
			}
			if c.victim != 0 && victim != "unknown" {
				t.damage.hits = append(t.damage.hits, callEvidence{c, spell, outer})
			}
		default:
			continue
		}
		row := []string{fmt.Sprint(ms), fmt.Sprint(clock), fmt.Sprint(tr.depth + 1), event, src, id, owner, victim, vid, amount, route, spell, outer, x, y}
		if e := w.Write(row); e != nil {
			return e
		}
	}
	t.prev = now
	w.Flush()
	return w.Error()
}

// Use short bursts only while the engine is processing a spell. Bound
// their duration so the normal roster loop still gets regular samples.
func (t *engineTrace) burst(r reader, tr *tracker, start time.Time) error {
	until := time.Now().Add(3 * time.Millisecond)
	for {
		if e := t.poll(r, tr, time.Since(start).Milliseconds()); e != nil {
			return e
		}
		if len(t.prev) == 0 || time.Now().After(until) {
			return nil
		}
	}
}

const traceInterval = time.Millisecond

// Return sites for direct calls in the verified original image.
var spellSites = map[uint32]uint32{
	0x43ae8b: dispatch,
	0x43ba6a: dispatch,
	0x43d9b7: dispatch,
	0x449aaa: dispatch,
	0x459643: dispatch,
	0x460bfc: dispatch,
	0x460c5a: dispatch,
	0x4619c7: dispatch,
	0x46cb6e: applyEffect,
	0x46d862: dispatch,
	0x4bc91c: dispatch,
	0x4bd1b7: dispatch,
	0x4bd2fb: dispatch,
	0x4bed86: dispatch,
	0x4bee67: dispatch,
	0x4bef53: dispatch,
	0x4befc6: dispatch,
	0x4befe3: dispatch,
	0x4bf398: dispatch,
	0x4bfbcb: dispatch,
	0x4c1945: dispatch,
	0x4c480d: applyEffect,
	0x4c578b: dispatch,
	0x4d2210: dispatch,
	0x4d2262: dispatch,
	0x4d29d3: dispatch,
	0x4df3b6: dispatch,
	0x4ea4e1: dispatch,
	0x4f5fb7: dispatch,
	0x518802: applyEffect,
	0x518aa1: applyEffect,
	0x518b84: applyEffect,
	0x51925b: applyEffect,
	0x5250b3: dispatch,
	0x52549f: dispatch,
	0x5254be: dispatch,
	0x529fa8: applyEffect,
	0x52a295: applyEffect,
	0x52a36b: applyEffect,
	0x52a7de: applyEffect,
	0x52a8bb: applyEffect,
	0x52aa03: applyEffect,
	0x52ad35: applyEffect,
	0x52ae40: applyEffect,
	0x52aef0: applyEffect,
	0x52afa9: applyEffect,
	0x52b0b8: applyEffect,
	0x52b4ee: applyEffect,
	0x52b728: applyEffect,
	0x52c066: dispatch,
	0x52c1eb: dispatch,
	0x55346d: dispatch,
	0x5536e2: dispatch,
	0x558f2c: dispatch,
	0x55927f: dispatch,
	0x55b150: dispatch,
	0x55c552: dispatch,
}
