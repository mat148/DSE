package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
)

type tracked struct {
	actor
	id int
}
type tracker struct {
	damage *damageReport
	read   reader
	fields fieldTrace
	next   int
	player uint32
	combat combat
	world  uint32
	depth  int32
	prev   map[uint32]tracked
	gap    bool
}
type change struct {
	tracked
	status string
}

func (t *tracker) update(s roster) []change {
	var changes []change
	if t.world != s.world || t.depth != s.depth || t.player != s.player {
		t.prev = nil
	}
	now := make(map[uint32]tracked, len(s.actors))
	for _, a := range s.actors {
		old, ok := t.prev[a.ptr]
		c := tracked{a, old.id}

		if !ok || old.def != a.def || old.kind != a.kind || old.Name != a.Name || old.Dead && !a.Dead {
			t.next++
			c.id = t.next
		}
		now[a.ptr] = c
	}
	// Resolve focus only after every actor has a session ID.
	for _, a := range s.actors {
		c := now[a.ptr]
		c.focusID = focusID(a, now)
		old := t.prev[a.ptr]
		status := "changed"
		if old.id != c.id {
			status = "seen"
		}
		if c != old {
			changes = append(changes, change{c, status})
		}
		now[a.ptr] = c
	}
	for p, c := range t.prev {
		if n, ok := now[p]; !ok || n.id != c.id {
			changes = append(changes, change{c, "missing"})
		}
	}
	t.prev = now
	t.world = s.world
	t.player = s.player
	t.depth = s.depth
	t.gap = false
	return changes
}
func safeName(s string) string {
	if strings.HasPrefix(strings.TrimSpace(s), "=") || strings.HasPrefix(strings.TrimSpace(s), "+") || strings.HasPrefix(strings.TrimSpace(s), "-") || strings.HasPrefix(strings.TrimSpace(s), "@") {
		return "'" + s
	}
	return s
}
func (c change) class() string {
	if c.kind == braxClass {
		return "shopkeeper"
	}
	return "monster"
}
func (c change) text() string {
	if c.Dead {
		c.Display += " [dead]"
	}
	return fmt.Sprintf("  #%03d %-7s %-11s %-24s (%d,%d) HP %d/%d", c.id, c.status, c.class(), c.Display, c.X, c.Y, c.HP, c.Max)
}
func (t *tracker) record(w io.Writer, ms int64, v state, s roster, err error, all bool) error {
	csvw := csv.NewWriter(w)
	elapsed := strconv.FormatInt(ms, 10)
	if err != nil {
		if t.gap {
			return nil
		}
		t.prev = nil
		t.gap = true
		fmt.Println("Actor tracking gap:", err)
		if w != nil {
			if e := csvw.Write([]string{elapsed, "", "", "gap", "", "", "", "", "", "", "", "", "", "", ""}); e != nil {
				return e
			}
		}
	} else {
		reset := t.prev == nil || t.world != s.world || t.depth != s.depth || t.player != s.player
		if !reset && (v.Clock < t.combat.previous.Clock || v.Total < t.combat.previous.Total) {
			t.prev = nil
			reset = true
		}
		old := t.prev
		changes := t.update(s)
		if t.damage != nil {
			if reset {
				t.damage.last = nil
			}
			if e := t.damage.sample(t.read, t, ms, v); e != nil {
				return e
			}
			s.credit = t.damage.credit
		}
		t.combat.fields = t.fields
		if e := t.fields.record(ms, v, s, t.prev, reset); e != nil {
			return e
		}
		if e := t.combat.observe(ms, v, s, old, changes, reset); e != nil {
			return e
		}
		if len(changes) == 0 && !reset {
			return nil
		}
		living, shops, zero := 0, 0, 0
		for _, a := range s.actors {
			if a.Dead {
				zero++
			} else if a.kind == braxClass {
				shops++
			} else {
				living++
			}
		}
		fmt.Printf("+%.2fs  Floor %d | %d live monsters | %d shopkeepers | %d dead | %d changes\n", float64(ms)/1000, v.Depth+1, living, shops, zero, len(changes))
		prefix := []string{elapsed, fmt.Sprint(v.Clock), fmt.Sprint(v.Depth + 1)}
		if reset && w != nil {
			if e := csvw.Write(append(prefix, "reset", "", "", "", "", "", "", "", "", "", "", "")); e != nil {
				return e
			}
		}
		for _, c := range changes {
			dx, dy := c.X-v.X, c.Y-v.Y
			if all || dx*dx+dy*dy <= 100 {
				fmt.Println(c.text())
			}
			if w != nil {
				row := append(prefix, c.status, fmt.Sprint(c.id), c.class(), safeName(c.Name), safeName(c.Display), fmt.Sprint(c.X), fmt.Sprint(c.Y), fmt.Sprint(c.HP), fmt.Sprint(c.Max), fmt.Sprint(c.Dead), c.owner, c.focusID)
				if e := csvw.Write(row); e != nil {
					return e
				}
			}
		}
	}
	if w != nil {
		csvw.Flush()
		return csvw.Error()
	}
	return nil
}
