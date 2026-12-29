package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"maps"
)

// The two instructions at bookQueue compare the next movement with
// Dredmor's sentinel. An empty iteration at the beginning of a Wait is
// the only time we may ask Dredmor to perform a storage move.
const (
	nativeMoveHead   = 0x603a20
	nativeTurnReturn = 0x4646f3
	waitTurnReturn   = 0x4e775a
	moveRecordSize   = 24
)

func (r reader) bookBoundary(regs *[179]uint32) bool {
	sp, root := regs[49], regs[44]
	if !valid(sp) || !valid(root) || regs[40] != root || regs[41] != 0 || regs[45] != 0xffffffff {
		return false
	}
	var h, links [8]byte
	if r(nativeMoveHead, h[:]) != nil || uintAt(h[:], 0) != root || uintAt(h[:], 4) != 0 ||
		r(uintptr(root), links[:]) != nil || uintAt(links[:], 0) != root || uintAt(links[:], 4) != root {
		return false
	}
	a, e := r.word(uintptr(sp) + 16)
	b, ee := r.word(uintptr(sp) + 0x64)
	return e == nil && ee == nil && a == nativeTurnReturn && b == waitTurnReturn
}

// Private, read/write data only. The iterator visits these records before
// returning to its own empty sentinel. The engine never links them to its
// list or saves them, and performs all tile allocation and removal itself.
func (p bookPlan) records(base, root uint32) ([]byte, error) {
	n := len(p.moves)
	if !valid(base) || !valid(root) || !valid(p.request.area) || n == 0 || n > bagSlots+2 || (base|root)&3 != 0 ||
		uint64(base)+uint64(n*moveRecordSize) > 0xffff0000 || root >= base && root < base+uint32(n*moveRecordSize) {
		return nil, unstable
	}
	data := make([]byte, n*moveRecordSize)
	seen := map[uint32]bool{}
	for i, m := range p.moves {
		if !valid(m.it.ptr) || m.it.ptr&3 != 0 || !m.it.canUse() || seen[m.it.ptr] || m.to == m.from {
			return nil, unstable
		}
		seen[m.it.ptr] = true
		next, prev := root, root
		if i+1 < n {
			next = base + uint32(i+1)*moveRecordSize
		}
		if i != 0 {
			prev = base + uint32(i-1)*moveRecordSize
		}
		if !valid(next) {
			return nil, unstable
		}
		area := p.request.area
		if m.to == (mapTile{}) {
			area = 0
		}
		for j, v := range [...]uint32{next, prev, m.it.ptr, uint32(m.to.x), uint32(m.to.y), area} {
			binary.LittleEndian.PutUint32(data[i*moveRecordSize+j*4:], v)
		}
	}
	return data, nil
}

type bookWord struct {
	at        uintptr
	old, next uint32
}

func (b *bookWorld) packChanges(p bookPlan) ([]bookWord, error) {
	var changes []bookWord
	add := func(at uintptr, old, next uint32) {
		if old != next {
			changes = append(changes, bookWord{at, old, next})
		}
	}
	for _, m := range p.moves {
		i, it := m.slot, m.it
		if i == bookHand {
			if !it.canUse() || it.inBag != 0 {
				return nil, unstable
			}
			if m.from == (mapTile{}) && b.hand == it {
				add(heldItem, it.ptr, 0)
			} else if m.to == (mapTile{}) && b.hand.ptr == 0 {
				add(heldItem, 0, it.ptr)
			} else {
				return nil, unstable
			}
			continue
		}
		if i < 0 {
			continue
		}
		if i >= len(b.bag) || !valid(it.ptr) || !it.canUse() {
			return nil, unstable
		}
		cell, ptr := bookSlot(b.w.player, i), uintptr(it.ptr)
		if m.from == (mapTile{}) && m.to != (mapTile{}) {
			if it != b.bag[i] || !it.bagIndex(i) {
				return nil, unstable
			}
			add(cell, it.ptr, 0)
			add(ptr+0x98, it.inBag, 0)
		} else if m.to == (mapTile{}) && m.from != (mapTile{}) {
			if i < beltSlots || b.bag[i].ptr != 0 || it.inBag != 0 {
				return nil, unstable
			}
			slot := uint32(i - beltSlots)
			add(ptr+0x9c, it.bx, slot%8)
			add(ptr+0xa0, it.by, slot/8)
			add(ptr+0x98, 0, 1)
			add(cell, 0, it.ptr)
		} else {
			return nil, unstable
		}
	}
	it := p.consume
	if it.ptr != 0 {
		if !it.iron() || it.Count <= 1 || p.request.kind != bookBuild || it != p.request.extra || !valid(it.ptr) {
			return nil, unstable
		}
		add(uintptr(it.ptr)+0xe8, uint32(it.Count), uint32(it.Count-1))
	}
	return changes, nil
}

// All writes occur together while the main thread is at the verified
// boundary, before its iterator can see a move. Failure cancels publication.
func changeBookWords(r reader, write statWriter, changes []bookWord) error {
	seen := map[uintptr]bool{}
	for _, c := range changes {
		x, e := r.word(c.at)
		if e != nil || x != c.old || seen[c.at] {
			return unstable
		}
		seen[c.at] = true
	}
	for i, c := range changes {
		e := write(c.at, int32(c.next))
		v, err := r.word(c.at)
		if e == nil && err == nil && v == c.next {
			continue
		}
		var rollback error
		for j := i; j >= 0; j-- {
			a := changes[j]
			if x, e := r.word(a.at); e == nil && x == a.old {
				continue
			}
			undo := write(a.at, int32(a.old))
			if x, e := r.word(a.at); e != nil || x != a.old {
				rollback = errors.Join(rollback, undo, e, errors.New("inventory rollback was not confirmed"))
			}
		}
		return errors.Join(errors.New("inventory update cancelled"), e, err, rollback)
	}
	return nil
}

