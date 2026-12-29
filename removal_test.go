package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestReverseRecipeOrder(t *testing.T) {
	r, rows := recipeFixture()
	n := len(r.stock)
	embedded := []recipeDef{{5, false, "forge"}, {1, true, "found"}, {2, true, "unknown"}}
	rows[1] = append(rows[1], n+1)
	rows[5] = append(rows[5], n)
	level := append(make([]byte, 32), encodeRecipes(rows)...)
	level = append(level, "inventory"...)
	migrated, e := r.migrate(level, embedded, nil)
	if e != nil {
		t.Fatal(e)
	}
	b, e := locateRecipes(migrated, append(append(r.stock, r.extra...), embedded...))
	if e != nil || b == nil {
		t.Fatal(e)
	}
	b.rows[3] = append(b.rows[3], n+2)
	migrated = append(append(migrated[:32], encodeRecipes(b.rows)...), "inventory"...)
	reverse := recipeLayout{stock: r.stock, previous: r.extra, extra: r.extra[1:]}
	got, e := reverse.reverse(migrated, embedded)
	if e != nil {
		t.Fatal(e)
	}
	rows[1][3] = n + 3
	rows[5] = append([]int{n}, rows[5]...)
	rows[5][4] = n + 2
	rows[3] = append(rows[3], n+1)
	expected := append(append(make([]byte, 32), encodeRecipes(rows)...), "inventory"...)
	if !bytes.Equal(got, expected) {
		t.Fatal("changed retained definitions, secrets or inventory")
	}
	reverse.previous = reverse.extra
	reverse.extra = nil
	restored, e := reverse.reverse(got, embedded)
	if e != nil || !bytes.Equal(restored, level) {
		t.Fatal("round trip", e)
	}
	if _, e = reverse.reverse(append(got, got...), embedded); e == nil {
		t.Fatal("ambiguous layout accepted")
	}
}

func removalMarker(t *testing.T, s saveStore) campaignRecord {
	t.Helper()
	var r campaignRecord
	b, e := os.ReadFile(s.campaignPath())
	if e != nil || json.Unmarshal(b, &r) != nil {
		t.Fatal("missing marker", e)
	}
	return r
}
func TestRemovalProtectsProgress(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	ch := makeRecipeSave(t, s, "Player")
	r, _ := recipeFixture()
	closed := func() error { return nil }
	if e := s.prepareCampaign(strings.Repeat("b", 64), r, closed); e != nil {
		t.Fatal(e)
	}
	prev := removalMarker(t, s)
	path := filepath.Join(s.gameDir, ch.Slot, "level0.dat")
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	campaignFile(t, path, string(b)+"carried item")
	d := newData()
	d.Mods["storage"] = modValues{"contents": "rare ring"}
	if e = s.checkpoint(ch, d); e != nil {
		t.Fatal(e)
	}
	before, _ := s.slotSnapshot(ch.Slot)
	rev := recipeLayout{stock: r.stock, previous: r.extra, other: "changed"}
	if e = s.removeRecipes(prev, "", rev, closed); e == nil || !strings.Contains(e.Error(), "may depend") {
		t.Fatal(e)
	}
	after, _ := s.slotSnapshot(ch.Slot)
	if !maps.Equal(before, after) || !reflect.DeepEqual(prev, removalMarker(t, s)) {
		t.Fatal("blocked removal changed data")
	}
	rev.other = r.other
	if e = s.removeRecipes(prev, "", rev, closed); e != nil {
		t.Fatal(e)
	}
	current, e := os.ReadFile(path)
	if e != nil || !bytes.HasSuffix(current, []byte("carried item")) {
		t.Fatal("lost item", e)
	}
	data, e := s.load(ch)
	if e != nil || !reflect.DeepEqual(data.Mods, d.Mods) {
		t.Fatal("lost mod data", e)
	}
}
func TestInterruptedRemoval(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	ch := makeRecipeSave(t, s, "A")
	makeRecipeSave(t, s, "B")
	original, _ := s.campaignSlots()
	r, _ := recipeFixture()
	closed := func() error { return nil }
	id := strings.Repeat("e", 64)
	if e := s.prepareCampaign(id, r, closed); e != nil {
		t.Fatal(e)
	}
	rev := recipeLayout{stock: r.stock, previous: r.extra, other: "empty"}
	e := s.removeRecipes(removalMarker(t, s), "", rev, func() error {
		now, _ := s.campaignSlots()
		if now[ch.Slot] == original[ch.Slot] {
			return os.ErrExist
		}
		return nil
	})
	if e == nil {
		t.Fatal("expected interruption")
	}
	pending := removalMarker(t, s)
	if pending.Removing == nil || s.checkCampaign(id) == nil || s.prepareCampaign(id, r, closed) == nil {
		t.Fatal("missing guard")
	}
	if e = s.removeRecipes(pending, "", rev, closed); e != nil {
		t.Fatal(e)
	}
	final, e := s.campaignSlots()
	if e != nil || !maps.Equal(original, final) {
		t.Fatal("different saves after retry", e)
	}
	if _, e = os.Stat(s.campaignPath()); !os.IsNotExist(e) {
		t.Fatal("stale marker")
	}
}
func TestUnknownRecipeHistory(t *testing.T) {
	r, rows := recipeFixture()
	original := append(make([]byte, 32), encodeRecipes(rows)...)
	migrated, e := r.migrate(original, nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	r.extra[0].key = "unrelated"
	r.requireSource = true
	if _, e = r.migrate(migrated, nil, nil); e == nil {
		t.Fatal("adopted foreign indices")
	}
}

func TestRemovalPackageIdentity(t *testing.T) {
	a, b, c := testContent(t, "a", "Mint"), testContent(t, "b", "Tea"), testContent(t, "c", "Leaf")
	_, id, e := mergeContent([]modPackage{a, b})
	if e != nil {
		t.Fatal(e)
	}
	prev := campaignRecord{Content: id}
	if _, e = previousPackages(prev, []modPackage{a}, []modPackage{a, b, c}); e != nil {
		t.Fatal(e)
	}
	prev.Packages = []string{"a", "b"}
	if _, e = previousPackages(prev, nil, []modPackage{c, b, a}); e != nil {
		t.Fatal(e)
	}
	if _, e = previousPackages(prev, nil, []modPackage{a, c}); e == nil {
		t.Fatal("accepted missing mod")
	}
	if _, e = previousPackages(prev, nil, []modPackage{a, testContent(t, "b", "Changed")}); e == nil {
		t.Fatal("accepted replaced content")
	}
}

func TestPristineRemoval(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	ch := makeRecipeSave(t, s, "Taylor")
	d := newData()
	d.Mods["other"] = modValues{"contents": "ring"}
	if e := s.checkpoint(ch, d); e != nil {
		t.Fatal(e)
	}
	before, _ := s.slotSnapshot(ch.Slot)
	r, _ := recipeFixture()
	closed := func() error { return nil }
	if e := s.prepareCampaign(strings.Repeat("a", 64), r, closed); e != nil {
		t.Fatal(e)
	}
	rev := recipeLayout{stock: r.stock, previous: r.extra, other: "empty"}
	if e := s.removeRecipes(removalMarker(t, s), "", rev, closed); e != nil {
		t.Fatal(e)
	}
	after, e := s.slotSnapshot(ch.Slot)
	if e != nil || !maps.Equal(before, after) {
		t.Fatal("slot changed", e)
	}
	got, e := s.load(ch)
	if e != nil || !reflect.DeepEqual(d.Mods, got.Mods) {
		t.Fatal("lost data", e)
	}
}
