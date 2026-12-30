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
	put(648, base+680)
	put(660, weaponClass)
	put(680, vendingMachineClass)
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
	put(680, armorClass)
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
