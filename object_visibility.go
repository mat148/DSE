package main

// Only the footprint is opaque. Artwork can extend above or beside it.
func (s *objectScene) blocked(t mapTile) bool {
	if s != nil {
		for i := range s.items {
			o := &s.items[i]
			if o.Solid && o.distance(t.x, t.y) == 0 {
				return true
			}
		}
	}
	return false
}

// Traverse cell centers using integer boundary crossings. At an exact
// corner neither side may be opaque. A solid destination can itself be seen.
func clearSegment(a, b mapTile, opaque func(mapTile) bool) bool {
	dx, dy := b.x-a.x, b.y-a.y
	sx, sy := int32(1), int32(1)
	if dx < 0 {
		dx, sx = -dx, -1
	}
	if dy < 0 {
		dy, sy = -dy, -1
	}
	var ix, iy int32
	for a != b {
		x, y := (2*ix+1)*dy, (2*iy+1)*dx
		if x == y && (opaque(mapTile{a.x + sx, a.y}) || opaque(mapTile{a.x, a.y + sy})) {
			return false
		}
		if x <= y {
			ix++
			a.x += sx
		}
		if y <= x {
			iy++
			a.y += sy
		}
		if a != b && opaque(a) {
			return false
		}
	}
	return true
}

const objectRange = 8
const sightSide = 2*objectRange + 1

type sightWindow struct {
	origin mapTile
	clear  [sightSide][sightSide]bool
}

func (w *sightWindow) visible(t mapTile) bool {
	if w == nil {
		return true
	} // synthetic frames have no native map
	x, y := t.x-w.origin.x, t.y-w.origin.y
	return x >= 0 && x < sightSide && y >= 0 && y < sightSide && w.clear[y][x]
}

// Snapshot only local visibility while sampling the frame. The Lua
// worker never reads the game, and missing rows remain opaque.
func (r reader) objectSight(area uint32, v state) *sightWindow {
	w := &sightWindow{origin: mapTile{max(0, v.X-objectRange), max(0, v.Y-objectRange)}}
	grid, e := r.word(uintptr(area) + 4)
	if e != nil || !valid(grid) || v.Width <= 0 || v.Height <= 0 || uint64(v.Width)*uint64(v.Height) > (1<<32-uint64(grid))/56 {
		return w
	}
	n := min(sightSide, v.Width-w.origin.x)
	if n < 1 {
		return w
	}
	row := make([]byte, 56*(n-1)+8)
	for y := int32(0); y < min(sightSide, v.Height-w.origin.y); y++ {
		if r(uintptr(grid)+56*uintptr((w.origin.y+y)*v.Width+w.origin.x), row) != nil {
			continue
		}
		for x := int32(0); x < n; x++ {
			cell := row[x*56:]
			// Current field of view, excluding solid rock and closed barriers.
			w.clear[y][x] = cell[4]&4 != 0 && cell[4]&1 == 0 && cell[0] != 0 && cell[0] != 2
		}
	}
	return w
}

func (s *objectScene) inReach(o placedObject, from mapTile) bool {
	for i := int32(0); i < o.span(); i++ {
		target := mapTile{o.X + i, o.Y}
		if max(from.x-target.x, target.x-from.x, from.y-target.y, target.y-from.y) > o.Radius {
			continue
		}
		if from == target {
			return true
		}
		if s.sight.visible(target) && clearSegment(from, target, func(t mapTile) bool {
			return !s.sight.visible(t) || s.blocked(t) && o.distance(t.x, t.y) != 0
		}) {
			return true
		}
	}
	return false
}
