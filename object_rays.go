package main

const (
	objectShot      = 0x55c174
	objectAmmo      = 0x55abfd
	objectArea      = 0x52a7c0
	areaNext        = 0x52a8d3
	objectRelay     = 0x4bcf87
	relayNext       = 0x4bcfa3
	objectFlight    = 0x51804c
	objectFlightAlt = 0x518242
	objectCast      = 0x529c34
	castCleanup     = 0x52b885
	objectEffect    = 0x521ac7
	effectCleanup   = 0x529a54
)

func barrierSkip(id, pc uint32) bool {
	return id == objectArea && pc == areaNext || id == objectPathStep && pc == objectPathDone || id == objectRelay && pc == relayNext || id == objectCast && pc == castCleanup || id == objectEffect && pc == effectCleanup
}

func (s *objectScene) intercept(from, to mapTile) bool {
	bounds := pursuitKey{width: s.width, height: s.height}
	return from != to && bounds.contains(from) && bounds.contains(to) && (s.blocked(to) || !clearSegment(from, to, s.blocked))
}

func (p *playSession) rayCheck(r reader, s *objectScene, id uint32, g *[179]uint32) {
	if id == objectFlight || id == objectFlightAlt {
		if byte(g[44]) == 0 && s.blocked(mapTile{int32(g[40]), int32(g[39])}) && p.ownsPlayer(r) {
			g[44] |= 1
			p.barriers.projectiles++
		}
		return
	}
	if !valid(g[49]) {
		return
	}
	var from, to mapTile
	var dest uint32
	var signature string
	switch id {
	case objectShot, objectAmmo:
		p.physicalCheck(r, s, id, g)
		return
	case objectArea:
		// The native template loop has already rotated and translated this cell.
		// Use the caster origin for anchored patterns and the impact for splash.
		if !valid(g[45]) || (g[45]&^7)-g[49] != 0x33c || !valid(g[40]) {
			return
		}
		var args [24]byte
		if r(uintptr(g[45])+4, args[:]) != nil || spellSites[uintAt(args[:], 0)] != dispatch || uintAt(args[:], 4) != g[40] {
			return
		}
		anchor, e := r.word(uintptr(g[40]) + 0xc8)
		if e != nil {
			return
		}
		from = mapTile{field(args[:], 16), field(args[:], 20)}
		if anchor == 1 {
			from = mapTile{field(args[:], 8), field(args[:], 12)}
		}
		to = mapTile{int32(g[41]), int32(g[39])}
		dest, signature = areaNext, "\x83\x6c\x24\x48\x01\x0f\x89\xf6\xfd\xff"
	case objectRelay:
		// Already within native hearing range. Skip only this recipient.
		dx, dy := int32(g[40]), int32(g[39])
		if dx < -1024 || dx > 1024 || dy < -1024 || dy > 1024 || uint32(dx*dx+dy*dy) != g[42] || g[42] > g[44] {
			return
		}
		sender, e := r.word(uintptr(g[49]) + 12)
		var a [0x5c]byte
		if e != nil || !valid(sender) || r(uintptr(sender), a[:]) != nil || uintAt(a[:], 0) != monsterClass {
			return
		}
		from = mapTile{field(a[:], 0x54), field(a[:], 0x58)}
		to = mapTile{from.x - dx, from.y - dy}
		dest, signature = relayNext, "\x8d\x4c\x24\x10\xe8\xb4\xab\xf5\xff"
	case objectCast, objectEffect:
		// Both functions have aligned frames and established SEH records. Use
		// their own early exits only before any temporary objects are constructed.
		var args [24]byte
		if !valid(g[45]) || r(uintptr(g[45])+4, args[:]) != nil || !valid(uintAt(args[:], 4)) {
			return
		}
		caller := spellSites[uintAt(args[:], 0)]
		frame := (g[45] &^ 7) - g[49]
		if id == objectCast {
			if frame != 0x33c || caller != dispatch || uintAt(args[:], 4) != g[40] || g[44] == 0 || g[44] > 24 {
				return
			}
			// A direction marker behind cover must not cancel a caster-centered pattern.
			if g[44] == 24 {
				anchor, e := r.word(uintptr(g[40]) + 0xc8)
				if e != nil || anchor == 1 {
					return
				}
			}
			from = mapTile{field(args[:], 8), field(args[:], 12)}
			to = mapTile{field(args[:], 16), field(args[:], 20)}
			dest, signature = castCleanup, "\x8b\x8c\x24\x30\x03\x00\x00\x64\x89\x0d"
		} else {
			// These cells were checked from the template center.
			if pc := uintAt(args[:], 0); pc == 0x52a7de || pc == 0x52a8bb {
				return
			}
			if frame != 0xa84 || caller != applyEffect || uintAt(args[:], 4) != g[42] {
				return
			}
			caster := uintAt(args[:], 16)
			if _, ok := p.track.prev[caster]; !ok && caster != p.player {
				return
			}
			var pos [8]byte
			if !valid(caster) || r(uintptr(caster)+0x54, pos[:]) != nil {
				return
			}
			from = mapTile{field(pos[:], 0), field(pos[:], 4)}
			to = mapTile{field(args[:], 8), field(args[:], 12)}
			dest, signature = effectCleanup, "\x8b\x8c\x24\x78\x0a\x00\x00\x64\x89\x0d"
		}
	default:
		return
	}
	if !s.intercept(from, to) || !p.ownsPlayer(r) {
		return
	}
	var code [10]byte
	if r(uintptr(dest), code[:len(signature)]) != nil || string(code[:len(signature)]) != signature {
		return
	}
	g[46] = dest
	if id == objectArea {
		p.barriers.area++
		return
	}
	if id == objectRelay {
		p.barriers.alerts++
		return
	}
	if id == objectCast && g[44] == 1 {
		p.barriers.projectiles++
	} else {
		p.barriers.spells++
	}
	g[44] = 0
}

