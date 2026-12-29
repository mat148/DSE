package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"slices"
)

const fieldHeader = "elapsed_ms,clock_candidate,floor,status,x,y,effect,timer,owner,owner_id"

type floorEffect struct {
	ptr, owner  uint32
	x, y, timer int32
	name        string
}

// The map retains expired entries. A zero timer is historical context only.
func (r reader) effects(m uint32, v state) ([]floorEffect, bool) {
	var head, end, catalog [8]byte
	if r(uintptr(m)+0x38, head[:]) != nil {
		return nil, false
	}
	root, n := uintAt(head[:], 0), uintAt(head[:], 4)
	if !valid(root) || n > 4096 {
		return nil, false
	}
	grid, e := r.word(uintptr(m) + 4)
	if e != nil || !valid(grid) || v.Width <= 0 || v.Height <= 0 || r(0x60719c, catalog[:]) != nil {
		return nil, false
	}
	lo, hi := uintAt(catalog[:], 0), uintAt(catalog[:], 4)
	if !valid(lo) || hi <= lo || hi-lo > 65536 || (hi-lo)%4 != 0 {
		return nil, false
	}
	first, e := r.word(uintptr(root))
	if e != nil {
		return nil, false
	}
	node := first
	var out []floorEffect
	names := map[uint32]string{}
	seen := map[uint32]bool{}
	for i := uint32(0); i < n; i++ {
		var link [12]byte
		if !valid(node) || node == root || r(uintptr(node), link[:]) != nil {
			return nil, false
		}
		obj := uintAt(link[:], 8)
		node = uintAt(link[:], 0)
		var b [20]byte
		if !valid(obj) || seen[obj] || r(uintptr(obj), b[:]) != nil {
			return nil, false
		}
		seen[obj] = true
		tile, def, index := uintAt(b[:], 0), uintAt(b[:], 4), uintAt(b[:], 8)
		if tile < grid || (tile-grid)%56 != 0 || !valid(def) || index >= (hi-lo)/4 {
			return nil, false
		}
		pos := int32((tile - grid) / 56)
		if pos/v.Width >= v.Height {
			return nil, false
		}
		ref, e := r.word(uintptr(lo + index*4))
		if e != nil || ref != def {
			return nil, false
		}
		name, ok := names[def]
		if !ok {
			var text [24]byte
			if r(uintptr(def)+4, text[:]) != nil {
				return nil, false
			}
			name, e = r.name(text[:])
			if e != nil || name == "" {
				return nil, false
			}
			names[def] = name
		}
		out = append(out, floorEffect{obj, uintAt(b[:], 12), pos % v.Width, pos / v.Width, field(b[:], 16), name})
	}
	if node != root || r(uintptr(m)+0x38, end[:]) != nil || end != head || r(0x60719c, end[:]) != nil || end != catalog {
		return nil, false
	}
	again, e := r.word(uintptr(root))
	return out, e == nil && again == first
}

type fieldTrace struct {
	out   io.Writer
	prior []floorEffect
	ok    bool
}

func ownerOf(f floorEffect, s roster, actors map[uint32]tracked) (string, string) {
	if f.owner != 0 && f.owner == s.player {
		return "player", ""
	}
	if a, ok := actors[f.owner]; ok && !a.Dead {
		return "monster", fmt.Sprint(a.id)
	}
	return "unknown", ""
}
func (t *fieldTrace) record(ms int64, v state, s roster, actors map[uint32]tracked, reset bool) error {
	changed := reset || t.ok != s.effectsOK || !slices.Equal(t.prior, s.effects)
	t.prior, t.ok = s.effects, s.effectsOK
	if !changed || t.out == nil {
		return nil
	}
	w := csv.NewWriter(t.out)
	prefix := []string{fmt.Sprint(ms), fmt.Sprint(v.Clock), fmt.Sprint(v.Depth + 1)}
	if !s.effectsOK || len(s.effects) == 0 {
		status := "empty"
		if !s.effectsOK {
			status = "unavailable"
		}
		if e := w.Write(append(prefix, status, "", "", "", "", "", "")); e != nil {
			return e
		}
	} else {
		for _, f := range s.effects {
			who, id := ownerOf(f, s, actors)
			if e := w.Write(append(prefix, "snapshot", fmt.Sprint(f.x), fmt.Sprint(f.y), safeName(f.name), fmt.Sprint(f.timer), who, id)); e != nil {
				return e
			}
		}
	}
	w.Flush()
	return w.Error()
}

// A ticking field on a stationary victim is evidence of exposure. It may
// coincide with a separate attack. Do not promote it to the killer column.
func (t fieldTrace) exposure(a actor, s roster, actors map[uint32]tracked) (string, string, string) {
	if !t.ok || !s.effectsOK {
		return "", "", ""
	}
	var match floorEffect
	for _, f := range t.prior {
		if f.timer <= 0 || f.x != a.X || f.y != a.Y {
			continue
		}
		if match.ptr != 0 {
			return "", "", ""
		}
		match = f
	}
	if match.ptr == 0 {
		return "", "", ""
	}
	for _, f := range s.effects {
		if f.x != a.X || f.y != a.Y || f.timer <= 0 {
			continue
		}
		if f.ptr != match.ptr {
			return "", "", ""
		}
	}
	match.timer--
	if !slices.Contains(s.effects, match) {
		return "", "", ""
	}
	who, id := ownerOf(match, s, actors)
	return who, id, safeName(match.name)
}

func (t fieldTrace) clearTile(a actor, s roster) bool {
	if !t.ok || !s.effectsOK {
		return false
	}
	for _, list := range [][]floorEffect{t.prior, s.effects} {
		for _, f := range list {
			if f.x == a.X && f.y == a.Y && f.timer != 0 {
				return false
			}
		}
	}
	return true
}
