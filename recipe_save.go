package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strings"
)

type recipePlan struct {
	ch     character
	floor  string
	key    string
	before snapshot
	sum    [32]byte
	data   saveData
	staged string
}

// Only the active floor supplies the recipe lists. Item removal checks every floor.
func (s saveStore) planRecipes(slot, tmp string, r recipeLayout, prior []int) (*recipePlan, error) {
	before, e := s.slotSnapshot(slot)
	if e != nil {
		return nil, e
	}
	prefix := "Game/" + slot + "/"
	if len(before) == 0 {
		return nil, nil
	}
	if _, ok := before[prefix+"thumbnail.bmp"]; ok && len(before) == 1 {
		return nil, nil
	}
	dir, e := os.OpenRoot(filepath.Join(s.gameDir, slot))
	if e != nil {
		return nil, e
	}
	defer dir.Close()
	meta, e := readLimited(dir, "metadata.dat", 65536)
	if e != nil || len(meta) < 48 || uintAt(meta, 8) > uint32(len(meta)-48) {
		return nil, errors.New("incomplete character metadata")
	}
	ch := character{string(meta[12 : 12+uintAt(meta, 8)]), slot}
	game, e := readLimited(dir, "savegame.dat", 16<<20)
	if e != nil || len(game) < 24 || uintAt(game, 16) > uint32(len(game)-24) {
		return nil, errors.New("unexpected save identity")
	}
	// Dredmor records the original character slot inside an autosave.
	// Validate against metadata, but keep all reads, writes and checkpoints
	// scoped to the physical autosave directory.
	embeddedSlot := string(game[20 : 20+uintAt(game, 16)])
	if !strings.EqualFold(embeddedSlot, slot) && !(strings.EqualFold(slot, autoSlot) &&
		safeSlot(embeddedSlot) && strings.EqualFold(embeddedSlot, ch.Name+".dredmorsave")) {
		return nil, errors.New("unexpected save identity")
	}
	var count uint32
	floor, e := savedDirectory(game, field(meta, len(meta)-36), &count)
	if e != nil || count == 0 {
		return nil, errors.New("unsupported save format")
	}
	mods := uintAt(game, 20+int(uintAt(game, 16)))
	if d := r.items; d != nil {
		if e = d.references(game, "savegame.dat"); e != nil {
			return nil, e
		}
		for i := range count {
			name := fmt.Sprintf("level%d.dat", i)
			b, e := readLimited(dir, name, 32<<20)
			if e != nil {
				return nil, e
			}
			if sha256.Sum256(b) != before[prefix+name] || !completeItemFloor(b, i) {
				return nil, fmt.Errorf("cannot verify item records in %s", name)
			}
			if e = checkItemRecords(b); e != nil {
				return nil, fmt.Errorf("%s: %w", name, e)
			}
			if e = d.references(b, name); e != nil {
				return nil, e
			}
		}
		for k := range before {
			if strings.HasSuffix(strings.ToLower(k), ".dat") {
				leaf := strings.TrimPrefix(k, prefix)
				if leaf == "metadata.dat" || leaf == "savegame.dat" {
					continue
				}
				var idx uint32
				if _, err := fmt.Sscanf(leaf, "level%d.dat", &idx); err == nil && idx < count && leaf == fmt.Sprintf("level%d.dat", idx) {
					continue
				}
				if _, err := fmt.Sscanf(leaf, "mod%d.dat", &idx); err == nil && idx < mods && leaf == fmt.Sprintf("mod%d.dat", idx) {
					continue
				}
				return nil, fmt.Errorf("unexpected save data %s", leaf)
			}
		}
		data, e := s.load(ch)
		if e != nil {
			return nil, e
		}
		if e = d.checkpoint(data); e != nil {
			return nil, e
		}

	}
	var embedded []recipeDef
	for i := uint32(0); i < mods; i++ {
		name := fmt.Sprintf("mod%d.dat", i)
		b, e := readLimited(dir, name, 64<<20)
		if e != nil {
			return nil, e
		}
		if r.items != nil {
			if e = r.items.embedded(b, name); e != nil {
				return nil, e
			}
		}
		rows, e := embeddedRecipes(b)
		if e != nil {
			return nil, fmt.Errorf("%s: %w", name, e)
		}
		embedded = append(embedded, rows...)
		if len(embedded) > 32768 {
			return nil, errors.New("too many embedded recipes")
		}
	}
	if r.items != nil && len(r.extra) == len(r.previous) {
		return nil, nil
	}
	var active []byte
	key, e := s.saveKey(ch, false, &active)
	if e != nil {
		return nil, e
	}
	updated, e := r.migrate(active, embedded, prior)
	if e != nil {
		return nil, e
	}
	if updated == nil {
		return nil, nil
	}
	data, e := s.load(ch)
	if e != nil {
		return nil, e
	}
	leaf := fmt.Sprintf("level%d.dat", floor)
	dest := filepath.Join(tmp, slot)
	if e = os.Mkdir(dest, 0700); e != nil {
		return nil, e
	}
	e = s.checkFloors(ch, key, false, func(name string, b []byte) error {
		if before[name] != sha256.Sum256(b) {
			return errors.New("save changed during recipe checks")
		}
		if name == prefix+leaf {
			b = updated
		}
		return writeNew(filepath.Join(dest, filepath.Base(name)), b)
	})
	if e != nil {
		return nil, e
	}
	return &recipePlan{ch: ch, key: key, floor: leaf, before: before, sum: sha256.Sum256(updated), data: data, staged: filepath.Join(dest, leaf)}, nil
}

