package main

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func recipeFixture() (recipeLayout, recipeLists) {
	var r recipeLayout
	var rows recipeLists
	for t := range rows {
		for j := 0; j < 3; j++ {
			rows[t] = append(rows[t], len(r.stock))
			r.stock = append(r.stock, recipeDef{t, false, "base"})
		}
	}
	r.other = "fixed"
	r.extra = []recipeDef{{2, false, "glue"}, {5, false, "bell"}, {3, true, "secret"}}
	return r, rows
}

func TestRecipesKnownAndHidden(t *testing.T) {
	r, rows := recipeFixture()
	n := len(r.stock)
	embedded := []recipeDef{{2, false, "old"}, {1, true, "discovered"}, {1, true, "locked"}}
	rows[2] = append(rows[2], n)
	rows[1] = append(rows[1], n+1)
	level := append(make([]byte, 33), encodeRecipes(rows)...)
	level = append(level, "suffix"...)
	out, e := r.migrate(level, embedded, nil)
	if e != nil {
		t.Fatal(e)
	}
	rows[2] = append([]int{n}, rows[2]...)
	rows[2][4] = n + 3
	rows[1][3] = n + 4
	rows[5] = append([]int{n + 1}, rows[5]...)
	want := append(append(make([]byte, 33), encodeRecipes(rows)...), "suffix"...)
	if !bytes.Equal(out, want) {
		t.Fatal("unexpected lists or surrounding data")
	}
	if b, e := r.migrate(out, embedded, nil); e != nil || b != nil {
		t.Fatal("not idempotent", e)
	}
	if _, e = r.migrate(append(level, level...), embedded, nil); e == nil {
		t.Fatal("ambiguous player accepted")
	}
	if _, e = r.migrate(level[:len(level)-12], embedded, nil); e == nil {
		t.Fatal("truncated player accepted")
	}
}

func makeRecipeSave(t *testing.T, s saveStore, name string) character {
	t.Helper()
	ch := character{name, name + ".dredmorsave"}
	write := func(file string, b []byte) { campaignFile(t, filepath.Join(s.gameDir, ch.Slot, file), string(b)) }
	m := make([]byte, 48+len(name))
	copy(m, "DMET\x01\x00\x00\x00")
	binary.LittleEndian.PutUint32(m[8:], uint32(len(name)))
	copy(m[12:], name)
	copy(m[len(m)-4:], "dmet")
	write("metadata.dat", m)
	g := []byte("DRDM")
	push := func(v ...int) {
		for _, x := range v {
			g = binary.LittleEndian.AppendUint32(g, uint32(x))
		}
	}
	push(1, 1, 4, len(ch.Slot))
	g = append(g, ch.Slot...)
	push(0, 1, 0, 0, 1, 0, 0, 0, 0, 0)
	write("savegame.dat", g)
	_, rows := recipeFixture()
	level := make([]byte, 32)
	copy(level, "DLEV")
	write("level0.dat", append(level, encodeRecipes(rows)...))
	return ch
}

func TestRecipeCampaign(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	ch := makeRecipeSave(t, s, "Ada")
	d := newData()
	d.Mods["herbs"] = modValues{"harvest": "pear"}
	if e := s.checkpoint(ch, d); e != nil {
		t.Fatal(e)
	}
	r, _ := recipeFixture()
	closed := func() error { return nil }
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if e := s.prepareCampaign(a, r, closed); e != nil {
		t.Fatal(e)
	}
	first, e := s.fingerprint(ch)
	if e != nil {
		t.Fatal(e)
	}
	if e = s.prepareCampaign(a, r, closed); e != nil {
		t.Fatal(e)
	}
	if second, e := s.fingerprint(ch); e != nil || first != second {
		t.Fatal("repeat changed save", e)
	}
	r.extra = append(r.extra, recipeDef{0, false, "tea"})
	if e = s.prepareCampaign(b, r, closed); e != nil {
		t.Fatal(e)
	}
	if second, e := s.fingerprint(ch); e != nil || first == second {
		t.Fatal("new recipe missing", e)
	}
	if got, e := s.load(ch); e != nil || !reflect.DeepEqual(got.Mods, d.Mods) {
		t.Fatal("lost state", e)
	}
	r.extra = r.extra[:3]
	if s.prepareCampaign(a, r, closed) == nil {
		t.Fatal("removed a recipe")
	}
	if s.releaseCampaign() == nil {
		t.Fatal("lost binding")
	}
}

func TestRecipeRefusesPartialMigration(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	ch := makeRecipeSave(t, s, "Ada")
	r, _ := recipeFixture()
	original, _ := s.fingerprint(ch)
	bad := makeRecipeSave(t, s, "Zed")
	path := filepath.Join(s.gameDir, bad.Slot, "level0.dat")
	campaignFile(t, path, "DLEV"+strings.Repeat("\x00", 80))
	if e := s.prepareCampaign(strings.Repeat("c", 64), r, func() error { return nil }); e == nil {
		t.Fatal("invalid save accepted")
	}
	if after, e := s.fingerprint(ch); e != nil || original != after {
		t.Fatal("partially migrated", e)
	}
	if _, err := os.Stat(s.campaignPath()); !os.IsNotExist(err) {
		t.Fatal("premature binding")
	}
}

