package main

import (
	"fmt"
	"image"
	"slices"
	"sort"
)

const alphaVersion = "0.39.1-alpha.1"
const modAPI = 1

type manifest struct {
	Repository   string   `json:"repository,omitempty"`
	PNGs         []string `json:"pngs,omitempty"`
	API          int      `json:"api"`
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description,omitempty"`
	Author       string   `json:"author,omitempty"`
	Permissions  []string `json:"permissions,omitempty"`
	TileSpells   []string `json:"tile_spells,omitempty"`
	TargetSpells []string `json:"target_spells,omitempty"`
	SelfSpells   []string `json:"self_spells,omitempty"`
	Drops        []string `json:"drops,omitempty"`
}
type modPackage struct {
	content contentSet
	artwork map[string]image.Image
	manifest
	source           []byte
	path, digest     string
	allowRandomPeace bool // Snapshot of the launcher preference, never a manifest field.
}

func (m manifest) spells() []string {
	names := slices.Clone(m.SelfSpells)
	for _, name := range m.TileSpells {
		names = append(names, tilePrefix+name)
	}
	for _, name := range m.TargetSpells {
		names = append(names, targetPrefix+name)
	}
	for _, name := range m.Drops {
		names = append(names, giftPrefix+name)
	}
	return names
}

var permissions = map[string]string{
	"adjust_gold": "player.gold", "heal": "player.health", "shield": "player.shield", "restore_mana": "player.mana",
	"guard_monster": "monster.guard", "adjust_monster_hp": "monster.health", "adjust_stack": "inventory.stack",
	"cast_tile": "spell.tile", "cast_at": "spell.target", "cast_self": "spell.self", "drop_item": "item.drop",
}

func (m manifest) permits(c modCommand) bool {
	if c.ability != "" && !slices.Contains(m.Permissions, "ui.hotbar") {
		return false
	}
	if !c.allowed() || !slices.Contains(m.Permissions, permissions[c.action]) {
		return false
	}
	switch c.action {
	case "cast_tile":
		return slices.ContainsFunc(m.TileSpells, func(k string) bool { return c.spell == tilePrefix+k })
	case "cast_at":
		return slices.ContainsFunc(m.TargetSpells, func(k string) bool { return c.spell == targetPrefix+k })
	case "cast_self":
		return slices.Contains(m.SelfSpells, c.spell)
	case "drop_item":
		return slices.ContainsFunc(m.Drops, func(k string) bool { return c.spell == giftPrefix+k })
	}
	return true
}

var eventNames = []string{
	"session.start", "session.stop", "world.snapshot", "capture.gap", "turn.advanced",
	"player.moved", "floor.changed", "inventory.changed", "equipment.changed", "status.changed", "gold.changed",
	"spell.dispatch", "spell.effect", "damage.applied", "damage.zero", "monster.death",
	"object.enter", "object.leave", "object.used", "monster.pursuit_step", "damage.prevented", "shield.ended", "monster.guard_ended", "ui.clicked", "ability.used", "link.ready", "link.lost", "action.result", "game.saved",
}

func permitsAction(event string) bool {
	switch event {
	case "object.enter", "object.leave", "object.used", "turn.advanced", "player.moved", "floor.changed", "inventory.changed", "equipment.changed", "status.changed", "gold.changed", "spell.dispatch", "spell.effect", "damage.applied", "damage.zero", "monster.death", "damage.prevented", "ui.clicked", "link.ready":
		return true
	}
	return false
}

// Immutable for the duration of all callbacks for one stable observation.
// Only explicit copies of documented fields are converted to Lua.
type gameFrame struct {
	sight   *sightWindow
	tiles   []mapTile
	guards  map[int]monsterGuard
	shield  *playerShield
	catalog itemCatalog
	ch      character
	w       worldView
	v       state
	actors  []tracked
	spells  map[string]bool
	linked  bool
}

