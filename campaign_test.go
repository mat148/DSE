package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func campaignFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}
func TestCampaignStaging(t *testing.T) {
	game, data := t.TempDir(), t.TempDir()
	for _, dir := range campaignDirs {
		if err := os.Mkdir(filepath.Join(game, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	stock := "<itemDB><item name=\"Original\"/></itemDB>"
	file := "expansion3/game/itemDB.xml"
	campaignFile(t, filepath.Join(game, file), stock)
	campaignFile(t, filepath.Join(game, "ignore.dll"), "skip")
	a, b := testContent(t, "herbs", "Mint"), testContent(t, "gems", "Opal")
	if err := b.addContent("spellDB.xml", []byte(`<spellDB><spell name="Glimmer" type="self" icon="skills/glimmer.png"/></spellDB>`)); err != nil {
		t.Fatal(err)
	}
	campaignFile(t, filepath.Join(game, "expansion3/game/spellDB.xml"), "<spellDB></spellDB>")
	dir, id, e := stageCampaign(game, data, []modPackage{a, b})
	if e != nil {
		t.Fatal(e)
	}
	_, want, _ := mergeContent([]modPackage{b, a})
	if id != want {
		t.Fatal(id, want)
	}
	read := func(path string) string {
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return string(b)
	}
	if read(filepath.Join(game, file)) != stock {
		t.Fatal("modified installed game")
	}
	result := read(filepath.Join(dir, file))
	if !strings.Contains(result, "Opal") || strings.Index(result, "Mint") < strings.Index(result, "Opal") || !strings.Contains(read(filepath.Join(dir, "expansion3/game/spellDB.xml")), "Glimmer") {
		t.Fatal(result)
	}
	if _, e = os.Stat(filepath.Join(dir, "ignore.dll")); !os.IsNotExist(e) {
		t.Fatal("copied executable code")
	}
	if _, _, e = stageCampaign(game, data, []modPackage{testContent(t, "dup", "Original")}); e == nil {
		t.Fatal("accepted collision")
	}
	if list, err := os.ReadDir(data); err != nil || len(list) != 1 {
		t.Fatal("failed stage left files", list, err)
	}
	if os.Symlink(filepath.Join(game, file), filepath.Join(game, "items", "link")) == nil {
		if _, _, e = stageCampaign(game, data, []modPackage{a}); e == nil {
			t.Fatal("accepted linked asset")
		}
	}
}

func TestCampaignSaveBoundary(t *testing.T) {
	s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
	old := filepath.Join(s.gameDir, "Old.dredmorsave", "mod1.dat")
	campaignFile(t, old, "before")
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if e := s.bindCampaign(a); e != nil {
		t.Fatal(e)
	}
	if e := s.checkCampaign(b); e != nil {
		t.Fatal(e)
	}
	campaignFile(t, old, "after")
	if e := s.bindCampaign(a); e != nil {
		t.Fatal(e)
	}
	if s.releaseCampaign() == nil || s.bindCampaign(b) == nil {
		t.Fatal("changed save escaped lock")
	}
	campaignFile(t, old, "before")
	if e := s.releaseCampaign(); e != nil {
		t.Fatal(e)
	}
	if e := s.bindCampaign(b); e != nil {
		t.Fatal(e)
	}
	campaignFile(t, filepath.Join(s.gameDir, "New.dredmorsave", "savegame.dat"), "new")
	if s.checkCampaign(a) == nil {
		t.Fatal("missed new slot")
	}
	campaignFile(t, s.journal(), "pending")
	if s.bindCampaign(b) == nil {
		t.Fatal("ignored interrupted session")
	}
	campaignFile(t, s.campaignPath(), "{}")
	if s.checkCampaign(b) == nil {
		t.Fatal("ignored corrupt marker")
	}
}
