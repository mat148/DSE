package main

import (
	"archive/zip"
	"bytes"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testContent(t *testing.T, id, name string) modPackage {
	t.Helper()
	p := modPackage{}
	p.ID = id
	if e := p.addContent("itemDB.xml", []byte(`<itemDB><item name="`+name+`"/></itemDB>`)); e != nil {
		t.Fatal(e)
	}
	return p
}
func TestContentStage(t *testing.T) {
	d := t.TempDir()
	game, base, profile := d+"/game", d+"/base", d+"/profile"
	for _, f := range []string{game + "/expansion3", base + "/game", profile} {
		if e := os.MkdirAll(f, 0700); e != nil {
			t.Fatal(e)
		}
	}
	original := `<itemDB><item name="Existing"/></itemDB>`
	if e := os.WriteFile(base+"/game/itemDB.xml", []byte(original), 0600); e != nil {
		t.Fatal(e)
	}
	a, b := testContent(t, "a", "First"), testContent(t, "b", "Second")
	stage := func(pkgs ...modPackage) (string, error) { return stageContent(game, base, profile, pkgs) }
	first, e := stage(b, a)
	if e != nil {
		t.Fatal(e)
	}
	read := func() string {
		raw, e := os.ReadFile(game + "/expansion3/game/itemDB.xml")
		if e != nil {
			t.Fatal(e)
		}
		return string(raw)
	}
	before := read()
	if strings.Count(before, "First") != 1 || strings.Index(before, "First") > strings.Index(before, "Second") || !strings.Contains(before, "Second") {
		t.Fatal(before)
	}
	if id, e := stage(a, b); e != nil || id != first || read() != before {
		t.Fatal(e)
	}
	if _, e = stage(a, testContent(t, "c", "first")); e == nil {
		t.Fatal("duplicate")
	}
	if _, e = stage(testContent(t, "c", "existing")); e == nil || read() != before {
		t.Fatal("base conflict")
	}
	save := profile + "/Hero.dredmorsave"
	if e = os.Mkdir(save, 0700); e != nil {
		t.Fatal(e)
	}
	if _, e = stage(a); e == nil || read() != before {
		t.Fatal("incompatible save")
	}
	if _, e = stage(a, b); e != nil {
		t.Fatal(e)
	}
	if e = os.Remove(save); e != nil {
		t.Fatal(e)
	}
	if _, e = stage(a); e != nil || strings.Contains(read(), "Second") {
		t.Fatal("stale entry", e)
	}
	if _, e = stage(); e != nil || read() != original {
		t.Fatal("reset", e)
	}
}
func TestContentRecords(t *testing.T) {
	for table, body := range map[string]string{"monDB": `<monster name="Newt"/>`, "spellDB": `<spell name="Glimmer" type="self"/>`, "skillDB": `<skill name="Smith" id="1234"/><ability name="Forge" skill="1234" level="1"/>`, "craftDB": `<craft><input name="Ore"/><tool tag="smithing"/><output name="Pin"/></craft>`} {
		if e := new(modPackage).addContent("mod/"+table+".xml", []byte("<"+table+">"+body+"</"+table+">")); e != nil {
			t.Fatal(e)
		}
	}
	for _, body := range []string{`<itemDB/>`, `<itemDB><item name="A" iconFile="../bad"/></itemDB>`, `<!DOCTYPE foo><itemDB><item name="X"/></itemDB>`, `<itemDB><spell name="Y"/></itemDB>`, `<itemDB><item name="X"/></itemDB><itemDB/>`} {
		if new(modPackage).addContent("itemDB.xml", []byte(body)) == nil {
			t.Fatal(body)
		}
	}
}
func TestContentPackage(t *testing.T) {
	d := t.TempDir()
	if e := os.MkdirAll(d+"/test/content", 0700); e != nil {
		t.Fatal(e)
	}
	files := map[string]string{"dse.json": `{"api":1,"id":"token","author":"Example","url":"https://github.com/example/token","name":"Token","version":"1.0","permissions":[]}`, "main.lua": "-- data only", "content/itemDB.xml": `<itemDB><item name="Sample"/></itemDB>`}
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for f, s := range files {
		entry, e := w.Create("wrapper/" + f)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = entry.Write([]byte(s)); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(d, "test", f), []byte(s), 0600); e != nil {
			t.Fatal(e)
		}
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	z, e := readModZip("test.zip", buf.Bytes())
	if e != nil {
		t.Fatal(e)
	}
	r, e := os.OpenRoot(d)
	if e != nil {
		t.Fatal(e)
	}
	defer r.Close()
	p, e := readMod(r, "test", true)
	if e != nil || len(p.content) != 1 || p.digest != z.digest {
		t.Fatal(e)
	}
	if !strings.Contains(strings.Join(previewMods([]modPackage{p}), " "), "1 of 1 loaded") {
		t.Fatal("content only")
	}
	if e = os.WriteFile(d+"/test/content/itemDB.xml", []byte(`<itemDB><item name="Changed"/></itemDB>`), 0600); e != nil {
		t.Fatal(e)
	}
	p, e = readMod(r, "test", true)
	if e != nil || p.digest == z.digest {
		t.Fatal("review not reset", e)
	}
}
func TestContainerArtwork(t *testing.T) {
	p := modPackage{}
	for path, rect := range map[string]image.Rectangle{"ui/skin.png": image.Rect(0, 0, 320, 310), "dungeon/box.png": image.Rect(0, 0, 32, 64)} {
		var b bytes.Buffer
		if e := png.Encode(&b, image.NewRGBA(rect)); e != nil {
			t.Fatal(e)
		}
		if e := p.addContent(path, b.Bytes()); e != nil {
			t.Fatal(e)
		}
	}
	if !new(storageRule).appearance(p, "ui/skin.png", "dungeon/box.png") || new(storageRule).appearance(p, "dungeon/box.png", "") || new(storageRule).appearance(p, "", "../fixture.spr") {
		t.Fatal("art validation")
	}
}

func TestContentCarrierOwnership(t *testing.T) {
	p := modPackage{}
	p.ID = "locker"
	p.Permissions = []string{containerPermission}
	p.source = []byte(`dse.container("Locker","","")`)
	if m, e := loadScript(p); e == nil {
		m.close()
		t.Fatal("accepted unowned carrier")
	}
	if e := p.addContent("itemDB.xml", []byte(`<itemDB><item name="Token"/><item name="Locker (Unlabeled)"><armour type="sleeve"/></item></itemDB>`)); e != nil {
		t.Fatal(e)
	}
	if !p.declaresContainer("Locker") || p.declaresContainer("Other") {
		t.Fatal("carrier mismatch")
	}
	m, e := loadScript(p)
	if e != nil {
		t.Fatal(e)
	}
	defer m.close()
	if m.storageRule == nil || m.storageRule.label != "Locker" {
		t.Fatal("missing container")
	}
}
