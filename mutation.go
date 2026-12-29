package main

import (
	"errors"
	"fmt"
	"strings"
)

// Only plain values cross the scripting boundary. The host binds an actor ID
// to an observed record and confirms that record again at the turn stop.
type modCommand struct {
	tile                 mapTile
	mod, action, ability string
	amount, duration     int32
	id                   int
	index                int
	spell                string
}

func (c modCommand) allowed() bool {
	switch c.action {
	case "guard_monster":
		return c.id > 0 && c.amount > 0 && c.duration >= 1 && c.duration <= 50
	case "shield":
		return c.amount >= 1 && c.amount <= 10 && c.duration >= 1 && c.duration <= 20
	case "adjust_monster_hp":
		return c.id > 0 && c.amount != 0 && c.amount >= -10 && c.amount <= 10
	case "adjust_stack":
		return c.index >= 0 && c.index < 57 && (c.amount == 1 || c.amount == -1)
	case "cast_tile":
		return c.tile.x >= 0 && c.tile.y >= 0 && strings.HasPrefix(c.spell, tilePrefix) && len(c.spell) > len(tilePrefix) && len(c.spell) <= 128
	case "cast_at":
		return c.id > 0 && strings.HasPrefix(c.spell, targetPrefix) && len(c.spell) > len(targetPrefix) && len(c.spell) <= 128
	case "cast_self", "drop_item":
		return len(c.spell) > 0 && len(c.spell) <= 128 && c.spell != linkName && c.spell != pulseName
	default:
		return (actionRequest{Action: c.action, Amount: c.amount}).allowed()
	}
}

func (c modCommand) resource() string {
	switch c.action {
	case "adjust_monster_hp", "guard_monster":
		return fmt.Sprintf("actor/%d", c.id)
	case "adjust_stack":
		return fmt.Sprintf("item/%d", c.index)
	case "cast_self", "drop_item", "cast_at", "cast_tile":
		return "spell"
	}
	return c.action
}

type mutation struct {
	at            uintptr
	before, after int32
}

func (m mutation) apply(r reader, write statWriter) (string, error) {
	if m.at < 0x10000 || m.at > 0xfffffff8 || m.at%4 != 0 || m.before == m.after {
		return "invalid_target", nil
	}
	previous, err := r.word(m.at)
	if err != nil || int32(previous) != m.before {
		return "value_changed", nil
	}
	err = write(m.at, m.after)
	now, e := r.word(m.at)
	if err != nil || e != nil || int32(now) != m.after {
		return "unconfirmed", errors.Join(errors.New("change unconfirmed, inspect the game before saving"), err, e)
	}
	return "", nil
}

// This is a nonlethal HP correction. It never performs an attack, modifies
// a death flag, awards XP or writes to a shopkeeper.
func (r reader) verifiedMonster(old tracked, tr *tracker, w worldView, v state) (actor, string) {
	if old.id <= 0 || old.kind != monsterClass || old.Dead || old.HP <= 0 || !valid(old.ptr) || !valid(old.def) || tr == nil || tr.player != w.player || tr.world != w.area || tr.depth != w.depth {
		return actor{}, "invalid_actor"
	}
	live, ok := tr.prev[old.ptr]
	if !ok || live.id != old.id || live.def != old.def || live.kind != old.kind || live.Dead || live.Name != old.Name {
		return actor{}, "actor_changed"
	}
	list, e := r.list(w.area)
	if e != nil {
		return actor{}, "unstable_roster"
	}
	seen := 0
	for _, a := range list {
		if a == old.ptr {
			seen++
		}
	}
	if seen != 1 {
		return actor{}, "lost_actor"
	}
	a, e := r.actorFields(old.ptr, v, true)
	if e != nil || a.kind != old.kind || a.def != old.def || a.Dead || a.HP < 1 || a.HP > a.Max || a.Max != old.Max {
		return actor{}, "actor_changed"
	}
	var b [24]byte
	if r(uintptr(a.def)+0x48, b[:]) != nil {
		return actor{}, "actor_changed"
	}
	name, e := r.name(b[:])
	if e != nil || name == "" || name != old.Name {
		return actor{}, "actor_changed"
	}
	return a, ""
}

func (r reader) monsterChange(c modCommand, old tracked, tr *tracker, w worldView, v state) (mutation, string) {
	if c.action != "adjust_monster_hp" || !c.allowed() || old.id != c.id {
		return mutation{}, "invalid_actor"
	}
	a, why := r.verifiedMonster(old, tr, w, v)
	if why != "" {
		return mutation{}, why
	}
	next := int32(max(int64(1), min(int64(a.Max), int64(a.HP)+int64(c.amount))))
	if next == a.HP {
		return mutation{}, "no_capacity"
	}
	return mutation{uintptr(a.ptr) + 0x12c, a.HP, next}, ""
}

const giftPrefix = "DSE Gift - "
const foodClass = 0x5b4d44

func slotIndex(container string, slot int) int {
	switch {
	case container == "belt" && slot >= 1 && slot <= 9:
		return slot - 1
	case container == "backpack" && slot >= 1 && slot <= 48:
		return slot + 8
	}
	return -1
}

// A previously stacked food is evidence of stackability. Never clone an
// object or allocate/delete a slot. The game's XML spawn effect handles drops.
func (r reader) stackChange(c modCommand, old, w worldView) (mutation, string) {
	if c.action != "adjust_stack" || !c.allowed() || old.player != w.player || old.area != w.area || old.depth != w.depth {
		return mutation{}, "invalid_slot"
	}
	idx := c.index
	it := old.slots[idx]
	ptr := old.itemPointers[idx]
	if !valid(ptr) || ptr != w.itemPointers[idx] || w.slots[idx] != it {
		return mutation{}, "item_changed"
	}
	if it.Kind != 5 || it.Count < 2 || it.Count > 99 || it.Count+c.amount > 99 {
		return mutation{}, "not_eligible"
	}
	for i, p := range w.itemPointers {
		if i != idx && p == ptr {
			return mutation{}, "ambiguous_item"
		}
	}
	kind, e := r.word(uintptr(ptr))
	if e != nil || kind != foodClass {
		return mutation{}, "unsupported_item"
	}
	at := uintptr(0x604de8 + 4*(idx-9))
	if idx < 9 {
		at = uintptr(w.player) + 0x640 + uintptr(idx*4)
	}
	q, e := r.word(at)
	if e != nil || q != ptr {
		return mutation{}, "item_changed"
	}
	var pair [8]byte
	if r(uintptr(ptr)+0x90, pair[:]) != nil || uintAt(pair[:], 0) != it.Kind || uintAt(pair[:], 4) != it.Subtype {
		return mutation{}, "item_changed"
	}
	return mutation{uintptr(ptr) + 0xe8, it.Count, it.Count + c.amount}, ""
}
