package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxZip = 2 << 20
const maxManifest = 16 << 10
const maxScript = 64 << 10

type modEntry struct {
	pkg     modPackage
	file    string
	problem string
	folder  bool
}

// A player override belongs to a capability. Never infer it from a package ID.
type capabilityPreference struct {
	label string
	field func(*choices) *bool
}

var playerOverrides = map[string]capabilityPreference{
	peacePermission: {"Allow random peaceful monsters", func(c *choices) *bool { return &c.AllowRandomPeace }},
}

// The details pane has one checkbox. Select it in manifest order.
func (e modEntry) preference() (capabilityPreference, bool) {
	if e.valid() {
		for _, permission := range e.pkg.Permissions {
			if pref, ok := playerOverrides[permission]; ok {
				return pref, true
			}
		}
	}
	return capabilityPreference{}, false
}
func (e modEntry) valid() bool { return e.problem == "" && e.pkg.ID != "" }

func plain(s string, n int) bool {
	return len(s) > 0 && len(s) <= n && utf8.ValidString(s) && s == strings.TrimSpace(s) && strings.IndexFunc(s, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) || r == utf8.RuneError }) < 0
}
func parseMod(file string, metadata, source []byte) (modPackage, error) {
	var p modPackage
	if len(metadata) > maxManifest || len(source) > maxScript {
		return p, errors.New("package file exceeds its size limit")
	}
	bom := []byte{0xef, 0xbb, 0xbf}
	metadata = bytes.TrimPrefix(metadata, bom)
	source = bytes.TrimPrefix(source, bom)
	if len(bytes.TrimSpace(source)) == 0 || !utf8.Valid(source) || bytes.IndexByte(source, 0) >= 0 || source[0] == 27 {
		return p, errors.New("main.lua must be UTF-8 source")
	}
	// Check field names and duplicates before Go's case-insensitive struct decoder.
	dec := json.NewDecoder(bytes.NewReader(metadata))
	tok, e := dec.Token()
	if e != nil || tok != json.Delim('{') {
		return p, errors.New("dse.json must be a JSON object")
	}
	seen := map[string]bool{}
	for dec.More() {
		key, e := dec.Token()
		if e != nil {
			return p, e
		}
		k, ok := key.(string)
		if !ok || seen[k] {
			return p, errors.New("invalid or duplicate manifest field")
		}
		switch k {
		case "api", "id", "name", "version", "description", "author", "permissions", "self_spells", "target_spells", "tile_spells", "drops", "pngs", "url":
		default:
			return p, fmt.Errorf("unknown manifest field %q", shortText(k, 60))
		}
		seen[k] = true
		var raw json.RawMessage
		if e = dec.Decode(&raw); e != nil {
			return p, e
		}
		if bytes.Equal(raw, []byte("null")) {
			return p, fmt.Errorf("null value for %s", k)
		}
	}
	if err := decodeOne(metadata, &p.manifest); err != nil {
		return p, fmt.Errorf("dse.json: %w", err)
	}
	if !plain(p.Author, 72) || !strings.HasPrefix(p.URL, "https://github.com/") {
		return p, errors.New("dse.json requires author and url (https://github.com/owner/repository)")
	}
	if _, e := githubRepo(p.URL); e != nil {
		return p, e
	}
	if p.API != modAPI {
		return p, fmt.Errorf("requires API %d, this build supports %d", p.API, modAPI)
	}
	if !modID.MatchString(p.ID) || !plain(p.Name, 72) || !plain(p.Version, 36) || p.Description != "" && !plain(p.Description, 384) {
		return p, errors.New("check the mod ID, name, version, author and description")
	}
	known := map[string]bool{objectGrant: true, containerPermission: true, companionPermission: true, "monster.pursuit": true, visionPermission: true, peacePermission: true, "ui.hud": true, "ui.panel": true, "ui.hotbar": true}
	for _, perm := range permissions {
		known[perm] = true
	}
	for _, perm := range p.Permissions {
		if !known[perm] {
			return p, fmt.Errorf("unknown or duplicate permission %q", shortText(perm, 48))
		}
		delete(known, perm)
	}
	if slices.Contains(p.Permissions, "ui.panel") && slices.Contains(p.Permissions, "ui.hud") {
		return p, errors.New("choose either ui.hud or ui.panel")
	}
	if (len(p.TileSpells) > 0) != slices.Contains(p.Permissions, "spell.tile") {
		return p, errors.New("declare spell.tile with tile_spells")
	}
	if (len(p.TargetSpells) > 0) != slices.Contains(p.Permissions, "spell.target") {
		return p, errors.New("declare spell.target with target_spells")
	}
	if (len(p.SelfSpells) > 0) != slices.Contains(p.Permissions, "spell.self") || (len(p.Drops) > 0) != slices.Contains(p.Permissions, "item.drop") {
		return p, errors.New("declare spell.self with self_spells, and item.drop with drops")
	}
	if len(p.SelfSpells)+len(p.TargetSpells)+len(p.TileSpells)+len(p.Drops) > 32 {
		return p, errors.New("maximum of 32 spell and drop names")
	}
	used := map[string]bool{linkName: true, pulseName: true}
	for _, group := range []struct {
		names  []string
		prefix string
	}{{p.SelfSpells, ""}, {p.TargetSpells, targetPrefix}, {p.TileSpells, tilePrefix}} {
		for _, name := range group.names {
			if !plain(name, 128-len(group.prefix)) || used[name] || strings.HasPrefix(name, giftPrefix) || strings.HasPrefix(name, targetPrefix) || strings.HasPrefix(name, tilePrefix) {
				return p, errors.New("invalid, reserved or duplicate spell")
			}
			used[name] = true
		}
	}
	for _, name := range p.Drops {
		if !plain(name, 128-len(giftPrefix)) || used[giftPrefix+name] {
			return p, errors.New("invalid or duplicate item name")
		}
		used[giftPrefix+name] = true
	}
	h := sha256.New()
	for _, part := range [][]byte{metadata, source} {
		sum := sha256.Sum256(part)
		h.Write(sum[:])
	}
	p.path, p.digest, p.source = file, fmt.Sprintf("%x", h.Sum(nil)), source
	return p, nil
}

