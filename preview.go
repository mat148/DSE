package main

import (
	"fmt"
	"slices"
	"strings"
)

// Dry run using the real mod runtimes, fresh private data and a synthetic
// observation. This path has no process handle, reader, writer or save store.
func previewMods(pkgs []modPackage) []string {
	return simulateMods(pkgs, nil, nil)
}

type previewPress struct{ mod, id string }
type previewResult struct {
	history []previewPress
	pkgs    []modPackage
	view    *panelView
	lines   []string
}

func runPreview(pkgs []modPackage, press *panelClick) previewResult {
	return continuePreview(pkgs, nil, press)
}
func continuePreview(pkgs []modPackage, prev []previewPress, press *panelClick) previewResult {
	r := previewResult{pkgs: pkgs}
	var presses []previewPress
	if press != nil {
		if len(prev) < 12 {
			presses = append(presses, prev...)
		}
		presses = append(presses, previewPress{press.mod, press.id})
	}
	r.lines = simulateMods(pkgs, presses, &r)
	return r
}
func simulateMods(pkgs []modPackage, presses []previewPress, sample *previewResult) (result []string) {
	defer func() {
		if x := recover(); x != nil {
			result = append(result, "Preview stopped. "+shortText(fmt.Sprint(x), 140))
		}
	}()
	h := new(scriptHost)
	defer h.close()
	start := h.start(pkgs, newData())
	for _, m := range start {
		if !strings.HasPrefix(m.text, "Loaded ") {
			result = append(result, "["+m.id+"] "+m.text)
		}
	}
	result = append(result, fmt.Sprintf("%d of %d loaded. Simulating three moves, a hit and a player kill.", len(h.mods), len(pkgs)))
	if len(h.mods) == 0 {
		return result
	}
	plan := h.subscriptions()
	if recipes := plan.bookRecipes(); slices.Contains(recipes, nativeBook) {
		result = append(result, "Enable Pocket Bookcases in Dredmor. Smith one Iron Ingot and one Hefty Stick at the anvil. Place in the Pocket Dimension. 48 slots per bookcase.")
	} else if n := len(recipes); n != 0 {
		result = append(result, fmt.Sprintf("Pocket Dimension storage registered. %d recipes, 48 slots per bookcase. Click Bookcases above Menu in a live game.", n))
	}
	if plan.wantsAwareness(sightFacing) {
		result = append(result, "Horizontal vision correction registered.")
	}
	if plan.wantsAwareness(randomPeace) {
		result = append(result, "Random peaceful starts off for new spawns.")
	} else if plan.allowsRandomPeace() {
		result = append(result, "Random peaceful starts allowed by player preference.")
	}
	if mode := plan.pursuitMode(); mode != pursuitOff {
		policy := "Fixed"
		if mode == pursuitAdaptive {
			policy = "Adaptive"
		} else if mode == pursuitIntercept {
			policy = "Intercept"
		}
		result = append(result, policy+" monster pursuit registered. Detours require a live game.")
	}
	f := &gameFrame{ch: character{Name: "Preview"}, v: state{X: 8, Y: 6, Width: 100, Height: 100, HP: 19, MaxHP: 30, MP: 12, MaxMP: 20, Gold: 20, Next: 125, Clock: 1}, spells: map[string]bool{tilePrefix + "Summon Slime": true, tilePrefix + "Harmless Steam Cloud": true, targetPrefix + "Knitting Tissue": true, targetPrefix + "Burn Hit A": true, targetPrefix + "Weak Firebolt": true, "Radiant Aura": true, giftPrefix + "Diggle Egg": true}}
	f.w.x = 8
	f.w.y = 6
	f.w.gold = 20
	f.w.clock = 1
	f.w.gear.ready = true
	f.w.gear.items[1] = itemState{1, 55, 1}
	f.w.slots[0] = itemState{5, 11, 3}
	f.catalog = itemCatalog{byID: map[uint32]itemInfo{}, byName: map[string]itemInfo{}}
	for _, info := range []itemInfo{{"Apple", 5, 11}, {"Diggle Egg", 5, 14}, {"Wooden Sword", 1, 55}, {"Iron Sword", 1, 49}, {"Leather Cuirass", 2, 314}, {"Potion of Healing", 3, 471}, {"Amber", 7, 376}, {"Malachite", 9, 404}, {"Night Cap", 8, 364}, {"Modular Alchemy Box", 11, 397}} {
		f.catalog.byID[info.subtype], f.catalog.byName[info.name] = info, info
		f.spells[giftPrefix+info.name] = true
	}
	f.actors = []tracked{{actor: actor{Name: "Diggle", Display: "Diggle", kind: monsterClass, X: 10, Y: 6, HP: 6, Max: 6}, id: 1}, {actor: actor{Name: "Pet", Display: "Pet", kind: monsterClass, X: 7, Y: 6, HP: 4, Max: 8, owner: "player"}, id: 2}}
	for _, p := range pkgs {
		if len(p.spells()) > 0 {
			f.linked = true
		}
	}
	readOnly := map[string]bool{}
	for _, p := range pkgs {
		readOnly[p.ID] = len(p.Permissions) == 0
	}
	used := map[string]bool{}
	actions := 0
	collect := func(delta scriptOutput) {

		for _, m := range delta.messages {
			if readOnly[m.id] || strings.HasPrefix(m.text, "Disabled for this session.") {
				result = append(result, "["+m.id+"] "+m.text)
			}
		}
		for _, c := range delta.commands {
			if used[c.resource()] {
				result = append(result, fmt.Sprintf("[%s] %s conflicts with an earlier request.", c.mod, c.action))
				continue
			}
			if len(used) >= maxRequests {
				result = append(result, "["+c.mod+"] turn limit reached.")
				continue
			}
			used[c.resource()] = true
			what := fmt.Sprintf("%s %+d", c.action, c.amount)
			switch c.action {
			case "guard_monster":
				what = fmt.Sprintf("guard actor %d at %d HP for %d turns.", c.id, c.amount, c.duration)
			case "shield":
				what = fmt.Sprintf("shield next hit by up to %d for %d turns.", c.amount, c.duration)
			case "drop_item":
				what = "request " + strings.TrimPrefix(c.spell, giftPrefix)
			case "cast_tile":
				what = fmt.Sprintf("request %s at tile %d, %d", nativeName(c.spell), c.tile.x, c.tile.y)
			case "cast_at":
				what = fmt.Sprintf("request %s at actor %d", nativeName(c.spell), c.id)
			case "cast_self":
				what = "request " + c.spell
			case "adjust_gold":
				what = fmt.Sprintf("gold would change from %d to %d.", f.v.Gold, f.v.Gold+c.amount)
			case "adjust_stack":
				what = fmt.Sprintf("change food count by %+d.", c.amount)
			case "adjust_monster_hp":
				what = fmt.Sprintf("change actor %d HP by %+d.", c.id, c.amount)
			}
			result = append(result, "["+c.mod+"] "+what)
			actions++
		}
	}
	send := func(e object) {
		f.tiles = []mapTile{{f.v.X, f.v.Y - 1}, {f.v.X, f.v.Y + 1}}
		e["floor"], e["clock"] = 1, f.v.Clock
		collect(h.deliver(e, f))
	}
	send(object{"type": "session.start", "version": alphaVersion})
	snapshot := f.w.snapshot(f.catalog)
	snapshot["statuses"] = []object{}
	snapshot["type"] = "world.snapshot"
	send(snapshot)
	if f.linked {
		send(object{"type": "link.ready"})
	}
	f.v.X = 9
	f.w.x = 9
	f.v.Clock = 2
	f.w.clock = 2
	send(object{"type": "turn.advanced", "from": 1, "to": 2, "delta": 1})
	send(object{"type": "player.moved", "from": object{"x": 8, "y": 6}, "to": f.w.tile()})
	clear(used)
	f.v.Clock = 3
	f.w.clock = 3
	f.v.HP = 14
	player := object{"kind": "player"}
	enemy := object{"kind": "actor", "id": 1, "name": "Diggle"}
	send(object{"type": "damage.applied", "source": enemy, "victim": player, "amount": 5, "hp_before": 19, "hp_after": 14, "seq": 5})
	send(object{"type": "damage.applied", "source": player, "victim": enemy, "amount": 6, "hp_before": 6, "hp_after": 0, "seq": 6})
	f.actors[0].Dead = true
	f.actors[0].HP = 0
	send(object{"type": "monster.death", "damage_seq": 6, "source": player, "victim": enemy, "seq": 7})
	for turn := 4; turn <= 5; turn++ {
		clear(used)
		from := f.w.tile()
		f.v.Y++
		f.w.y++
		f.v.Clock++
		f.w.clock++
		send(object{"type": "turn.advanced", "from": turn - 1, "to": turn, "delta": 1})
		send(object{"type": "player.moved", "from": from, "to": f.w.tile()})
	}
	if sample != nil {
		sample.view = h.previewView(f)
		// Repeat only bounded interface-only choices on fresh data. Once a
		// button requests a game action, keep its pre-click view usable. There
		// is no fake action receipt or pending game turn in a dry run.
		for i, press := range presses {
			if !sample.view.clickable(press.mod, press.id) {
				break
			}
			clear(used)
			before := actions
			if i == len(presses)-1 {
				result = append(result, "["+press.mod+"] testing button "+press.id+".")
			}
			if power := sample.view.previewPower(press); power != nil {
				if q, ok := power.sample(f); ok {
					result = append(result, "["+press.mod+"] "+power.name+". "+power.description)
					collect(scriptOutput{commands: []modCommand{q}})
				}
			} else {
				send(object{"type": "ui.clicked", "id": press.id, "mod_id": press.mod})
			}
			if actions != before {
				break
			}
			sample.view = h.previewView(f)
			sample.history = append(sample.history, press)
		}
	}
	send(object{"type": "session.stop"})
	label := "requests"
	if actions == 1 {
		label = "request"
	}
	result = append(result, fmt.Sprintf("Finished with %d %s. No game or save changes.", actions, label))
	return result
}

