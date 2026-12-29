package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strings"
)

const combatHeader = "elapsed_ms,clock_candidate,floor,victim_id,victim,x,y,hp_before,hp_raw,event,killer,killer_id,evidence,candidate_source,candidate_spell,field_owner,field_owner_id,ticking_effect,attacker_owner,prior_focus_match,attack_verb,engine_spell"

type evidence struct{ source, id, reason, owner, focus, verb string }

var unknown = evidence{source: "unknown", reason: "no_unique_source"}

type combat struct {
	shots     io.Writer
	fields    fieldTrace
	spells    spellTrace
	output    io.Writer
	lines     []line
	valid     bool
	previous  state
	at        int64
	recent    []line
	mana      int32
	lastClock int32
}

func label(name string) string {
	return strings.TrimPrefix(strings.ToLower(strings.TrimSpace(name)), "the ")
}
func matches(a actor, s string) bool {
	return label(a.Display) == label(s) || label(a.Name) == label(s)
}
func logDelta(before, after []line) []line {
	if len(before) == 0 {
		return after
	}
	for n := min(len(before), len(after)); n > 0; n-- {
		if slices.Equal(before[len(before)-n:], after[:n]) {
			return after[n:]
		}
	}
	// No continuous history. Do not replay the text panel on reload.
	return nil
}

var verbs = strings.Fields("crush slash blast pierce ignite freeze shock poison bless curse dissolve putrefy change mystify choke philosophize shoot")
var third = strings.Fields("crushes slashes blasts pierces ignites freezes shocks poisons blesses curses dissolves putrefies changes mystifies chokes philosophizes shoots")

