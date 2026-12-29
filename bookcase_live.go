package main

import (
	"fmt"
	"slices"
	"strings"
)

// Item operations have to agree with both the live inventory and the map.
// No mod can submit a pointer, position, slot, stack count or storage path.
func bookSlot(player uint32, i int) uintptr {
	if i < 0 || i >= beltSlots+bagSlots {
		return 0
	}
	if i < beltSlots {
		return uintptr(player) + 0x640 + uintptr(i*4)
	}
	return bagBase + uintptr((i-beltSlots)*4)
}

func (it bookItem) bagIndex(i int) bool {
	if i < beltSlots {
		return it.inBag == 0
	}
	index := uint32(i - beltSlots)
	return it.inBag == 1 && it.bx == index%8 && it.by == index/8
}

func (r reader) bookObject(ptr uint32, c itemCatalog, selected uint32) (bookItem, error) {
	var raw [0xf0]byte
	if !valid(ptr) || ptr%4 != 0 || r(uintptr(ptr), raw[:]) != nil {
		return bookItem{}, unstable
	}
	b := raw[:]
	it := bookItem{ptr: ptr, cls: uintAt(b, 0), sprite: uintAt(b, 0xa8), inBag: uintAt(b, 0x98), bx: uintAt(b, 0x9c), by: uintAt(b, 0xa0),
		itemState: itemState{uintAt(b, 0x90), uintAt(b, 0x94), field(b, 0xe8)}}
	if it.Count <= 0 || it.inBag > 1 {
		return bookItem{}, unstable
	}
	it.name = c.describe(it.Kind, it.Subtype)
	if it.Kind == 2 && c.container != "" && (it.name == c.container+" (Unlabeled)" || it.name == c.container && c.byName[c.container+" (Unlabeled)"].name == "") {
		it.name = c.container
		it.container = c.container
	}
	cls := (itemRef{kind: it.Kind}).class()
	switch it.Kind {
	case 4:
		cls = 0x5ca8a4 // Wand
	case 6: // Misc is not in the regular item table.
		if it.Subtype == 0 {
			cls = 0x5b64e4
			it.name = "Lockpick"
		}
	}
	if cls == 0 || cls != it.cls || it.name == "" {
		if it.name == "" {
			it.name = fmt.Sprintf("Item %d", it.Subtype)
		}
		it.locked = "This item cannot be stored."
		return it, nil
	}
	if it.Kind == 1 || it.Kind == 2 {
		var name [24]byte
		at := uintptr(ptr) + 0x234
		if it.Kind == 1 {
			at += 4
		}
		if r(at, name[:]) != nil {
			return bookItem{}, unstable
		}
		title, e := r.name(name[:])
		if e != nil {
			it.locked = "Cannot check this item's name."
		} else {
			it.title = title
		}
	}
	if it.container != "" && it.Kind == 2 {
		tag, err := r.name(b[0x78:0x90])
		name, ok := caseName(tag)
		if err != nil || !ok || it.title != "" || uintAt(b, 0x8c) != 15 {
			it.locked = "Unsupported container."
		} else {
			it.title = name
		}
	}
	if ptr == selected {
		it.locked = "Deselect this item first."
	}
	if uintAt(b, 0xec) != 0 {
		it.locked = "Shop merchandise cannot be stored."
	}
	return it, nil
}

func (r reader) bookVector(area uint32) ([]uint32, error) {
	var head [12]byte
	if !valid(area) || r(uintptr(area)+0xb8, head[:]) != nil {
		return nil, unstable
	}
	begin, end, cap := uintAt(head[:], 0), uintAt(head[:], 4), uintAt(head[:], 8)
	if !valid(begin) || !valid(cap) || begin >= end || end > cap || end-begin > 8192*4 || (begin|end|cap)&3 != 0 {
		return nil, unstable
	}
	data := make([]byte, end-begin)
	if r(uintptr(begin), data) != nil {
		return nil, unstable
	}
	result := make([]uint32, len(data)/4)
	for i := range result {
		ptr := uintAt(data, 4*i)
		if !valid(ptr) || ptr&3 != 0 {
			return nil, unstable
		}
		result[i] = ptr
	}
	return result, nil
}

func (b *bookWorld) tileAddress(t mapTile) uint32 {
	if t.x < 0 || t.y < 0 || t.x >= b.v.Width || t.y >= b.v.Height {
		return 0
	}
	p := uint64(b.grid) + uint64(t.y*b.v.Width+t.x)*56
	if p > 0xffff0000 {
		return 0
	}
	return uint32(p)
}

