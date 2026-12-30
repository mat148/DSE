package main

import "testing"

func TestPursuitExtensions(t *testing.T) {
	pkg := func(id, source string) modPackage {
		return modPackage{manifest: manifest{ID: id, Permissions: []string{"monster.pursuit"}}, source: []byte(source), digest: id}
	}
	var h scriptHost
	defer h.close()
	log := h.start([]modPackage{pkg("base", `dse.pursuit("intercept")`), pkg("escort", `dse.pursuit("adaptive") dse.extend_pursuit("followers")`), pkg("merchant", `dse.pursuit("fixed") dse.extend_pursuit("shopkeepers")`)}, newData())
	c := h.subscriptions()
	if c.roleMode(enemy) != pursuitIntercept || c.roleMode(follower) != pursuitAdaptive || c.roleMode(shopkeeper) != pursuitFixed {
		t.Fatal(log)
	}
	h.mods[1].close()
	if c.roleMode(follower) != pursuitOff || c.roleMode(shopkeeper) != pursuitFixed {
		t.Fatal("extension survived unload or affected another mod")
	}
	for _, s := range []string{`dse.extend_pursuit("followers")`, `dse.pursuit("adaptive") dse.extend_pursuit("all")`, `dse.pursuit("fixed") dse.extend_pursuit("followers") dse.extend_pursuit("followers")`} {
		if m, e := loadScript(pkg("invalid", s)); e == nil {
			m.close()
			t.Fatal(s)
		}
	}
}
func TestCompanionDetour(t *testing.T) {
	f := pursuitFrame{pursuitKey: pursuitKey{role: follower, width: 5, height: 4, tiles: 0x100000}, from: mapTile{1, 1}, goal: mapTile{3, 1}}
	cells := make([]byte, 5*4*56)
	for i := 0; i < len(cells); i += 56 {
		cells[i] = 1
	}
	read := reader(func(at uintptr, b []byte) error { copy(b, cells[at-uintptr(f.tiles):]); return nil })
	for _, terrain := range []byte{2, 3} {
		for y := 0; y < 3; y++ {
			cells[(y*5+2)*56] = terrain
		}
		if to, ok := f.followStep(read); !ok || to != (mapTile{1, 2}) {
			t.Fatal(to, ok)
		}
	}
	f.actors = []actor{{ptr: 2, X: 2, Y: 3}}
	if _, ok := f.followStep(read); ok {
		t.Fatal("crossed occupied choke point")
	}
	f.goal = mapTile{1, 2}
	if _, ok := f.followStep(read); ok {
		t.Fatal("stepped onto player")
	}
}

func TestShopkeeperChaseOnly(t *testing.T) {
	const ptr, player = 0x210000, 0x310000
	var hostile, active byte
	var focus byte
	r := reader(func(addr uintptr, b []byte) error {
		switch addr - ptr {
		case 0x474:
		case 0x4fc:
			b[0] = hostile
		case 0x4e4:
			b[0] = active
		case 0x3d8:
			b[2] = focus
		default:
			t.Fatalf("unexpected field %x", addr)
		}
		return nil
	})
	for _, tc := range []struct {
		hostile, active, focus byte
		ok                     bool
	}{
		{0, 0, 0, false}, {0, 1, 0, false}, {1, 0, 0, false}, {1, 1, 0, true}, {1, 1, 0x31, true}, {1, 1, 0x35, false}, {2, 1, 0, false},
	} {
		hostile, active, focus = tc.hostile, tc.active, tc.focus
		if r.pursuitTarget(ptr, player, shopkeeper) != tc.ok {
			t.Fatal(tc)
		}
	}
	var f pursuitFrame
	f.role = shopkeeper
	if !f.walkable([]byte{13, 0, 0, 0, 0}) || f.walkable([]byte{13, 0, 0, 0, 1}) || f.walkable([]byte{7, 0, 0, 0, 0}) {
		t.Fatal("shop floor or merchandise")
	}
	f.role = enemy
	if f.walkable([]byte{13, 0, 0, 0, 0}) {
		t.Fatal("changed legacy floor rules")
	}
}

// A hostile shopkeeper starts a native detour on shop tiles, then
// recalculates when the player moves onto ordinary dungeon ground.
func TestShopkeeperDetour(t *testing.T) {
	f := pursuitFrame{pursuitKey: pursuitKey{role: shopkeeper, width: 6, height: 3, tiles: 0x100000}, from: mapTile{0, 1}, goal: mapTile{4, 1}}
	path := []mapTile{{0, 1}, {0, 2}, {1, 2}, {2, 2}, {3, 2}, {4, 2}, {4, 1}}
	route, ok := f.remember(path)
	if !ok {
		t.Fatal("no initial route")
	}
	cells := make([]byte, 6*3*56)
	for _, point := range path {
		cells[(point.y*6+point.x)*56] = 13
	}
	cells[(2*6+4)*56] = 1
	read := reader(func(at uintptr, b []byte) error { copy(b, cells[at-uintptr(f.tiles):]); return nil })
	f.clock++
	f.from = path[1]
	f.goal = path[5]
	if to, changed, ok := route.next(f, pursuitIntercept, read); !ok || !changed || to != path[2] {
		t.Fatal(to, changed, ok)
	}
	f.from = path[2]
	f.clock++
	f.role = enemy
	if _, _, ok := route.next(f, pursuitIntercept, read); ok {
		t.Fatal("reused a shopkeeper route for an enemy")
	}
}

func TestFollowerRequiresPlayerOwnershipAndReturnTarget(t *testing.T) {
	const actorPtr, player = 0x210000, 0x310000
	for _, a := range []actor{{kind: monsterClass}, {kind: monsterClass, owner: "monster"}, {kind: braxClass, owner: "player"}} {
		if a.matchesRole(follower) {
			t.Fatal("accepted non-companion", a)
		}
	}
	a := actor{kind: monsterClass, owner: "player"}
	if !a.matchesRole(follower) || a.matchesRole(enemy) {
		t.Fatal("wrong companion role")
	}
	var marked, focus byte
	r := reader(func(addr uintptr, b []byte) error {
		switch addr - actorPtr {
		case 0x474:
			b[0] = marked
		case 0x3d8:
			b[2] = focus
		default:
			t.Fatalf("unexpected field %x", addr)
		}
		return nil
	})
	if r.pursuitTarget(actorPtr, player, follower) {
		t.Fatal("accepted an unmarked actor")
	}
	marked = 1
	if !r.pursuitTarget(actorPtr, player, follower) {
		t.Fatal("rejected return to owner")
	}
	focus = 0x42
	if r.pursuitTarget(actorPtr, player, follower) {
		t.Fatal("overrode combat target")
	}
}