func readModZip(file string, b []byte) (modPackage, error) {
	var none modPackage
	if len(b) > maxZip {
		return none, errors.New("ZIP exceeds 2 MiB")
	}
	archive, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(archive.File) > 128 {
		return none, errors.New("invalid ZIP or over 128 entries")
	}
	var dir string
	files := map[string]*zip.File{}
	for _, f := range archive.File {
		name := strings.TrimSuffix(f.Name, "/")
		if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:\x00") || f.Mode()&os.ModeSymlink != 0 {
			return none, errors.New("unsafe ZIP path")
		}
		if f.FileInfo().IsDir() || strings.HasPrefix(name, "__MACOSX/") {
			continue
		}
		base := path.Base(name)
		if base != "dse.json" && base != "main.lua" {
			continue
		}
		if !f.Mode().IsRegular() || files[base] != nil || strings.Count(name, "/") > 1 || dir != "" && path.Dir(name) != dir {
			return none, errors.New("use one dse.json and main.lua together at the ZIP root or in one folder")
		}
		dir = path.Dir(name)
		files[base] = f
	}
	read := func(name string, limit int64) ([]byte, error) {
		f := files[name]
		if strings.HasSuffix(name, ".png") {
			for _, entry := range archive.File {
				if entry.Name == path.Join(dir, name) {
					if f != nil || !entry.Mode().IsRegular() {
						return nil, errors.New("duplicate or invalid artwork")
					}
					f = entry
				}
			}
		}
		if f == nil {
			return nil, fmt.Errorf("missing %s. Use the game's launcher for ordinary XML mods", name)
		}
		if f.UncompressedSize64 > uint64(limit) {
			return nil, fmt.Errorf("%s too large", name)
		}
		stream, e := f.Open()
		if e != nil {
			return nil, e
		}
		defer stream.Close()
		data, e := io.ReadAll(io.LimitReader(stream, limit+1))
		if e != nil || int64(len(data)) > limit || uint64(len(data)) != f.UncompressedSize64 {
			return nil, fmt.Errorf("invalid %s", name)
		}
		return data, nil
	}
	meta, e := read("dse.json", maxManifest)
	if e != nil {
		return none, e
	}
	src, e := read("main.lua", maxScript)
	if e != nil {
		return none, e
	}
	p, e := parseMod(file, meta, src)
	if e != nil {
		return none, e
	}
	p, e = p.loadPNGs(read)
	if e != nil {
		return none, e
	}
	return p.zipContent(archive, dir)
}

