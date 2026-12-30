//go:build events && 386

package main

import (
	"image"
	"time"
)

func (d *session) handleObjects(site uint32, g *[179]uint32, r reader) (bool, error) {
	p := d.play
	l := p.objects
	if l == nil || p.hud == nil {
		return false, nil
	}
	input := site == hudInput && byte(g[43]>>16) == 1 && (byte(g[43]) == 5 || byte(g[43]) == 6)
	release := input && byte(g[43]) == 6 && l.pressed != nil

	hover := site == hudPresent
	if site != storageDraw && site != storageWalk && !input && !hover {
		return false, nil
	}
	world := p.hud.world.Load()
	s := l.latest.Load()
	if s == nil || d.bar.saving || len(s.items) == 0 || site != storageWalk && (world == nil || world.area != s.area) {
		return release, nil
	}
	if site == storageWalk {
		if g[40] != s.area || byte(g[43]) != 1 {
			return false, nil
		}
		at := mapTile{int32(g[39]), int32(g[41])}
		for _, it := range s.items {
			if it.Solid && it.distance(at.x, at.y) == 0 {
				grid, e := r.word(uintptr(s.area) + 4)
				if e == nil && valid(grid) && uint64(g[44]) == uint64(grid)+(uint64(at.y)*uint64(s.width)+uint64(at.x))*56 {
					g[43] &= 0xffffff00
				}
				break
			}
		}
		return false, nil
	}
	area, e := r.word(mapSlot)
	if e != nil || area != s.area {
		return release, nil
	}
	depth, e := r.word(uintptr(area) + 0x74)
	if e != nil || int32(depth) != s.depth {
		return release, nil
	}
	cam, ok := r.storageCamera()
	if !ok {
		return release, nil
	}
	size := d.storageScreen()
	visible := image.Rect(0, 0, size.X, size.Y-106)
	pt := l.cursor
	if input || hover {
		if d.hud.held || d.storage.ui.held || d.storage.ui.page != storageRoom && p.inPocket && p.capture.hasStorage() {
			return release, nil
		}
		if input {
			xy, e := r.word(uintptr(g[49]) + 0x1c)
			if e != nil {
				return release, nil
			}
			pt = image.Pt(int(xy&65535), int(xy>>16))
		}
		if d.hud.hit(pt.X, pt.Y) != -2 || pt.In(image.Rect(size.X-310, 0, size.X, 310)) {
			return release, nil
		}
		hand, e := r.word(heldItem)
		if e != nil || hand != 0 || !d.storage.readPanels(r, false) {
			return release, nil
		}
	}
	now := time.Now()
	for i := range s.items {
		index := i
		// Hit test in the reverse of paint order.
		if input || hover {
			index = len(s.items) - 1 - i
		}
		it := &s.items[index]
		rect := cam.tileRect(it.tile())
		rect.Max.X += int(it.span()-1) * cam.tile
		img := it.image(cam.tile, now)
		origin := image.Pt(rect.Min.X+(rect.Dx()-img.Rect.Dx())/2, rect.Max.Y-img.Rect.Dy())
		if !rect.Overlaps(visible) || rect.Max.Y > visible.Max.Y {
			continue
		}
		if !input && !hover {
			if e := d.storageBlit(origin, img); e != nil {
				return false, e
			}
			continue
		}
		if !pt.In(visible) || (!pt.In(rect) && img.RGBAAt(pt.X-origin.X, pt.Y-origin.Y).A == 0) {
			continue
		}
		if hover {
			if it.Tip != "" {
				return false, d.drawHoverTip(it.Tip, pt)
			}
			return false, nil
		}
		if p.last == nil || p.last.w.area != area || it.distance(p.last.v.X, p.last.v.Y) != 1 {
			continue
		}
		if !release {
			l.pressed = it
			l.pressWorld = world
		} else if l.pressWorld == world && l.pressed.mod == it.mod && l.pressed.id == it.id && l.pressed.placedObject == it.placedObject {
			p.add(delivery{use: it, event: object{"type": "object.used", "mod_id": it.mod, "id": it.id, "x": it.X, "y": it.Y, "floor": it.Depth + 1}})
		}
		g[43] &= 0xffffff00
		return true, nil
	}
	return release, nil
}
