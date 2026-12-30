package main

// Follow and chase have separate direction comparisons. Leave target
// selection, collision checks and execution to the original game.
const (
	followX           = 0x4bcb8e
	followY           = 0x4bcbcb
	pursuitFound      = 0x4c3418
	pursuitX          = 0x4c30d8
	pursuitY          = 0x4c3112
	searchContextSlot = 0x603508
	pursuitNodeClass  = 0x5aeee4
)

func barrierSite(id uint32) bool {
	switch id {
	case objectAmmo, objectShot, objectArea, objectRelay, objectFlight, objectFlightAlt, objectCast, objectEffect, objectPathStep, objectSightCheck, objectGroundCheck:
		return true
	}
	return false
}

func pursuitSite(id uint32) bool {
	return id == companionStart || id == companionCandidate || id == followX || id == followY || barrierSite(id) || id == pursuitFound || id == pursuitX || id == pursuitY
}

// Read only checked, bounded spans of the 32-bit game's temporary result.
// Stack layout and node geometry apply to the single supported game build.
func (r reader) pursuitPath(f pursuitFrame, ptr, sp uint32) []mapTile {
	if !valid(ptr) || !valid(sp) || ptr%4 != 0 || sp%4 != 0 {
		return nil
	}
	// The search routine copies the last argument (zero here) over
	// its scratch context on entry. ESI, the roster and the endpoints
	// identify this actor, not the shared scratch word.
	context, err := r.word(searchContextSlot)
	if err != nil || context != 0 {
		return nil
	}
	// The remaining argument slots are reused as scratch before return.
	var args [20]byte
	if r(uintptr(sp), args[:]) != nil ||
		field(args[:], 0) != f.from.x || field(args[:], 4) != f.from.y ||
		field(args[:], 8) != f.goal.x || field(args[:], 12) != f.goal.y ||
		uintAt(args[:], 16) != sp+0x40 {
		return nil
	}
	n, err := r.word(uintptr(sp) + 0x40)
	if err != nil || n < 4 || n > maxPursuitPoints {
		return nil
	}
	nodes := make([]byte, 4*n)
	if r(uintptr(ptr), nodes) != nil {
		return nil
	}
	base := f.tiles + 44
	w := uint32(f.width)
	path := make([]mapTile, n)
	for i := range path {
		node := uintAt(nodes, 4*i)
		if !valid(node) || node < base || (node-base)%56 != 0 {
			return nil
		}
		k := (node - base) / 56
		if w == 0 || k >= w*uint32(f.height) {
			return nil
		}
		var cell [12]byte
		if r(uintptr(node), cell[:]) != nil || uintAt(cell[:], 0) != pursuitNodeClass ||
			uintAt(cell[:], 4) != k%w || uintAt(cell[:], 8) != k/w {
			return nil
		}
		path[i] = mapTile{int32(k % w), int32(k / w)}
	}
	return path
}

func (p *playSession) pursuitFrame(r reader, ptr uint32) (pursuitFrame, bool) {
	return p.movementFrame(r, ptr, false)
}

func (p *playSession) movementFrame(r reader, ptr uint32, following bool) (pursuitFrame, bool) {
	var f pursuitFrame
	tr := p.track
	if tr == nil || tr.gap || tr.player != p.player || !valid(ptr) {
		return f, false
	}
	a, ok := tr.prev[ptr]
	if !ok || a.id <= 0 || a.ptr != ptr || a.Dead || a.HP < 1 {
		return f, false
	}
	role := enemy
	if following {
		role = follower
	} else if a.kind == braxClass {
		role = shopkeeper
	}
	if !a.matchesRole(role) || role != enemy && p.capture.roleMode(role) == pursuitOff {
		return f, false
	}
	if !p.ownsPlayer(r) {
		return f, false
	}
	v, e := r.sample()
	if e != nil || v.Depth < 0 || v.Depth != tr.depth || v.HP < 1 || v.Clock < 0 {
		return f, false
	}
	ro, e := r.collect(v, false)
	if e != nil || ro.world != tr.world || ro.player != p.player || !ro.membersOK {
		return f, false
	}
	tiles, e := r.word(uintptr(ro.world) + 4)
	if e != nil || !valid(tiles) || uint64(tiles)+56*uint64(v.Width)*uint64(v.Height) > 0x100000000 {
		return f, false
	}
	for _, live := range ro.actors {
		if live.ptr != ptr {
			continue
		}
		if live.Dead || live.HP < 1 || live.HP > live.Max || live.Max != a.Max || !live.matchesRole(role) ||
			live.kind != a.kind || live.def != a.def || live.Name != a.Name {
			return f, false
		}
		if !r.pursuitTarget(ptr, p.player, role) {
			return f, false
		}
		f.pursuitKey = pursuitKey{ro.world, tiles, ptr, live.def, v.Depth, v.Width, v.Height, a.id, role}
		f.from = mapTile{live.X, live.Y}
		f.goal = mapTile{v.X, v.Y}
		f.clock = v.Clock
		f.actors = ro.actors
		f.scene = p.solids(ro.world, v.Depth)
		return f, true
	}
	return f, false
}

