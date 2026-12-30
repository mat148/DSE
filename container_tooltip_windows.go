//go:build events && 386

package main

import "image"

const inventoryTip = 0x4767d0
const worldTipReturn = 0x4f58ac

// Bind one tooltip to the current draw frame. The local flag controls
// only the final world hover pass, leaving cursor drawing alone.
func (d *session) prepareStorageTip(r reader, g *[179]uint32) error {
	s := &d.storage
	s.tipFrame, s.tipItem = 0, 0
	u := &s.ui
	sp := uintptr(g[49])
	if s.blocked || u.snapshot == nil || !valid(g[49]) {
		return nil
	}
	w := u.topContainer(u.cursor)
	if w == nil {
		return nil
	}
	flags, e := r.word(sp + 12)
	if e != nil || flags>>24 > 1 {
		return nil
	}
	next := flags & 0xffffff
	if !u.dragging && !u.editing && s.pending == nil && s.turn == nil && u.snapshot.hand.ptr == 0 {
		it := w.slotItem(u.cursor)
		if d.liveStoredItem(r, w, it) {
			s.tipFrame, s.tipItem = g[49]-4, it.ptr
			next |= 1 << 24
		}
	}
	if next == flags {
		return nil
	}
	return d.writeStat(sp+12, int32(next))
}

func (d *session) liveStoredItem(r reader, w *storageUI, it storageItem) bool {
	b := w.snapshot
	if !it.canUse() || it.fixture() || b == nil || b.w.player != d.play.player || b.w.depth != pocketDepth {
		return false
	}
	live, e := r.storageObject(it.ptr, d.play.catalog, 0)
	if e != nil || live != it || live.inBag != 0 {
		return false
	}
	t := (storageCell{w.focus, true}).backing(b.v.Width)
	var loc [24]byte
	return r(uintptr(it.ptr)+0x54, loc[:]) == nil && field(loc[:], 0) == t.x && field(loc[:], 4) == t.y && uintAt(loc[:], 16) == b.tileAddress(t) && uintAt(loc[:], 20) == b.w.area
}

func (d *session) handleStorageTip(r reader, site uint32, g *[179]uint32) error {
	s := &d.storage
	sp := uintptr(g[49])
	if !valid(g[49]) || d.bar.saving || (!d.play.inPocket && site != storageCategory && site != storageCaption) {
		return nil
	}
	switch site {
	case storageWorldTip:
		if s.tipFrame == g[49] && s.tipItem != 0 {
			ret, e := r.word(sp)
			var entry [7]byte
			if e == nil && ret == worldTipReturn && r(inventoryTip, entry[:]) == nil && string(entry[:]) == "\x6a\xff\x68\x48\x5c\x59\x00" {
				g[46] = inventoryTip
			}
		}
	case storageHover:
		// Inventory lookup has completed. Substitute only its local result,
		// never the backpack array, item coordinates or the held pointer.
		ret, e := r.word(sp + 0x48)
		if e != nil {
			return nil
		}
		if ret == worldTipReturn && s.tipFrame == g[49]+0x48 {
			g[44] = s.tipItem
			s.tipItem, s.tipFrame = 0, 0
		} else if ret == 0x4ef6f4 {
			var xy [8]byte
			if r(sp+0x18, xy[:]) == nil && s.ui.overContainer(image.Pt(int(field(xy[:], 4)), int(field(xy[:], 0)))) {
				g[44] = 0
			}
		}
	case storageCategory:
		if g[44] == 2 {
			if it, e := r.storageObject(g[40], d.play.catalog, 0); e == nil && it.fixture() {
				g[44] = 0
			}
		}
	case storageCaption:
		ptr, e := r.word(sp + 0x8d8)
		if e != nil {
			return nil
		}
		it, e := r.storageObject(ptr, d.play.catalog, 0)
		if e != nil || !it.fixture() {
			return nil
		}
		// The category is a temporary inline string for this draw only.
		// Preserve the original interaction hint and item description.
		if g[44] == uint32(sp+0x3c) {
			words, e := r.shortStorageString(sp+0x3c, "Armor", "Storage")
			if e == nil {
				return changeStorageWords(r, d.writeStat, words)
			}
		}
	}
	return nil
}
