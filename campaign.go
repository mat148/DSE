package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Only data travels to the temporary working directory. Windows loads the
// executable and DLLs from the original installation.
var campaignDirs = strings.Fields("achievements dungeon expansion expansion2 expansion3 fonts game items sfx skills sprites tilesets tunes ui")

func stageCampaign(game, data string, pkgs []modPackage) (string, string, error) {
	files, id, err := mergeContent(pkgs)
	if err != nil {
		return "", "", err
	}
	if len(files) == 0 {
		return "", "", errors.New("no native content selected")
	}
	dir, err := os.MkdirTemp(data, "Native-")
	if err != nil {
		return "", "", err
	}
	ready := false
	defer func() {
		if !ready {
			os.RemoveAll(dir)
		}
	}()
	for _, name := range campaignDirs {
		src := filepath.Join(game, name)
		info, e := os.Lstat(src)
		if e != nil {
			return "", "", e
		}
		if !info.IsDir() {
			return "", "", fmt.Errorf("expected game data directory %s", name)
		}
		dst := filepath.Join(dir, name)
		if e = os.Mkdir(dst, 0700); e != nil {
			return "", "", e
		}
		// Hide ReadLinkFS so CopyFS rejects links instead of recreating
		// them in a directory where we will subsequently write XML.
		if e = os.CopyFS(dst, struct{ fs.FS }{os.DirFS(src)}); e != nil {
			return "", "", e
		}
	}
	if err = os.Mkdir(filepath.Join(dir, "playLogs"), 0700); err != nil {
		return "", "", err
	}
	base := filepath.Join(dir, "expansion3")
	if err = assembleContent(dir, base, pkgs, files); err != nil {
		return "", "", err
	}
	for name, b := range files {
		if !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) {
			return "", "", errors.New("unsafe native content path")
		}
		path := filepath.Join(base, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return "", "", err
		}
		if err = os.WriteFile(path, b, 0600); err != nil {
			return "", "", err
		}
	}
	ready = true
	return dir, id, nil
}

type campaignRecord struct {
	Content    string
	Baseline   map[string]string
	Backup     string
	Other      string
	RecipeKeys []string
	Prior      []int
	Packages   []string
	Removing   *removalPlan `json:",omitempty"`
}

func (s saveStore) campaignPath() string {
	return filepath.Join(filepath.Dir(s.dataDir), "campaign-content.json")
}
func (s saveStore) campaignSlots() (map[string]string, error) {
	return s.projectSlots(nil)
}
func (s saveStore) projectSlots(changes map[string][32]byte) (map[string]string, error) {
	hashes := map[string]string{}
	err := s.scanSaves(nil, "", func(name string, b []byte) error {
		rel, ok := strings.CutPrefix(name, "Game/")
		if !ok || !strings.HasSuffix(strings.ToLower(rel), ".dat") {
			return nil
		}
		slot, _, _ := strings.Cut(rel, "/")
		sum := sha256.Sum256(b)
		if v, ok := changes[name]; ok {
			sum = v
		}
		hashes[slot] = fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%x", hashes[slot], rel, sum))))
		return nil
	})
	return hashes, err
}

// Bind changed and new slots to the original ordered database. Never advance
// the baseline just because the same content was launched a second time.
func (s saveStore) checkCampaign(id string) error {
	b, e := os.ReadFile(s.campaignPath())
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	var prev campaignRecord
	if json.Unmarshal(b, &prev) != nil || prev.Baseline == nil || len(prev.Content) != 64 {
		return errors.New("invalid campaign-content.json. Check your DSE backups")
	}
	if prev.Removing != nil {
		return errors.New("finish interrupted native content removal before changing mods")
	}
	if id == prev.Content {
		return nil
	}
	slots, e := s.campaignSlots()
	if e != nil {
		return e
	}
	for slot, h := range slots {
		if prev.Baseline[slot] != h {
			return fmt.Errorf("%s changed with different native content. Re-enable the original versions or restore the pre-content saves. Backup: %s", slot, prev.Backup)
		}
	}
	return nil
}

func (s saveStore) bindCampaign(id string) error {
	return s.prepareCampaign(id, recipeLayout{}, func() error { return nil })
}

func (s saveStore) prepareCampaign(id string, r recipeLayout, closed func() error) error {
	if _, err := os.Lstat(s.journal()); !os.IsNotExist(err) {
		return errors.New("check interrupted save recovery before launching native content")
	}
	var prev campaignRecord
	if b, e := os.ReadFile(s.campaignPath()); e == nil {
		if json.Unmarshal(b, &prev) != nil || prev.Baseline == nil || len(prev.Content) != 64 || len(prev.Prior) > len(prev.RecipeKeys) {
			return errors.New("invalid native campaign history")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	if prev.Removing != nil {
		return errors.New("finish interrupted native content removal")
	}
	keys := r.keys()
	same := prev.Content == id
	positions, retained := recipePositions(prev.RecipeKeys, keys)
	additive := prev.Other != "" && prev.Other == r.other && len(keys) > len(prev.RecipeKeys) && retained
	if !additive {
		if err := s.checkCampaign(id); err != nil {
			return err
		}
	}
	if same && prev.Other != "" && (prev.Other != r.other || !slices.Equal(keys, prev.RecipeKeys)) {
		return errors.New("native campaign history does not match the staged data")
	}
	slots, err := s.campaignSlots()
	if err != nil {
		return err
	}
	backup, err := s.backup(nil)
	if err != nil {
		return err
	}
	if err = s.checkSync(backup, nil, func(string) {}); err != nil {
		return err
	}
	record := campaignRecord{Content: id, Baseline: slots, Backup: backup, Other: r.other, RecipeKeys: keys, Packages: r.packages}
	r.requireSource = !same
	if same || additive {
		record.Baseline = prev.Baseline
		record.Backup = prev.Backup
		record.Prior = prev.Prior
		if additive {
			record.Prior = positions
		}
	}
	return s.migrateRecipes(r, record.Prior, closed, nil, func() error {
		current, e := s.campaignSlots()
		if e != nil {
			return e
		}
		if !maps.Equal(current, slots) {
			return errors.New("save files changed during campaign preparation")
		}
		if e = closed(); e != nil {
			return e
		}
		return atomicJSON(s.campaignPath(), record)
	})
}

// Do not attribute subsequent ordinary Steam saves to a rolled-back trial.
func (s saveStore) releaseCampaign() error {
	if _, err := os.Lstat(s.campaignPath()); err == nil {
		if _, err = os.Lstat(s.journal()); !os.IsNotExist(err) {
			return errors.New("resolve interrupted save recovery before releasing native content")
		}
	}
	if err := s.checkCampaign(""); err != nil {
		return err
	}
	if err := os.Remove(s.campaignPath()); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
