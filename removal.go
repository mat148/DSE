package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
)

type removalPlan struct {
	Target   string
	Expected map[string]string
	Backup   string
}

// Refuse to guess the old catalog from saved indices. Reconstruct it from
// installed packages, including disabled ones, and match its full fingerprint.
// Older markers lack a package list. Try one removal or the entire installed set.
func previousPackages(prev campaignRecord, selected, installed []modPackage) ([]modPackage, error) {
	var retained, disabled []modPackage
	seen := map[string]bool{}
	for _, p := range selected {
		if len(p.content) > 0 {
			retained = append(retained, p)
			seen[p.ID] = true
		}
	}
	for _, p := range installed {
		if len(p.content) == 0 || seen[p.ID] || len(prev.Packages) > 0 && !slices.Contains(prev.Packages, p.ID) {
			continue
		}
		disabled = append(disabled, p)
	}
	match := func(pkgs []modPackage) bool {
		_, id, e := mergeContent(pkgs)
		return e == nil && id == prev.Content
	}
	all := slices.Concat(retained, disabled)
	if match(all) {
		return all, nil
	}
	if len(prev.Packages) == 0 {
		for _, p := range disabled {
			one := append(retained, p)
			if match(one) {
				return one, nil
			}
		}
	}
	return nil, errors.New("cannot verify the old native packages. Keep the previous versions installed and disable them in DSE before removal")
}

// A reverse pass drops only removed definitions. Retained recipes, including
// discovered secrets and embedded recipes, keep their exact order.
func (r recipeLayout) reverse(level []byte, embedded []recipeDef) ([]byte, error) {
	old := slices.Concat(r.stock, r.previous, embedded)
	next := slices.Concat(r.stock, r.extra, embedded)
	positions, ok := recipePositions(r.keys(), (recipeLayout{extra: r.previous}).keys())
	if !ok {
		return nil, errors.New("recipe replacement or reorder is unsafe")
	}
	index := map[int]int{}
	keptKeys := map[string]bool{}
	for i, k := range positions {
		index[k] = i
		keptKeys[r.previous[k].key] = true
	}
	for i, d := range r.previous {
		if _, kept := index[i]; !kept && keptKeys[d.key] {
			return nil, errors.New("ambiguous duplicate recipe")
		}
	}
	source, e := locateRecipes(level, old)
	if e != nil {
		return nil, e
	}
	current, e := locateRecipes(level, next)
	if e != nil {
		return nil, e
	}
	if source == nil {
		if current != nil && !r.requireSource {
			return nil, nil
		}
		return nil, errors.New("cannot verify existing recipe lists")
	}
	var rows recipeLists
	for t, ids := range source.rows {
		for _, id := range ids {
			k := id
			if j := id - len(r.stock); j >= len(r.previous) {
				k -= len(r.previous) - len(r.extra)
			} else if j >= 0 {
				v, keep := index[j]
				if !keep {
					continue
				}
				k = len(r.stock) + v
			}
			if old[id] != next[k] {
				return nil, errors.New("retained recipe changed")
			}
			rows[t] = append(rows[t], k)
		}
	}
	encoded := encodeRecipes(rows)
	out := slices.Concat(level[:source.start], encoded, level[source.end:])
	if slices.Equal(level, out) {
		return nil, nil
	}
	if current != nil {
		return nil, errors.New("ambiguous reverse recipe history")
	}
	check, e := locateRecipes(out, next)
	if e != nil || check == nil || check.start != source.start || !slices.Equal(encodeRecipes(check.rows), encoded) {
		return nil, errors.New("reverse recipe verification failed")
	}
	return out, nil
}

