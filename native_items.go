package main

import "strings"

// These sites belong to the game's named-item effect. Let the engine
// handle allocation, construction and map ownership, including delayed pickup.
const (
	itemNameSite    = 0x522955
	itemCreated     = 0x52295e
	itemCatalogSlot = 0x605024
)

type itemRef struct {
	name                            string
	def, slot, subtype, chars, kind uint32
}

func (r reader) itemBounds() (uint32, uint32, bool) {
	var b [8]byte
	if r(itemCatalogSlot, b[:]) != nil {
		return 0, 0, false
	}
	base, end := uintAt(b[:], 0), uintAt(b[:], 4)
	if !valid(base) || !valid(end) || end < base || end-base != 80 || r(uintptr(base)+4, b[:]) != nil {
		return 0, 0, false
	}
	lo, hi := uintAt(b[:], 0), uintAt(b[:], 4)
	return lo, hi, valid(lo) && valid(hi) && lo%4 == 0 && hi > lo && hi-lo <= 65536 && (hi-lo)%4 == 0
}
func (r reader) itemAt(slot, index uint32) itemRef {
	def, e := r.word(uintptr(slot))
	var b [24]byte
	if e != nil || !valid(def) || r(uintptr(def)+4, b[:]) != nil {
		return itemRef{}
	}
	n, e := r.name(b[:])
	if e != nil || n == "" {
		return itemRef{}
	}
	chars := def + 4
	if uintAt(b[:], 20) >= 16 {
		chars = uintAt(b[:], 0)
	}
	kind, e := r.word(uintptr(def) + 0x94)
	if e != nil || kind == 0 {
		return itemRef{}
	}
	return itemRef{n, def, slot, index, chars, kind}
}
func (f itemRef) valid(r reader) bool {
	lo, hi, ok := r.itemBounds()
	if !ok || f.subtype >= (hi-lo)/4 || !valid(f.chars) || f.slot < lo || f.slot >= hi || f.slot-lo != 4*f.subtype || r.itemAt(f.slot, f.subtype) != f {
		return false
	}
	if f.class() == 0 || !plain(f.name, 128-len(giftPrefix)) {
		return false
	}
	b := make([]byte, len(f.name)+1)
	return r(uintptr(f.chars), b) == nil && string(b) == f.name+"\x00"
}

// Only kinds whose factory return, ground record and subsequent pickup have
// all been observed are eligible. Stack edits remain food-only.
const (
	weaponClass = 0x5cab34
	armorClass  = 0x5aecbc
)

func (f itemRef) class() uint32 {
	switch f.kind {
	case 1:
		return weaponClass
	case 2:
		return armorClass
	case 3:
		return 0x5c025c // potion
	case 5:
		return foodClass
	case 7:
		return 0x5b5394 // gem
	case 8:
		return 0x5bc8ec // mushroom
	case 9:
		return 0x5c0764 // material
	case 11:
		return 0x5b22e4 // crafting tool
	}
	return 0
}

// Compact immutable display data is shared by frames in one connection.
// Keep native references on the engine side of the worker boundary.
type itemInfo struct {
	name          string
	kind, subtype uint32
}
type itemCatalog struct {
	container string
	byID      map[uint32]itemInfo
	byName    map[string]itemInfo
}

func (c itemCatalog) describe(kind, subtype uint32) string {
	if entry, ok := c.byID[subtype]; ok && entry.kind == kind {
		return entry.name
	}
	return ""
}
func (r reader) loadItems(want map[string]bool) (itemCatalog, map[string]itemRef) {
	var empty itemCatalog
	lo, hi, ok := r.itemBounds()
	if !ok {
		return empty, nil
	}
	catalog := itemCatalog{"", map[uint32]itemInfo{}, map[string]itemInfo{}}
	drops := map[string]itemRef{}
	seen := map[string]string{}
	for at := lo; at < hi; at += 4 {
		f := r.itemAt(at, (at-lo)/4)
		if f.name == "" {
			// An unreadable entry could be a second definition of a requested name.
			return empty, nil
		}
		info := itemInfo{f.name, f.kind, f.subtype}
		catalog.byID[f.subtype] = info
		// Reject duplicate names even where the second would be ineligible.
		folded := strings.ToLower(f.name)
		if first, taken := seen[folded]; taken {
			delete(catalog.byName, first)
			delete(drops, giftPrefix+first)
			continue
		}
		seen[folded] = f.name
		catalog.byName[f.name] = info
		key := giftPrefix + f.name
		if want[key] && f.valid(r) {
			drops[key] = f
		}
	}
	if a, b, ok := r.itemBounds(); !ok || lo != a || hi != b {
		return empty, nil
	}
	return catalog, drops
}

func (p *playSession) itemEffect(r reader, site uint32, regs *[179]uint32) {
	c := &p.cast
	if !c.seen || !c.effect || c.item.def == 0 || p.inflight == nil || c.name != eggSpell {
		return
	}
	if site == itemNameSite {
		var arg [11]byte
		var pos [8]byte
		if !valid(regs[45]) || r(uintptr(regs[45])+12, pos[:]) != nil || field(pos[:], 0) != c.v.X || field(pos[:], 4) != c.v.Y {
			return
		}
		if c.factorySP != 0 || !valid(regs[49]) || !valid(regs[44]) || r(uintptr(regs[44]), arg[:]) != nil || string(arg[:]) != "Diggle Egg\x00" || !c.item.valid(r) {
			return
		}
		c.factorySP = regs[49]
		regs[44] = c.item.chars
	} else if site == itemCreated && c.factorySP != 0 && regs[49] == c.factorySP && valid(regs[44]) {
		obj := uintptr(regs[44])
		cls, e := r.word(obj)
		kind, e2 := r.word(obj + 0x90)
		sub, e3 := r.word(obj + 0x94)
		if e == nil && e2 == nil && e3 == nil && c.item.class() != 0 && cls == c.item.class() && kind == c.item.kind && sub == c.item.subtype {
			c.created = uint32(obj)
		}
	}
}
func requestedItem(key string) bool { return strings.HasPrefix(key, giftPrefix) }