// Keep identity, titles and stack counts for every object, including those
// which should not have moved. Shelf order and redrawn sprites can change.
type bookEntry struct {
	itemState
	cls         uint32
	name, title string
	at          mapTile
	slot        int
}

func (b *bookWorld) entries() map[uint32]bookEntry {
	out := make(map[uint32]bookEntry)
	unique := true
	add := func(it bookItem, at mapTile, slot int) {
		if it.ptr != 0 {
			if _, seen := out[it.ptr]; seen {
				unique = false
				return
			}
			out[it.ptr] = bookEntry{it.itemState, it.cls, it.name, it.title, at, slot}
		}
	}
	add(b.hand, mapTile{}, bookHand)
	for t, items := range b.packed {
		if !carryCell(t) || len(items) > bagSlots {
			return nil
		}
		for _, it := range items {
			if !it.canUse() || it.fixture() {
				return nil
			}
			add(it, t, -1)
		}
	}
	for i, it := range b.bag {
		add(it, mapTile{}, i)
	}
	for t, it := range b.loose {
		add(it, t, -1)
	}
	for t, shelf := range b.cases {
		if shelf == nil || len(shelf.items) > bagSlots {
			return nil
		}
		anchor := (bookCell{t, false}).backing(b.v.Width)
		contents := (bookCell{t, true}).backing(b.v.Width)
		add(shelf.wood, anchor, -1)
		add(shelf.iron, anchor, -1)
		for _, it := range shelf.items {
			if it.ptr == 0 || it.fixture() {
				return nil
			}
			add(it, contents, -1)
		}
	}
	if !unique {
		return nil
	}
	return out
}

func (p bookPlan) matches(before, after *bookWorld) bool {
	want := before.entries()
	if want == nil {
		return false
	}
	for _, m := range p.moves {
		it, ok := want[m.it.ptr]
		if !ok || it.at != m.from || it.itemState != m.it.itemState || m.from == (mapTile{}) && it.slot != m.slot {
			return false
		}
		it.at, it.slot = m.to, -1
		if m.to == (mapTile{}) {
			if m.slot == bookHand {
				if after.hand.ptr != m.it.ptr || !after.hand.canUse() {
					return false
				}
			} else if m.slot < beltSlots || m.slot >= len(after.bag) || !after.bag[m.slot].canUse() || !after.bag[m.slot].bagIndex(m.slot) {
				return false
			}
			it.slot = m.slot
		}
		if p.retitle && m.it.ptr == p.request.item.ptr {
			it.title = p.title
		}
		want[m.it.ptr] = it
	}
	if p.consume.ptr != 0 {
		entry, ok := want[p.consume.ptr]
		if !ok || entry.Count <= 1 || entry.slot < 0 || entry.itemState != p.consume.itemState {
			return false
		}
		entry.Count--
		want[p.consume.ptr] = entry
	}
	got := after.entries()
	return got != nil && maps.Equal(want, got)
}

func (r reader) confirmBookPlan(before *bookWorld, p bookPlan, c itemCatalog) (*bookWorld, error) {
	w, e := r.worldView()
	if e != nil || w.player != before.w.player || w.area != before.w.area || w.clock != before.w.clock {
		return nil, unstable
	}
	b, e := r.bookcases(w, c)
	if e != nil || !p.matches(before, b) {
		return nil, unstable
	}
	return b, nil
}

// Read Dredmor's own active key bindings. Only an unambiguous, unmodified
// Space assigned to Wait can turn a confirmation click into one Wait. For
// other bindings the user can confirm with their normal Wait key instead.
func (r reader) bookSpace() bool {
	var h [8]byte
	if r(0x606cfc, h[:]) != nil {
		return false
	}
	sentinel, n := uintAt(h[:], 0), uintAt(h[:], 4)
	if !valid(sentinel) || n < 1 || n > 128 {
		return false
	}
	start, e := r.word(uintptr(sentinel) + 4)
	if e != nil {
		return false
	}
	nodes := []uint32{start}
	found := false
	seen := map[uint32]bool{}
	for len(nodes) > 0 {
		at := nodes[len(nodes)-1]
		nodes = nodes[:len(nodes)-1]
		if at == sentinel {
			continue
		}
		var b [88]byte
		if !valid(at) || seen[at] || len(seen) >= int(n) || r(uintptr(at), b[:]) != nil || b[0x55] != 0 {
			return false
		}
		seen[at] = true
		if b[0x53] != 0 && uintAt(b[:], 0x44) == 32 && uintAt(b[:], 0x48) == 0 {
			key, e := r.name(b[16:])
			if e != nil || key != "4" || found {
				return false
			}
			found = true
		}
		nodes = append(nodes, uintAt(b[:], 0), uintAt(b[:], 8))
	}
	return found && uint32(len(seen)) == n
}

func waitOnRelease(r reader, write statWriter, regs *[179]uint32) error {
	if !valid(regs[49]) || byte(regs[43]) != 6 || byte(regs[43]>>16) != 1 {
		return unstable
	}
	var event [16]byte
	at := uintptr(regs[49]) + 0x18
	if r(at, event[:]) != nil || uintAt(event[:], 0) != regs[43] {
		return unstable
	}
	var changes []bookWord
	for j, v := range [...]uint32{3, 0x39, 32, 0} {
		changes = append(changes, bookWord{at + uintptr(j*4), uintAt(event[:], j*4), v})
	}
	if e := changeBookWords(r, write, changes); e != nil {
		return fmt.Errorf("container confirmation failed. %w", e)
	}
	regs[43] = 3
	return nil
}
