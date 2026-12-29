package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const (
	pickerDraw  = 0x401e71
	pickerClick = 0x4020cf
	pickerSlot  = 0x5ff9b4
	pickerOpen  = 0x607020
	pickWidth   = 202
	pickRow     = 36
	pickTitle   = 24
)

type skillPicker struct {
	box        image.Rectangle
	rows, slot int
	cells      barCells
	indices    []int
	pixels     []byte
	view       *abilityView
}

// Dredmor draws its learned skills from the chosen slot to the right.
// Reserve the space immediately to the left for temporary abilities.
func (b *hotbar) layoutPicker(target, left, bottom int, cells barCells) *skillPicker {
	if target < 0 || target >= spellSlots || bottom < pickTitle+pickRow {
		return nil
	}
	p := &skillPicker{slot: target, cells: cells, view: b.shown}
	for i, a := range b.entries {
		if a.active && a.slot >= 0 && a.slot < spellSlots && cells[a.slot] == b.item(i) {
			p.indices = append(p.indices, i)
		}
	}
	if len(p.indices) == 0 {
		return nil
	}
	p.rows = min(10, len(p.indices), (bottom-pickTitle)/pickRow)
	cols := (len(p.indices) + p.rows - 1) / p.rows
	x := left - 4 - cols*pickWidth
	if x < 0 {
		return nil
	}
	p.box = image.Rect(x, bottom-pickTitle-p.rows*pickRow, left-4, bottom)
	return p
}
func (p *skillPicker) hit(x, y int) int {
	if p == nil || !image.Pt(x, y).In(p.box) || y < p.box.Min.Y+pickTitle {
		return -1
	}
	i := (x-p.box.Min.X)/pickWidth*p.rows + (y-p.box.Min.Y-pickTitle)/pickRow
	if i >= len(p.indices) {
		return -1
	}
	return p.indices[i]
}
func (p *skillPicker) paint(b *hotbar) {
	img := image.NewRGBA(image.Rect(0, 0, p.box.Dx(), p.box.Dy()))
	ink := func(c uint32) *image.Uniform {
		return image.NewUniform(color.RGBA{byte(c), byte(c >> 8), byte(c >> 16), 255})
	}
	fill := func(r image.Rectangle, c uint32) { draw.Draw(img, r, ink(c), image.Point{}, draw.Src) }
	label := func(x, y int, s string, c uint32) {
		d := font.Drawer{Dst: img, Src: ink(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
		d.DrawString(s)
	}
	fill(img.Rect, 0xb68c52)
	fill(img.Rect.Inset(1), 0x201b19)
	label(9, 16, fmt.Sprintf("Mod skills    Page %d  Key %d", p.slot/9+1, p.slot%9+1), 0xffdb91)
	var icon [32 * 32 * 4]byte
	for n, i := range p.indices {
		a := b.entries[i]
		x, y := n/p.rows*pickWidth, n%p.rows*pickRow+pickTitle
		bg := uint32(0x392e26)
		if a.slot == p.slot {
			bg = 0x365854
		}
		fill(image.Rect(x+2, y, x+pickWidth-2, y+pickRow-2), bg)
		a.raster(icon[:], 32)
		for j := 0; j < 32; j++ {
			for k := 0; k < 32; k++ {
				v := icon[(j*32+k)*4:]
				img.SetRGBA(x+3+k, y+j+1, color.RGBA{v[2], v[1], v[0], 255})
			}
		}
		name := []rune(a.name)
		if len(name) > 22 {
			name = append(name[:19], '.', '.', '.')
		}
		label(x+40, y+14, string(name), 0xfff3d8)
		label(x+40, y+29, fmt.Sprintf("Page %d   Key %d", a.slot/9+1, a.slot%9+1), 0xd0b899)
	}
	p.pixels = img.Pix
}

// Move the existing record, never hand a temporary skill to the native
// item constructor. An occupied destination trades places with the source.
func (b *hotbar) relocate(r reader, write statWriter, p *skillPicker, i int) (bool, error) {
	if p == nil || b.busy || b.saving || b.dirty || b.base == 0 || i < 0 || i >= len(b.entries) || !b.entries[i].active || !slices.Contains(p.indices, i) {
		return false, nil
	}
	src, dst := b.entries[i].slot, p.slot
	if src < 0 || src >= spellSlots || dst < 0 || dst >= spellSlots || src == dst {
		return false, nil
	}
	page, err := r.word(uintptr(b.player) + barPage)
	if err != nil || page != uint32(dst/slotsPerPage) {
		return false, nil
	}
	cells, err := b.read(r)
	if err != nil || cells != p.cells || cells[src] != b.item(i) || cells[dst] == cells[src] {
		return false, nil
	}
	other := b.index(cells[dst])
	if other >= 0 && (!b.entries[other].active || b.entries[other].slot != dst) {
		return false, nil
	}
	if err := barSwap(r, write, b.cell(src), cells[src], cells[dst]); err != nil {
		return false, err
	}
	if err := barSwap(r, write, b.cell(dst), cells[dst], cells[src]); err != nil {
		if v, e := r.word(b.cell(dst)); e == nil && v == cells[dst] {
			if undo := barSwap(r, write, b.cell(src), cells[dst], cells[src]); undo != nil {
				return false, fmt.Errorf("%w, rollback: %v", err, undo)
			}
		}
		return false, err
	}
	b.entries[i].slot = dst
	if other >= 0 {
		b.entries[other].slot = src
	}
	return true, nil
}
