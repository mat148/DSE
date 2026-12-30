package main

import (
	"fmt"
	"sync/atomic"
)

// A load-time policy. No Lua VM, user callback or file access on a movement
// decision. The worker can revoke a failed mod's rule while play is running.
type pursuitMode uint8

const (
	pursuitOff pursuitMode = iota
	pursuitFixed
	pursuitAdaptive
	pursuitIntercept
	maxPursuitRoutes = 64
	maxPursuitPoints = 256
)

type pursuitRole uint8

const (
	enemy pursuitRole = iota
	follower
	shopkeeper
)

func (role pursuitRole) String() string {
	switch role {
	case follower:
		return "follower"
	case shopkeeper:
		return "shopkeeper"
	default:
		return "enemy"
	}
}

func (a actor) matchesRole(role pursuitRole) bool {
	switch role {
	case follower:
		return a.kind == monsterClass && a.owner == "player"
	case shopkeeper:
		return a.kind == braxClass && a.owner == ""
	case enemy:
		return a.kind == monsterClass && a.owner == ""
	}
	return false
}

func (r *pursuitRule) extensions() uint8 {
	if r == nil {
		return 0
	}
	return r.extra
}

type pursuitRule struct {
	extra   uint8
	policy  pursuitMode
	stopped atomic.Bool
}

func (r *pursuitRule) stop() {
	if r != nil {
		r.stopped.Store(true)
	}
}

func (r *pursuitRule) mode() pursuitMode {
	if r == nil || r.stopped.Load() {
		return pursuitOff
	}
	return r.policy
}

func (c capturePlan) pursuitMode() pursuitMode {
	return c.roleMode(enemy)
}

func (c capturePlan) roleMode(role pursuitRole) pursuitMode {
	var mode pursuitMode
	if role == follower && c.party.active() {
		mode = pursuitAdaptive
	}
	for _, rule := range c.pursuits {
		if role != enemy && rule.extensions()&(1<<role) == 0 {
			continue
		}
		mode = max(mode, rule.mode())
	}
	return mode
}

func (a mapTile) cardinalNeighbor(b mapTile) bool {
	dx, dy := a.x-b.x, a.y-b.y
	return dx == 0 && (dy == 1 || dy == -1) || dy == 0 && (dx == 1 || dx == -1)
}

type pursuitKey struct {
	area, tiles, ptr, def uint32
	depth, width, height  int32
	id                    int
	role                  pursuitRole
}

func (k pursuitKey) contains(t mapTile) bool {
	return t.x >= 0 && t.y >= 0 && t.x < k.width && t.y < k.height
}

type pursuitFrame struct {
	scene *objectScene
	pursuitKey
	from, goal mapTile
	clock      int32
	actors     []actor
}

type pursuitRoute struct {
	key   pursuitKey
	clock int32
	// The first coordinate is where the monster must be on the NEXT decision.
	// The last is the player. Never request a step onto that last square.
	steps   []mapTile
	trail   []pursuitPair
	cutting bool
}

func (f pursuitFrame) remember(path []mapTile) (pursuitRoute, bool) {
	if len(path) < 4 || len(path) > maxPursuitPoints || path[0] != f.from || path[len(path)-1] != f.goal || f.from.cardinalNeighbor(f.goal) {
		return pursuitRoute{}, false
	}
	seen := make(map[mapTile]bool, len(path))
	for i, t := range path {
		if !f.contains(t) || seen[t] || i > 0 && !t.cardinalNeighbor(path[i-1]) {
			return pursuitRoute{}, false
		}
		seen[t] = true
	}
	// Take ownership of a fresh path of coordinates, never the search buffer.
	return pursuitRoute{key: f.pursuitKey, clock: f.clock, steps: path[1:]}, true
}

