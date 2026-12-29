package main

import (
	"fmt"
	"slices"
)

const (
	objectPathStep    = 0x4c3447
	objectPathDone    = 0x4c34f8
	objectSightCheck  = 0x4ba9f0
	objectGroundCheck = 0x486407
)

type barrierStats struct{ hidden, blocked, detours, alerts, projectiles, spells, physical, area int }

func (b barrierStats) summary() string {
	return fmt.Sprintf("Dungeon objects. Sight checks blocked %d, ground steps blocked %d, detours requested %d, alerts blocked %d, projectiles blocked %d, spells blocked %d, physical shots blocked %d, area tiles blocked %d.", b.hidden, b.blocked, b.detours, b.alerts, b.projectiles, b.spells, b.physical, b.area)
}

func (p *playSession) solids(area uint32, depth int32) *objectScene {
	if p.objects == nil {
		return nil
	}
	s := p.objects.latest.Load()
	if s == nil || s.area != area || s.depth != depth {
		return nil
	}
	for i := range s.items {
		if s.items[i].Solid {
			return s
		}
	}
	return nil
}

// Use local comparison results and the normal path cleanup. Never change terrain, actor
// ownership, alert state or a saved map. The game decides what to do next.
func (p *playSession) barrierCheck(r reader, id uint32, g *[179]uint32) {
	if p.objects == nil || p.track == nil || p.track.gap {
		return
	}
	s := p.solids(p.track.world, p.track.depth)
	if s == nil {
		return
	}
	// Most ground checks are unrelated to a placed base.
	if (id == objectGroundCheck || id == objectPathStep) && !s.blocked(mapTile{int32(g[39]), int32(g[41])}) {
		return
	}
	area, e := r.word(mapSlot)
	if e != nil || area != s.area {
		return
	}
	depth, e := r.word(uintptr(area) + 0x74)
	if e != nil || int32(depth) != s.depth {
		return
	}
	switch id {
	case objectAmmo, objectShot, objectArea, objectRelay, objectFlight, objectFlightAlt, objectCast, objectEffect:
		p.rayCheck(r, s, id, g)
	case objectPathStep:
		// A native fallback path may bypass the ordinary terrain check.
		// The first step is loaded, but no move has started. Reject a blocked
		// destination via the normal path release, keeping the allocation intact.
		target := mapTile{int32(g[39]), int32(g[41])}
		if !valid(g[40]) || !valid(g[49]) || !p.ownsPlayer(r) {
			return
		}
		var cleanup [10]byte
		var pos [8]byte
		path, e := r.word(uintptr(g[49]) + 0x18)
		if e != nil || !valid(path) || path != g[43] || r(objectPathDone, cleanup[:]) != nil || string(cleanup[:]) != "\x8b\x4c\x24\x18\x51\xe8\x21\xab\x0a\x00" {
			return
		}
		node, e := r.word(uintptr(path) + 4)
		if e != nil || !valid(node) || node != g[44] || r(uintptr(g[40])+0x54, pos[:]) != nil {
			return
		}
		from := mapTile{field(pos[:], 0), field(pos[:], 4)}
		if !from.cardinalNeighbor(target) {
			return
		}
		grid, e := r.word(uintptr(area) + 4)
		if e != nil || !valid(grid) || uint64(node) != uint64(grid)+56*(uint64(target.y)*uint64(s.width)+uint64(target.x))+44 {
			return
		}
		g[46] = objectPathDone
		delete(p.chase.routes, g[40])
		p.barriers.blocked++
	case objectGroundCheck:
		t := mapTile{int32(g[39]), int32(g[41])}
		if g[40] != area || byte(g[43]) != 1 {
			return
		}
		grid, e := r.word(uintptr(area) + 4)
		if e == nil && valid(grid) && uint64(g[44]) == uint64(grid)+56*(uint64(t.y)*uint64(s.width)+uint64(t.x)) {
			g[43] &^= 255
			p.barriers.blocked++
		}
	case objectSightCheck:
		// The range comparison tests C0 and C2 in the saved x87 status.
		// Choose the out-of-range branch only for an otherwise passing check.
		if g[44]&0x500 != 0 || !valid(g[40]) {
			return
		}
		var actor [0x5c]byte
		if r(uintptr(g[40]), actor[:]) != nil || uintAt(actor[:], 0) != monsterClass {
			return
		}
		from := mapTile{field(actor[:], 0x54), field(actor[:], 0x58)}
		goal := mapTile{from.x + int32(g[39]), from.y + int32(g[41])}
		var player [8]byte
		if r(uintptr(p.player)+0x54, player[:]) != nil || goal != (mapTile{field(player[:], 0), field(player[:], 4)}) {
			return
		}
		bounds := pursuitKey{width: s.width, height: s.height}
		if bounds.contains(from) && bounds.contains(goal) && !clearSegment(from, goal, s.blocked) && p.ownsPlayer(r) {
			g[44] |= 0x100
			p.barriers.hidden++
		}
	}
}

// Redirect only active ground pursuit when the shortest ordinary route
// meets a solid base. Recompute every step so opening a gate takes effect.
func (p *playSession) barrierDetour(r reader, g *[179]uint32) bool {
	if p.objects == nil || p.track == nil || !valid(g[49]) {
		return false
	}
	s := p.solids(p.track.world, p.track.depth)
	if s == nil {
		return false
	}
	ptr := g[40]
	a, ok := p.track.prev[ptr]
	if !ok {
		return false
	}
	near := false
	for _, it := range s.items {
		if it.Solid && it.distance(a.X, a.Y) <= 12 {
			near = true
			break
		}
	}
	if !near {
		return false
	}
	f, ok := p.pursuitFrame(r, ptr)
	if !ok || f.scene == nil || int32(g[44]) != f.goal.x || int32(g[43]) != f.from.x {
		return false
	}
	to, ok := barrierStep(r, f)
	if !ok {
		return false
	}
	delete(p.chase.routes, ptr)
	p.chase.pending = pursuitStep{pursuitReceipt: pursuitReceipt{f.pursuitKey, f.from, to, f.clock, true}, stack: g[49], goalY: f.goal.y, redirected: true}
	g[44] = uint32(to.x)
	p.barriers.detours++
	return true
}
func barrierStep(r reader, f pursuitFrame) (mapTile, bool) {
	d := pursuitDistance(f.from, f.goal)
	if d < 2 || d > 24 || f.scene == nil || f.scene.blocked(f.goal) {
		return mapTile{}, false
	}
	budget := int(d) + 12
	route := pursuitRoute{}
	if clearSegment(f.from, f.goal, f.scene.blocked) {
		plain := f
		plain.scene = nil
		path := route.shortest(plain, r.pursuitDistances(plain, budget))
		if !slices.ContainsFunc(path, f.scene.blocked) {
			return mapTile{}, false
		}
	}
	detour := route.shortest(f, r.pursuitDistances(f, budget))
	if len(detour) < 3 || !r.pursuitFloor(f, detour[1]) {
		return mapTile{}, false
	}
	return detour[1], true
}