// Backing tiles may never be walkable. Require a closed, two-way list
// containing exactly the objects also found in the map's owning vector.
func (r reader) bookLinks(b *bookWorld, t mapTile, want map[uint32]bool) bool {
	return r.checkedBookList(b, t, want, 0)
}
func (r reader) checkedBookList(b *bookWorld, t mapTile, want map[uint32]bool, terrain uint32) bool {
	adr := b.tileAddress(t)
	var h [44]byte
	if !valid(adr) || r(uintptr(adr), h[:]) != nil || uintAt(h[:], 0) != terrain || uintAt(h[:], 40) != uint32(len(want)) || len(want) > bagSlots {
		return false
	}
	root := uintAt(h[:], 36)
	var head [8]byte
	if !valid(root) || r(uintptr(root), head[:]) != nil {
		return false
	}
	at, prev := uintAt(head[:], 0), root
	for range len(want) {
		var link [12]byte
		if at == root || !valid(at) || r(uintptr(at), link[:]) != nil || uintAt(link[:], 4) != prev {
			return false
		}
		ptr := uintAt(link[:], 8)
		if !want[ptr] {
			return false
		}
		delete(want, ptr)
		prev, at = at, uintAt(link[:], 0)
	}
	return len(want) == 0 && at == root && prev == uintAt(head[:], 4)
}

