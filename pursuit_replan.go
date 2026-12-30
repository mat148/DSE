package main

// Only an already active ground pursuit can get here. Moving the goal one
// square adds at most one edge to the old route. If that bound no longer
// suffices (e.g. a door closed), leave the new decision to Dredmor.
const maxPursuitSide = 64

func pursuitDistance(a, b mapTile) int32 {
	return max(a.x, b.x) - min(a.x, b.x) + max(a.y, b.y) - min(a.y, b.y)
}

func pursuitNeighbors(t mapTile) [4]mapTile {
	return [4]mapTile{{t.x, t.y - 1}, {t.x + 1, t.y}, {t.x, t.y + 1}, {t.x - 1, t.y}}
}

// A cardinal walk leaving the endpoints' bounding box must spend two
// steps per square outside it. This window contains every route within
// budget, including shortcuts on the opposite side of a wall. Never use
// a partial window to pick a direction.
func (read reader) pursuitDistances(f pursuitFrame, budget int) map[mapTile]int {
	direct := pursuitDistance(f.from, f.goal)
	if budget < int(direct) || budget >= maxPursuitPoints || !f.contains(f.from) || !f.contains(f.goal) ||
		!valid(f.tiles) || uint64(f.tiles)+56*uint64(f.width)*uint64(f.height) > 1<<32 {
		return nil
	}
	pad := (int32(budget) - direct) / 2
	left, right := max(0, min(f.from.x, f.goal.x)-pad), min(f.width-1, max(f.from.x, f.goal.x)+pad)
	top, bottom := max(0, min(f.from.y, f.goal.y)-pad), min(f.height-1, max(f.from.y, f.goal.y)+pad)
	if right-left >= maxPursuitSide || bottom-top >= maxPursuitSide {
		return nil
	}

	// One bounded read per row. Missing keys are walls, zero is unvisited
	// floor and positive values count points to the player, inclusive.
	dist := make(map[mapTile]int, (right-left+1)*(bottom-top+1))
	// Native furniture can occupy ordinary floor. Keep list headers only
	// for populated follower tiles and inspect only candidate paths.
	var contents map[mapTile]floorContents
	tail := int32(8)
	if f.role == follower {
		contents = make(map[mapTile]floorContents)
		tail = 44
	}
	row := make([]byte, (right-left)*56+tail)
	for y := top; y <= bottom; y++ {
		at := uintptr(f.tiles) + 56*uintptr(y*f.width+left)
		if read(at, row) != nil {
			return nil
		}
		for x := left; x <= right; x++ {
			cell, t := row[(x-left)*56:], (mapTile{x, y})
			if f.walkable(cell) && !f.scene.blocked(t) {
				dist[t] = 0
				if contents != nil && t != f.from && t != f.goal && uintAt(cell, 40) != 0 {
					contents[t] = floorContents{uintAt(cell, 36), uintAt(cell, 40)}
				}
			}
		}
	}
	for _, a := range f.actors {
		if a.ptr != f.ptr && !a.Dead {
			delete(dist, mapTile{a.X, a.Y})
		}
	}

	// Validate only the proposed route. Large piles elsewhere in the room
	// must not exhaust the follower's per-decision read budget. Each retry
	// removes at least one blocked tile. Never reuse a check across turns.
	queue := make([]mapTile, 1, len(dist)+1)
	linksLeft := uint32(64)
	for fillPursuitDistances(f, budget, dist, queue) {
		if len(contents) == 0 {
			return dist
		}
		blocked := false
		for _, t := range (pursuitRoute{}).shortest(f, dist) {
			list, present := contents[t]
			if !present {
				continue
			}
			if list.count > linksLeft {
				return nil
			}
			linksLeft -= list.count
			clear, ok := list.passable(read)
			if !ok {
				return nil
			}
			delete(contents, t)
			if !clear {
				delete(dist, t)
				blocked = true
				break
			}
		}
		if !blocked {
			return dist
		}
		for t := range dist {
			dist[t] = 0
		}
	}
	return nil
}

