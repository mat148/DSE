package main

import (
	"encoding/binary"
	"testing"
)

// A follower west of a machine must step south, even though the tile
// beneath the machine is normal floor and east wins a shortest-path tie.
func TestFollowerFurniture(t *testing.T) {
	const base = 0x100000
	f := pursuitFrame{pursuitKey: pursuitKey{role: follower, width: 5, height: 2, tiles: base}, goal: mapTile{4, 1}}
	data := make([]byte, 1024)
	read := reader(func(at uintptr, b []byte) error { copy(b, data[at-base:]); return nil })
	put := func(offset int, v uint32) { binary.LittleEndian.PutUint32(data[offset:], v) }
	for i := 0; i < 10; i++ {
		put(i*56, 1)
	}
	// One loose item and one machine on the same square.
	put(56+36, base+600)
	put(56+40, 2)
	put(600, base+620)
	put(604, base+640)
	put(620, base+640)
	put(624, base+600)
	put(628, base+660)
	put(640, base+600)
	put(644, base+620)
	put(648, base+760)
	put(660, weaponClass)
	put(760, 0x5af324)
	put(760+0x40, 1)
	for _, want := range []mapTile{{0, 1}, {1, 1}, {2, 1}, {3, 1}} {
		if got, ok := f.followStep(read); !ok || got != want {
			t.Fatalf("from %v got %v, want %v", f.from, got, want)
		}
		f.from = want
	}
	f.from = mapTile{}
	put(5*56, 2)
	if _, ok := f.followStep(read); ok {
		t.Fatal("walked through machine when detour sealed")
	}
	// An unknown solid type must block as well.
	put(760, 0x701234)
	put(760+0x40, 256)
	if _, ok := f.followStep(read); ok {
		t.Fatal("ignored nonzero collision field")
	}
	// The same object becomes passable without changing its class.
	put(760+0x40, 0)
	if got, ok := f.followStep(read); !ok || got != (mapTile{1, 0}) {
		t.Fatal("stale collision after state change")
	}
	put(760, armorClass)
	if got, ok := f.followStep(read); !ok || got != (mapTile{1, 0}) {
		t.Fatal("loose items blocked floor")
	}
	put(644, 0)
	if _, ok := f.followStep(read); ok {
		t.Fatal("trusted broken list")
	}
	put(56+40, 65)
	if _, ok := f.followStep(read); ok {
		t.Fatal("ignored work limit")
	}
}

// Two open chests north of a bookshelf and three decorative shelves.
// The left detour is shorter. Closing it should send the follower east.
func TestFollowerShelfRow(t *testing.T) {
	const base = 0x100000
	f := pursuitFrame{pursuitKey: pursuitKey{role: follower, width: 6, height: 3, tiles: base}, from: mapTile{1, 2}, goal: mapTile{3, 0}}
	data := make([]byte, 3072)
	read := reader(func(at uintptr, b []byte) error { copy(b, data[at-base:]); return nil })
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(data[off:], v) }
	for i := 0; i < 18; i++ {
		put(i*56, 1)
	}
	place := func(x, y int, kind, solid uint32) {
		i := y*6 + x
		root := 1024 + i*96
		put(i*56+36, uint32(base+root))
		put(i*56+40, 1)
		for _, off := range []int{0, 4} {
			put(root+off, uint32(base+root+8))
			put(root+8+off, uint32(base+root))
		}
		put(root+16, uint32(base+root+20))
		put(root+20, kind)
		put(root+20+0x40, solid)
	}
	place(1, 1, 0x5af42c, 1)
	for x := 2; x <= 4; x++ {
		place(x, 1, 0x5afd5c, 1)
	}
	place(1, 0, 0x5b0034, 0)
	place(2, 0, 0x5b0034, 0)
	place(0, 2, 0x5af9d4, 0)
	for _, want := range []mapTile{{0, 2}, {0, 1}, {0, 0}, {1, 0}, {2, 0}} {
		if got, ok := f.followStep(read); !ok || got != want {
			t.Fatalf("from %v got %v, want %v", f.from, got, want)
		}
		f.from = want
	}
	f.from = mapTile{1, 2}
	put(6*56, 2)
	if got, ok := f.followStep(read); !ok || got != (mapTile{2, 2}) {
		t.Fatal("missed east detour", got)
	}
	put(11*56, 2)
	if _, ok := f.followStep(read); ok {
		t.Fatal("crossed solid shelf row")
	}
}

// A crowded side aisle is closer to the player than the follower. Scanning
// it during the reverse search would exhaust the list budget before arrival.
func TestFollowerSkipsOffRouteLoot(t *testing.T) {
	const base = 0x100000
	f := pursuitFrame{pursuitKey: pursuitKey{role: follower, width: 6, height: 2, tiles: base}, goal: mapTile{5, 0}}
	data := make([]byte, 12*56)
	for i := 0; i < 12; i++ {
		data[i*56] = 1
		if i >= 6 {
			binary.LittleEndian.PutUint32(data[i*56+36:], base+4096)
			binary.LittleEndian.PutUint32(data[i*56+40:], 32)
		}
	}
	read := reader(func(at uintptr, b []byte) error {
		if at >= base+uintptr(len(data)) {
			t.Fatal("inspected off-route pile")
		}
		copy(b, data[at-base:])
		return nil
	})
	if got, ok := f.followStep(read); !ok || got != (mapTile{1, 0}) {
		t.Fatal(got, ok)
	}
}
