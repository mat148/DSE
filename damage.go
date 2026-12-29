package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// The statically linked runtime's stdout can be unbuffered. When a
// buffer exists, accept only complete combat diagnostics from new bytes.
const damageHeader = "elapsed_ms,clock_candidate,floor,target_kind,amount,hp_before,hp_result,max_hp,engine_source,victim_id,victim,source,source_id,owner,spell,outer_spell,evidence"

type damageNote struct {
	player          bool
	amount, hp, max int
	source          string
}
type outputCursor struct {
	base    uint32
	length  int
	tail    []byte
	partial string
}

func (c *outputCursor) read(r reader) ([]damageNote, bool) {
	var a, b [32]byte
	const stdout = 0x601d20
	if r(stdout, a[:]) != nil {
		return nil, false
	}
	base, pos, size := uintAt(a[:], 8), uintAt(a[:], 0), uintAt(a[:], 24)
	if !valid(base) || pos < base || size < 128 || size > 65536 || pos-base > size || uintAt(a[:], 16) != 1 {
		return nil, false
	}
	n := int(pos - base)

	start := max(0, c.length-16)
	if c.base != base || n < c.length {
		start = max(0, n-16)
	}
	data := make([]byte, n-start)
	if len(data) > 0 && r(uintptr(base)+uintptr(start), data) != nil {
		return nil, false
	}
	if r(stdout, b[:]) != nil || a != b {
		return nil, false
	}
	var lines string
	if c.base == base && n >= c.length && bytes.HasPrefix(data, c.tail) {
		lines = c.partial + string(data[c.length-start:])
	}
	c.base, c.length = base, n
	c.tail = append(c.tail[:0], data[max(0, len(data)-16):]...)
	rows, rest := parseNotes(lines)
	c.partial = rest
	return rows, true
}

var monsterNote = regexp.MustCompile(`^Monster takes ([0-9]{1,8}) damage (.{0,160})$`)
var playerNote = regexp.MustCompile(`^Player takes ([0-9]{1,8}) damage! Remaining HP: (-?[0-9]{1,8})/([0-9]{1,8})$`)
var hpNote = regexp.MustCompile(`^; HP (-?[0-9]{1,8}) / ([0-9]{1,8})$`)

func parseNotes(lines string) ([]damageNote, string) {
	var out []damageNote
	var pending string
	for {
		line, rest, ok := strings.Cut(lines, "\n")
		if !ok {
			if len(lines) > 256 {
				lines = ""
			}
			return out, pending + lines
		}
		lines = rest
		line = strings.TrimSpace(line)
		var p []string
		var d damageNote
		if pending != "" {
			if h := hpNote.FindStringSubmatch(line); h != nil {
				m := monsterNote.FindStringSubmatch(strings.TrimSpace(pending))
				d.source = m[2]
				p = []string{"", m[1], h[1], h[2]}
			}
			pending = ""
		}
		if p == nil {
			if monsterNote.MatchString(line) {
				pending = line + "\n"
				continue
			}
			p = playerNote.FindStringSubmatch(line)
			if p == nil {
				continue
			}
			d.player = true
		}
		d.amount, _ = strconv.Atoi(p[1])
		d.hp, _ = strconv.Atoi(p[2])
		d.max, _ = strconv.Atoi(p[3])
		if d.max > 0 && d.amount > 0 {
			out = append(out, d)
		}
	}
}

type callEvidence struct {
	c            activeCall
	spell, outer string
}
type damageCredit struct {
	victim                           uint32
	source, id, owner, spell, reason string
}
type damageReport struct {
	credit        damageCredit
	cursor        outputCursor
	out           io.Writer
	last          map[uint32]tracked
	world, player uint32
	hits          []callEvidence
}

func (d *damageReport) sample(r reader, tr *tracker, ms int64, v state) error {
	d.credit = damageCredit{}
	if d.out == nil {
		return nil
	}
	defer func() { d.last = tr.prev; d.world = tr.world; d.player = tr.player; d.hits = nil }()
	if tr.gap || tr.world != d.world || tr.player != d.player || d.last == nil {
		d.cursor = outputCursor{}
		d.hits = nil
	}
	rows, ok := d.cursor.read(r)
	if !ok {
		d.cursor = outputCursor{}
		return nil
	}
	if len(rows) == 0 {
		return nil
	}
	return d.write(rows, tr, ms, v)
}

