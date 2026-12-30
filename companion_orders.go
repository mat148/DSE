package main

import (
	"image"
	"sort"
	"sync/atomic"
)

const (
	companionPermission = "companion.orders"
	companionStart      = 0x4bc9a2
	companionCandidate  = 0x4bcb29
)

type stance uint8

const (
	aggressive stance = iota
	defensive
	passive
)

type companionRule struct {
	mode    stance
	markers bool
	stopped atomic.Bool
}

func (c *companionRule) active() bool { return c != nil && !c.stopped.Load() }
func (c *companionRule) stop() {
	if c != nil {
		c.stopped.Store(true)
	}
}
func (c *companionRule) same(b *companionRule) bool {
	if c == nil || b == nil {
		return c == b
	}
	return c.mode == b.mode && c.markers == b.markers
}

type companionOrder struct {
	picture            image.Image
	sampled            bool
	mode               stance
	target, attempts   int
	returning, engaged bool
}

func (o *companionOrder) recall() {
	o.attempts = 0
	o.target = 0
	o.returning = true
	o.engaged = false
}
func (o *companionOrder) command(id int) {
	o.attempts = 0
	o.target = id
	o.returning = false
	o.engaged = false
}
func (o *companionOrder) allow(id int, alert bool) bool {
	if o.mode == passive || o.returning || id <= 0 {
		return false
	}
	if o.target != 0 {
		return o.target == id
	}
	return o.mode == aggressive || (o.mode == defensive && alert)
}

// Give a direct order two native decisions to acquire the marked monster.
// If it escapes or dies, regroup instead of suppressing all future targets.
func (o *companionOrder) advance(hasFocus, targetAlive, beside bool) {
	if o.target != 0 && !hasFocus {
		o.attempts++
	}
	if o.target != 0 && (!targetAlive || o.attempts > 2) || o.engaged && !hasFocus {
		o.recall()
	}
	if o.returning && beside {
		o.returning = false
	}
}

type companionTeam struct {
	orders                  map[int]*companionOrder
	selected, offset, hover int
	cursor                  image.Point
	held                    byte
	deciding                uint32
	initial                 companionOrder
}

func (s *companionTeam) sync(roster map[uint32]tracked, initial stance) []tracked {
	if s.orders == nil {
		s.orders = map[int]*companionOrder{}
	}
	var list []tracked
	for _, a := range roster {
		if a.owner != "player" || a.Dead || a.HP <= 0 || a.id <= 0 || a.kind != monsterClass {
			continue
		}
		if s.orders[a.id] == nil {
			s.orders[a.id] = &companionOrder{mode: initial}
		}
		list = append(list, a)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].id < list[j].id })
	for id := range s.orders {
		found := false
		for _, a := range list {
			if a.id == id {
				found = true
				break
			}
		}
		if !found {
			delete(s.orders, id)
			if s.selected == id {
				s.selected = 0
			}
		}
	}
	return list
}