func (r *pursuitRoute) next(f pursuitFrame, mode pursuitMode, read reader) (to mapTile, revised, ok bool) {
	s := r.steps
	if mode == pursuitOff || len(s) < 3 || r.key != f.pursuitKey || int64(f.clock)-int64(r.clock) != 1 ||
		s[0] != f.from || !f.contains(f.goal) || f.from == f.goal || f.from.cardinalNeighbor(f.goal) {
		return mapTile{}, false, false
	}
	goal := s[len(s)-1]
	revised = goal != f.goal
	if revised && !goal.cardinalNeighbor(f.goal) {
		return mapTile{}, false, false
	}
	if !revised || mode != pursuitIntercept {
		r.trail = nil
	}
	if revised || r.cutting {
		if mode != pursuitAdaptive && mode != pursuitIntercept {
			return mapTile{}, false, false
		}
		s = r.replan(f, read, revised && mode == pursuitIntercept)
	}
	if len(s) < 3 || s[1] == f.goal || !s[1].cardinalNeighbor(f.from) || !f.contains(s[1]) {
		return mapTile{}, false, false
	}
	r.steps, r.clock = s[1:], f.clock
	return s[1], revised, true
}

func (f pursuitFrame) occupied(t mapTile) bool {
	for _, a := range f.actors {
		if a.ptr != f.ptr && !a.Dead && a.X == t.x && a.Y == t.y {
			return true
		}
	}
	return false
}

type pursuitReceipt struct {
	pursuitKey
	from, to mapTile
	clock    int32
	revised  bool
}

type pursuitStep struct {
	pursuitReceipt
	stack      uint32
	goalY      int32
	redirected bool
}

type pursuitState struct {
	turn     int32
	routes   map[uint32]pursuitRoute
	pending  pursuitStep
	receipts []pursuitReceipt

	searches, accepted, requested, confirmed        int
	revised, redirects, blocked, discarded, invalid int
}

// A request can still be refused by the engine. Only report movement on
// the first subsequent stable turn, against a freshly tracked live actor.
// A missed observation is never inferred from later progress along a route.
func (p *playSession) observePursuit(f *gameFrame) {
	c := &p.chase
	keep := c.receipts[:0]
	for _, step := range c.receipts {
		if step.area != f.w.area || step.depth != f.v.Depth || f.w.player != p.player ||
			f.v.Width != step.width || f.v.Height != step.height {
			continue
		}
		if step.clock == f.v.Clock {
			keep = append(keep, step)
			continue
		}
		if int64(f.v.Clock)-int64(step.clock) != 1 {
			continue
		}
		a, ok := p.track.prev[step.ptr]
		if !ok || a.id != step.id || a.def != step.def || !a.matchesRole(step.role) ||
			a.Dead || a.HP < 1 || a.X != step.to.x || a.Y != step.to.y {
			continue
		}
		c.confirmed++
		p.emit(object{
			"type": "monster.pursuit_step", "actor_id": a.id, "clock": f.v.Clock, "role": step.role.String(),
			"floor": f.v.Depth + 1, "adjusted": step.revised,
			"from": object{"x": step.from.x, "y": step.from.y},
			"to":   object{"x": a.X, "y": a.Y},
		})
	}
	c.receipts = keep
}

// Search and movement happen before the game advances its turn counter.
// During the rest of this turn, no actor that just moved needs another
// comparison. Stop looking as soon as every due actor has been served.
func (c *pursuitState) due() bool {
	if c.turn > 0 {
		for _, route := range c.routes {
			if route.clock == c.turn-1 {
				return true
			}
		}
	}
	return false
}

func (c *pursuitState) clear() {
	c.discarded += len(c.routes)
	clear(c.routes)
	c.receipts = nil
}

func (c *pursuitState) prune(area uint32, depth, clock int32) {
	for ptr, t := range c.routes {
		if t.key.area != area || t.key.depth != depth || clock < t.clock || int64(clock)-int64(t.clock) > 1 {
			delete(c.routes, ptr)
			c.discarded++
		}
	}
}

func (c *pursuitState) summary() string {
	return fmt.Sprintf("Monster pursuit. Searches %d, routes kept %d, steps confirmed %d of %d requested, adjustments %d, turns redirected %d, blocked %d, discarded %d, rejected %d.", c.searches, c.accepted, c.confirmed, c.requested, c.revised, c.redirects, c.blocked, c.discarded, c.invalid)
}
