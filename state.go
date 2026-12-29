package main

import (
	"encoding/binary"
	"errors"
	"fmt"
)

const (
	buildHash  = "3db6daf54a415227c1a554490382753a850533fa7a71e4a8820774ef75ae297f"
	playerSlot = 0x606c64
	mapSlot    = 0x6052e8
	clockSlot  = 0x6038b0
)

type reader func(uintptr, []byte) error
type state struct{ X, Y, Width, Height, HP, MaxHP, MP, MaxMP, Level, XP, Total, Next, Clock, Depth, Gold int32 }

func field(b []byte, at int) int32 { return int32(binary.LittleEndian.Uint32(b[at:])) }
func (r reader) word(addr uintptr) (uint32, error) {
	var b [4]byte
	err := r(addr, b[:])
	return binary.LittleEndian.Uint32(b[:]), err
}
func (r reader) sample() (state, error) {
	p, e := r.word(playerSlot)
	if e != nil {
		return state{}, e
	}
	m, e := r.word(mapSlot)
	if e != nil {
		return state{}, e
	}
	if p < 65536 || m < 65536 || p > 0xfffff000 || m > 0xfffff000 {
		return state{}, errors.New("waiting for player and map")
	}
	var v state
	// Only request known gameplay fields. Do not dump process memory.
	for _, f := range []struct {
		at  uintptr
		dst []*int32
	}{
		{uintptr(p) + 0x54, []*int32{&v.X, &v.Y}},
		{uintptr(m) + 0x54, []*int32{&v.Width, &v.Height}},
		{uintptr(p) + 0x12c, []*int32{&v.HP, &v.MP}},
		{uintptr(p) + 0x214, []*int32{&v.MaxHP, &v.MaxMP}},
		{uintptr(p) + 0x370, []*int32{&v.Level}},
		{uintptr(p) + 0xa18, []*int32{&v.XP, &v.Total}},
		{uintptr(m) + 0x74, []*int32{&v.Depth}},
		{uintptr(p) + 0x620, []*int32{&v.Gold}},
		{clockSlot, []*int32{&v.Clock}},
	} {
		var buf [8]byte
		if e = r(f.at, buf[:4*len(f.dst)]); e != nil {
			return state{}, e
		}
		for i, d := range f.dst {
			*d = field(buf[:], i*4)
		}
	}
	if v.Level < 0 || v.Level >= 50 || v.Width <= 0 || v.Height <= 0 || v.Width > 4096 || v.Height > 4096 || v.X < 0 || v.X >= v.Width || v.Y < 0 || v.Y >= v.Height || v.MaxHP <= 0 || v.MaxMP < 0 || v.XP < 0 || v.Total < 0 {
		return state{}, errors.New("unsupported or transitional values")
	}
	next, e := r.word(0x606b98 + 4*uintptr(v.Level))
	if e != nil {
		return state{}, e
	}
	v.Next = int32(next)
	p2, e := r.word(playerSlot)
	if e != nil {
		return state{}, e
	}
	m2, e := r.word(mapSlot)
	if e != nil {
		return state{}, e
	}
	if p != p2 || m != m2 {
		return state{}, errors.New("changing player or map")
	}
	return v, nil
}
func (v state) text() string {
	return fmt.Sprintf("HP %d/%d  MP %d/%d  XP %d/%d  total %d  level index %d\nFloor %d  Zorkmids %d  XY (%d,%d)  grid %dx%d  spawn clock? %d", v.HP, v.MaxHP, v.MP, v.MaxMP, v.XP, v.Next, v.Total, v.Level, v.Depth+1, v.Gold, v.X, v.Y, v.Width, v.Height, v.Clock)
}