func fillPursuitDistances(f pursuitFrame, budget int, dist map[mapTile]int, queue []mapTile) bool {
	// Reverse breadth-first search gives exact distances for equal-cost
	// cardinal steps. The player is a terminal, never a requested step.
	dist[f.goal] = 1
	queue = queue[:1]
	queue[0] = f.goal
	for head := 0; head < len(queue); head++ {
		t := queue[head]
		d := dist[t]
		if d > budget {
			break
		}
		for _, u := range pursuitNeighbors(t) {
			if n, floor := dist[u]; floor && n == 0 {
				dist[u] = d + 1
				if u == f.from {
					return true
				}
				queue = append(queue, u)
			}
		}
	}
	return false
}

// Keep the old direction on ties. At a fork, only follow the old path
// if it still makes one square of progress toward the current player.
func (r pursuitRoute) shortest(f pursuitFrame, dist map[mapTile]int) []mapTile {
	n := dist[f.from]
	if n < 3 {
		return nil
	}
	path := make([]mapTile, n)
	path[0] = f.from
	for i := 1; i < n; i++ {
		prev := path[i-1]
		if i < len(r.steps) && prev.cardinalNeighbor(r.steps[i]) && dist[r.steps[i]] == n-i {
			path[i] = r.steps[i]
			continue
		}
		for _, t := range pursuitNeighbors(prev) {
			if dist[t] == n-i {
				path[i] = t
				break
			}
		}
	}
	return path
}

// A proven lap allows a brief exception to pure shortest-path pursuit.
// Retest the full reverse leg and the player's actual direction every turn.
// As soon as this leg is shortest, normal replanning takes over. A stop,
// deviation or new obstruction cancels the prediction immediately.
func (r *pursuitRoute) replan(f pursuitFrame, read reader, intercept bool) []mapTile {
	s := r.steps
	var cut []mapTile
	if intercept {
		if !r.cutting {
			cut = r.circuit(f)
		} else if f.goal == s[len(s)-2] {
			cut = s[:len(s)-1]
		}
	}
	starting := !r.cutting
	r.cutting = false
	dist := read.pursuitDistances(f, max(len(s), len(cut)-1))
	best := r.shortest(f, dist)
	if len(best) == 0 || len(best) > len(s)+1 {
		return nil
	}
	if len(cut) < len(best) || (starting && (len(best) != len(s)+1 || best[1] != s[1])) {
		return best
	}
	for _, t := range cut {
		if _, clear := dist[t]; !clear {
			return best
		}
	}
	r.cutting = len(cut) > len(best)
	return cut
}

// Dredmor checks this per-instance field on every tile occupant during
// follower movement. The same fixture can change solidity without changing
// class. Read it afresh, including for content supplied by other mods.
const movementBlockOffset = 0x40

type floorContents struct{ root, count uint32 }

// Invalid or changing lists abort the override and leave movement to the game.
func (c floorContents) passable(read reader) (clear, ok bool) {
	var head [8]byte
	if !valid(c.root) || read(uintptr(c.root), head[:]) != nil {
		return false, false
	}
	at, prev := uintAt(head[:], 0), c.root
	clear = true
	for range c.count {
		var link [12]byte
		if !valid(at) || at == c.root || read(uintptr(at), link[:]) != nil || uintAt(link[:], 4) != prev {
			return false, false
		}
		obj := uintAt(link[:], 8)
		if !valid(obj) {
			return false, false
		}
		var object [movementBlockOffset + 4]byte
		if read(uintptr(obj), object[:]) != nil || !valid(uintAt(object[:], 0)) {
			return false, false
		}
		if uintAt(object[:], movementBlockOffset) != 0 {
			clear = false
		}
		prev, at = at, uintAt(link[:], 0)
	}
	return clear, at == c.root && prev == uintAt(head[:], 4)
}
