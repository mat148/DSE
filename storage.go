package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

const saveDone = 0x4a0695
const autoSlot = "autosave.dredmorsave"
const dataLimit = 1 << 20
const maxMods = 32

var modID = regexp.MustCompile("^[a-z][a-z0-9_-]{0,47}$")
var dataKey = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_.-]{0,47}$")

type character struct{ Name, Slot string }

func safeSlot(name string) bool {
	return len(name) > len(".dredmorsave") && len(name) <= 200 && strings.HasSuffix(strings.ToLower(name), ".dredmorsave") && filepath.IsLocal(name) && filepath.Base(name) == name && !strings.ContainsAny(name, "/\\:*?\"<>|") && strings.IndexFunc(name, unicode.IsControl) < 0 && !strings.ContainsRune(name, utf8.RuneError)
}
func (r reader) character(p uint32) (character, error) {
	if !valid(p) {
		return character{}, unstable
	}
	var b [52]byte
	if r(uintptr(p)+0x37c, b[:]) != nil {
		return character{}, unstable
	}
	name, e := r.name(b[:24])
	if e != nil || name == "" {
		return character{}, unstable
	}
	slot, e := r.name(b[28:])
	if e != nil || !safeSlot(slot) {
		return character{}, errors.New("unsupported save name")
	}
	return character{name, slot}, nil
}

// At the common return from the native save routine, AL reports success.
// Only recognize known callers. Never use an arbitrary path from the game.
func (r reader) savedSlot(regs *[179]uint32, ch character) string {
	sp := regs[49]
	if regs[44]&255 != 1 || !valid(sp) {
		return ""
	}
	var stack [12]byte
	if r(uintptr(sp)+0x218, stack[:]) != nil {
		return ""
	}
	caller, addr, isAuto := uintAt(stack[:], 0), uintAt(stack[:], 4), uintAt(stack[:], 8)
	switch caller {
	case 0x464d9d, 0x4e6d5b, 0x4628ef, 0x462bd2:
		if addr == 0x5b1698 && isAuto == 1 {
			return autoSlot
		}
	case 0x443de7, 0x4a8b2b, 0x4a8b40:
		if !valid(addr) || isAuto != 0 || !safeSlot(ch.Slot) {
			return ""
		}
		b := make([]byte, len(ch.Slot)+1)
		if r(uintptr(addr), b) == nil && string(b) == ch.Slot+"\x00" {
			return ch.Slot
		}
	}
	return ""
}

type modValues map[string]any
type saveData struct {
	RunID       string               `json:"run_id,omitempty"`
	Permadeath  *bool                `json:"permadeath,omitempty"`
	Version     int                  `json:"version"`
	Fingerprint string               `json:"save"`
	Mods        map[string]modValues `json:"mods"`
}