func TestRecipeMigrationRetry(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	a := makeRecipeSave(t, s, "Ada")
	z := makeRecipeSave(t, s, "Zed")
	beforeA, _ := s.fingerprint(a)
	beforeZ, _ := s.fingerprint(z)
	r, _ := recipeFixture()
	id := strings.Repeat("d", 64)
	// Simulate another process starting between two slot commits.
	err := s.prepareCampaign(id, r, func() error {
		if key, _ := s.fingerprint(a); key != beforeA {
			return os.ErrExist
		}
		return nil
	})
	afterA, _ := s.fingerprint(a)
	afterZ, _ := s.fingerprint(z)
	if err == nil || afterA == beforeA || afterZ != beforeZ {
		t.Fatal(err, afterA, afterZ)
	}
	if err = s.prepareCampaign(id, r, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	endA, _ := s.fingerprint(a)
	endZ, _ := s.fingerprint(z)
	if endA != afterA || endZ == beforeZ {
		t.Fatal("retry didn't finish exactly once")
	}
}

func TestRecipeInsertingEarlierPackage(t *testing.T) {
	r, rows := recipeFixture()
	n := len(r.stock)
	r.extra = []recipeDef{{5, false, "jam"}, {5, false, "pickle"}, {1, true, "secret"}}
	rows[1] = append(rows[1], n+1)
	rows[5] = append(rows[5], n)
	level := append(make([]byte, 32), encodeRecipes(rows)...)
	prev, ok := recipePositions([]string{"pickle", "secret"}, r.keys())
	if !ok {
		t.Fatal("missing previous recipes")
	}
	out, e := r.migrate(level, nil, prev)
	if e != nil {
		t.Fatal(e)
	}
	rows[1][3] = n + 2
	rows[5][3] = n + 1
	rows[5] = append([]int{n}, rows[5]...)
	if !bytes.Equal(out[32:], encodeRecipes(rows)) {
		t.Fatal("prior DSE recipes changed")
	}
	if _, ok = recipePositions([]string{"secret", "jam"}, r.keys()); ok {
		t.Fatal("accepted reordering")
	}
}

func TestRecipeCollisionAndRace(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	ch := makeRecipeSave(t, s, "Ada")
	r, _ := recipeFixture()
	tmp := t.TempDir()
	p, e := s.planRecipes(ch.Slot, tmp, r, nil)
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(s.gameDir, ch.Slot, p.floor)
	original, _ := os.ReadFile(path)
	campaignFile(t, p.staged, "tampered")
	if e = s.installRecipes(p, func() error { return nil }); e == nil {
		t.Fatal("tampered replacement accepted")
	}
	if now, _ := os.ReadFile(path); !bytes.Equal(now, original) {
		t.Fatal("changed original")
	}
	p, e = s.planRecipes(ch.Slot, t.TempDir(), r, nil)
	if e != nil {
		t.Fatal(e)
	}
	campaignFile(t, path, "external change")
	if e = s.installRecipes(p, func() error { return nil }); e == nil {
		t.Fatal("stale plan accepted")
	}
	if now, _ := os.ReadFile(path); string(now) != "external change" {
		t.Fatal("concurrent change overwritten")
	}
}

func TestRecipeAutosaveIdentity(t *testing.T) {
	for _, tc := range []struct {
		slot, name string
		depth      int32
		valid      bool
	}{
		{autoSlot, "Ada", -1, true},
		{autoSlot, "Ada", 0, true},
		{autoSlot, "Eva", 0, false},
		{"other.dredmorsave", "Ada", 0, false},
		{autoSlot, "Ada", -3, false},
	} {
		s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
		ch := makeRecipeSave(t, s, "Ada")
		dst := filepath.Join(s.gameDir, tc.slot)
		if err := os.Rename(filepath.Join(s.gameDir, ch.Slot), dst); err != nil {
			t.Fatal(err)
		}
		for _, file := range []string{"metadata.dat", "savegame.dat"} {
			path := filepath.Join(dst, file)
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if file == "metadata.dat" {
				copy(b[12:], tc.name)
				binary.LittleEndian.PutUint32(b[len(b)-36:], uint32(tc.depth))
			} else {
				binary.LittleEndian.PutUint32(b[len(b)-12:], uint32(tc.depth))
			}
			if err := os.WriteFile(path, b, 0600); err != nil {
				t.Fatal(err)
			}
		}
		r, _ := recipeFixture()
		plan, err := s.planRecipes(tc.slot, t.TempDir(), r, nil)
		if (err == nil) != tc.valid {
			t.Fatalf("%+v: %v", tc, err)
		}
		if tc.valid && (plan == nil || plan.ch.Slot != tc.slot || plan.ch.Name != tc.name) {
			t.Fatal("migration left physical slot")
		}
	}
}
