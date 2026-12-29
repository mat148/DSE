package main

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"sort"
	"time"
)

// Only a normal character boundary can request a fresh connection.
// Errors from restoration, attachment or mod storage must still reach the user.
var errNextCharacter = errors.New("waiting for the next character")

type displayState struct {
	monsterReady bool
	panels       *panelLink
	character    string
	stats        string
}
type playOutput struct {
	note  func(string)
	state func(displayState)
}

func (o playOutput) say(msg string) {
	if o.note != nil {
		o.note(shortText(msg, 520))
	}
}
func (o playOutput) report(msgs []modMessage) {
	for _, msg := range msgs {
		o.say("[" + msg.id + "] " + msg.text)
	}
}
func (o playOutput) show(v displayState) {
	if o.state != nil {
		o.state(v)
	}
}
func newPlay(ch character, player uint32, pkgs []modPackage) *playSession {
	p := &playSession{ch: ch, player: player, grants: map[string]manifest{}, jobs: make(chan gameBatch, 16), replies: make(chan proposal, 256), finished: make(chan struct{}), failed: make(chan error, 1)}
	for _, pkg := range pkgs {
		p.grants[pkg.ID] = pkg.manifest
		if slices.Contains(pkg.Permissions, "monster.guard") {
			p.canGuard = true
		}
		if slices.Contains(pkg.Permissions, "player.shield") {
			p.canShield = true
		}
		for _, grant := range pkg.Permissions {
			if grant == objectGrant {
				p.objects = new(objectLink)
			}
			if grant == objectGrant || grant == "ui.hud" || grant == bookPermission || grant == containerPermission {
				p.hud = new(panelLink)
				p.regularHUD = p.regularHUD || grant == "ui.hud"
			} else if grant == "ui.panel" {
				p.panels = new(panelLink)
			} else if grant == "ui.hotbar" {
				p.abilities = new(abilityLink)
			} else if grant != "monster.pursuit" && grant != visionPermission && grant != peacePermission {
				p.writes = true
			}
		}
	}
	return p
}
func (p *playSession) configureSpells(r reader) {
	p.spells, p.targets = nil, false
	want := map[string]bool{}
	for _, m := range p.grants {
		for _, logical := range m.spells() {
			want[logical] = true
		}
	}
	p.catalog, p.drops = r.loadItems(want)
	for _, rule := range p.capture.books {
		if rule != nil && rule.label != "" {
			p.catalog.container = rule.label
			if rule.ownItem {
				name := rule.label + " (Unlabeled)"
				if it, ok := p.catalog.byName[name]; !ok || it.kind != 2 || p.catalog.describe(2, it.subtype) != name {
					p.catalog.container = ""
				}
			}
		}
	}
	if len(want) == 0 {
		return
	}
	p.spells = make(map[string]spellRef)
	names := map[string]bool{}
	for key := range want {
		names[nativeName(key)] = true
	}
	available := r.availableSpells(names)
	if _, ok := available[eggSpell]; !ok {
		p.drops = nil
	}
	for key := range want {
		if ref, ok := available[nativeName(key)]; ok && spellMatches(key, ref.kind) {
			if requestedItem(key) {
				item, found := p.drops[key]
				if !found {
					p.out.say("Unavailable item. " + key[len(giftPrefix):])
					continue
				}
				p.out.say("Native item ready. " + item.name)
			} else if ref.kind == 9 {
				p.targets = true
				p.out.say("Native floor spell ready. " + ref.name)
			} else if supportedTarget(ref.kind) {
				p.targets = true
				p.out.say("Native targeted spell ready. " + ref.name)
			} else {
				p.out.say("Native self spell ready. " + ref.name)
			}
			p.spells[key] = ref
		} else {
			p.out.say("Unavailable spell. " + nativeName(key) + ". Check enabled game content.")
		}
	}
}
func (p *playSession) describe(f *gameFrame) displayState {
	v := f.v
	area := fmt.Sprintf("Floor %d", v.Depth+1)
	if v.Depth == pocketDepth {
		area = "Pocket"
	}
	d := displayState{panels: p.panels, character: f.ch.Name, stats: fmt.Sprintf("%s    HP %d/%d    MP %d/%d    Gold %d    Tile %d, %d", area, v.HP, v.MaxHP, v.MP, v.MaxMP, v.Gold, v.X, v.Y)}
	return d
}

