//go:build events && 386

package main

import (
	"fmt"
	"golang.org/x/image/font/basicfont"
	"image"
)

const (
	teamWidth  = 188
	teamRow    = 55
	teamHeader = 29
)

func (d *session) handleCompanions(site uint32, g *[179]uint32, r reader) (bool, error) {
	p := d.play
	s := &p.squad
	tr := p.track
	input := site == hudInput
	kind, btn := byte(g[43]), byte(g[43]>>16)
	consume := func() (bool, error) { g[43] &= 0xffffff00; return true, nil }
	if input {
		if kind == 6 && btn == s.held && s.held != 0 {
			s.held = 0
			return consume()
		}
		if kind != 4 && kind != 5 {
			return false, nil
		}
		xy, e := r.word(uintptr(g[49]) + 0x1c)
		if e != nil {
			return false, nil
		}
		s.cursor = image.Pt(int(xy&65535), int(xy>>16))
		if kind == 4 || btn != 1 && btn != 3 {
			return false, nil
		}
	}
	if tr == nil || tr.gap || tr.player != p.player || p.inPocket || d.bar.saving || p.hud.world.Load() == nil {
		return false, nil
	}
	if area, e := r.word(mapSlot); e != nil || area != tr.world || !p.ownsPlayer(r) {
		return false, nil
	}
	var inv [1]byte
	if r(0x606cdf, inv[:]) != nil || inv[0] != 0 || !d.storage.readPanels(r, false) {
		s.selected = 0
		return false, nil
	}
	team := s.sync(tr.prev, p.capture.party.mode)
	if len(team) == 0 {
		return false, nil
	}
	size := d.storageScreen()
	origin := image.Pt(12, 106)
	if d.hud.visible {
		origin.Y = hudTop + len(d.hud.pixels)/(4*hudWidth) + 4
	}
	limit := min(7, (size.Y-106-origin.Y-teamHeader)/teamRow)
	if limit < 1 {
		return false, nil
	}
	if s.offset >= len(team) {
		s.offset = 0
	}
	show := team[s.offset:min(len(team), s.offset+limit)]
	pt := s.cursor.Sub(origin)
	rect := image.Rect(0, 0, teamWidth, teamHeader+teamRow*len(show))
	cam, ok := r.storageCamera()
	if !ok {
		return false, nil
	}
	inside := pt.In(rect)
	s.hover = 0
	if inside && pt.Y >= teamHeader {
		s.hover = show[(pt.Y-teamHeader)/teamRow].id
	}
	if input {
		if inside {
			s.held = btn
			if btn == 3 {
				s.selected = 0
				return consume()
			}
			if s.hover == 0 {
				if pt.X >= 102 {
					for _, o := range s.orders {
						o.recall()
					}
					s.selected = 0
				} else if len(team) > limit {
					s.offset += limit
					if s.offset >= len(team) {
						s.offset = 0
					}
				}
			} else if pt.X >= 55 && (pt.Y-teamHeader)%teamRow >= 31 {
				o := s.orders[s.hover]
				o.mode = (o.mode + 1) % 3
				o.command(0)
				s.selected = 0
			} else if s.selected == s.hover || s.orders[s.hover].mode == passive {
				s.selected = 0
			} else {
				s.selected = s.hover
			}
			return consume()
		}
		if s.selected == 0 {
			return false, nil
		}
		id := s.selected
		s.selected = 0
		if btn != 3 || s.cursor.Y >= size.Y-106 || s.cursor.X >= size.X-310 && s.cursor.Y < 310 || d.hud.hit(s.cursor.X, s.cursor.Y) != -2 {
			return false, nil
		}
		if hand, e := r.word(heldItem); e != nil || hand != 0 {
			return false, nil
		}
		for _, a := range tr.prev {
			if a.owner == "" && a.kind == monsterClass && !a.Dead && a.HP > 0 && s.cursor.In(cam.tileRect(mapTile{a.X, a.Y})) {
				s.orders[id].command(a.id)
				break
			}
		}
		s.held = btn
		return consume()
	}
	if screen, e := r.word(0x60551c); e != nil || screen != d.hud.surface {
		return false, nil
	}
	c := storageCanvas{img: image.NewRGBA(rect)}
	c.frame()
	label := func(x, y, w int, text string, ink uint32) { c.label(x, y+11, w, text, basicfont.Face7x13, ink, 0) }
	title := fmt.Sprintf("Followers %d", len(team))
	if len(team) > limit {
		title = fmt.Sprintf("Page %d/%d >", 1+s.offset/limit, 1+(len(team)-1)/limit)
	}
	label(10, 9, 93, title, storageGold)
	c.fill(103, 6, 78, 20, 0x473222)
	c.edge(103, 6, 78, 20, storageBrass, storageDark)
	label(108, 9, 73, "Recall all", storagePale)
	for i, a := range show {
		o := s.orders[a.id]
		y := teamHeader + i*teamRow
		border := uint32(storageBrass)
		if s.selected == a.id || s.hover == a.id {
			border = storageMint
		}
		c.fill(8, y, 44, 48, 0x100f13)
		c.edge(8, y, 44, 48, border, storageDark)
		if !o.sampled {
			o.sampled = true
			o.picture = r.companionPortrait(a)
		}
		portrait := o.picture
		if portrait != nil {
			b := portrait.Bounds()
			k := max(b.Dx(), b.Dy())
			w, h := max(1, 40*b.Dx()/k), max(1, 40*b.Dy()/k)
			c.art(portrait, 30-w/2, y+24-h/2, w, h)
		} else {
			label(20, y+17, 28, fmt.Sprintf("#%d", i+1), border)
		}
		name := a.Display
		if s.selected == a.id {
			name = "Right-click foe"
		} else if o.returning {
			name = "Returning"
		} else if o.target != 0 {
			name = "Attack order"
		}
		label(57, y, 123, name, border)
		c.fill(57, y+15, 123, 15, 0x190f12)
		c.fill(57, y+15, min(123, int(123*int64(a.HP)/max(1, int64(a.Max)))), 15, 0x862e29)
		label(61, y+15, 114, fmt.Sprintf("HP %d/%d", a.HP, a.Max), storagePale)
		c.fill(57, y+32, 123, 17, 0x463125)
		label(62, y+33, 115, []string{"Aggressive >", "Defensive >", "Passive >"}[o.mode], storageGold)
		if s.hover == a.id || s.selected == a.id {
			tile := cam.tileRect(mapTile{a.X, a.Y})
			if tile.Min.Y >= 0 && tile.Max.Y < size.Y-106 && !(tile.Max.X > size.X-310 && tile.Min.Y < 310) {
				box := storageCanvas{img: image.NewRGBA(image.Rect(0, 0, cam.tile, cam.tile))}
				for k := 0; k < 2; k++ {
					box.edge(k, k, cam.tile-k*2, cam.tile-k*2, storageMint, storageMint)
				}
				if e := d.storageBlit(tile.Min, box.img); e != nil {
					return false, e
				}
			}
		}
	}
	if p.capture.party.markers {
		if e := d.partyMarkers(team, r, size); e != nil {
			return false, e
		}
	}
	return false, d.storageBlit(origin, c.img)
}

