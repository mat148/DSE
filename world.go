package main

import (
	"encoding/json"
	"fmt"
	"slices"
)

const worldInterval = 35 // milliseconds between debugger idle samples
const pocketDepth = -2   // Wizardlands Pocket Dimension, distinct from a normal floor

type itemState struct {
	Kind    uint32 `json:"kind"`
	Subtype uint32 `json:"subtype"`
	Count   int32  `json:"count"`
}
type statusState struct {
	Icon  string `json:"icon"`
	Timer int32  `json:"timer"`
}
type worldView struct {
	down                     bool // sampled with the same player, area and clock as the rest of the view
	gear                     equipmentView
	player, area             uint32
	x, y, depth, clock, gold int32
	slots                    [57]itemState
	itemPointers             [57]uint32
	buffs                    []statusState
}

func (r reader) worldView() (worldView, error) {
	var w worldView
	p, e := r.word(playerSlot)
	if e != nil || !valid(p) {
		return w, unstable
	}
	m, e := r.word(mapSlot)
	if e != nil || !valid(m) {
		return w, unstable
	}
	v, e := r.sample()
	if e != nil || v.Depth < 0 && v.Depth != pocketDepth || v.Depth > 4095 || v.Clock < 0 {
		return w, unstable
	}
	if !r.actorOnTile(p, m, v) {
		return w, unstable
	}
	w.down = v.HP <= 0
	w.player, w.area, w.x, w.y, w.depth, w.clock, w.gold = p, m, v.X, v.Y, v.Depth, v.Clock, v.Gold
	var bounds [12]byte
	if r(uintptr(p)+0x114, bounds[:]) != nil {
		return w, unstable
	}
	lo, hi, end := uintAt(bounds[:], 0), uintAt(bounds[:], 4), uintAt(bounds[:], 8)
	if lo > hi || hi > end || hi-lo > 4*256 || (hi-lo)%4 != 0 || lo != 0 && !valid(lo) || lo == 0 && end != 0 {
		return w, unstable
	}
	list := make([]byte, hi-lo)
	if len(list) > 0 && r(uintptr(lo), list) != nil {
		return w, unstable
	}
	for i := 0; i < len(list); i += 4 {
		a := uintAt(list, i)
		if !valid(a) {
			return w, unstable
		}
		kind, err := r.word(uintptr(a))
		if err != nil || kind != 0x5b0028 {
			return w, unstable
		}
		var b [32]byte
		if r(uintptr(a)+0x434, b[:]) != nil {
			return w, unstable
		}
		icon, err := r.name(b[8:])
		if err != nil {
			return w, unstable
		}
		w.buffs = append(w.buffs, statusState{icon, field(b[:], 0)})
	}
	var slots [57 * 4]byte
	if r(uintptr(p)+0x640, slots[:36]) != nil || r(0x604de8, slots[36:]) != nil {
		return w, unstable
	}
	for i := range w.slots {
		q := uintAt(slots[:], 4*i)
		if q == 0 {
			continue
		}
		if !valid(q) {
			return w, unstable
		}
		var b [0x5c]byte
		if r(uintptr(q)+0x90, b[:]) != nil {
			return w, unstable
		}
		it := itemState{uintAt(b[:], 0), uintAt(b[:], 4), field(b[:], 0x58)}
		if it.Count <= 0 {
			return w, unstable
		}
		w.slots[i] = it
		w.itemPointers[i] = q
	}
	w.gear = r.equipment(p)
	for addr, val := range map[uintptr]uint32{playerSlot: p, mapSlot: m, clockSlot: uint32(v.Clock)} {
		if a, e := r.word(addr); e != nil || a != val {
			return w, unstable
		}
	}
	return w, nil
}

func (w worldView) equal(b worldView) bool {
	return w.down == b.down && w.player == b.player && w.area == b.area && w.x == b.x && w.y == b.y && w.depth == b.depth && w.clock == b.clock && w.gold == b.gold && w.gear == b.gear && w.slots == b.slots && w.itemPointers == b.itemPointers && slices.Equal(w.buffs, b.buffs)
}
func (w worldView) tile() object { return object{"x": w.x, "y": w.y} }
func slot(i int) object {
	if i < 9 {
		return object{"container": "belt", "slot": i + 1}
	}
	return object{"container": "backpack", "slot": i - 8}
}
func (c itemCatalog) value(it itemState) any {
	if it.Count == 0 {
		return nil
	}
	o := object{"kind": it.Kind, "subtype": it.Subtype, "count": it.Count}
	if name := c.describe(it.Kind, it.Subtype); name != "" {
		o["name"] = name
	}
	return o
}
func (w worldView) snapshot(c itemCatalog) object {
	items := []object{}
	for i, it := range w.slots {
		if it.Count != 0 {
			a := slot(i)
			a["item"] = c.value(it)
			items = append(items, a)
		}
	}
	return object{"tile": w.tile(), "gold": w.gold, "inventory": items, "equipment": w.gear.public(c), "statuses": append([]statusState{}, w.buffs...)}
}