func (p *playSession) frame(l *eventLog, r reader, w worldView) (*gameFrame, error) {
	v, e := l.refresh(r)
	if e != nil || l.tr.player != p.player || l.tr.world != w.area || v.Clock != w.clock || v.Depth != w.depth || v.Gold != w.gold || v.X != w.x || v.Y != w.y {
		return nil, unstable
	}
	ch, e := r.character(p.player)
	if e != nil || ch != p.ch {
		return nil, errNextCharacter
	}
	f := &gameFrame{tiles: r.adjacentFloor(w.area, v), shield: p.shield, catalog: p.catalog, v: v, w: w, ch: ch, actors: make([]tracked, 0, len(l.tr.prev)), linked: len(p.spells) > 0, spells: map[string]bool{}}
	if p.objects != nil {
		f.sight = r.objectSight(w.area, v)
	}
	if len(p.guards) > 0 {
		f.guards = make(map[int]monsterGuard)
		for _, g := range p.guards {
			f.guards[g.target.id] = g
		}
	}
	for _, a := range l.tr.prev {
		f.actors = append(f.actors, a)
	}
	sort.Slice(f.actors, func(i, j int) bool { return f.actors[i].id < f.actors[j].id })
	for name := range p.spells {
		f.spells[name] = true
	}
	return f, nil
}
func (p *playSession) idle(l *eventLog, r reader, tr *worldTracker, ms int64) error {
	select {
	case e := <-p.failed:
		return e
	default:
	}
	// Dredmor can keep the dead player and map readable on the tombstone.
	// Require consecutive stable observations and allow short-lived zero HP.
	if tr.gap || !tr.candidate.down || tr.candidate.player != p.player {
		p.downSince = time.Time{}
	}
	if tr.gap || tr.previous.player == 0 || !tr.previous.equal(tr.candidate) {
		if tr.gap {
			p.rejectAll("unstable_world")
			p.chase.clear()
			if p.invalidSince.IsZero() {
				p.invalidSince = time.Now()
			}
			if time.Since(p.invalidSince) > 3*time.Second {
				return errNextCharacter
			}
		}
		return nil
	}
	w := tr.previous
	p.invalidSince = time.Time{}
	if w.player != p.player || p.last != nil && w.clock < p.last.w.clock {
		p.rejectAll("character_changed")
		return errNextCharacter
	}
	if w.down {
		if p.downSince.IsZero() {
			p.downSince = time.Now()
			p.rejectAll("player_down")
			p.chase.clear()
		} else if time.Since(p.downSince) >= 500*time.Millisecond {
			p.out.say("Character defeated. Ending session for " + p.ch.Name + ".")
			return errNextCharacter
		}
		return nil
	}
	// A new character can reuse the same allocation, tile and clock.
	if !p.ownsPlayer(r) {
		p.rejectAll("character_changed")
		return errNextCharacter
	}
	if p.last != nil && p.last.w.area != w.area {
		p.rejectAll("floor_changed")
	}
	p.chase.prune(w.area, w.depth, w.clock)
	p.expireShield(w.clock)
	p.pruneGuards(w, &l.tr)
	p.checkDrop(r, w, ms)
	p.drain(ms)
	for i := 0; i < len(p.pending); {
		q := p.pending[i]
		why := ""
		if ms-q.ms >= playTTL {
			why = "expired"
		} else if q.frame.w.clock != w.clock || q.frame.w.area != w.area {
			why = "world_changed"
		}
		if why != "" {
			p.outcome(q, "rejected", why, nil)
			p.pending = append(p.pending[:i], p.pending[i+1:]...)
		} else {
			i++
		}
	}
	p.pollPanel(w)
	if len(p.events) == 0 && p.started {
		return nil
	}
	f, e := p.frame(l, r, w)
	if errors.Is(e, unstable) {
		p.missed++
		if p.missed >= 60 {
			return errors.New("could not verify the actor list")
		}
		return nil
	}
	if e != nil {
		return e
	}
	p.missed = 0
	if !p.started {
		start := delivery{event: object{"type": "session.start", "version": alphaVersion}}
		p.events = append([]delivery{start}, p.events...)
		p.started = true
		if f.linked {
			p.emit(object{"type": "link.ready"})
		}
	}
	p.observePursuit(f)
	p.last = f
	p.out.show(p.describe(f))
	return p.send(ms)
}

