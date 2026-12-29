package main

import (
	"slices"
	"strings"
)

const tilePrefix = "DSE Tile - "

type mapTile struct{ x, y int32 }

func (c modCommand) aimed() bool { return c.action == "cast_at" || c.action == "cast_tile" }
func spellMatches(key string, kind int32) bool {
	switch {
	case strings.HasPrefix(key, targetPrefix):
		return supportedTarget(kind)
	case strings.HasPrefix(key, tilePrefix):
		return kind == 9
	default:
		return kind == 0
	}
}
func adjacent(v state, t mapTile) bool {
	if t.x < 0 || t.y < 0 || t.x >= v.Width || t.y >= v.Height {
		return false
	}
	dx, dy := t.x-v.X, t.y-v.Y
	return (dx != 0 || dy != 0) && dx >= -1 && dx <= 1 && dy >= -1 && dy <= 1
}

// The observed regular floor code alone is insufficient. A closed empty
// list excludes actors, dropped items, furniture and loose tile objects.
func (r reader) emptyFloor(area uint32, v state, t mapTile) bool {
	if !adjacent(v, t) || !valid(area) {
		return false
	}
	grid, e := r.word(uintptr(area) + 4)
	if e != nil || !valid(grid) {
		return false
	}
	at := uint64(grid) + (uint64(t.y)*uint64(v.Width)+uint64(t.x))*56
	var cell [44]byte
	if at > 0xffffffff-uint64(len(cell)) || r(uintptr(at), cell[:]) != nil || uintAt(cell[:], 0) != 1 || uintAt(cell[:], 40) != 0 {
		return false
	}
	root := uintAt(cell[:], 36)
	var list [8]byte
	return valid(root) && r(uintptr(root), list[:]) == nil && uintAt(list[:], 0) == root && uintAt(list[:], 4) == root
}
func (r reader) adjacentFloor(area uint32, v state) []mapTile {
	var out []mapTile
	for _, d := range []mapTile{{0, -1}, {1, 0}, {0, 1}, {-1, 0}, {1, -1}, {1, 1}, {-1, 1}, {-1, -1}} {
		t := mapTile{v.X + d.x, v.Y + d.y}
		if r.emptyFloor(area, v, t) {
			out = append(out, t)
		}
	}
	return out
}
func (f *gameFrame) openTiles() []object {
	var tiles []object
	for _, t := range f.tiles {
		tiles = append(tiles, object{"x": t.x, "y": t.y, "dx": t.x - f.v.X, "dy": t.y - f.v.Y})
	}
	return tiles
}
func (f *gameFrame) canPlace(t mapTile) bool { return adjacent(f.v, t) && slices.Contains(f.tiles, t) }