func newData() saveData { return saveData{Version: 1, Mods: map[string]modValues{}} }
func dataValue(v any) bool {
	switch x := v.(type) {
	case string:
		return len(x) <= 512 && utf8.ValidString(x)
	case float64:
		return !math.IsNaN(x) && math.Abs(x) <= 9007199254740991
	case int64:
		return x >= -9007199254740991 && x <= 9007199254740991
	case bool:
		return true
	}
	return false
}
func (d saveData) valid() bool {
	if (d.RunID == "") != (d.Permadeath == nil) || (d.RunID != "" && !runKey.MatchString(d.RunID)) {
		return false
	}
	if d.Version != 1 || d.Mods == nil || len(d.Mods) > 128 {
		return false
	}
	for id, m := range d.Mods {
		if !modID.MatchString(id) || m == nil || len(m) > 64 {
			return false
		}
		for k, v := range m {
			if !dataKey.MatchString(k) || !dataValue(v) {
				return false
			}
		}
	}
	return true
}
func readLimited(root *os.Root, name string, limit int64) ([]byte, error) {
	st, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() || st.Size() > limit {
		return nil, errors.New("expected a bounded ordinary file")
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	end, e := f.Stat()
	if e != nil || int64(len(b)) != st.Size() || !os.SameFile(st, end) || !st.ModTime().Equal(end.ModTime()) {
		return nil, errors.New("file changed while reading")
	}
	return b, nil
}
func decodeOne(b []byte, v any) error {
	if !utf8.Valid(b) {
		return errors.New("invalid UTF-8")
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if e := dec.Decode(v); e != nil {
		return e
	}
	if dec.Decode(new(any)) != io.EOF {
		return errors.New("trailing data")
	}
	return nil
}
func atomicJSON(path string, v any) error {
	b, e := json.MarshalIndent(v, "", "  ")
	if e != nil {
		return e
	}
	if len(b)+1 > dataLimit {
		return errors.New("DSE data size limit exceeded")
	}
	dir := filepath.Dir(path)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	f, e := os.CreateTemp(dir, ".saving-*")
	if e != nil {
		return e
	}
	name := f.Name()
	defer os.Remove(name)
	if _, e = f.Write(append(b, '\n')); e == nil {
		e = f.Sync()
	}
	if closeErr := f.Close(); e == nil {
		e = closeErr
	}
	if e != nil {
		return e
	}
	return os.Rename(name, path)
}

// DSE stores its own files outside Dredmor. Bind a checkpoint to matching
// native files, so a copied or rolled-back save can recover its own values.
type saveStore struct{ gameDir, dataDir string }

// Wizardlands saves use a signed depth in metadata and a *file index* in
// levelN.dat. After a visit to the Pocket Dimension even a regular floor
// can have a different index. Read the 1.1.4 directory, never a path from
// the save. Multi-floor checkpoints also bind all inactive floors.
func savedLevelIndex(game []byte, depth int32) (uint32, error) {
	return savedDirectory(game, depth, nil)
}

func savedDirectory(game []byte, depth int32, countOut *uint32) (uint32, error) {
	bad := errors.New("inconsistent Dredmor level directory")
	if len(game) < 20 || string(game[:4]) != "DRDM" || depth < 0 && depth != pocketDepth && depth != -1 || depth > 4095 {
		return 0, bad
	}
	if uintAt(game, 4) != 1 || uintAt(game, 8) != 1 || uintAt(game, 12) != 4 {
		if depth < 0 {
			return 0, bad
		}
		return uint32(depth), nil
	}
	pos := 16
	skipString := func() bool {
		if pos > len(game)-4 {
			return false
		}
		n := uintAt(game, pos)
		if n > uint32(len(game)-4-pos) {
			return false
		}
		pos += 4 + int(n)
		return true
	}
	if !skipString() || pos > len(game)-4 {
		return 0, bad
	}
	count := uintAt(game, pos)
	pos += 4
	if count > 256 {
		return 0, bad
	}
	for range count {
		if !skipString() {
			return 0, bad
		}
	}
	if pos > len(game)-4 {
		return 0, bad
	}
	rows := uintAt(game, pos)
	if rows == 0 || rows > 100000 {
		return 0, bad
	}
	pos += 4 + int(rows)*8
	if pos > len(game)-12 {
		return 0, bad
	}
	levels, index := uintAt(game, pos), uintAt(game, len(game)-4)
	if levels > 256 || index >= levels || len(game)-4-int(levels)*12 < pos+8 {
		return 0, bad
	}
	if field(game, len(game)-int(levels-index)*12) != depth {
		return 0, bad
	}
	if countOut != nil {
		*countOut = levels
	}
	return index, nil
}

func (s saveStore) fingerprint(ch character) (string, error) { return s.saveKey(ch, false, nil) }
func (s saveStore) saveKey(ch character, legacy bool, active *[]byte) (string, error) {
	if !safeSlot(ch.Slot) || ch.Name == "" || s.gameDir == "" {
		return "", errors.New("unsupported save identity")
	}
	game, e := os.OpenRoot(s.gameDir)
	if e != nil {
		return "", e
	}
	defer game.Close()
	st, e := game.Lstat(ch.Slot)
	if e != nil {
		return "", e
	}
	if !st.IsDir() {
		return "", errors.New("save is not a directory")
	}
	dir, e := game.OpenRoot(ch.Slot)
	if e != nil {
		return "", e
	}
	defer dir.Close()
	meta, e := readLimited(dir, "metadata.dat", 65536)
	if e != nil {
		return "", e
	}
	if len(meta) < 48+len(ch.Name) || string(meta[:8]) != "DMET\x01\x00\x00\x00" || uintAt(meta, 8) != uint32(len(ch.Name)) || string(meta[12:12+len(ch.Name)]) != ch.Name || string(meta[len(meta)-4:]) != "dmet" {
		return "", errors.New("character does not match save metadata")
	}
	gameData, e := readLimited(dir, "savegame.dat", 16<<20)
	if e != nil {
		return "", e
	}
	var total uint32
	floor, e := savedDirectory(gameData, field(meta, len(meta)-36), &total)
	if e != nil {
		return "", e
	}
	level, e := readLimited(dir, fmt.Sprintf("level%d.dat", floor), 32<<20)
	if e != nil {
		return "", e
	}
	if len(gameData) < 20 || string(gameData[:4]) != "DRDM" || len(level) < 24 || string(level[:4]) != "DLEV" || uintAt(level, 16) != floor {
		return "", errors.New("incomplete Dredmor save")
	}
	h := sha256.New()
	for _, part := range [][]byte{meta, gameData, level} {
		sum := sha256.Sum256(part)
		h.Write(sum[:])
	}
	if active != nil {
		*active = level
	}
	if !legacy {
		for i := uint32(0); i < total; i++ {
			if i == floor {
				continue
			}
			b, err := readLimited(dir, fmt.Sprintf("level%d.dat", i), 32<<20)
			if err != nil || len(b) < 24 || string(b[:4]) != "DLEV" || uintAt(b, 16) != i {
				return "", errors.New("missing or incomplete inactive floor")
			}
			sum := sha256.Sum256(b)
			h.Write(sum[:])
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
func (s saveStore) load(ch character) (saveData, error) {
	return s.loadCheckpoint(ch, nil)
}
func (s saveStore) loadCheckpoint(ch character, active *[]byte) (saveData, error) {
	key, e := s.saveKey(ch, false, active)
	if os.IsNotExist(e) {
		return newData(), nil
	}
	if e != nil {
		return saveData{}, e
	}
	root, e := os.OpenRoot(s.dataDir)
	if os.IsNotExist(e) {
		return newData(), nil
	}
	if e != nil {
		return saveData{}, e
	}
	defer root.Close()
	b, e := readLimited(root, key+".json", dataLimit)
	// Never fall back to an active-floor-only key. A legacy multi-floor
	// checkpoint can be migrated from its paired recovery archive.
	if os.IsNotExist(e) {
		return newData(), nil
	}
	if e != nil {
		return saveData{}, e
	}
	var d saveData
	if e = decodeOne(b, &d); e != nil || !d.valid() || d.Fingerprint != key {
		return saveData{}, errors.New("invalid DSE checkpoint, keep a backup before resetting")
	}
	return d, nil
}
func (s saveStore) checkpoint(ch character, d saveData) error {
	if !d.valid() || s.dataDir == "" {
		return errors.New("invalid DSE data")
	}
	key, e := s.fingerprint(ch)
	if e != nil {
		return e
	}
	d.Fingerprint = key
	return atomicJSON(filepath.Join(s.dataDir, key+".json"), d)
}
