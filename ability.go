package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	rt "github.com/arnodel/golua/runtime"
)

// A Lua callback prepares a bounded action in advance. Only values go to the
// game thread. The engine supplies the actual click and consumes the turn.
type ability struct {
	name, description, icon string
	enabled                 bool
	charges, capacity       int32
	cmd                     modCommand
}

const (
	abilitiesPerMod = 6
	slotsPerPage    = 9
	spellSlots      = 3 * slotsPerPage
)

type abilityView struct {
	frame   *gameFrame
	entries []ability
}
type abilityLink struct{ latest atomic.Pointer[abilityView] }

// Game tooltip text goes through the old single-byte font and formatting
// functions. Keep it short, printable and free of format directives.
func abilityText(s string, max int) bool {
	return plain(s, max) && strings.IndexFunc(s, func(r rune) bool { return r < ' ' || r > '~' || r == '%' }) < 0
}

func (a ability) samePower(b ability) bool {
	return a.name == b.name && a.icon == b.icon && a.cmd.mod == b.cmd.mod &&
		a.cmd.ability == b.cmd.ability && a.cmd.action == b.cmd.action && a.cmd.spell == b.cmd.spell
}

// Only update declarations made on session.start. A selected slot cannot
// silently turn into a different power, even after a Lua VM recycle.
func (m *luaMod) editAbility(c *rt.GoCont) error {
	if !slices.Contains(m.pkg.Permissions, "ui.hotbar") {
		return errors.New("dse.ui.ability requires ui.hotbar permission")
	}
	cb := m.current
	cb.uiEdits++
	if cb.uiEdits > 12 {
		return errors.New("too many interface updates in one event")
	}
	id, err := c.StringArg(0)
	if err != nil || !dataKey.MatchString(id) {
		return errors.New("invalid ability ID")
	}
	spec, ok := c.Arg(1).TryTable()
	if !ok {
		return errors.New("expected an ability table")
	}
	a, err := parseAbility(m.pkg.manifest, id, spec)
	if err != nil {
		return fmt.Errorf("ability %s: %w", id, err)
	}
	i := slices.IndexFunc(cb.abilities, func(v ability) bool { return v.cmd.ability == id })
	if i < 0 {
		if cb.event != "session.start" {
			return errors.New("declare abilities during session.start")
		}
		if len(cb.abilities) >= abilitiesPerMod {
			return errors.New("at most six abilities per mod")
		}
		cb.abilities = append(cb.abilities, a)
	} else {
		if !a.samePower(cb.abilities[i]) {
			return errors.New("ability name, icon, action and spell or item must stay the same")
		}
		cb.abilities[i] = a
	}
	return nil
}