type worldTracker struct {
	previous, candidate worldView
	failures            int
	gap                 bool
}

func (t *worldTracker) observe(l *eventLog, w worldView, err error, ms int64) error {
	emit := func(name string, data object) error {
		l.seq++
		row := make([]string, 22+resolutionColumns)
		row[0], row[1], row[4], row[17] = fmt.Sprint(l.seq), fmt.Sprint(ms), name, "sampled"
		if w.player != 0 {
			row[2], row[3] = fmt.Sprint(w.clock), fmt.Sprint(w.depth+1)
		}
		b, e := json.Marshal(data)
		if e != nil {
			return e
		}
		row[len(row)-1] = string(b)
		return l.emit(row)
	}
	if err != nil {
		t.candidate = worldView{}
		t.failures++
		if t.failures >= 3 && !t.gap {
			t.gap = true
			w = worldView{}
			return emit("capture.gap", object{"observed": "world", "reason": "unstable_read"})
		}
		return nil
	}
	t.failures = 0
	if !w.equal(t.candidate) {
		t.candidate = w
		return nil
	}
	old := t.previous
	if old.equal(w) && !t.gap {
		return nil
	}
	t.previous = w
	rebase := t.gap || old.player != w.player || old.area != w.area || old.depth != w.depth || w.clock < old.clock
	if old.player == w.player && old.depth != w.depth {
		if e := emit("floor.changed", object{"from": old.depth + 1, "to": w.depth + 1, "tile": w.tile(), "after_gap": t.gap}); e != nil {
			return e
		}
	}
	if rebase {
		t.gap = false
		return emit("world.snapshot", w.snapshot(l.catalog))
	}
	if old.clock != w.clock {
		if e := emit("turn.advanced", object{"from": old.clock, "to": w.clock, "delta": w.clock - old.clock}); e != nil {
			return e
		}
	}
	if old.x != w.x || old.y != w.y {
		if e := emit("player.moved", object{"from": old.tile(), "to": w.tile()}); e != nil {
			return e
		}
	}
	if old.gold != w.gold {
		if e := emit("gold.changed", object{"before": old.gold, "after": w.gold}); e != nil {
			return e
		}
	}
	for i, it := range w.slots {
		if old.slots[i] == it {
			continue
		}
		a := slot(i)
		a["before"], a["after"] = l.catalog.value(old.slots[i]), l.catalog.value(it)
		if e := emit("inventory.changed", a); e != nil {
			return e
		}
	}
	if e := w.gear.changes(old.gear, l.catalog, emit); e != nil {
		return e
	}
	if !slices.Equal(old.buffs, w.buffs) {
		return emit("status.changed", object{"before": append([]statusState{}, old.buffs...), "after": append([]statusState{}, w.buffs...)})
	}
	return nil
}

// During level generation the new depth can coexist with the old coordinates
// for seconds. Wait for the player to appear in the destination tile list.
func (r reader) actorOnTile(p, m uint32, v state) bool {
	grid, e := r.word(uintptr(m) + 4)
	if e != nil || !valid(grid) {
		return false
	}
	addr := uint64(grid) + uint64(v.Y*v.Width+v.X)*56 + 36
	if addr > 0xfffffff7 {
		return false
	}
	var header [8]byte
	if r(uintptr(addr), header[:]) != nil {
		return false
	}
	root, n := uintAt(header[:], 0), uintAt(header[:], 4)
	if !valid(root) || n == 0 || n > 1024 {
		return false
	}
	node, e := r.word(uintptr(root))
	if e != nil {
		return false
	}
	for i := uint32(0); i < n; i++ {
		var link [12]byte
		if !valid(node) || node == root || r(uintptr(node), link[:]) != nil {
			return false
		}
		if uintAt(link[:], 8) == p {
			return true
		}
		node = uintAt(link[:], 0)
	}
	return false
}
