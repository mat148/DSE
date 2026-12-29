package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

type library struct {
	preview  bool
	launched string
	gamePID  uint32
	home     string
	entries  []modEntry
	choices  choices
}

func (l *library) mods() string     { return filepath.Join(l.home, "Mods") }
func (l *library) data() string     { return filepath.Join(l.home, "Data") }
func (l *library) settings() string { return filepath.Join(l.data(), "settings.json") }
func loadLibrary(home string) (*library, error) {
	lib := &library{home: home}
	if e := os.MkdirAll(lib.data(), 0700); e != nil {
		return nil, e
	}
	if st, e := os.Lstat(lib.data()); e != nil || !st.IsDir() {
		return nil, errors.New("Data must be a local directory")
	}
	root, e := os.OpenRoot(lib.data())
	if e != nil {
		return nil, e
	}
	defer root.Close()
	raw, e := readLimited(root, "settings.json", 128<<10)
	if os.IsNotExist(e) {
		lib.choices.Enabled = map[string]string{}
		if err := atomicJSON(lib.settings(), lib.choices); err != nil {
			return nil, fmt.Errorf("extract DSE into a writable folder. %w", err)
		}
	} else if e != nil {
		return nil, e
	} else if decodeOne(raw, &lib.choices) != nil || lib.choices.Enabled == nil {
		return nil, errors.New("settings.json is damaged. Move it out of Data and reopen DSE")
	}
	return lib, lib.refresh()
}
func (l *library) refresh() error {
	entries, e := discoverMods(l.mods())
	if e != nil {
		return e
	}
	sort.SliceStable(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.valid() != b.valid() {
			return a.valid()
		}
		if !a.valid() {
			return a.file < b.file
		}
		return strings.ToLower(a.pkg.Name) < strings.ToLower(b.pkg.Name)
	})
	l.entries = entries
	return nil
}
func (l *library) sourceDir(entry modEntry) (string, error) {
	if !entry.valid() || !entry.folder || !filepath.IsLocal(entry.file) || filepath.Base(entry.file) != entry.file || entry.file == "." {
		return "", errors.New("select an editable mod folder")
	}
	path := filepath.Join(l.mods(), entry.file)
	if st, err := os.Lstat(path); err != nil || !st.IsDir() {
		return "", errors.New("mod folder has changed. Choose Refresh and try again")
	}
	return path, nil
}
func (l *library) change(i int) error {
	c := l.choices
	if i == -1 {
		c.Full = !c.Full
	} else {
		if i < 0 || i >= len(l.entries) || !l.entries[i].valid() {
			return errors.New("select a valid mod")
		}
		entry := l.entries[i]
		c.Enabled = map[string]string{}
		for k, v := range l.choices.Enabled {
			c.Enabled[k] = v
		}
		if c.selected(entry) {
			delete(c.Enabled, entry.pkg.ID)
		} else {
			c.Enabled[entry.pkg.ID] = entry.pkg.digest
		}
	}
	return l.saveChoices(c)
}
func (l *library) setRandomPeace(allow bool) error {
	c := l.choices
	c.AllowRandomPeace = allow
	return l.saveChoices(c)
}
func (l *library) saveChoices(c choices) error {
	if e := atomicJSON(l.settings(), c); e != nil {
		return e
	}
	l.choices = c
	return nil
}
func (l *library) active() (int, int) {
	total, blocked := 0, 0
	for _, e := range l.entries {
		if l.choices.selected(e) {
			total++
		}
		if !e.valid() {
			blocked++
		}
	}
	return total, blocked
}

// Keep the visible selection consistent with the player's enabled mods.
func (l *library) initialMod() string {
	for _, e := range l.entries {
		if l.choices.selected(e) {
			return e.pkg.ID
		}
	}
	return ""
}

func (l *library) review(i int) bool {
	if i < 0 || i >= len(l.entries) {
		return false
	}
	entry := l.entries[i]
	return entry.valid() && l.choices.Enabled[entry.pkg.ID] != "" && !l.choices.selected(entry)
}
func (l *library) pick() ([]modPackage, error) {
	enabled := func() []string {
		var ids []string
		for _, e := range l.entries {
			if l.choices.selected(e) {
				ids = append(ids, e.pkg.ID)
			}
		}
		return ids
	}
	before := enabled()
	if e := l.refresh(); e != nil {
		return nil, e
	}
	if !slices.Equal(before, enabled()) {
		return nil, errors.New("your mod files changed. Review the refreshed list before starting")
	}
	return l.choices.pick(l.entries)
}
func (l *library) find(id string) int {
	return slices.IndexFunc(l.entries, func(e modEntry) bool { return e.pkg.ID == id })
}

func writeNew(path string, b []byte) error {
	f, e := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	if _, e = f.Write(b); e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		os.Remove(path)
	}
	return e
}
func (l *library) importZip(name string) (string, error) {
	if !strings.EqualFold(filepath.Ext(name), ".zip") {
		return "", errors.New("choose a DSE mod ZIP")
	}
	st, e := os.Lstat(name)
	if e != nil {
		return "", e
	}
	if !st.Mode().IsRegular() || st.Size() > maxZip {
		return "", errors.New("choose an ordinary ZIP up to 2 MiB")
	}
	f, e := os.Open(name)
	if e != nil {
		return "", e
	}
	data, e := io.ReadAll(io.LimitReader(f, maxZip+1))
	f.Close()
	if e != nil {
		return "", e
	}
	pkg, e := readModZip(filepath.Base(name), data)
	if e != nil {
		return "", e
	}
	if e = l.refresh(); e != nil {
		return "", e
	}
	if l.find(pkg.ID) >= 0 {
		return "", errors.New("that ID is already installed. Move the previous copy out of Mods to replace it")
	}
	dest := filepath.Join(l.mods(), pkg.ID+".zip")
	if e = writeNew(dest, data); e != nil {
		return "", e
	}
	return pkg.ID, l.refresh()
}