func (p *playSession) worker(h *scriptHost, store saveStore, out playOutput) {
	defer close(p.finished)
	defer h.close()
	defer func() {
		if x := recover(); x != nil {
			p.failed <- fmt.Errorf("script host stopped: %v", x)
		}
	}()
	var nearby proximityTracker
	for job := range p.jobs {
		if job.frame == nil {
			continue
		}
		for _, item := range job.events {
			if it := item.use; it != nil {
				current, ok := readPlacement(h.data.Mods[it.mod][objectKey+it.id])
				if !ok || current != it.placedObject || current.Depth != job.frame.w.depth || it.distance(job.frame.v.X, job.frame.v.Y) != 1 {
					continue
				}
			}
			if item.click != nil && !p.panels.valid(item.click) && !p.hud.valid(item.click) {
				continue
			}
			ev := item.event
			if item.row != nil {
				var e error
				ev, e = publicEvent(item.row)
				if e == nil && ev["type"] == "damage.applied" {
					maps.Copy(ev, item.event)
				}
				if e != nil {
					p.failed <- e
					return
				}
			}
			if item.save != "" {
				ch := job.frame.ch
				ch.Slot = item.save
				archive, e := store.recovery(ch, h.data)
				if archive != "" {
					out.say("Verified recovery copy: " + archive)
				}
				if e != nil {
					p.failed <- fmt.Errorf("DSE checkpoint failed. Keep the game save and Data/Backups. %w", e)
					return
				}
				out.say("Mod data saved for " + ch.Name + ".")
				ev = object{"type": "game.saved", "autosave": item.save == autoSlot}
			}
			switch ev["type"] {

			case "session.start":
				out.say("Connected to " + job.frame.ch.Name + ".")
			case "action.result":
				s := fmt.Sprintf("[%s] %s %s", ev["mod_id"], ev["action"], ev["status"])
				if reason, ok := ev["reason"]; ok {
					s += fmt.Sprintf(" (%s)", reason)
				}
				if before, ok := ev["before"]; ok {
					s += fmt.Sprintf("   %v to %v", before, ev["after"])
				}
				out.say(s)
			case "capture.gap":
				out.say("Capture gap. Waiting for stable game data.")
			case "link.ready":
				out.say("Native casting available.")
			}
			output := h.deliver(ev, job.frame)
			if p.objects != nil {
				switch ev["type"] {
				case "capture.gap", "floor.changed", "session.start":
					nearby = nil
					nearby.update(h.scene(job.frame), job.frame.v)
				case "player.moved":
					for _, edge := range nearby.update(h.scene(job.frame), job.frame.v) {
						delta := h.deliver(edge, job.frame)
						output.commands = append(output.commands, delta.commands...)
						output.messages = append(output.messages, delta.messages...)
						output.uiChanged = output.uiChanged || delta.uiChanged
					}
				}
			}
			if output.uiChanged {
				for i, l := range []*panelLink{p.panels, p.hud} {
					if l != nil {
						isHUD := i == 1
						v := h.pagesFor(&isHUD)
						if !samePages(l.latest.Load(), v) {
							l.latest.Store(v)
						}
					}
				}
			}
			for _, cmd := range output.commands {
				select {
				case p.replies <- proposal{cmd, job.frame, job.ms}:
				default:
					p.failed <- errors.New("too many queued actions, stopping DSE")
					return
				}
			}
			out.report(output.messages)
		}
		if p.objects != nil {
			scene := h.scene(job.frame)
			nearby.update(scene, job.frame.v)
			p.objects.latest.Store(scene)
		}
		if p.abilities != nil {
			p.abilities.latest.Store(h.abilities(job.frame))
		}
	}
}

func (p *playSession) finish(ms int64) error {
	p.rejectAll("stopped")
	if p.started && p.last != nil {
		p.emit(object{"type": "session.stop"})
		select {
		case p.jobs <- gameBatch{p.events, p.last, ms}:
		case <-p.finished:
		}
	}
	close(p.jobs)
	<-p.finished
	select {
	case e := <-p.failed:
		return e
	default:
		return nil
	}
}