// Check the native intent again on every decision. A stored route never
// authorizes a new target, ownership change or a shopkeeper leaving duty.
func (r reader) pursuitTarget(ptr, player uint32, role pursuitRole) bool {
	summoned, e := r.word(uintptr(ptr) + 0x474)
	if e != nil || (role == follower) && summoned != 1 || role != follower && summoned != 0 {
		return false
	}
	if role != follower {
		active, e := r.word(uintptr(ptr) + 0x4e4)
		if e != nil || active != 1 {
			return false
		}
		if role == shopkeeper {
			// Brax delegates to the monster chase only with this flag set.
			var hostile [1]byte
			if r(uintptr(ptr)+0x4fc, hostile[:]) != nil || hostile[0] != 1 {
				return false
			}
		}
	}
	focus, e := r.word(uintptr(ptr) + 0x3d8)
	if e != nil || focus != 0 && focus != player {
		return false
	}
	return true
}

func pursuitGround(cell []byte) bool {
	return cell[0] == 1 && cell[4]&1 == 0
}

// Shop floor is distinct from merchandise, walls and ordinary ground.
func (f pursuitFrame) walkable(cell []byte) bool {
	return pursuitGround(cell) || (f.role == shopkeeper || f.role == follower) && cell[0] == 13 && cell[4]&1 == 0
}

func (r reader) pursuitFloor(f pursuitFrame, t mapTile) bool {
	if !f.contains(t) || f.occupied(t) || f.scene.blocked(t) {
		return false
	}
	var b [8]byte
	at := uintptr(f.tiles) + 56*uintptr(t.x+t.y*f.width)
	return r(at, b[:]) == nil && f.walkable(b[:])
}

// Always consume an old route on a fresh search, even a failed one.
func (p *playSession) rememberPursuit(r reader, g *[179]uint32) {
	c := &p.chase
	ptr, path, sp := g[40], g[44], g[49]
	c.searches++
	delete(c.routes, ptr)
	if path == 0 {
		return
	}
	f, ok := p.pursuitFrame(r, ptr)
	if !ok {
		c.invalid++
		return
	}
	c.prune(f.area, f.depth, f.clock)
	if len(c.routes) >= maxPursuitRoutes {
		c.invalid++
		return
	}
	route, ok := f.remember(r.pursuitPath(f, path, sp))
	if !ok {
		c.invalid++
		return
	}
	if c.routes == nil {
		c.routes = make(map[uint32]pursuitRoute)
	}
	c.routes[ptr] = route
	c.accepted++
}

func (p *playSession) pursueX(r reader, g *[179]uint32, mode pursuitMode) {
	c := &p.chase
	ptr := g[40]
	route, ok := c.routes[ptr]
	if !ok {
		return
	}
	delete(c.routes, ptr)
	f, ok := p.pursuitFrame(r, ptr)
	if !ok || int32(g[44]) != f.goal.x || int32(g[43]) != f.from.x || !valid(g[49]) {
		c.invalid++
		return
	}
	if f.role == shopkeeper {
		mode = p.capture.roleMode(shopkeeper)
	}
	prior := route.steps
	to, revised, ok := route.next(f, mode, r)
	if !ok {
		c.discarded++
		return
	}
	if !r.pursuitFloor(f, to) {
		c.blocked++
		return
	}
	if len(route.steps) >= 3 {
		c.routes[ptr] = route
	}
	c.pending = pursuitStep{
		pursuitReceipt: pursuitReceipt{f.pursuitKey, f.from, to, f.clock, revised},
		stack:          g[49],
		goalY:          f.goal.y,
		redirected:     to != prior[1],
	}
	g[44] = uint32(to.x)
}

func (c *pursuitState) pursueY(r reader, g *[179]uint32) {
	step := c.pending
	c.pending = pursuitStep{}
	if step.ptr == 0 {
		return
	}
	clock, e := r.word(clockSlot)
	if e != nil || int32(clock) != step.clock || g[40] != step.ptr || g[49] != step.stack ||
		int32(g[43]) != step.from.y || int32(g[44]) != step.goalY {
		delete(c.routes, step.ptr)
		c.invalid++
		return
	}
	g[44] = uint32(step.to.y)
	c.requested++
	if step.revised {
		c.revised++
	}
	if step.redirected {
		c.redirects++
	}
	if len(c.receipts) < maxPursuitRoutes {
		c.receipts = append(c.receipts, step.pursuitReceipt)
	}
}

// A companion has no native search result to reuse. Re-evaluate its
// route to the current player on each return step, without interception.
func (p *playSession) followPlayer(r reader, g *[179]uint32) {
	if g[42] != p.player || !valid(g[49]) {
		return
	}
	f, ok := p.movementFrame(r, g[40], true)
	if !ok || int32(g[44]) != f.goal.x || int32(g[43]) != f.from.x {
		return
	}
	to, ok := f.followStep(r)
	if !ok {
		return
	}
	p.chase.pending = pursuitStep{pursuitReceipt: pursuitReceipt{f.pursuitKey, f.from, to, f.clock, false}, stack: g[49], goalY: f.goal.y}
	g[44] = uint32(to.x)
}

func (f pursuitFrame) followStep(r reader) (mapTile, bool) {
	d := pursuitDistance(f.from, f.goal)
	if f.role != follower || d < 2 || d > 24 || !f.contains(f.from) || !f.contains(f.goal) || f.scene.blocked(f.goal) {
		return mapTile{}, false
	}
	route := pursuitRoute{}
	path := route.shortest(f, r.pursuitDistances(f, int(d)+12))
	if len(path) < 3 || !f.from.cardinalNeighbor(path[1]) || !r.pursuitFloor(f, path[1]) {
		return mapTile{}, false
	}
	return path[1], true
}
