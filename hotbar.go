package main

import (
	"errors"
	"fmt"
	"slices"
)

// Locations in the one supported Dredmor build. Nothing here is a general
// purpose script interface. See hotbar_data.go for the data we own.
const (
	barDraw       = 0x4f27e0
	barChoose     = 0x4e24cf
	barReturn     = 0x4e25db
	barCommit     = 0x52be1a
	barSave       = 0x4db3a0
	barSaved      = 0x4db436
	barDestroy    = 0x4dc21d
	barLearn      = 0x40256f
	barReplace    = 0x402227
	barSlots      = 0x664
	barPage       = 0xa38
	selectedItem  = 0x60522c
	selectedSpell = 0x6071d8
)

func barSite(h uint32) bool {
	switch h {
	case pickerDraw, pickerClick, barDraw, barChoose, barCommit, barReturn, barSave, barSaved, barDestroy, barLearn, barReplace:
		return true
	}
	return false
}

type barCells [spellSlots]uint32
type barEntry struct {
	ability
	slot   int // -1 when there is no space
	active bool
}
type hotbar struct {
	player, base        uint32
	entries             []barEntry // fixed identity for each record until teardown
	shown               *abilityView
	dirty, saving, busy bool
	request             proposal
	blocked             uint32
	picker              *skillPicker
}

func (b *hotbar) item(i int) uint32 { return b.base + uint32(i)*barStride }
func (b *hotbar) index(ptr uint32) int {
	if b.base == 0 || ptr < b.base || (ptr-b.base)%barStride != 0 {
		return -1
	}
	i := int((ptr - b.base) / barStride)
	if i >= len(b.entries) {
		return -1
	}
	return i
}
func (b *hotbar) cell(i int) uintptr { return uintptr(b.player) + barSlots + uintptr(4*i) }
func (b *hotbar) read(r reader) (barCells, error) {
	var bytes [spellSlots * 4]byte
	var bar barCells
	if !valid(b.player) || uint64(b.player)+barPage+4 > 0xffff0000 || r(b.cell(0), bytes[:]) != nil {
		return bar, errors.New("cannot read the player's spell bar")
	}
	for i := range bar {
		bar[i] = uintAt(bytes[:], i*4)
	}
	return bar, nil
}

// Never restore a previous snapshot over the live bar. Each write must match
// the value just observed, and the new value must read back before resuming.
func barSwap(r reader, write statWriter, at uintptr, old, next uint32) error {
	if got, e := r.word(at); e != nil || got != old {
		return errors.New("spell bar changed unexpectedly")
	}
	if e := write(at, int32(next)); e != nil {
		return e
	}
	if got, e := r.word(at); e != nil || got != next {
		return errors.New("spell bar update not confirmed")
	}
	return nil
}

// The 2x bottom bar can extend past a narrow game window. Use the
// renderer's own width, layout and left offset, in game (not desktop)
// pixels. Unknown layouts retain ordinary key order.
func visibleKeys(r reader) int {
	w, e1 := r.word(0x5ff984)
	large, e2 := r.word(0x603648)
	origin, e3 := r.word(0x606fa4)
	if e1 != nil || e2 != nil || e3 != nil || w < 640 || w > 16384 || large > 1 {
		return slotsPerPage
	}
	half, first, stride, side := 512, 626, 36, 32
	if large == 1 {
		half, first, stride, side = 800, 949, 70, 64
	}
	left := int(int32(origin))
	if left != int(w)/2-half {
		return slotsPerPage
	}
	return min(slotsPerPage, max(1, 1+(int(w)-left-first-side)/stride))
}
func barOrder(page, visible int) [spellSlots]int {
	var order [spellSlots]int
	shown, clipped := 0, visible*3
	for j := 0; j < spellSlots; j++ {
		cell := (page*slotsPerPage + j) % spellSlots
		if cell%slotsPerPage < visible {
			order[shown] = cell
			shown++
		} else {
			order[clipped] = cell
			clipped++
		}
	}
	return order
}