func attack(text string, v actor) (string, string, bool) {
	text = strings.ToLower(strings.TrimSpace(text))
	if !strings.HasSuffix(text, "!") {
		return "", "", false
	}
	text = strings.TrimSuffix(text, "!")
	for i, verb := range verbs {
		if target, ok := strings.CutPrefix(text, "you "+verb+" "); ok && matches(v, target) {
			return "player", verb, true
		}
		if src, target, ok := strings.Cut(text, " "+third[i]+" "); ok && matches(v, target) && src != "" {
			if label(src) == "player" || label(src) == "something" {
				return "", "", false
			}
			return src, verb, true
		}
	}
	return "", "", false
}
func attribute(v tracked, lines []line, live map[uint32]tracked, mana int32) evidence {
	var src, verb string
	attacks, ends := 0, 0
	for _, l := range lines {
		text := strings.ToLower(strings.TrimSpace(l.text))
		if name, _, ok := strings.Cut(text, " collapses in a pile of "); ok {
			if !matches(v.actor, name) {
				return unknown
			}
			ends++
			continue
		}
		if text == "the monster dodges out of the way!" && attacks == 0 && ends == 0 {
			continue
		}
		if name, ok := strings.CutSuffix(text, " becomes hostile!"); ok && attacks == 1 && ends == 0 && matches(v.actor, name) {
			continue
		}
		if who, how, ok := attack(text, v.actor); ok {
			if ends > 0 {
				return unknown
			}
			attacks++
			src, verb = who, how
		} else if strings.HasSuffix(text, "!") || strings.Contains(text, " the ") {
			return unknown
		}
	}
	if ends != 1 || attacks > 1 {
		return unknown
	}
	if attacks == 1 {
		if src == "player" {
			return evidence{source: "player", reason: "attack_and_collapse", verb: verb}
		}
		var found tracked
		for _, a := range live {
			if a.id != v.id && !a.Dead && matches(a.actor, src) {
				if found.id != 0 {
					return unknown
				}
				found = a
			}
		}
		if found.id > 0 {
			focus := ""
			if found.focusID != "" {
				focus = fmt.Sprint(found.focusID == fmt.Sprint(v.id))
			}
			return evidence{source: "monster", id: fmt.Sprint(found.id), reason: "attack_and_collapse", owner: found.owner, focus: focus, verb: verb}
		}
		return unknown
	}
	if mana > 0 {
		return evidence{source: "unknown", reason: "collapse_with_player_mana_spend_and_xp"}
	}
	return unknown
}
func (b *combat) observe(ms int64, v state, s roster, old map[uint32]tracked, changes []change, reset bool) error {
	if err := b.spells.sample(ms, v, b.previous, s, reset); err != nil {
		return err
	}
	if reset {
		*b = combat{shots: b.shots, spells: b.spells, output: b.output, previous: v, lines: s.lines, valid: s.logOK, at: -10000}
		return nil
	}
	var fresh []line
	if s.logOK && b.valid {
		fresh = logDelta(b.lines, s.lines)
	}
	if e := b.projectiles(ms, v, s, old, fresh); e != nil {
		return e
	}
	b.lines, b.valid = s.lines, s.logOK
	if ms-b.at > 750 || v.Clock-b.lastClock > 1 || v.Clock < b.lastClock || !s.logOK {
		b.recent = nil
		b.mana = 0
	}
	if len(fresh) > 0 || v.MP < b.previous.MP {
		if len(b.recent) == 0 && b.mana == 0 {
			b.at, b.lastClock = ms, v.Clock
		}
		b.recent = append(b.recent, fresh...)
		if v.MP < b.previous.MP && v.MaxMP == b.previous.MaxMP {
			b.mana = b.previous.MP - v.MP
		}

	}
	defer func() { b.previous = v }()
	deaths, losses := 0, 0
	for _, c := range changes {
		if c.status == "missing" || c.status == "changed" && !old[c.ptr].Dead && (c.Dead || c.HP < old[c.ptr].HP) {
			losses++
		}
		if c.status == "changed" && c.Dead && !old[c.ptr].Dead {
			deaths++
		}
	}
	clear := false
	for _, c := range changes {
		before, ok := old[c.ptr]
		if !ok || before.id != c.id || before.Dead {
			continue
		}
		event := ""
		ev := evidence{}
		switch {
		case c.status == "missing":
			clear = true
			event = "lost"
			ev = unknown
		case c.Dead:
			event = "death"
			ev = unknown
			clear = true
			if deaths == 1 && v.Clock-b.previous.Clock <= 1 {
				mana := b.mana
				if v.Total <= b.previous.Total {
					mana = 0
				}
				ev = attribute(c.tracked, b.recent, old, mana)
			}
		case c.HP < before.HP:
			event = "hp_loss"
			clear = true
		case c.HP > before.HP:
			event = "hp_gain"
		default:
			continue
		}
		engineSpell := ""
		if event == "death" && losses == 1 && s.credit.victim == c.ptr && s.credit.reason != "" && v.Clock-b.previous.Clock <= 1 {
			source := "monster"
			if s.credit.id == "" {
				source = "player"
			}
			if ev.source == "unknown" {
				ev = evidence{source: source, id: s.credit.id, owner: s.credit.owner, reason: "engine_" + s.credit.reason}
			} else if ev.source != source || ev.id != s.credit.id {
				ev = evidence{source: "unknown", reason: "conflicting_sources"}
			}
			if ev.source != "unknown" {
				engineSpell = s.credit.spell
			}
		}
		if event == "death" {
			fmt.Printf("Death #%d %s at (%d,%d) | source %s %s [%s]\n", c.id, c.Display, c.X, c.Y, ev.source, ev.id, ev.reason)
		}
		src, spell := "", ""
		aim := s.spell
		if event == "death" && losses == 1 && ev.reason == "collapse_with_player_mana_spend_and_xp" &&
			b.spells.spent && aim.kind == 1 && aim.x == c.X && aim.y == c.Y &&
			before.X == c.X && before.Y == c.Y && b.fields.clearTile(c.actor, s) {
			src, spell = "player", safeName(aim.name)
		}
		owner, ownerID, effect := "", "", ""
		if (event == "death" || event == "hp_loss") && before.X == c.X && before.Y == c.Y && v.Clock-b.previous.Clock <= 1 {
			owner, ownerID, effect = b.fields.exposure(c.actor, s, old)
		}
		if b.output != nil {
			w := csv.NewWriter(b.output)
			row := []string{fmt.Sprint(ms), fmt.Sprint(v.Clock), fmt.Sprint(v.Depth + 1), fmt.Sprint(c.id), safeName(c.Display), fmt.Sprint(c.X), fmt.Sprint(c.Y), fmt.Sprint(before.HP), fmt.Sprint(c.HP), event, ev.source, ev.id, ev.reason, src, spell, owner, ownerID, effect, ev.owner, ev.focus, ev.verb, engineSpell}
			if e := w.Write(row); e != nil {
				return e
			}
			w.Flush()
			if e := w.Error(); e != nil {
				return e
			}
		}
	}
	if clear {
		b.spells.aimed, b.spells.spent = false, false
		b.recent = nil
		b.mana = 0
	}
	return nil
}