func (f *gameFrame) player() object {
	v := f.v
	player := object{"name": f.ch.Name, "x": v.X, "y": v.Y, "floor": v.Depth + 1, "clock": v.Clock,
		"hp": v.HP, "max_hp": v.MaxHP, "mp": v.MP, "max_mp": v.MaxMP, "gold": v.Gold, "level": v.Level + 1,
		"xp": v.XP, "xp_total": v.Total, "next_xp": v.Next}
	if left := f.shield.left(v.Clock); left > 0 {
		player["shield"] = object{"strength": f.shield.strength, "turns_left": left, "mod_id": f.shield.mod}
	}
	return player
}
func (f *gameFrame) actor(id int) (tracked, bool) {
	i, ok := slices.BinarySearchFunc(f.actors, id, func(a tracked, b int) int { return a.id - b })
	if !ok {
		return tracked{}, false
	}
	return f.actors[i], true
}
func publicActor(a tracked) object {
	obj := object{"id": a.id, "name": a.Name, "display": a.Display, "x": a.X, "y": a.Y, "hp": a.HP, "max_hp": a.Max,
		"dead": a.Dead, "shopkeeper": a.kind == braxClass}
	if a.owner == "player" {
		obj["owner"] = "player"
	}
	return obj
}
func (f *gameFrame) describeActor(a tracked) object {
	o := publicActor(a)
	if g, ok := f.guards[a.id]; ok && g.left(f.v.Clock) > 0 {
		o["guard"] = object{"mod_id": g.mod, "threshold": g.threshold, "turns_left": g.left(f.v.Clock)}
	}
	return o
}
func (f *gameFrame) monsters() []object {
	out := make([]object, 0, len(f.actors))
	for _, a := range f.actors {
		if !a.Dead && a.kind == monsterClass {
			out = append(out, f.describeActor(a))
		}
	}
	return out
}
func (f *gameFrame) inventory() []object {
	var slots []object
	for i, it := range f.w.slots {
		if it.Count > 0 {
			row := slot(i)
			row["kind"] = int(it.Kind)
			row["subtype"] = int(it.Subtype)
			row["count"] = it.Count
			if name := f.catalog.describe(it.Kind, it.Subtype); name != "" {
				row["name"] = name
			}
			slots = append(slots, row)
		}
	}
	return slots
}
func (f *gameFrame) statuses() []object {
	var out []object
	for _, b := range f.w.buffs {
		out = append(out, object{"icon": b.Icon, "timer": b.Timer})
	}
	return out
}
func (f *gameFrame) accepts(c modCommand) string {
	if !c.allowed() {
		return "invalid_argument"
	}
	switch c.action {
	case "shield":
		if f.shield.left(f.v.Clock) > 0 {
			return "shield_active"
		}
	case "adjust_monster_hp", "guard_monster":
		a, ok := f.actor(c.id)
		if !ok || a.kind != monsterClass || a.Dead || a.HP <= 0 {
			return "invalid_actor"
		}
		if c.action == "guard_monster" {
			if _, ok := f.guards[c.id]; ok {
				return "guard_active"
			}
			if c.amount >= a.HP {
				return "threshold_reached"
			}
		}
	case "adjust_stack":
		it := f.w.slots[c.index]
		if it.Kind != 5 || it.Count < 2 || it.Count+c.amount > 99 {
			return "not_eligible"
		}
	case "cast_at", "cast_tile":
		if c.action == "cast_tile" {
			if !f.canPlace(c.tile) {
				return "tile_unavailable"
			}
		} else {
			a, ok := f.actor(c.id)
			if !ok || a.kind != monsterClass || a.Dead || a.HP < 1 {
				return "invalid_actor"
			}
			if !withinCastRange(f.v, a.actor) {
				return "out_of_range"
			}
		}
		fallthrough
	case "cast_self", "drop_item":
		if !f.linked {
			return "spell_unavailable"
		}
		if !f.spells[c.spell] {
			return "spell_unavailable"
		}
	}
	return ""
}

type modMessage struct{ id, text string }
type scriptOutput struct {
	uiChanged bool
	commands  []modCommand
	messages  []modMessage
}
type scriptHost struct {
	mods []*luaMod
	data saveData
}

func (h *scriptHost) start(pkgs []modPackage, data saveData) []modMessage {
	h.data = data
	var out []modMessage
	ordered := slices.Clone(pkgs)
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].ID < ordered[j].ID })
	for _, p := range ordered {
		m, e := loadScript(p)
		if e != nil {
			out = append(out, modMessage{p.ID, "Disabled for this session. " + e.Error()})
			continue
		}
		h.mods = append(h.mods, m)
		out = append(out, modMessage{p.ID, fmt.Sprintf("Loaded %s %s", p.Name, p.Version)})
	}
	return out
}
func (h *scriptHost) close() {
	for _, m := range h.mods {
		m.close()
	}
	h.mods = nil
}
func (h *scriptHost) deliver(ev object, frame *gameFrame) scriptOutput {
	var out scriptOutput
	for _, m := range h.mods {
		if m.r == nil || m.handlers[ev["type"].(string)] == nil {
			continue
		}
		if id, ok := ev["mod_id"]; ok && id != m.pkg.ID {
			continue
		}
		m.owner = h
		next, delta, e := m.deliver(ev, frame, h.data.Mods[m.pkg.ID])
		m.owner = nil
		out.uiChanged = out.uiChanged || delta.uiChanged || e != nil && len(m.widgets) != 0
		if e != nil {
			m.close()
			out.messages = append(out.messages, modMessage{m.pkg.ID, "Disabled for this session. " + e.Error()})
			continue
		}
		if len(next) > 0 {
			h.data.Mods[m.pkg.ID] = next
		} else {
			delete(h.data.Mods, m.pkg.ID)
		}
		out.messages = append(out.messages, delta.messages...)
		out.commands = append(out.commands, delta.commands...)
	}
	return out
}