func (s saveStore) verifyRecipeSource(p *recipePlan) error {
	now, e := s.slotSnapshot(p.ch.Slot)
	if e != nil {
		return e
	}
	data, e := s.load(p.ch)
	if e != nil || !maps.Equal(now, p.before) || !reflect.DeepEqual(data, p.data) {
		return errors.New("save or checkpoint changed during migration. Close Dredmor and pause sync")
	}
	return nil
}

// Commit a single synced file on the target filesystem. Both checkpoint
// generations are already available if power is lost around the rename.
func (s saveStore) installRecipes(p *recipePlan, closed func() error) error {
	b, e := os.ReadFile(p.staged)
	if e != nil {
		return e
	}
	if sha256.Sum256(b) != p.sum {
		return errors.New("staged recipe data changed")
	}
	f, e := os.CreateTemp(s.gameDir, ".dse-recipes-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e = errors.Join(e, f.Sync(), f.Close()); e != nil {
		return e
	}
	if e = s.verifyRecipeSource(p); e != nil {
		return e
	}
	if e = closed(); e != nil {
		return e
	}
	return os.Rename(f.Name(), filepath.Join(s.gameDir, p.ch.Slot, p.floor))
}

func (s saveStore) migrateRecipes(r recipeLayout, prior []int, closed func() error, preflight func([]*recipePlan) error, bind func() error) error {
	if len(r.extra) == 0 && len(r.previous) == 0 && r.items == nil {
		return bind()
	}
	if e := closed(); e != nil {
		return e
	}
	tmp, e := os.MkdirTemp(filepath.Dir(s.dataDir), ".recipe-check-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(tmp)
	entries, e := os.ReadDir(s.gameDir)
	if e != nil {
		return e
	}
	var plans []*recipePlan
	for _, entry := range entries {
		slot := entry.Name()
		if !strings.HasSuffix(strings.ToLower(slot), ".dredmorsave") {
			continue
		}
		if !entry.IsDir() || !safeSlot(slot) {
			return errors.New("unexpected save directory")
		}
		p, e := s.planRecipes(slot, tmp, r, prior)
		if e != nil {
			return fmt.Errorf("%s: %w", slot, e)
		}
		if p != nil {
			plans = append(plans, p)
		}
	}
	if preflight != nil {
		if e = preflight(plans); e != nil {
			return e
		}
	}
	staged := saveStore{tmp, s.dataDir}
	for _, p := range plans {
		if e = s.verifyRecipeSource(p); e != nil {
			return e
		}
		key, e := staged.fingerprint(p.ch)
		if e != nil {
			return e
		}
		expected := p.data
		expected.Fingerprint = key
		existing, e := staged.load(p.ch)
		if e != nil || existing.Fingerprint != "" && !reflect.DeepEqual(expected, existing) {
			return errors.New("migrated save conflicts with a previous checkpoint")
		}
		if e = closed(); e != nil {
			return e
		}
		// Give Restore a complete pre-migration slot as well as the migrated one.
		if _, e = s.recoveryExpected(p.ch, p.data, p.key); e != nil {
			return e
		}
		if p.data.Fingerprint == "" {
			p.data.Fingerprint = p.key
		}
		if _, e = staged.recoveryExpected(p.ch, p.data, key); e != nil {
			return e
		}
	}
	if e = bind(); e != nil {
		return e
	}
	for _, p := range plans {
		if e = s.installRecipes(p, closed); e != nil {
			return fmt.Errorf("%s: %w. Retry with the same content", p.ch.Slot, e)
		}
	}
	return nil
}
