package main

import (
	"encoding/csv"
	"fmt"
	"strings"
)

const projectileHeader = "elapsed_ms,clock_candidate,floor,source,source_id,owner,spell,aim_x,aim_y,evidence,source_name"

type missile struct {
	name, text string
	kind       int32
}

// Resolve descriptions only through the current build's catalog. Several
// different spells can produce identical monsterText.
func (r reader) book(def uint32, catalog map[uint32]bool) ([]missile, bool) {
	var b, after [8]byte
	if r(uintptr(def)+0x738, b[:]) != nil {
		return nil, false
	}
	lo, hi := uintAt(b[:], 0), uintAt(b[:], 4)
	if lo == hi {
		return nil, true
	}
	if !valid(lo) || hi < lo || hi-lo > 1024 || lo%4 != 0 || hi%4 != 0 {
		return nil, false
	}
	list := make([]byte, hi-lo)
	if r(uintptr(lo), list) != nil {
		return nil, false
	}
	var out []missile
	for i := 0; i < len(list); i += 4 {
		q := uintAt(list, i)
		if !valid(q) || !catalog[q] {
			return nil, false
		}
		var f [0x7c]byte
		if r(uintptr(q), f[:]) != nil {
			return nil, false
		}
		text, e := r.name(f[0x3c:])
		if e != nil {
			return nil, false
		}
		if text == "" {
			continue
		}
		name, e := r.name(f[4:])
		if e != nil || name == "" {
			return nil, false
		}
		out = append(out, missile{name, strings.ToLower(strings.TrimSpace(text)), field(f[:], 0x78)})
	}
	if r(uintptr(def)+0x738, after[:]) != nil || b != after {
		return nil, false
	}
	return out, true
}

func (r reader) books(s roster) map[uint32][]missile {
	var b, end [8]byte
	if r(0x60719c, b[:]) != nil {
		return nil
	}
	lo, hi := uintAt(b[:], 0), uintAt(b[:], 4)
	if !valid(lo) || hi <= lo || hi-lo > 65536 || hi%4 != 0 || lo%4 != 0 {
		return nil
	}
	data := make([]byte, hi-lo)
	if r(uintptr(lo), data) != nil {
		return nil
	}
	catalog := map[uint32]bool{}
	for i := 0; i < len(data); i += 4 {
		catalog[uintAt(data, i)] = true
	}
	books := map[uint32][]missile{}
	for _, a := range s.actors {
		if _, ok := books[a.def]; ok || a.kind != monsterClass {
			continue
		}
		if list, ok := r.book(a.def, catalog); ok {
			books[a.def] = list
		}
	}
	if r(0x60719c, end[:]) != nil || end != b {
		return nil
	}
	return books
}

type shot struct{ source, id, owner, name, x, y, reason, display string }

func namedMissile(text string, old map[uint32]tracked, books map[uint32][]missile) (shot, bool) {
	text = label(text)
	var found shot
	count := 0
	for _, a := range old {
		if a.Dead {
			continue
		}
		for _, m := range books[a.def] {
			src, ok := strings.CutSuffix(text, " "+m.text)
			if !ok || !matches(a.actor, src) {
				continue
			}
			if m.kind != 1 {
				return shot{}, false
			}
			count++
			if count == 1 {
				found = shot{"monster", fmt.Sprint(a.id), a.owner, m.name, "", "", "message_and_spellbook", a.Display}
			} else {
				if found.display != a.Display {
					found.display = ""
				}
				if found.name != m.name {
					found.name = ""
				}
				if found.id != fmt.Sprint(a.id) {
					found.id = ""
					found.owner = ""
				}
				found.reason = "ambiguous_message"
			}
		}
	}
	if count == 0 {
		return shot{}, false
	}
	// Missing spellbooks and same-name creatures make source identity uncertain.
	for _, a := range old {
		if a.Dead || fmt.Sprint(a.id) == found.id {
			continue
		}
		for _, n := range []string{a.Name, a.Display} {
			if label(n) != "" && strings.HasPrefix(text, label(n)+" ") {
				found.id, found.owner, found.reason = "", "", "ambiguous_message"
				if _, ok := books[a.def]; !ok {
					found.name = ""
				}
			}
		}
	}
	return found, true
}

func (b *combat) projectiles(ms int64, v state, s roster, old map[uint32]tracked, fresh []line) error {
	if b.shots == nil {
		return nil
	}
	var events []shot
	for _, l := range fresh {
		if ev, ok := namedMissile(l.text, old, s.books); ok {
			events = append(events, ev)
		}
	}
	if b.spells.spent && v.MP < b.previous.MP && s.spell.kind == 1 {
		events = append(events, shot{"player", "", "", s.spell.name, fmt.Sprint(s.spell.x), fmt.Sprint(s.spell.y), "aim_and_mana_candidate", "player"})
	}
	if len(events) == 0 {
		return nil
	}
	w := csv.NewWriter(b.shots)
	for _, e := range events {
		if err := w.Write([]string{fmt.Sprint(ms), fmt.Sprint(v.Clock), fmt.Sprint(v.Depth + 1), e.source, e.id, e.owner, safeName(e.name), e.x, e.y, e.reason, safeName(e.display)}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}
