package main

import (
	"fmt"
	"sync/atomic"
)

// These are different decisions. Each mod must request the corresponding
// permission AND register the rule at load time. Neither grants Lua access to
// actor memory or the ability to pick a target.
const (
	sightFacing      = 0x4baa29
	randomPeace      = 0x494e5a
	visionPermission = "monster.vision"
	peacePermission  = "monster.random_peace"
)

func awarenessSite(id uint32) bool { return id == sightFacing || id == randomPeace }

type awarenessRule struct {
	facing, preventPeace bool
	allowPeace           bool // Player choice takes priority over all mods.
	stopped              atomic.Bool
}

func (r *awarenessRule) stop() {
	if r != nil {
		r.stopped.Store(true)
	}
}

func (r *awarenessRule) same(other *awarenessRule) bool {
	if r == nil || other == nil {
		return r == other
	}
	return r.facing == other.facing && r.preventPeace == other.preventPeace && r.allowPeace == other.allowPeace
}

func (c capturePlan) wantsAwareness(id uint32) bool {
	for _, r := range c.awareness {
		if !r.stopped.Load() && ((id == sightFacing && r.facing) ||
			(id == randomPeace && r.preventPeace && !r.allowPeace)) {
			return true
		}
	}
	return false
}

type awarenessStats struct {
	checks, corrected, rolls, prevented, skipped int
}

func (a awarenessStats) summary() string {
	return fmt.Sprintf("Monster awareness. Horizontal corrections %d of %d sight checks. Peaceful starts prevented %d of %d rolls. Uncertain decisions skipped %d.", a.corrected, a.checks, a.prevented, a.rolls, a.skipped)
}

// The verified game has already checked visibility and distance at the
// facing site. At the other site it has already consumed the one-in-five
// draw, but has not ORed the peaceful bit into the new actor's status.
// Both rules change only the local result going into the next instruction.
func (a *awarenessStats) apply(plan capturePlan, r reader, id uint32, g *[179]uint32) {
	if !plan.wantsAwareness(id) {
		return
	}
	switch id {
	case sightFacing:
		a.checks++
		if g[44] != 1 && g[44] != 3 {
			return
		}
	case randomPeace:
		a.rolls++
		if byte(g[44]) == 0 {
			return
		}
		if byte(g[44]) != 1 {
			a.skipped++
			return
		}
	default:
		return
	}
	ptr := g[40]
	var b [0x4e8]byte
	if !valid(ptr) || ptr%4 != 0 || r(uintptr(ptr), b[:]) != nil ||
		uintAt(b[:], 0) != monsterClass || !valid(uintAt(b[:], 0x3d0)) ||
		field(b[:], 0x12c) < 1 || uintAt(b[:], 0x42c) != 0 ||
		uintAt(b[:], 0x474) != 0 || uintAt(b[:], 0x378)&8 != 0 ||
		uintAt(b[:], 0x428) != 0 || uintAt(b[:], 0x440) != 0 ||
		uintAt(b[:], 0x4dc) != 0 || uintAt(b[:], 0x4e4) != 0 {
		a.skipped++
		return
	}
	if id == randomPeace {
		// The following sleep roll, an explicit peaceful disposition and
		// later spell/skill effects are separate. Never clear a status bit.
		g[44] &^= 0xff
		a.prevented++
		return
	}
	if g[45] != uintAt(b[:], 0x3d0) || !matchesHorizontal(b[:], g[44]) {
		a.skipped++
		return
	}
	g[44] = 4 - g[44]
	a.corrected++
}

// Dredmor 1.1.4 gives the left-facing walk sprite sector 1 (east)
// and the right-facing one sector 3 (west). Other animations and shared
// or incomplete directional sets do not establish a unique walk direction.
func matchesHorizontal(b []byte, sector uint32) bool {
	sprite, left, right := uintAt(b, 0x24), uintAt(b, 0x380), uintAt(b, 0x384)
	if !valid(left) || !valid(right) || left == right ||
		sprite == uintAt(b, 0x388) || sprite == uintAt(b, 0x38c) {
		return false
	}
	return sector == 1 && sprite == left || sector == 3 && sprite == right
}

func (c capturePlan) allowsRandomPeace() bool {
	for _, r := range c.awareness {
		if !r.stopped.Load() && r.preventPeace && r.allowPeace {
			return true
		}
	}
	return false
}
