package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A one-room floor with a variable payload in a single occupied tile.
func dependencyFloor(idx uint32, payload []byte) []byte {
	b := []byte("DLEV")
	push := func(values ...uint32) {
		for _, v := range values {
			b = binary.LittleEndian.AppendUint32(b, v)
		}
	}
	push(1, 1, 4, idx, 1, 0, 1, 0)
	b = append(b, make([]byte, 32)...)
	push(0, 0, 75, 75, 0, 0)
	tile := append(make([]byte, 45), 13, 240, 173, 186)
	b = append(b, bytes.Repeat(tile, 75*75-1)...)
	b = append(b, make([]byte, 37)...)
	push(1)
	b = append(b, make([]byte, 57)...)
	b = append(b, payload...)
	push(0, 0xbaadf00d, 0, 0, 0xdeadbeef, 0, 0, 0, 0, 0, 1, 0)
	return b
}
func savedName(s string) []byte {
	return append(binary.LittleEndian.AppendUint32(nil, uint32(len(s))), s...)
}

func TestDependencyScan(t *testing.T) {
	p := testContent(t, "optics", "Amber Lens")
	d, e := removedItems([]modPackage{p}, nil)
	if e != nil || d == nil {
		t.Fatal(e)
	}
	item := make([]byte, 57)
	binary.LittleEndian.PutUint32(item, 0xce657cf4)
	item = append(item, savedName("Personal")...)
	item = append(item, make([]byte, 32)...)
	binary.LittleEndian.PutUint32(item[len(item)-32:], 2)
	item = append(item, savedName("Amber Lens")...)
	b := dependencyFloor(3, item)
	if !completeItemFloor(b, 3) || checkItemRecords(b) != nil || d.references(b, "level3.dat") == nil {
		t.Fatal("missed named item")
	}
	if completeItemFloor(b[:len(b)-1], 3) || completeItemFloor(b, 1) || checkItemRecords(item[:len(item)-2]) == nil {
		t.Fatal("accepted incomplete record")
	}
	if d.references(savedName("Amber Lens Cap"), "other") != nil {
		t.Fatal("partial name")
	}
	if d.references(savedName("AMBER LENS"), "belt") == nil {
		t.Fatal("case folding")
	}
	state := newData()
	state.Mods["trades"] = modValues{"stock": "Amber Lens"}
	if d.checkpoint(state) == nil {
		t.Fatal("ignored stored name")
	}
	s := saveStore{t.TempDir(), t.TempDir()}
	campaignFile(t, filepath.Join(s.gameDir, "magicbox.dat"), "DRDM"+string(savedName("Amber Lens")))
	if d.shared(s) == nil {
		t.Fatal("ignored shared storage")
	}
}

func TestDependencyCatalog(t *testing.T) {
	p := testContent(t, "optics", "Amber Lens")
	other := testContent(t, "sun", "Solar Light")
	body := []byte(`<craftDB><craft><output name="Solar Light"/><tool tag="smithing"/><input name="Amber&#32;Lens"/></craft></craftDB>`)
	if e := other.addContent("craftDB.xml", body); e != nil {
		t.Fatal(e)
	}
	if _, e := removedItems([]modPackage{p, other}, []modPackage{other}); e == nil {
		t.Fatal("broke retained recipe")
	}
	d, _ := removedItems([]modPackage{p}, nil)
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	f, e := z.Create("mod/craftDB.xml")
	if e != nil {
		t.Fatal(e)
	}
	if _, e = f.Write(body); e != nil {
		t.Fatal(e)
	}
	if e = z.Close(); e != nil {
		t.Fatal(e)
	}
	if e = d.embedded(buf.Bytes(), "mod0.dat"); e == nil || !strings.Contains(e.Error(), "Amber Lens") {
		t.Fatal("missed embedded dependency", e)
	}
	if e = p.addContent("spellDB.xml", []byte(`<spellDB><spell type="self" name="Glimmer"/></spellDB>`)); e != nil {
		t.Fatal(e)
	}
	if d, e := removedItems([]modPackage{p}, nil); e == nil && d != nil {
		t.Fatal("unlocked unrelated tables")
	}
}

func TestItemOnlyRemoval(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	closed := func() error { return nil }
	set := []modPackage{testContent(t, "optics", "Amber Lens")}
	_, id, _ := mergeContent(set)
	if e := s.prepareSelection("", id, set, set, closed); e != nil {
		t.Fatal(e)
	}
	a := makeRecipeSave(t, s, "Ada")
	z := makeRecipeSave(t, s, "Zed")
	level := func(ch character, payload []byte) {
		campaignFile(t, filepath.Join(s.gameDir, ch.Slot, "level0.dat"), string(dependencyFloor(0, payload)))
	}
	level(a, savedName("Totally unrelated"))
	level(z, savedName("Amber Lens"))
	before, _ := s.campaignSlots()
	if e := s.prepareSelection("", "", nil, set, closed); e == nil || !strings.Contains(e.Error(), "Zed.dredmorsave") {
		t.Fatal("missed second character", e)
	}
	after, _ := s.campaignSlots()
	if !maps.Equal(before, after) {
		t.Fatal("changed saves")
	}
	level(z, nil)
	before, _ = s.campaignSlots()
	if e := s.prepareSelection("", "", nil, set, closed); e != nil {
		t.Fatal(e)
	}
	after, _ = s.campaignSlots()
	if !maps.Equal(before, after) {
		t.Fatal("item-only removal wrote a save")
	}
	if _, e := os.Stat(s.campaignPath()); !os.IsNotExist(e) {
		t.Fatal("marker remains")
	}
}

func TestItemOnInactiveFloor(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	ch := makeRecipeSave(t, s, "Taylor")
	dir := filepath.Join(s.gameDir, ch.Slot)
	game, e := os.ReadFile(filepath.Join(dir, "savegame.dat"))
	if e != nil {
		t.Fatal(e)
	}
	// Two directory entries, with the player still on the original floor.
	binary.LittleEndian.PutUint32(game[len(game)-24:], 2)
	game = append(game[:len(game)-4], make([]byte, 16)...)
	campaignFile(t, filepath.Join(dir, "savegame.dat"), string(game))
	campaignFile(t, filepath.Join(dir, "level0.dat"), string(dependencyFloor(0, nil)))
	inactive := filepath.Join(dir, "level1.dat")
	d, e := removedItems([]modPackage{testContent(t, "optics", "Amber Lens")}, nil)
	if e != nil {
		t.Fatal(e)
	}
	check := func() error { _, e := s.planRecipes(ch.Slot, t.TempDir(), recipeLayout{items: d}, nil); return e }
	campaignFile(t, inactive, string(dependencyFloor(1, savedName("Amber Lens"))))
	if e = check(); e == nil || !strings.Contains(e.Error(), "level1.dat still references") {
		t.Fatal(e)
	}
	campaignFile(t, inactive, string(dependencyFloor(1, nil)))
	if e = check(); e != nil {
		t.Fatal(e)
	}
	if e = os.Truncate(inactive, 1024); e != nil {
		t.Fatal(e)
	}
	if e = check(); e == nil {
		t.Fatal("accepted truncated inactive floor")
	}
}