// Only the launcher's explicit dry run turns spell slots into preview
// buttons. Never send these controls to the live floating panel.
const previewAbility = "@spell."

func (h *scriptHost) previewView(f *gameFrame) *panelView {
	v := new(panelView)
	for _, m := range h.mods {
		if m.r == nil {
			continue
		}
		page := panelPage{mod: m.pkg.ID, title: m.pkg.Name, widgets: slices.Clone(m.widgets)}
		if len(m.abilities) > 0 {
			if len(page.widgets) > 0 && len(page.widgets)+len(m.abilities)+1 > 6 {
				v.pages = append(v.pages, page)
				page.widgets = nil
			}
			if len(page.widgets)+len(m.abilities) < 6 {
				page.widgets = append(page.widgets, widget{kind: "text", label: "In game   /   Spell bar"})
			}
			if len(page.widgets) == 1 && len(m.abilities) <= 3 {
				if a := m.abilities[0]; a.capacity > 0 {
					page.widgets = append(page.widgets, widget{kind: "meter", label: "Charges", value: a.charges, max: a.capacity})
				}
				page.widgets = append(page.widgets, widget{kind: "text", label: "Select, then right-click to cast."})
			}
			for _, power := range m.abilities {
				_, power.enabled = power.sample(f)
				page.widgets = append(page.widgets, widget{kind: "button", id: previewAbility + power.cmd.ability, label: power.name, enabled: power.enabled, spell: &power})
			}
		}
		if len(page.widgets) > 0 {
			v.pages = append(v.pages, page)
		}
	}
	if len(v.pages) == 0 {
		return nil
	}
	return v
}
func (v *panelView) previewPower(p previewPress) *ability {
	if v != nil && strings.HasPrefix(p.id, previewAbility) {
		for _, page := range v.pages {
			if page.mod != p.mod {
				continue
			}
			for _, w := range page.widgets {
				if w.id == p.id && w.enabled {
					return w.spell
				}
			}
		}
	}
	return nil
}
