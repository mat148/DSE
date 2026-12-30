package main

import (
	"image"
	"image/color"
)

// Copy the first down-facing idle frame, including the individual actor's
// palette. Only keep the resulting portrait for this actor's lifetime.
func (r reader) companionPortrait(a tracked) image.Image {
	if a.owner != "player" || a.kind != monsterClass || !valid(a.ptr) {
		return nil
	}
	def, e := r.word(uintptr(a.ptr) + 0x3d0)
	if e != nil || def != a.def {
		return nil
	}
	sprite, e := r.word(uintptr(a.ptr) + 0x38c)
	if e != nil || !valid(sprite) {
		return nil
	}
	frames, e := r.word(uintptr(sprite) + 0x320)
	if e != nil || !valid(frames) {
		return nil
	}
	surface, e := r.word(uintptr(frames))
	var h [24]byte
	if e != nil || !valid(surface) || r(uintptr(surface), h[:]) != nil {
		return nil
	}
	fmtPtr, pixels := uintAt(h[:], 4), uintAt(h[:], 20)
	w, height, pitch := int(field(h[:], 8)), int(field(h[:], 12)), int(uintAt(h[:], 16)&65535)
	if !valid(fmtPtr) || !valid(pixels) || w < 1 || w > 256 || height < 1 || height > 256 || pitch < w || pitch > w+3 {
		return nil
	}
	var f [8]byte
	if r(uintptr(fmtPtr), f[:]) != nil || f[4] != 8 || f[5] != 1 {
		return nil
	}
	pal := uintAt(f[:], 0)
	var header [8]byte
	if !valid(pal) || r(uintptr(pal), header[:]) != nil {
		return nil
	}
	count, colors := int(field(header[:], 0)), uintAt(header[:], 4)
	if count < 2 || count > 256 || !valid(colors) {
		return nil
	}
	table := make([]byte, count*4)
	frame := make([]byte, pitch*height)
	if r(uintptr(colors), table) != nil || r(uintptr(pixels), frame) != nil {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, w, height))
	var box image.Rectangle
	for i, index := range frame {
		x, y := i%pitch, i/pitch
		if index == 0 || x >= w {
			continue
		}
		if int(index) >= count {
			return nil
		}
		j := 4 * int(index)
		img.SetRGBA(x, y, color.RGBA{table[j], table[j+1], table[j+2], 255})
		box = box.Union(image.Rect(x, y, x+1, y+1))
	}
	if box.Empty() {
		return nil
	}
	return img.SubImage(box)
}
