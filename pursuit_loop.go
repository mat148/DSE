package main

// Keep only consecutive one-tile moves in this chase. A pair includes the
// player's move this turn and the monster's position before its own move.
type pursuitPair struct{ monster, hero mapTile }

const maxPursuitLap = 32

// A player revisiting a tile is insufficient. Both actors must return to
// the same pair of tiles, having traversed the same simple circuit in the
// same direction at a constant gap. A switchback or a corridor won't match.
func (r *pursuitRoute) circuit(f pursuitFrame) []mapTile {
	now := pursuitPair{f.from, f.goal}
	for i, seen := range r.trail {
		if seen.hero != now.hero {
			continue
		}
		lap := r.trail[i:]
		r.trail = nil
		if seen != now || len(lap) < 8 {
			break
		}
		for j, p := range lap {
			if p.hero != now.monster {
				continue
			}
			// The player is j steps from the monster on this circuit.
			// Require that the other way is the route we keep following.
			for k, q := range lap {
				if q.monster != lap[(k+j)%len(lap)].hero {
					return nil
				}
			}
			if j < len(lap)-j || len(lap)-j != len(r.steps) {
				return nil
			}
			// Only break an actual tail chase. Never overrule a shortcut
			// that the monster has already started taking.
			for k, t := range r.steps {
				if t != lap[j+k].hero {
					return nil
				}
			}
			if !lap[len(lap)-1].hero.cardinalNeighbor(f.goal) {
				return nil
			}
			cut := make([]mapTile, j+1)
			for k := range cut {
				cut[k] = lap[j-k].hero
			}
			return cut
		}
		break
	}
	if len(r.trail) == maxPursuitLap {
		r.trail = r.trail[1:]
	}
	r.trail = append(r.trail, now)
	return nil
}