// Require one uninterrupted chain of HP arithmetic for the whole monster
// group. Multi-victim or interrupted batches remain unassigned.
func (d *damageReport) target(rows []damageNote, tr *tracker) uint32 {
	var first, last damageNote
	n := 0
	for _, row := range rows {
		if row.player {
			continue
		}
		if n == 0 {
			first = row
		} else if row.hp+row.amount != last.hp || row.max != last.max {
			return 0
		}
		last = row
		n++
	}
	if n == 0 {
		return 0
	}
	var match uint32
	losses := 0
	for ptr, a := range d.last {
		b, ok := tr.prev[ptr]
		if !a.Dead && (!ok || a.id != b.id || b.Dead || b.HP < a.HP) {
			losses++
			if losses > 1 {
				return 0
			}
		}
		if !ok || a.id != b.id || a.Dead || (a.HP == b.HP && !b.Dead) || int(a.HP) != first.hp+first.amount || int(a.Max) != first.max || a.Max != b.Max {
			continue
		}
		if int(b.HP) != last.hp && !(last.hp <= 0 && b.Dead && b.HP == 0) {
			continue
		}
		if match != 0 {
			return 0
		}
		match = ptr
	}
	return match
}
func (d *damageReport) write(rows []damageNote, tr *tracker, ms int64, v state) error {
	w := csv.NewWriter(d.out)
	target := d.target(rows, tr)
	for _, row := range rows {
		kind, victim := "monster", target
		if row.player {
			kind, victim = "player", tr.player
		}
		label, id, _ := traceActor(victim, tr)
		origin, src, sid, owner, spell, outer := "unspecified", "unknown", "", "", "", ""
		evidence := "diagnostic"
		if !row.player && victim != 0 {
			evidence = "hp_chain"
		}
		switch row.source {
		case "by the player":
			origin, src = "player", "player"
		case "from a spell mine":
			origin = "spell_mine"
		case "by a spell":
			origin = "spell"
		default:
			if name, ok := strings.CutPrefix(row.source, "by a "); ok {
				for _, a := range d.last {
					if !a.Dead && matches(a.actor, name) {
						origin = "named_monster"
						src = safeName(a.Display)
						break
					}
				}
			}
		}
		// Exact frame joins require one matching call and one corresponding
		// diagnostic. Never transfer a spell to another hit just because it was selected.
		var matched *callEvidence
		if victim != 0 {
			count := 0
			for _, other := range rows {
				if other.player == row.player && other.amount == row.amount {
					count++
				}
			}
			if count == 1 {
				for i, h := range d.hits {
					if h.c.victim == victim && int(h.c.amount) == row.amount {
						if matched != nil {
							matched = nil
							break
						}
						matched = &d.hits[i]
					}
				}
			}
		}
		if matched != nil {
			who, key, own := traceActor(matched.c.source, tr)
			before, after := d.last[matched.c.source], tr.prev[matched.c.source]
			stable := matched.c.source == tr.player || before.id != 0 && before.id == after.id
			if stable && who != "unknown" && (src == "unknown" || who == src) {
				src, sid, owner, spell, outer = who, key, own, matched.spell, matched.outer
				evidence = "diagnostic_and_frame"
			} else if stable && who != "unknown" && src != "unknown" && who != src {
				src, evidence = "unknown", "conflicting_sources"
			}
		}
		if target != 0 && !row.player && row.hp <= 0 && tr.prev[target].Dead &&
			(src == "player" && origin == "player" || sid != "" && evidence == "diagnostic_and_frame") {
			d.credit = damageCredit{target, src, sid, owner, spell, evidence}
		}
		fields := []string{fmt.Sprint(ms), fmt.Sprint(v.Clock), fmt.Sprint(v.Depth + 1), kind, fmt.Sprint(row.amount), fmt.Sprint(row.hp + row.amount), fmt.Sprint(row.hp), fmt.Sprint(row.max), origin, id, label, src, sid, owner, spell, outer, evidence}
		if e := w.Write(fields); e != nil {
			return e
		}
	}
	w.Flush()
	return w.Error()
}

// Preview on a copy. The tail's backing array must also be independent.
func (c outputCursor) monsterPending(r reader) bool {
	c.tail = bytes.Clone(c.tail)
	rows, ok := c.read(r)
	if ok {
		for _, row := range rows {
			if !row.player {
				return true
			}
		}
	}
	return false
}