// Both successors immediately replace the arithmetic flags with another CMP.
// A zoo queries this tile predicate hundreds of times per turn. Keep its
// breakpoint armed and avoid the second debugger round trip on this build.
func fastWalk(r reader, id uint32) bool {
	if id == objectGroundCheck {
		var code [8]byte
		var taken [4]byte
		return r(objectGroundCheck, code[:]) == nil && string(code[:]) == "\xcc\xf9\x01\x74\x5c\x80\xf9\x06" &&
			r(0x486468, taken[:]) == nil && string(taken[:]) == "\x83\x78\x28\x00"
	}
	if id != storageWalk {
		return false
	}
	var code [8]byte
	var taken [4]byte
	return r(storageWalk, code[:]) == nil && string(code[:]) == "\xcc\xf9\x01\x74\x22\x80\xf9\x06" &&
		r(0x486219, taken[:]) == nil && string(taken[:]) == "\x80\x7d\x14\x00"
}

func walkBranch(id uint32, cl byte) uint32 {
	if id == objectGroundCheck && cl == 1 {
		return 0x486468
	}
	if cl == 1 {
		return 0x486219
	}
	return id + 5
}

// Reject the attempt through the ordinary invalid-target branch before
// damage, ammo consumption or attack-triggered spells can run.
func (p *playSession) physicalCheck(r reader, s *objectScene, id uint32, g *[179]uint32) {
	var pos [8]byte
	if !valid(p.player) || r(uintptr(p.player)+0x54, pos[:]) != nil {
		return
	}
	from := mapTile{field(pos[:], 0), field(pos[:], 4)}
	var to mapTile
	switch id {
	case objectAmmo:
		if g[44] != 5 && g[44] != 6 || !valid(g[43]) || r(uintptr(g[49])+0x78, pos[:]) != nil {
			return
		}
		kind, e := r.word(uintptr(g[43]) + 0x2ac)
		if e != nil || kind != g[44] {
			return
		}
		to = mapTile{field(pos[:], 0), field(pos[:], 4)}
	case objectShot:
		if g[44] == 0 || g[41] != p.player || !valid(g[40]) || !valid(g[45]) || (g[45]&^7)-g[49] != 0x7c {
			return
		}
		var args [8]byte
		if r(uintptr(g[45])+8, args[:]) != nil || uintAt(args[:], 0) != g[40] || uintAt(args[:], 4) != p.player {
			return
		}
		if !valid(g[39]) {
			return
		}
		def, e := r.word(uintptr(g[39]) + 0x204)
		if e != nil || !valid(def) {
			return
		}
		kind, e := r.word(uintptr(def) + 0x2ac)
		if e != nil || kind != 5 && kind != 6 {
			return
		}
		class, e := r.word(uintptr(g[40]))
		if e != nil || class != monsterClass || r(uintptr(g[40])+0x54, pos[:]) != nil {
			return
		}
		to = mapTile{field(pos[:], 0), field(pos[:], 4)}
	default:
		return
	}
	if s.intercept(from, to) && p.ownsPlayer(r) {
		g[44] = 0
		p.barriers.physical++
	}
}

// Native sight tests AH & 5 and rejects odd parity. Both branches overwrite
// the flags before using them, on multiplication or XOR respectively.
func fastSight(r reader, id uint32) bool {
	if id != objectSightCheck {
		return false
	}
	var code [23]byte
	var end [5]byte
	return r(objectSightCheck, code[:]) == nil && string(code[:]) == "\xcc\xc4\x05\x0f\x8b\xf5\x00\x00\x00\x8b\x0d\xe8\x52\x60\x00\x8b\x41\x54\x0f\xaf\x44\x24\x14" &&
		r(0x4baaee, end[:]) == nil && string(end[:]) == "\x5f\x5d\x5b\x33\xc0"
}
func sightBranch(ax uint32) uint32 {
	if bits := ax & 0x500; bits == 0x100 || bits == 0x400 {
		return 0x4baaee
	}
	return 0x4ba9f9
}
