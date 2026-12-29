package main

import "fmt"

// Player +0x614 points to a tree sentinel. Its parent is the root.
// Only accept members that also carry the player-summon marker.
func (r reader) companions(player uint32, actors []actor) (map[uint32]bool, bool) {
	var h, end [8]byte
	if r(uintptr(player)+0x614, h[:]) != nil {
		return nil, false
	}
	head, count := uintAt(h[:], 0), uintAt(h[:], 4)
	if !valid(head) || count > uint32(len(actors)) || count > maxActors {
		return nil, false
	}
	root, e := r.word(uintptr(head) + 4)
	if e != nil {
		return nil, false
	}
	allowed := map[uint32]bool{}
	for _, a := range actors {
		if a.kind == monsterClass && !a.Dead {
			allowed[a.ptr] = true
		}
	}
	members := map[uint32]bool{}
	type edge struct{ node, parent uint32 }
	stack := []edge{{root, head}}
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if cur.node == head {
			continue
		}
		var b [16]byte
		if !valid(cur.node) || len(members) >= int(count) || r(uintptr(cur.node), b[:]) != nil || uintAt(b[:], 4) != cur.parent {
			return nil, false
		}
		ptr := uintAt(b[:], 12)
		if !allowed[ptr] || members[ptr] {
			return nil, false
		}
		flag, e := r.word(uintptr(ptr) + 0x474)
		if e != nil || flag != 1 {
			return nil, false
		}
		members[ptr] = true
		stack = append(stack, edge{uintAt(b[:], 0), cur.node}, edge{uintAt(b[:], 8), cur.node})
	}
	again, e := r.word(uintptr(head) + 4)
	if e != nil || again != root || len(members) != int(count) || r(uintptr(player)+0x614, end[:]) != nil || h != end {
		return nil, false
	}
	return members, true
}

func (r reader) relationships(s *roster) {
	members, ok := r.companions(s.player, s.actors)
	for i, a := range s.actors {
		if a.Dead || a.kind != monsterClass {
			continue
		}
		if ok && members[a.ptr] {
			s.actors[i].owner = "player"
		}
		// AI focus may change during the same tick as damage.
		if p, e := r.word(uintptr(a.ptr) + 0x3d8); e == nil && valid(p) && p != a.ptr {
			s.actors[i].focus = p
		}
	}
}

func focusID(a actor, now map[uint32]tracked) string {
	if target, ok := now[a.focus]; ok && a.focus != 0 && !target.Dead {
		return fmt.Sprint(target.id)
	}
	return ""
}
