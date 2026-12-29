package main

import (
	"encoding/binary"
	"errors"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	monsterClass = 0x5bc72c
	braxClass    = 0x5c5514
	maxActors    = 4096
)

var unstable = errors.New("incomplete or changing actor collection")

type actor struct {
	owner, focusID string
	focus          uint32
	ptr, def, kind uint32
	Dead           bool
	Name, Display  string
	X, Y, HP, Max  int32
}
type roster struct {
	credit    damageCredit
	books     map[uint32][]missile
	effects   []floorEffect
	effectsOK bool
	membersOK bool
	spell     spellView
	spellOK   bool
	world     uint32
	depth     int32
	actors    []actor
	lines     []line
	logOK     bool
	player    uint32
}

func uintAt(b []byte, off int) uint32 { return binary.LittleEndian.Uint32(b[off:]) }
func valid(a uint32) bool             { return a >= 0x10000 && a <= 0xffff0000 }
func (r reader) name(b []byte) (string, error) {
	n, cap := uintAt(b, 16), uintAt(b, 20)
	if n > 512 || cap < n || cap < 15 {
		return "", unstable
	}
	if cap >= 16 && n > 0 {
		ptr := uintAt(b, 0)
		if !valid(ptr) {
			return "", unstable
		}
		b = make([]byte, n)
		if err := r(uintptr(ptr), b); err != nil {
			return "", err
		}
	}
	s := strings.ToValidUTF8(string(b[:n]), string(utf8.RuneError))
	if strings.IndexFunc(s, unicode.IsControl) >= 0 {
		return "", unstable
	}
	return s, nil
}
func (r reader) list(m uint32) ([]uint32, error) {
	var bounds [8]byte
	if err := r(uintptr(m)+0xe8, bounds[:]); err != nil {
		return nil, err
	}
	lo, hi := uintAt(bounds[:], 0), uintAt(bounds[:], 4)
	if lo == hi {
		return nil, nil
	}
	if !valid(lo) || hi < lo || hi-lo > 4*maxActors || lo%4 != 0 || hi%4 != 0 {
		return nil, unstable
	}
	data := make([]byte, hi-lo)
	if err := r(uintptr(lo), data); err != nil {
		return nil, err
	}
	out := make([]uint32, len(data)/4)
	for i := range out {
		out[i] = uintAt(data, i*4)
	}
	return out, nil
}
func (r reader) actors(v state) (roster, error) { return r.collect(v, true) }

// Suspended event capture only needs actor identities and ownership.
func (r reader) collect(v state, includeReports bool) (roster, error) {
	m, e := r.word(mapSlot)
	if e != nil || !valid(m) {
		return roster{}, unstable
	}
	start, e := r.word(clockSlot)
	if e != nil || int32(start) != v.Clock {
		return roster{}, unstable
	}
	entries, e := r.list(m)
	if e != nil {
		return roster{}, e
	}
	player, e := r.word(playerSlot)
	if e != nil || !valid(player) {
		return roster{}, unstable
	}
	out := roster{world: m, depth: v.Depth, player: player}
	seen := make(map[uint32]bool)
	names := make(map[uint32][2]string)
	for _, ptr := range entries {
		if !valid(ptr) || seen[ptr] {
			return roster{}, unstable
		}
		seen[ptr] = true
		a, e := r.actorFields(ptr, v, !includeReports)
		if e != nil {
			return roster{}, e
		}
		pair, ok := names[a.def]
		if !ok {
			var b [80]byte
			if e = r(uintptr(a.def)+0x48, b[:]); e != nil {
				return roster{}, e
			}
			pair[0], e = r.name(b[:24])
			if e != nil || pair[0] == "" {
				return roster{}, unstable
			}
			pair[1], e = r.name(b[56:])
			if e != nil {
				return roster{}, e
			}
			if pair[1] == "" {
				pair[1] = pair[0]
			}
			names[a.def] = pair
		}
		a.Name, a.Display = pair[0], pair[1]
		out.actors = append(out.actors, a)
	}
	if includeReports {
		r.relationships(&out)
		out.lines, out.logOK = r.messages()
		if out.logOK && len(out.lines) > 0 {
			out.books = r.books(out)
		}
		out.spell, out.spellOK = r.spell(v)
		out.effects, out.effectsOK = r.effects(m, v)
	} else if members, ok := r.companions(player, out.actors); ok {
		out.membersOK = true
		for i, a := range out.actors {
			if members[a.ptr] {
				out.actors[i].owner = "player"
			}
		}
	}
	playerEnd, e := r.word(playerSlot)
	if e != nil || playerEnd != player {
		return roster{}, unstable
	}
	again, e := r.list(m)
	if e != nil || len(again) != len(entries) {
		return roster{}, unstable
	}
	for i, p := range entries {
		if again[i] != p {
			return roster{}, unstable
		}
	}
	depth, e := r.word(uintptr(m) + 0x74)
	if e != nil || int32(depth) != v.Depth {
		return roster{}, unstable
	}
	end, e := r.word(clockSlot)
	if e != nil || end != start {
		return roster{}, unstable
	}
	world, e := r.word(mapSlot)
	if e != nil || world != m {
		return roster{}, unstable
	}
	return out, nil
}

// During an event stop the game cannot change this record. Copy only
// through the last required field and discard the scratch bytes immediately.
// Preserve the scalar reader for Observer and incomplete spans.
func (r reader) actorFields(ptr uint32, v state, batch bool) (actor, error) {
	if batch {
		var b [0x430]byte
		if r(uintptr(ptr), b[:]) == nil {
			a := actor{ptr: ptr, kind: uintAt(b[:], 0), X: field(b[:], 0x54), Y: field(b[:], 0x58), HP: field(b[:], 0x12c), Max: field(b[:], 0x214), def: uintAt(b[:], 0x3d0)}
			flag := uintAt(b[:], 0x42c)
			if (a.kind != monsterClass && a.kind != braxClass) || a.X < 0 || a.X >= v.Width || a.Y < 0 || a.Y >= v.Height || a.Max <= 0 || !valid(a.def) || flag > 1 {
				return actor{}, unstable
			}
			a.Dead = flag == 1
			return a, nil
		}
	}
	kind, e := r.word(uintptr(ptr))
	if e != nil {
		return actor{}, e
	}
	if kind != monsterClass && kind != braxClass {
		return actor{}, unstable
	}
	a := actor{ptr: ptr, kind: kind}
	var xy [8]byte
	if e = r(uintptr(ptr)+0x54, xy[:]); e != nil {
		return actor{}, e
	}
	a.X, a.Y = field(xy[:], 0), field(xy[:], 4)
	if a.X < 0 || a.X >= v.Width || a.Y < 0 || a.Y >= v.Height {
		return actor{}, unstable
	}
	hp, e := r.word(uintptr(ptr) + 0x12c)
	if e != nil {
		return actor{}, e
	}
	mx, e := r.word(uintptr(ptr) + 0x214)
	if e != nil {
		return actor{}, e
	}
	flag, e := r.word(uintptr(ptr) + 0x42c)
	if e != nil || flag > 1 {
		return actor{}, unstable
	}
	a.Dead = flag == 1
	a.HP, a.Max = int32(hp), int32(mx)
	if a.Max <= 0 {
		return actor{}, unstable
	}
	a.def, e = r.word(uintptr(ptr) + 0x3d0)
	if e != nil || !valid(a.def) {
		return actor{}, unstable
	}
	return a, nil
}
