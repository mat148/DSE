package main

import (
	"encoding/binary"
	"errors"
)

// Fixed layout for Dredmor 1.1.4 (Windows x86). One privately owned record
// contains the display item, its inert spell and skill description, two
// single-frame sprites, and all their text and pixels. The engine's regular
// spell-item class provides selection, rendering and tooltip handling.
// There is no script-provided address, code, path, format or effect list.
const (
	barClass    = 0x5c5c24
	barActivate = 0x512ab0
	barStride   = 0x7000
	barSpell    = 0x400
	barSkill    = 0x800
	barSmall    = 0x1000
	barLarge    = 0x1400
	barSurface  = 0x1800
	barPixels   = 0x2000
	barCooldown = barSpell + 0xdc
	barEnabled  = barSpell + 0xe0
)

func (a ability) cursor() uint32 {
	switch a.cmd.action {
	case "cast_tile":
		return 9
	case "cast_at":
		return 1
	}
	return 0
}

func (a ability) barRecord(base uint32) ([]byte, error) {
	if !valid(base) || base%4 != 0 || uint64(base)+barStride > 0xffff0000 ||
		!knownGlyph(a.icon) || !abilityText(a.name, 30) || !abilityText(a.description, 190) ||
		a.charges < 0 || a.charges > a.capacity || a.capacity > 6 {
		return nil, errors.New("invalid spell bar display data")
	}
	b := make([]byte, barStride)
	put := func(i, v uint32) { binary.LittleEndian.PutUint32(b[i:i+4], v) }
	// MSVC small strings. Each long string gets its own NUL-terminated storage.
	text := uint32(0xc00)
	str := func(i uint32, s string) {
		n := uint32(len(s))
		if n < 16 {
			copy(b[i+4:], s)
			put(i+24, 15)
		} else {
			copy(b[text:], s)
			put(i+4, base+text)
			put(i+24, n)
			text += n + 1
		}
		put(i+20, n)
	}
	put(0, barClass)
	put(4, 1)
	put(12, 0xffffffff)
	put(16, 0xffffffff)
	put(0x24, base+barSmall)
	put(0x28, 0x3f800000)
	put(0x54, 3)
	put(0xa4, base+barLarge)
	put(0xa8, base+barSmall)
	put(0x210, 0xffffffff)
	put(0x214, base+barSpell)
	put(0x218, base+barSkill)
	for _, i := range []uint32{barSpell, barSkill} {
		str(i, a.name)
		str(i+28, a.description)
		str(i+56, a.name)
		str(i+84, "")
	}
	put(barSpell+0x70, base+barSmall)
	put(barSpell+0x78, a.cursor())
	str(barSpell+0x7c, "")
	// Non-mana ability, no native effect iterations. Dredmor treats zero
	// iterations as one, and skips the effect loop for negative counts.
	put(barSpell+0xa4, 0xffffffff)
	put(barSpell+0xbc, 0x3f800000)
	put(barSpell+0xd8, 1)
	if a.enabled {
		put(barEnabled, 1)
	}
	put(barSpell+0xe8, 0xffffffff)
	put(barSpell+0x104, 1)
	str(barSkill+0x80, "DSE")
	put(barSkill+0x370, base+barSpell)
	put(barSkill+0x3ac, base+barSurface+0x100)
	if text > barSmall {
		return nil, errors.New("ability text exceeds reserved space")
	}

	// SDL 1.2 RGBA software surfaces with no palette, native allocation or
	// cached blitter. SDL fills in its own map when it first draws each size.
	for i := uint32(0); i < 2; i++ {
		width := uint32(32) << i
		sprite := barSmall + i*0x400
		surface := barSurface + i*0x100
		format, cache, pixels := surface+0x50, surface+0x80, barPixels+i*0x1000
		put(sprite+0x318, 15)
		put(sprite+0x320, base+surface+0xd0)
		put(sprite+0x328, 1)
		put(sprite+0x32c, base+surface+0xd4)
		put(sprite+0x330, width<<16|width)
		put(surface+0xd0, base+surface)
		put(surface, 0x10000)
		put(surface+4, base+format)
		put(surface+8, width)
		put(surface+12, width)
		put(surface+16, width*4)
		put(surface+20, base+pixels)
		put(surface+0x24, width<<16|width)
		put(surface+0x30, base+cache)
		put(surface+0x34, 1)
		put(surface+0x38, 1)
		put(cache+0x18, base+surface+0xb0)
		put(cache+0x1c, 0xffffffff)
		for j, v := range [...]uint32{0, 0x420, 0x08000000, 0x1810, 0xff, 0xff00, 0xff0000, 0xff000000, 0, 0xff} {
			put(format+uint32(j*4), v)
		}
		a.raster(b[pixels:pixels+width*width*4], int(width))
	}
	return b, nil
}
