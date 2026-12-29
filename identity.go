package main

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"regexp"
)

var runKey = regexp.MustCompile("^[a-f0-9]{32}$")

// Dredmor 1.1.4 compares the entire player field to zero (0x443b4e,
// 0x443cb3). Menu-created characters can have noncanonical true values.
// Never infer the mode from whether a slot disappeared.
func (r reader) permadeath(player uint32) (bool, error) {
	if !valid(player) {
		return false, unstable
	}
	v, err := r.word(uintptr(player) + 0x62c)
	if err != nil {
		return false, unstable
	}
	return v != 0, nil
}

// Compare room ordinals and bounds, ignoring raw pointers, translated names
// and mutable fields such as whether a room has been explored.
func (r reader) matchesRooms(area uint32, level []byte) (bool, error) {
	if len(level) < 24 || !valid(area) {
		return false, unstable
	}
	n := uintAt(level, 20)
	if n == 0 || n > 10000 {
		return false, unstable
	}
	var vec [8]byte
	if r(uintptr(area)+0x28, vec[:]) != nil {
		return false, unstable
	}
	begin, end := uintAt(vec[:], 0), uintAt(vec[:], 4)
	if !valid(begin) || end <= begin || (end-begin)%4 != 0 {
		return false, unstable
	}
	if (end-begin)/4 != n {
		return false, nil
	}
	ptrs := make([]byte, n*4)
	if r(uintptr(begin), ptrs) != nil {
		return false, unstable
	}
	pos := 24
	skip := func() bool {
		if pos > len(level)-4 {
			return false
		}
		size := uintAt(level, pos)
		if size > uint32(len(level)-pos-4) {
			return false
		}
		pos += 4 + int(size)
		return true
	}
	for i := 0; i < int(n); i++ {
		if !skip() || pos > len(level)-8 {
			return false, unstable
		}
		links := uintAt(level, pos+4)
		if links >= n {
			return false, unstable
		}
		pos += 8 + 4*int(links)
		if pos > len(level)-32 || uintAt(level, pos+8) != uint32(i) {
			return false, unstable
		}
		ptr := uintAt(ptrs, i*4)
		var geometry [20]byte
		if !valid(ptr) || r(uintptr(ptr)+0x1c, geometry[:]) != nil {
			return false, unstable
		}
		if geometry != [20]byte(level[pos+8:pos+28]) {
			return false, nil
		}
		pos += 32
		if !skip() || pos > len(level)-4 || uintAt(level, pos) != 0 {
			return false, unstable
		}
		pos += 4
	}
	return true, nil
}

func (s saveStore) loadRun(r reader, ch character, w worldView) (saveData, error) {
	mode, err := r.permadeath(w.player)
	if err != nil {
		return saveData{}, errors.New("cannot confirm permadeath setting")
	}
	var level []byte
	d, err := s.loadCheckpoint(ch, &level)
	if err != nil {
		return saveData{}, err
	}
	if d.Fingerprint != "" {
		match, err := r.matchesRooms(w.area, level)
		if err != nil {
			return saveData{}, errors.New("cannot verify live dungeon against the save")
		}
		if !match || d.Permadeath != nil && *d.Permadeath != mode {
			// Another character may still own the on-disk slot before the first save.
			d = newData()
		}
	}
	if d.RunID == "" {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return saveData{}, err
		}
		d.RunID = hex.EncodeToString(id[:])
		d.Permadeath = &mode
	}
	return d, nil
}