func parseAbility(m manifest, id string, t *rt.Table) (ability, error) {
	var a ability
	var err error
	read := func(field string) rt.Value { return t.Get(rt.StringValue(field)) }
	text := func(field string, max int) string {
		s, ok := read(field).TryString()
		if !ok || !abilityText(s, max) {
			if err == nil {
				err = fmt.Errorf("expected plain ASCII %s, up to %d characters, without %%", field, max)
			}
			return ""
		}
		return strings.Clone(s)
	}
	integer := func(field string, lo, hi int32) int32 {
		v, ok := read(field).TryInt()
		if !ok || v < int64(lo) || v > int64(hi) {
			if err == nil {
				err = fmt.Errorf("expected %s between %d and %d", field, lo, hi)
			}
			return 0
		}
		return int32(v)
	}
	a.name = text("name", 30)
	a.description = text("description", 190)
	a.icon = text("icon", 18)
	a.cmd = modCommand{mod: m.ID, ability: strings.Clone(id), action: text("action", 20)}
	if err != nil {
		return ability{}, err
	}
	if !knownGlyph(a.icon) {
		return ability{}, errors.New("unknown ability icon")
	}
	var ok bool
	a.enabled, ok = read("enabled").TryBool()
	if !ok {
		return ability{}, errors.New("expected enabled to be a boolean")
	}
	if !read("charges").IsNil() || !read("capacity").IsNil() {
		a.capacity = integer("capacity", 1, 6)
		a.charges = integer("charges", 0, a.capacity)
	}
	keys := []string{"name", "description", "icon", "enabled", "charges", "capacity", "action"}
	switch a.cmd.action {
	case "shield":
		keys = append(keys, "amount", "turns")
		a.cmd.amount = integer("amount", 1, 10)
		a.cmd.duration = integer("turns", 1, 20)
	case "cast_self", "cast_at", "cast_tile":
		keys = append(keys, "spell")
		a.cmd.spell = text("spell", 128)
		if a.cmd.action == "cast_tile" {
			a.cmd.spell = tilePrefix + a.cmd.spell
		}
		if a.cmd.action == "cast_at" {
			keys = append(keys, "actor_id")
			a.cmd.spell = targetPrefix + a.cmd.spell
			if !read("actor_id").IsNil() {
				a.cmd.id = int(integer("actor_id", 1, 0x7fffffff))
			}
		}
	case "drop_item":
		keys = append(keys, "item")
		a.cmd.spell = giftPrefix + text("item", 128)
	case "heal", "restore_mana", "adjust_gold":
		keys = append(keys, "amount")
		a.cmd.amount = integer("amount", -1000000, 1000000)
	default:
		return ability{}, errors.New("unsupported hotbar action")
	}
	if err != nil {
		return ability{}, err
	}
	// Inspect only a bounded number of raw fields. No Lua callbacks or
	// conversions are invoked for values in this table.
	for k := rt.NilValue; ; {
		key, _, ok := t.Next(k)
		if !ok {
			return ability{}, errors.New("invalid ability table")
		}
		if key.IsNil() {
			break
		}
		s, ok := key.TryString()
		if !ok || !slices.Contains(keys, s) {
			return ability{}, errors.New("unknown or inapplicable ability field")
		}
		k = key
	}
	check := a.cmd
	// A cursor target can only be resolved when the user casts. Validate
	// the declared permission and spell name now, then the actual ID later.
	if check.action == "cast_at" && check.id == 0 {
		check.id = 1
	}
	if !check.allowed() {
		return ability{}, errors.New("invalid ability arguments")
	}
	if !m.permits(check) {
		return ability{}, errors.New("undeclared ability action, spell or item")
	}
	return a, nil
}

func (a ability) command(f *gameFrame, at mapTile) (modCommand, string) {
	if !a.enabled || f == nil {
		return modCommand{}, "disabled"
	}
	q := a.cmd
	switch q.action {
	case "cast_tile":
		q.tile = at
	case "cast_at":
		id := 0
		for _, actor := range f.actors {
			if actor.X != at.x || actor.Y != at.y || actor.Dead || actor.HP < 1 || actor.kind != monsterClass {
				continue
			}
			if id != 0 {
				return modCommand{}, "ambiguous_target"
			}
			id = actor.id
		}
		if id == 0 || q.id != 0 && id != q.id {
			return modCommand{}, "wrong_target"
		}
		q.id = id
	}
	if why := f.accepts(q); why != "" {
		return modCommand{}, why
	}
	return q, ""
}

// Used only for the preview and availability. A live cast always resolves
// its own coordinates through command, including actor identity checks.
func (a ability) sample(f *gameFrame) (modCommand, bool) {
	if f == nil || !a.enabled {
		return modCommand{}, false
	}
	var t mapTile
	switch a.cmd.action {
	case "cast_tile":
		if len(f.tiles) == 0 {
			return modCommand{}, false
		}
		t = f.tiles[0]
	case "cast_at":
		for _, v := range f.actors {
			if a.cmd.id != 0 && a.cmd.id != v.id {
				continue
			}
			if v.kind != monsterClass || v.Dead || v.HP < 1 || !withinCastRange(f.v, v.actor) {
				continue
			}
			t = mapTile{v.X, v.Y}
			break
		}
	}
	c, why := a.command(f, t)
	return c, why == ""
}
func (h *scriptHost) abilities(f *gameFrame) *abilityView {
	v := &abilityView{frame: f}
	for _, m := range h.mods {
		if m.r == nil {
			continue
		}
		for _, a := range m.abilities {
			_, a.enabled = a.sample(f)
			v.entries = append(v.entries, a)
		}
	}
	return v
}