func readMod(root *os.Root, file string, isDir bool) (modPackage, error) {
	var none modPackage
	if !isDir {
		b, e := readLimited(root, file, maxZip)
		if e != nil {
			return none, e
		}
		return readModZip(file, b)
	}
	dir, e := root.OpenRoot(file)
	if e != nil {
		return none, e
	}
	defer dir.Close()
	meta, e := readLimited(dir, "dse.json", maxManifest)
	if e != nil {
		return none, e
	}
	src, e := readLimited(dir, "main.lua", maxScript)
	if e != nil {
		return none, e
	}
	p, e := parseMod(file, meta, src)
	if e != nil {
		return none, e
	}
	p, e = p.loadPNGs(func(name string, limit int64) ([]byte, error) { return readLimited(dir, name, limit) })
	if e != nil {
		return none, e
	}
	return p.folderContent(dir)
}
func discoverMods(folder string) ([]modEntry, error) {
	if err := os.MkdirAll(folder, 0700); err != nil {
		return nil, err
	}
	st, e := os.Lstat(folder)
	if e != nil || !st.IsDir() {
		return nil, errors.New("Mods must be a local directory")
	}
	root, e := os.OpenRoot(folder)
	if e != nil {
		return nil, e
	}
	defer root.Close()
	list, e := fs.ReadDir(root.FS(), ".")
	if e != nil {
		return nil, e
	}
	var entries []modEntry
	counts := map[string]int{}
	for _, ent := range list {
		name := ent.Name()
		if strings.HasPrefix(name, ".") || !ent.IsDir() && !strings.EqualFold(filepath.Ext(name), ".zip") {
			continue
		}
		if len(entries) >= 256 {
			return nil, errors.New("too many entries in Mods")
		}
		p, err := readMod(root, name, ent.IsDir())
		item := modEntry{pkg: p, file: name, folder: ent.IsDir()}
		if err != nil {
			item.problem = shortText(err.Error(), 200)
		} else {
			counts[p.ID]++
		}
		entries = append(entries, item)
	}
	for i, e := range entries {
		if e.valid() && counts[e.pkg.ID] > 1 {
			entries[i].problem = "Duplicate ID " + e.pkg.ID + ". Keep only one copy."
		}
	}
	sort.Slice(entries, func(i, j int) bool {
		a, b := entries[i], entries[j]
		if a.valid() != b.valid() {
			return a.valid()
		}
		if a.pkg.ID != b.pkg.ID {
			return a.pkg.ID < b.pkg.ID
		}
		return a.file < b.file
	})
	return entries, nil
}

// Grant consent only to the exact manifest, artwork and script shown to the player.
// ZIP timestamps and documentation are excluded from the digest.
type choices struct {
	Repositories     map[string]string `json:"repositories,omitempty"`
	ClientID         string            `json:"github_client_id,omitempty"`
	Enabled          map[string]string `json:"enabled"`
	Full             bool              `json:"full_combat"`
	AllowRandomPeace bool              `json:"allow_random_peaceful_monsters"`
}

func (c choices) selected(e modEntry) bool { return e.valid() && c.Enabled[e.pkg.ID] == e.pkg.digest }
func (c choices) pick(entries []modEntry) ([]modPackage, error) {
	var picked []modPackage
	for _, e := range entries {
		if c.selected(e) {
			pkg := e.pkg
			pkg.allowRandomPeace = c.AllowRandomPeace
			picked = append(picked, pkg)
		}
	}
	if len(picked) == 0 {
		return nil, errors.New("enable a mod first")
	}
	if len(picked) > maxMods {
		return nil, fmt.Errorf("enable at most %d mods", maxMods)
	}
	storage, controller := "", ""
	for _, p := range picked {
		if slices.Contains(p.Permissions, companionPermission) {
			if controller != "" {
				return nil, fmt.Errorf("choose one follower controller: %s or %s", controller, p.ID)
			}
			controller = p.ID
		}
		if slices.Contains(p.Permissions, containerPermission) {
			if storage != "" {
				return nil, fmt.Errorf("only one portable storage provider is supported: %s and %s", storage, p.ID)
			}
			storage = p.ID
		}
	}
	if _, _, err := mergeContent(picked); err != nil {
		return nil, err
	}
	return picked, nil
}