func (d *session) partyMarkers(team []tracked, r reader, size image.Point) error {
	var pos [8]byte
	if r(uintptr(d.play.player)+0x54, pos[:]) != nil {
		return nil
	}
	px, py := int(field(pos[:], 0)), int(field(pos[:], 4))
	// Confirm the native minimap's player icon before placing markers. A hidden
	// or scaled map must never leave floating icons over the dungeon.
	origin := image.Pt(size.X-310, 0)
	center := image.Pt(7+px*3, 8+py*3)
	if !center.In(image.Rect(5, 6, 305, 302)) {
		return nil
	}
	at := origin.Add(center)
	addr := uintptr(uintAt(d.hud.header[:], 20))
	var rgb [4]byte
	match := func(y int, v uint32) bool {
		return r(addr+uintptr((at.Y+y)*d.hud.pitch+at.X*4), rgb[:]) == nil && uintAt(rgb[:], 0)&0xffffff == v
	}
	if !match(-3, 0xfecdbe) || !match(0, 0x9b6e35) {
		return nil
	}
	for _, a := range team {
		pt := center.Add(image.Pt((int(a.X)-px)*3, (int(a.Y)-py)*3))
		// Keep adjacent markers from obscuring the player icon.
		delta := pt.Sub(center)
		if dx, dy := delta.X, delta.Y; dx*dx+dy*dy <= 18 {
			pt = pt.Add(delta.Mul(2))
		}
		if !pt.In(image.Rect(9, 11, 302, 300)) {
			continue
		}
		c := storageCanvas{img: image.NewRGBA(image.Rect(0, 0, 7, 9))}
		ink := uint32(storageMint)
		if d.play.squad.hover == a.id {
			ink = storageGold
		}
		c.fill(1, 1, 5, 7, storageDark)
		c.fill(2, 0, 3, 3, ink)
		c.fill(1, 4, 5, 2, ink)
		c.fill(1, 6, 2, 3, ink)
		c.fill(4, 6, 2, 3, ink)
		if e := d.storageBlit(origin.Add(pt).Sub(image.Pt(3, 4)), c.img); e != nil {
			return e
		}
	}
	return nil
}
