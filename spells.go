package main

import (
	"encoding/csv"
	"fmt"
	"io"
)

const spellHeader = "elapsed_ms,clock_candidate,floor,event,selected_spell,type_code,aim_x,aim_y,mp_drop"

type spellView struct {
	ptr                   uint32
	name                  string
	kind, x, y, base, min int32
}

// The UI selection and aim point can persist independently. Neither proves a cast.
func (r reader) spell(v state) (spellView, bool) {
	var a, b [28]byte
	if r(0x6071c0, a[:]) != nil {
		return spellView{}, false
	}
	p := uintAt(a[:], 24)
	if p == 0 {
		return spellView{}, true
	}
	if !valid(p) || p%4 != 0 {
		return spellView{}, false
	}
	var bounds, again [8]byte
	if r(0x60719c, bounds[:]) != nil {
		return spellView{}, false
	}
	lo, hi := uintAt(bounds[:], 0), uintAt(bounds[:], 4)
	if !valid(lo) || hi <= lo || hi-lo > 65536 || lo%4 != 0 || hi%4 != 0 {
		return spellView{}, false
	}
	defs := make([]byte, hi-lo)
	if r(uintptr(lo), defs) != nil {
		return spellView{}, false
	}
	for i := 0; i < len(defs); i += 4 {
		if uintAt(defs, i) != p {
			continue
		}
		var f [0xb8]byte
		if r(uintptr(p), f[:]) != nil {
			return spellView{}, false
		}
		name, e := r.name(f[4:28])
		if e != nil || name == "" || r(0x60719c, again[:]) != nil || bounds != again || r(0x6071c0, b[:]) != nil || a != b {
			return spellView{}, false
		}
		slot, e := r.word(uintptr(lo) + uintptr(i))
		if e != nil || slot != p {
			return spellView{}, false
		}
		x, y := field(a[:], 4), field(a[:], 0)
		if x < 0 || x >= v.Width || y < 0 || y >= v.Height {
			x, y = -1, -1
		}
		return spellView{p, name, field(f[:], 0x78), x, y, field(f[:], 0xac), field(f[:], 0xb4)}, true
	}
	return spellView{}, false
}

type spellTrace struct {
	out          io.Writer
	prior        spellView
	ok           bool
	aimed, spent bool
	at           int64
	clock        int32
}

func (t *spellTrace) sample(ms int64, v, prev state, s roster, reset bool) error {
	cur := s.spell
	changed := cur != t.prior || s.spellOK != t.ok
	drop := prev.MP - v.MP
	if reset || prev.MaxMP != v.MaxMP {
		drop = 0
	}
	if drop < 0 {
		drop = 0
	}
	same := !reset && v.MaxMP == prev.MaxMP && s.spellOK && t.ok && cur.ptr != 0 && cur.ptr == t.prior.ptr && cur.name == t.prior.name
	if !same || ms-t.at > 750 || v.Clock < t.clock || v.Clock-t.clock > 1 {
		t.aimed = false
		t.spent = false
	}
	if same && changed {
		t.aimed = cur.x >= 0 && t.prior.x >= 0 && (cur.x != t.prior.x || cur.y != t.prior.y) && v.Clock-prev.Clock <= 1
		t.at, t.clock, t.spent = ms, v.Clock, false
	}
	if drop > 0 {
		if t.spent || drop < cur.min || drop > cur.base || cur.min < 0 {
			t.aimed = false
		}
		t.spent = t.aimed
	}
	t.prior, t.ok = cur, s.spellOK
	if !reset && !changed && drop == 0 {
		return nil
	}
	event := "selection_or_aim"
	if reset {
		event = "baseline"
	} else if drop > 0 {
		event = "mp_drop"
	}
	name, kind, x, y := "", "", "", ""
	if !s.spellOK {
		event = "unavailable"
	} else if cur.ptr != 0 {
		name, kind = safeName(cur.name), fmt.Sprint(cur.kind)
		if cur.x >= 0 {
			x, y = fmt.Sprint(cur.x), fmt.Sprint(cur.y)
		}
	}
	if t.out == nil {
		return nil
	}
	w := csv.NewWriter(t.out)
	if e := w.Write([]string{fmt.Sprint(ms), fmt.Sprint(v.Clock), fmt.Sprint(v.Depth + 1), event, name, kind, x, y, fmt.Sprint(drop)}); e != nil {
		return e
	}
	w.Flush()
	return w.Error()
}
