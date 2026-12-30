package main

import (
	"encoding/binary"
	"testing"
)

func TestCompanionPermissions(t *testing.T) {
	for _, tc := range []struct {
		source string
		grants []string
		valid  bool
	}{
		{`dse.companion_controls("defensive", true)`, []string{companionPermission, "ui.hud"}, true},
		{`dse.companion_controls("defensive", true)`, []string{"ui.hud"}, false},
		{`dse.companion_controls("aggressive", false)`, []string{companionPermission}, false},
		{`dse.companion_controls("random", false)`, []string{companionPermission, "ui.hud"}, false},
		{`dse.companion_controls("passive", false) dse.companion_controls("passive", true)`, []string{companionPermission, "ui.hud"}, false},
	} {
		var h scriptHost
		pkg := modPackage{manifest: manifest{ID: "escort", Permissions: tc.grants}, source: []byte(tc.source)}
		log := h.start([]modPackage{pkg}, newData())
		plan := h.subscriptions()
		if plan.party.active() != tc.valid || plan.roleMode(enemy) != pursuitOff || (plan.roleMode(follower) != pursuitOff) != tc.valid {
			t.Fatal(tc, log)
		}
		h.close()
		if plan.party.active() {
			t.Fatal("controller survived shutdown")
		}
	}
}
func TestIndependentOrders(t *testing.T) {
	roster := map[uint32]tracked{}
	for i := 1; i <= 4; i++ {
		a := actor{kind: monsterClass, owner: "player", HP: 10, Name: "same", ptr: uint32(i)}
		if i == 3 {
			a.owner = ""
		}
		if i == 4 {
			a.Dead = true
		}
		roster[a.ptr] = tracked{a, i}
	}
	var s companionTeam
	team := s.sync(roster, defensive)
	if len(team) != 2 || team[0].id != 1 || team[1].id != 2 {
		t.Fatal(team)
	}
	first, second := s.orders[1], s.orders[2]
	if first.allow(3, false) || !first.allow(3, true) {
		t.Fatal("defensive")
	}
	first.mode = passive
	second.mode = aggressive
	if first.allow(3, true) || !second.allow(3, false) {
		t.Fatal("shared stance")
	}
	second.command(3)
	if !second.allow(3, false) || second.allow(4, true) || first.target != 0 {
		t.Fatal("shared order")
	}
	second.advance(false, false, false)
	if !second.returning || second.allow(4, true) {
		t.Fatal("did not regroup")
	}
	second.advance(false, false, true)
	if !second.allow(4, false) {
		t.Fatal("did not resume")
	}
	second.command(3)
	for i := 0; i < 3; i++ {
		second.advance(false, true, false)
	}
	if !second.returning || second.target != 0 {
		t.Fatal("unreachable target")
	}
	s.selected = 1
	next := roster[1]
	next.id = 5
	roster[1] = next
	s.sync(roster, defensive)
	if s.selected != 0 || s.orders[1] != nil || s.orders[5].mode != defensive || s.orders[2] != second {
		t.Fatal("reused actor inherited state")
	}
}
func TestCompanionPicture(t *testing.T) {
	a := tracked{actor: actor{kind: monsterClass, owner: "player", ptr: 0x10000, def: 0x11000}}
	data := map[uintptr][]byte{}
	put := func(addr uintptr, values ...uint32) {
		x := make([]byte, len(values)*4)
		for i, v := range values {
			binary.LittleEndian.PutUint32(x[i*4:], v)
		}
		data[addr] = x
	}
	put(0x103d0, a.def)
	put(0x1038c, 0x20000)
	put(0x20320, 0x30000)
	put(0x30000, 0x40000)
	put(0x40000, 0, 0x50000, 3, 1, 4, 0x60000)
	put(0x50000, 0x70000, 0x108)
	put(0x70000, 2, 0x80000)
	put(0x80000, 0, 0x334455)
	put(0x60000, 0xff000100)
	r := reader(func(addr uintptr, dst []byte) error {
		if len(data[addr]) != len(dst) {
			return unstable
		}
		copy(dst, data[addr])
		return nil
	})
	pic := r.companionPortrait(a)
	if pic == nil || pic.Bounds().Dx() != 1 {
		t.Fatal("portrait crop")
	}
	red, _, _, _ := pic.At(1, 0).RGBA()
	if red != 0x5555 {
		t.Fatal("palette")
	}
	put(0x60000, 0x0200)
	if r.companionPortrait(a) != nil {
		t.Fatal("invalid palette")
	}
}