func (r reader) bookcases(w worldView, c itemCatalog) (*bookWorld, error) {
	v, e := r.sample()
	if e != nil || !pocketSize(v) || v.Depth != w.depth || w.clock != v.Clock || w.x != v.X || w.y != v.Y || !valid(w.area) || !w.gear.ready {
		return nil, unstable
	}
	grid, e := r.word(uintptr(w.area) + 4)
	if e != nil || !valid(grid) || uint64(grid)+uint64(v.Width*v.Height)*56 > 0xffff0000 {
		return nil, unstable
	}
	selected, e := r.word(selectedItem)
	if e != nil {
		return nil, unstable
	}
	hand, e := r.word(heldItem)
	if e != nil {
		return nil, unstable
	}
	b := &bookWorld{v: v, w: w, grid: grid, selected: selected, cases: map[mapTile]*placedBookcase{}}
	seen := map[uint32]bool{}
	for _, ptr := range w.gear.pointers {
		if ptr != 0 {
			if ptr == w.player {
				return nil, unstable
			}
			seen[ptr] = true
		}
	}
	for i, ptr := range w.itemPointers {
		if ptr == 0 {
			continue
		}
		if ptr == w.player || seen[ptr] {
			return nil, unstable
		}
		seen[ptr] = true
		it, e := r.bookObject(ptr, c, selected)
		if e != nil || it.itemState != w.slots[i] {
			return nil, unstable
		}
		var refs [8]byte
		if r(uintptr(ptr)+0x64, refs[:]) != nil || refs != [8]byte{} || !it.bagIndex(i) {
			it.locked = "Check this slot in your inventory first."
		}
		b.bag[i] = it
	}

	if hand != 0 {
		if seen[hand] || hand == w.player {
			return nil, unstable
		}
		it, err := r.bookObject(hand, c, selected)
		var refs [8]byte
		if err != nil || it.inBag != 0 || r(uintptr(hand)+0x64, refs[:]) != nil || refs != [8]byte{} {
			return nil, unstable
		}
		b.hand = it
		seen[hand] = true
	}
	vector, e := r.bookVector(w.area)
	if e != nil {
		return nil, e
	}
	links := map[mapTile]map[uint32]bool{}
	for _, ptr := range vector {
		if seen[ptr] {
			return nil, unstable
		}
		seen[ptr] = true
		var loc [24]byte
		if r(uintptr(ptr)+0x54, loc[:]) != nil {
			return nil, unstable
		}
		t := mapTile{field(loc[:], 0), field(loc[:], 4)}
		if carryCell(t) {
			if uintAt(loc[:], 16) != b.tileAddress(t) || uintAt(loc[:], 20) != w.area {
				return nil, unstable
			}
			it, err := r.bookObject(ptr, c, selected)
			if err != nil || !it.canUse() || it.inBag != 0 || it.fixture() {
				return nil, unstable
			}
			if b.packed == nil {
				b.packed = map[mapTile][]bookItem{}
			}
			b.packed[t] = append(b.packed[t], it)
			if links[t] == nil {
				links[t] = map[uint32]bool{}
			}
			links[t][ptr] = true
			continue
		}
		addr, reserved := bookAddress(v.Width, t)
		if !reserved {
			// Only consider single dropped items. Check both native indexes,
			// ownership, terrain and both backing cells before offering placement.
			if adjacent(v, t) && pocketTile(v.Width, t) && t != (mapTile{v.Width / 2, v.Height/2 - 3}) &&
				uintAt(loc[:], 16) == b.tileAddress(t) && uintAt(loc[:], 20) == w.area {
				if cls, e := r.word(uintptr(ptr)); e == nil && cls == armorClass {
					it, e := r.bookObject(ptr, c, selected)
					if e == nil && it.fixture() && it.canUse() && it.inBag == 0 &&
						r.checkedBookList(b, t, map[uint32]bool{ptr: true}, 1) &&
						r.bookLinks(b, (bookCell{t, false}).backing(v.Width), nil) &&
						r.bookLinks(b, (bookCell{t, true}).backing(v.Width), nil) {
						if b.loose == nil {
							b.loose = map[mapTile]bookItem{}
						}
						b.loose[t] = it
					}
				}
			}
			continue
		}
		if !pocketTile(v.Width, addr.at) || uintAt(loc[:], 16) != b.tileAddress(t) || uintAt(loc[:], 20) != w.area {
			return nil, unstable
		}
		it, err := r.bookObject(ptr, c, selected)
		if err != nil || !it.canUse() || it.inBag != 0 {
			return nil, unstable
		}
		s := b.cases[addr.at]
		if s == nil {
			s = &placedBookcase{at: addr.at}
			b.cases[addr.at] = s
		}
		switch {
		case addr.contents && len(s.items) < bagSlots:
			s.items = append(s.items, it)
		case !addr.contents && it.marker() && s.wood.ptr == 0:
			s.wood = it
		case !addr.contents && it.iron() && it.Count == 1 && s.iron.ptr == 0:
			s.iron = it
		default:
			return nil, unstable
		}
		if links[t] == nil {
			links[t] = map[uint32]bool{}
		}
		links[t][ptr] = true
	}
	if !slices.Contains(vector, w.player) {
		return nil, unstable
	}
	for t := range b.packed {
		if !r.bookLinks(b, t, links[t]) {
			return nil, unstable
		}
	}
	claims := b.carryClaims()
	for i := 0; i < 225; i++ {
		at := carryAt(i)
		if len(b.packed[at]) != 0 || claims[at] != 0 {
			continue
		}
		if r.bookLinks(b, at, nil) {
			b.vacant = at
		}
		break
	}
	for t, s := range b.cases {
		if s.wood.ptr == 0 || s.wood.fixture() && s.iron.ptr != 0 {
			return nil, unstable
		}
		var tile [4]byte
		if r(uintptr(b.tileAddress(t)), tile[:]) != nil || uintAt(tile[:], 0) != 1 {
			return nil, unstable
		}
		for _, contents := range []bool{false, true} {
			at := (bookCell{t, contents}).backing(v.Width)
			if !r.bookLinks(b, at, links[at]) {
				return nil, unstable
			}
		}
		// Engine object order can change across a load. Keep identical
		// stacks together and present enchanted items by their own names.
		slices.SortStableFunc(s.items, func(a, b bookItem) int { return strings.Compare(a.label(), b.label()) })
	}
	for _, t := range r.adjacentFloor(w.area, v) {
		if !pocketTile(v.Width, t) || b.cases[t] != nil || t == (mapTile{v.Width / 2, v.Height/2 - 3}) {
			continue
		}
		if r.bookLinks(b, (bookCell{t, false}).backing(v.Width), nil) && r.bookLinks(b, (bookCell{t, true}).backing(v.Width), nil) {
			b.free = append(b.free, t)
		}
	}
	if p, e := r.word(playerSlot); e != nil || p != w.player {
		return nil, unstable
	}
	if m, e := r.word(mapSlot); e != nil || m != w.area {
		return nil, unstable
	}
	return b, nil
}

// The game has fetched terrain for its walking check. Treat only the floor
// under a placed case as blocked for this query. Never edit the map or save.
func (b *bookWorld) blockCaseStep(regs *[179]uint32, player uint32) {
	if b == nil || len(b.cases) == 0 || b.w.depth != pocketDepth || b.w.player != player || regs[40] != b.w.area || byte(regs[43]) != 1 {
		return
	}
	t := mapTile{int32(regs[39]), int32(regs[41])}
	if sh := b.cases[t]; sh != nil && sh.wood.fixture() && regs[44] == b.tileAddress(t) {
		regs[43] &= 0xffffff00
	}
}