func (s saveStore) removeRecipes(prev campaignRecord, id string, r recipeLayout, closed func() error) error {
	if _, e := os.Lstat(s.journal()); !os.IsNotExist(e) {
		return errors.New("resolve interrupted save recovery before removing content")
	}
	if e := closed(); e != nil {
		return e
	}
	if prev.Removing != nil && prev.Removing.Target != id {
		return errors.New("retry the interrupted removal with the same mod selection")
	}
	if !slices.Equal(prev.RecipeKeys, (recipeLayout{extra: r.previous}).keys()) || prev.Other == "" || len(r.previous) < len(r.extra) || len(r.previous) == len(r.extra) && (r.items == nil || !slices.Equal(prev.RecipeKeys, r.keys())) {
		return errors.New("cannot prove safe removal of these native packages")
	}
	slots, e := s.campaignSlots()
	if e != nil {
		return e
	}
	backup, e := s.backup(nil)
	if e != nil {
		return e
	}
	if e = s.checkSync(backup, nil, func(string) {}); e != nil {
		return e
	}
	if r.items != nil {
		if e = r.items.shared(s); e != nil {
			return e
		}
	}
	r.requireSource = prev.Removing == nil
	e = s.migrateRecipes(r, nil, closed, func(plans []*recipePlan) error {
		changes := map[string][32]byte{}
		for _, p := range plans {
			changes["Game/"+p.ch.Slot+"/"+p.floor] = p.sum
		}
		now, e := s.campaignSlots()
		if e != nil {
			return e
		}
		if !maps.Equal(now, slots) {
			return errors.New("saves changed during removal")
		}
		projected, e := s.projectSlots(changes)
		if e != nil {
			return e
		}
		if prev.Other != r.other && r.items == nil {
			// A played save can refer to item IDs anywhere, including inactive
			// floors. Only accept an exact return to the original DAT files.
			for slot, h := range projected {
				if prev.Baseline[slot] != h {
					return fmt.Errorf("%s may depend on removed items or other native content. Re-enable the original mods. No items were deleted", slot)
				}
			}
		}
		if prev.Removing != nil {
			if !maps.Equal(prev.Removing.Expected, projected) {
				return errors.New("save changed since removal started")
			}
		} else {
			prev.Removing = &removalPlan{id, projected, backup}
		}
		if e = closed(); e != nil {
			return e
		}
		return nil
	}, func() error {
		now, e := s.campaignSlots()
		if e != nil {
			return e
		}
		if !maps.Equal(now, slots) {
			return errors.New("save changed before removal")
		}
		if e = closed(); e != nil {
			return e
		}
		if r.items != nil {
			if e = r.items.shared(s); e != nil {
				return e
			}
		}
		return atomicJSON(s.campaignPath(), prev)
	})
	if e != nil {
		return e
	}
	now, e := s.campaignSlots()
	if e != nil {
		return e
	}
	if !maps.Equal(now, prev.Removing.Expected) {
		return errors.New("removal incomplete. Retry the same selection")
	}
	if e = closed(); e != nil {
		return e
	}
	if id == "" {
		return os.Remove(s.campaignPath())
	}
	return atomicJSON(s.campaignPath(), campaignRecord{Content: id, Baseline: prev.Baseline, Backup: prev.Backup, Other: r.other, RecipeKeys: r.keys(), Packages: r.packages})
}

// Used by both the staged launcher and the transition back to Steam.
func (s saveStore) prepareSelection(game, id string, pkgs, installed []modPackage, closed func() error) error {
	var prev campaignRecord
	raw, e := os.ReadFile(s.campaignPath())
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	if e == nil && (json.Unmarshal(raw, &prev) != nil || len(prev.Content) != 64 || prev.Baseline == nil) {
		return errors.New("invalid native campaign history")
	}
	r, e := campaignRecipes(game, pkgs)
	if e != nil {
		return e
	}
	if prev.Removing != nil || (prev.Content != id && len(prev.RecipeKeys) >= len(r.extra) && s.checkCampaign(id) != nil) {
		old, e := previousPackages(prev, pkgs, installed)
		if e != nil {
			return e
		}
		prior, e := campaignRecipes(game, old)
		if e != nil {
			return e
		}
		if prior.other != prev.Other {
			return errors.New("previous native content mismatch")
		}
		if prior.other != r.other {
			r.items, e = removedItems(old, pkgs)
			if e != nil {
				return e
			}
		}
		r.previous = prior.extra
		r.stock = prior.stock
		return s.removeRecipes(prev, id, r, closed)
	}
	if id == "" {
		if e = closed(); e != nil {
			return e
		}
		return s.releaseCampaign()
	}
	return s.prepareCampaign(id, r, closed)
}
