package main

import (
	"slices"
	"strings"
	"testing"
)

const storageDefaultTitle = "Locker (Unlabeled)"

func TestStorageStatus(t *testing.T) {
	c := capturePlan{storageRules: []*storageRule{{label: "Locker"}}}
	if !strings.Contains(c.storageStatus(itemCatalog{}), "unavailable") {
		t.Fatal("empty catalog")
	}
	for _, tc := range []struct {
		name  string
		kind  uint32
		ready bool
	}{
		{"Other", 5, false}, {storageDefaultTitle, 1, false}, {storageDefaultTitle, 2, true}, {"Locker", 2, false},
	} {
		it := itemInfo{tc.name, tc.kind, 1}
		cat := itemCatalog{"Locker", map[uint32]itemInfo{1: it}, map[string]itemInfo{it.name: it}}
		if strings.Contains(c.storageStatus(cat), "detected") != tc.ready {
			t.Fatal(tc, c.storageStatus(cat))
		}
		delete(cat.byName, it.name)
		if strings.Contains(c.storageStatus(cat), "detected") {
			t.Fatal("ambiguous item")
		}
	}
}

func TestIndependentCapabilities(t *testing.T) {
	for _, allow := range []bool{false, true} {
		patrol := modPackage{manifest: manifest{ID: "patrol", Permissions: []string{"monster.pursuit", visionPermission, peacePermission}}, source: []byte(`dse.pursuit("adaptive") dse.correct_facing() dse.prevent_random_peace()`), digest: "patrol-v1"}
		locker := modPackage{manifest: manifest{ID: "locker", Permissions: []string{containerPermission}}, source: []byte(`dse.container("Locker","","")`), digest: "locker-v1"}
		if err := locker.addContent("itemDB.xml", []byte(`<itemDB><item name="Locker (Unlabeled)"><armour type="sleeve"/></item></itemDB>`)); err != nil {
			t.Fatal(err)
		}
		entries := []modEntry{{pkg: locker}, {pkg: patrol}}
		_, storageOption := entries[0].preference()
		pref, aiOption := entries[1].preference()
		if storageOption || !aiOption {
			t.Fatal("incorrect preference visibility")
		}
		selection := choices{Enabled: map[string]string{locker.ID: locker.digest, patrol.ID: patrol.digest}}
		*pref.field(&selection) = allow
		pkgs, e := selection.pick(entries)
		if e != nil {
			t.Fatal(e)
		}
		var h scriptHost
		log := h.start(pkgs, newData())
		plan := h.subscriptions()
		if !plan.hasStorage() || plan.pursuitMode() != pursuitAdaptive || !plan.wantsAwareness(sightFacing) || plan.wantsAwareness(randomPeace) == allow || plan.allowsRandomPeace() != allow {
			t.Fatal(log)
		}
		h.mods[0].close()
		if plan.hasStorage() || !plan.wantsAwareness(sightFacing) {
			t.Fatal("storage and AI lifetimes coupled")
		}
		h.close()
		if plan.hasStorage() || plan.pursuitMode() != pursuitOff || plan.wantsAwareness(sightFacing) || plan.wantsAwareness(randomPeace) {
			t.Fatal("rules still active after unload")
		}
	}
}

func TestPortableFullContainer(t *testing.T) {
	at := mapTile{51, 50}
	v := state{Depth: pocketDepth, Width: 100, Height: 100, X: 50, Y: 50, HP: 10}
	carrier := storageItem{container: "Vault", name: "Vault", title: "Tools", ptr: 1, cls: armorClass, itemState: itemState{Kind: 2, Count: 1}}
	items := make([]storageItem, bagSlots)
	for i := range items {
		items[i] = storageItem{ptr: uint32(i + 2), name: "Apple", itemState: itemState{Kind: 5, Count: int32(i + 1)}}
	}
	cell := carryAt(0)
	placed := storageWorld{v: v, containers: map[mapTile]*placedContainer{at: {at: at, carrier: carrier, items: items}}, vacant: cell}
	q, reason := placed.request(storageLift, at, 0)
	if reason != "" {
		t.Fatal(reason)
	}
	lift, reason := placed.plan(q)
	if reason != "" {
		t.Fatal(reason)
	}
	packed := storageWorld{v: v, hand: carrier, packed: map[mapTile][]storageItem{cell: items}, free: []mapTile{at}}
	packed.hand.title = carryTitle(carrier.title, cell)
	if !lift.matches(&placed, &packed) {
		t.Fatal("lift lost identity")
	}
	q, reason = packed.request(storageDirect, at, 0)
	if reason != "" {
		t.Fatal(reason)
	}
	drop, reason := packed.plan(q)
	if reason != "" || !drop.matches(&packed, &placed) {
		t.Fatal("round trip", reason)
	}
	packed.bag[10] = packed.hand
	if _, reason = packed.plan(q); reason == "" {
		t.Fatal("accepted duplicate claim")
	}
	packed.bag[10] = storageItem{}
	packed.v.Depth = 0
	if _, reason = packed.plan(q); reason == "" {
		t.Fatal("allowed placement outside dimension")
	}
}

func TestContainerDepth(t *testing.T) {
	bases := []mapTile{{49, 51}, {50, 51}, {50, 52}, {50, 53}, {50, 54}}
	b := &storageWorld{containers: map[mapTile]*placedContainer{}}
	for i := len(bases) - 1; i >= 0; i-- {
		at := bases[i]
		b.containers[at] = &placedContainer{at: at}
	}
	var u storageUI
	u.setWorld(b)
	if !slices.Equal(u.order, bases) {
		t.Fatalf("base order %v", u.order)
	}
	for _, tile := range []int{32, 64} {
		for _, tc := range []struct {
			player  mapTile
			covered bool
		}{
			{mapTile{50, 53}, true}, {mapTile{50, 51}, false}, {mapTile{51, 53}, false}, {mapTile{50, 54}, false},
		} {
			base := mapTile{50, 52}
			lo, hi := containerRows(base, tc.player, false, tile)
			start, end := containerRows(base, tc.player, true, tile)
			if start != 0 || end != lo || hi != 2*tile || (tc.covered && lo != tile) || (!tc.covered && lo != hi) {
				t.Fatalf("tile %d player %v: %d..%d and %d..%d", tile, tc.player, lo, hi, start, end)
			}
		}
	}
}