// Preserve every foreign entry. Keep assignments across page changes, and
// use empty cells on the current page first for new or displaced entries.
func (b *hotbar) arrange(cells barCells, page, visible int) barCells {
	order := barOrder(page, visible)
	used := [spellSlots]bool{}
	for i, ptr := range cells {
		if k := b.index(ptr); k >= 0 {
			if !b.entries[k].active || used[k] {
				cells[i] = 0
				continue
			}
			used[k] = true
			b.entries[k].slot = i
		}
	}
	for k, power := range b.entries {
		if !power.active || used[k] {
			continue
		}
		i := power.slot
		if i >= 0 && i < spellSlots && cells[i] == 0 {
			cells[i] = b.item(k)
			used[k] = true
		}
	}
	for k, power := range b.entries {
		if !power.active || used[k] {
			continue
		}
		b.entries[k].slot = -1
		for _, i := range order {
			if cells[i] == 0 {
				b.entries[k].slot = i
				cells[i] = b.item(k)
				break
			}
		}
	}
	return cells
}
func (b *hotbar) unselect(r reader, write statWriter, all bool) error {
	for _, part := range [...]struct {
		at  uintptr
		off uint32
	}{{selectedSpell, barSpell}, {selectedItem, 0}} {
		ptr, e := r.word(part.at)
		if e != nil {
			return e
		}
		if k := b.index(ptr - part.off); k >= 0 {
			p := b.entries[k]
			if all || !p.active || p.slot < 0 {
				if err := barSwap(r, write, part.at, ptr, 0); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
func (b *hotbar) publish(r reader, write statWriter) error {
	if b.saving {
		return errors.New("cannot publish abilities during a save")
	}
	page, err := r.word(uintptr(b.player) + barPage)
	if err != nil || page >= 3 {
		return errors.New("unexpected spell bar page")
	}
	cells, err := b.read(r)
	if err != nil {
		return err
	}
	want := b.arrange(cells, int(page), visibleKeys(r))
	if err := b.unselect(r, write, false); err != nil {
		return err
	}
	for i, ptr := range cells {
		if want[i] == ptr {
			continue
		}
		if ptr != 0 && b.index(ptr) < 0 {
			return errors.New("refusing to replace a learned spell")
		}
		if err := barSwap(r, write, b.cell(i), ptr, want[i]); err != nil {
			return err
		}
	}
	b.dirty = false
	return nil
}

// Temporarily withdraw every DSE reference before the game's serializer
// reads the 27 cells or a new skill looks for its first free cell.
func (b *hotbar) hide(r reader, write statWriter, disconnect bool) error {
	if b.base == 0 {
		return nil
	}
	cells, err := b.read(r)
	if err != nil {
		return err
	}
	if disconnect {
		if err := b.unselect(r, write, true); err != nil {
			return err
		}
	}
	for i, ptr := range cells {
		if b.index(ptr) >= 0 {
			if err := barSwap(r, write, b.cell(i), ptr, 0); err != nil {
				return err
			}
		}
	}
	b.dirty = true
	return nil
}
func (b *hotbar) positions() map[string]string {
	result := map[string]string{}
	for _, a := range b.entries {
		if !a.active {
			continue
		}
		where := "No free spell slot"
		if a.slot >= 0 {
			where = fmt.Sprintf("Spell bar %d, key %d", a.slot/slotsPerPage+1, a.slot%slotsPerPage+1)
		}
		result[a.cmd.mod+"\n"+a.cmd.ability] = where
	}
	return result
}

type writeDisplay func(index int, record []byte, initial bool) error

func (b *hotbar) refresh(r reader, write statWriter, v *abilityView, put writeDisplay, out playOutput) error {
	if b.base == 0 || v == nil || v.frame == nil || v.frame.w.player != b.player {
		return errors.New("invalid ability view")
	}
	old := b.positions()
	for i := range b.entries {
		b.entries[i].active = false
	}
	for _, a := range v.entries {
		i := slices.IndexFunc(b.entries, func(p barEntry) bool { return p.samePower(a) })
		fresh := i < 0
		if fresh {
			if len(b.entries) == spellSlots {
				if b.shown == nil {
					out.say("[" + a.cmd.mod + "] No free spell slot for " + a.name + ".")
				}
				continue
			}
			i = len(b.entries)
			b.entries = append(b.entries, barEntry{slot: -1})
		}
		if fresh || a != b.entries[i].ability {
			bytes, err := a.barRecord(b.item(i))
			if err != nil {
				return err
			}
			if err = put(i, bytes, fresh); err != nil {
				return err
			}
		}
		b.entries[i].ability = a
		b.entries[i].active = true
	}
	if err := b.publish(r, write); err != nil {
		return err
	}
	now := b.positions()
	for _, a := range b.entries {
		key := a.cmd.mod + "\n" + a.cmd.ability
		if a.active && old[key] != now[key] {
			out.say("[" + a.cmd.mod + "] " + now[key] + "  " + a.name)
		}
	}
	b.shown = v
	return nil
}

func (b *hotbar) needsDraw(p *playSession) bool {
	if p == nil || p.abilities == nil || b.saving {
		return false
	}
	v := p.abilities.latest.Load()
	if v == nil || v.frame != p.last {
		return false
	}
	if !b.dirty {
		if b.shown == v {
			return false
		}
		if b.shown != nil && slices.Equal(v.entries, b.shown.entries) {
			b.shown = v
			return false
		}
	}
	return b.base != 0 || len(v.entries) > 0
}

// Match both native selection globals and the actual slot. A selected
// regular spell can have exactly the same name as a script ability.
func (b *hotbar) selected(r reader, i int) bool {
	if i < 0 || i >= len(b.entries) {
		return false
	}
	a := b.entries[i]
	if !a.active || a.slot < 0 || a.slot >= spellSlots {
		return false
	}
	item := b.item(i)
	for _, field := range [...]struct {
		at   uintptr
		want uint32
	}{
		{selectedItem, item}, {selectedSpell, item + barSpell}, {b.cell(a.slot), item},
		{uintptr(item), barClass}, {uintptr(item) + 0x214, item + barSpell},
		{uintptr(item) + barSpell + 0xa4, 0xffffffff},
	} {
		if actual, err := r.word(field.at); err != nil || actual != field.want {
			return false
		}
	}
	return true
}
func (b *hotbar) prepare(p *playSession, r reader, i int, t mapTile, ms int64) (proposal, string) {
	if b.saving || b.dirty || p.abilities == nil || b.shown == nil || p.last == nil ||
		p.last != b.shown.frame || p.abilities.latest.Load() != b.shown || !b.selected(r, i) {
		return proposal{}, "stale_bar"
	}
	a := b.entries[i]
	cmd, why := a.command(b.shown.frame, t)
	if why != "" {
		return proposal{}, why
	}
	q := proposal{cmd, b.shown.frame, ms}
	p.drain(ms)
	if why = p.reason(q, ms); why != "" {
		return proposal{}, why
	}
	w, v, e := p.live(r, q.frame.w, 0)
	if e != nil || !w.equal(q.frame.w) || v.HP != q.frame.v.HP || v.MP != q.frame.v.MP {
		return proposal{}, "world_changed"
	}
	if cmd.aimed() {
		if _, why = p.checkTarget(r, q, w, v); why != "" {
			return proposal{}, why
		}
	}
	if cmd.spell != "" && !p.spells[cmd.spell].valid(r) {
		return proposal{}, "spell_unavailable"
	}
	return q, ""
}

// Selection is free. Only a right-click that reaches the native spell
// resolver can commit a command. Reject invalid targets via the same
// cooldown comparison Dredmor uses for its own spells, for one instruction.
func (b *hotbar) choose(p *playSession, r reader, write statWriter, regs *[179]uint32, ms int64, stopping bool) error {
	b.request = proposal{}
	i := b.index(regs[40] - barSpell)
	if i < 0 {
		return nil
	}
	if regs[41] != 0 {
		return errors.New("unexpected spell bar comparison")
	}
	t := mapTile{int32(regs[43]), int32(regs[44])}
	why := "stopping"
	if !stopping {
		b.request, why = b.prepare(p, r, i, t, ms)
	}
	if why == "" {
		return nil
	}
	b.blocked = b.item(i) + barCooldown
	return barSwap(r, write, uintptr(b.blocked), 0, 1)
}
func (b *hotbar) unblock(r reader, write statWriter) error {
	if b.blocked == 0 {
		return nil
	}
	at := b.blocked
	b.blocked = 0
	return barSwap(r, write, uintptr(at), 1, 0)
}
func (b *hotbar) commit(p *playSession, r reader, regs *[179]uint32, ms int64, stopping bool) {
	q := b.request
	b.request = proposal{}
	if q.frame == nil || stopping {
		return
	}
	i := b.index(regs[44] - barSpell)
	if !b.selected(r, i) || q.cmd.mod != b.entries[i].cmd.mod || q.cmd.ability != b.entries[i].cmd.ability {
		return
	}
	if why := p.reason(q, ms); why != "" {
		p.outcome(q, "rejected", why, nil)
		return
	}
	ev := object{"type": "ability.used", "mod_id": q.cmd.mod, "id": q.cmd.ability, "action": q.cmd.action,
		"origin": q.frame.w.tile(), "clock": q.frame.w.clock}
	if q.cmd.action == "cast_tile" {
		ev["tile"] = object{"x": q.cmd.tile.x, "y": q.cmd.tile.y}
	}
	if q.cmd.action == "cast_at" {
		ev["actor_id"] = q.cmd.id
	}
	p.emit(ev)
	p.pending = append(p.pending, q)
}
