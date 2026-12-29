//go:build events && 386

package main

import "fmt"

func (d *session) handlePicker(site uint32, regs *[179]uint32) error {
	h, b, r := &d.hud, &d.bar, reader(d.p.read)
	last := b.picker
	b.picker = nil
	if open, e := r.word(pickerOpen); e != nil || open != 1 {
		return nil
	}
	if current, e := r.word(playerSlot); e != nil || current != b.player {
		return nil
	}
	key, e := r.word(pickerSlot)
	if e != nil || key >= slotsPerPage {
		return nil
	}
	page, e := r.word(uintptr(b.player) + barPage)
	if e != nil || page >= 3 {
		return nil
	}
	target := int(page*slotsPerPage + key)
	if site == pickerClick {
		// SDL_GetMouseState has just filled both locals. The original game
		// still handles every native choice and closes its picker normally.
		if last == nil || last.slot != target {
			return nil
		}
		var pt [8]byte
		if r(uintptr(regs[49])+0x2c, pt[:]) != nil {
			return nil
		}
		i := last.hit(int(field(pt[:], 0)), int(field(pt[:], 4)))
		if i < 0 || !d.play.ownsPlayer(r) {
			return nil
		}
		moved, err := b.relocate(r, d.writeStat, last, i)
		if moved {
			d.play.out.say(fmt.Sprintf("Moved %s to spell bar %d, key %d.", b.entries[i].name, page+1, key+1))
		}
		return err
	}
	if screen, e := r.word(0x60551c); e != nil || screen != h.surface {
		return nil
	}
	large, e := r.word(0x603648)
	if e != nil || large > 1 {
		return nil
	}
	origin, e := r.word(0x606fa4)
	if e != nil {
		return nil
	}
	offset, stride, dy, asset := 626, 36, 47, uintptr(0x605600)
	if large == 1 {
		offset, stride, dy, asset = 949, 68, 91, 0x6055ec
	}
	sprite, e := r.word(asset)
	if e != nil || !valid(sprite) {
		return nil
	}
	height, e := r.word(uintptr(sprite) + 12)
	if e != nil || height > 2048 {
		return nil
	}
	left := int(int32(origin)) + offset + int(key)*stride
	bottom := int(field(h.header[:], 12)) - int(height) + dy - 4
	if left < 0 || left > int(field(h.header[:], 8)) || bottom > int(field(h.header[:], 12)) {
		return nil
	}
	cells, e := b.read(r)
	if e != nil {
		return nil
	}
	p := b.layoutPicker(target, left, bottom, cells)
	if p == nil {
		return nil
	}
	if last != nil && last.view == p.view && last.slot == target && last.cells == cells && last.box == p.box {
		p.pixels = last.pixels
	} else {
		p.paint(b)
	}
	addr := uintptr(uintAt(h.header[:], 20)) + uintptr(p.box.Min.Y*h.pitch+p.box.Min.X*4)
	if err := d.blitUI(addr, p.box.Dx(), p.pixels); err != nil {
		d.play.out.say("Mod picker unavailable. " + err.Error())
		return nil
	}
	b.picker = p
	return nil
}
