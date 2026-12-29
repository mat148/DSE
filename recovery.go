package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func (s saveStore) journal() string {
	return filepath.Join(filepath.Dir(s.dataDir), "Backups", "Active.json")
}

// This file is a warning, never an instruction to overwrite a game slot.
// It stays on disk if either process disappears during an attached session.
func (s saveStore) beginSession(archive string) error {
	if archive != "" {
		archive = filepath.Base(archive)
	}
	return atomicJSON(s.journal(), map[string]string{"version": alphaVersion, "before": archive})
}

func (s saveStore) endSession(result error) error {
	if result != nil && result != errNextCharacter {
		return result
	}
	if err := os.Remove(s.journal()); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("could not clear recovery warning: %w", err)
	}
	return result
}

// Pair the game files and mod checkpoint, including inactive Pocket Dimension storage.
func (s saveStore) recovery(ch character, d saveData) (string, error) {
	return s.recoveryExpected(ch, d, "")
}

func (s saveStore) recoveryExpected(ch character, d saveData, expected string) (string, error) {
	if !d.valid() || s.dataDir == "" {
		return "", errors.New("invalid recovery checkpoint")
	}
	key, err := s.fingerprint(ch)
	if err != nil {
		return "", err
	}
	if expected != "" && key != expected {
		return "", errors.New("save changed before recovery checkpoint")
	}
	d.Fingerprint = key
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return "", err
	}
	data = append(data, '\n')
	if len(data) > dataLimit {
		return "", errors.New("checkpoint too large")
	}
	// fingerprint has validated the slot as a single local path component.
	dir := filepath.Join(s.recoveryDir(), ch.Slot)
	path, err := writeBackup(dir, nil, func(visit func(string, []byte) error) error {
		if e := s.checkFloors(ch, key, false, visit); e != nil {
			return e
		}
		return visit("Data/Saves/"+key+".json", data)
	})
	if err != nil {
		return "", err
	}
	// Do not publish a checkpoint against a newer version of the live slot.
	if current, e := s.fingerprint(ch); e != nil || current != key {
		return path, errors.New("save changed before checkpoint publication")
	}
	if err = atomicJSON(filepath.Join(s.dataDir, key+".json"), d); err != nil {
		return path, err
	}
	if _, e := os.Lstat(s.journal()); !os.IsNotExist(e) {
		if err = s.rememberRecovery(ch.Slot, d); err != nil {
			return path, err
		}
	}
	return path, nil
}

func (s saveStore) checkFloors(ch character, key string, legacy bool, visit func(string, []byte) error) error {
	levels := map[uint32][32]byte{}
	var meta, game []byte
	err := s.scanSaves(nil, ch.Slot, func(name string, b []byte) error {
		parts := strings.SplitN(name, "/", 3)
		if len(parts) != 3 {
			return errors.New("invalid slot layout")
		}
		leaf := parts[2]
		if strings.Contains(leaf, "/") || strings.TrimRight(leaf, " .") != leaf {
			return errors.New("unsupported nested or ambiguous save file")
		}
		switch strings.ToLower(leaf) {
		case "metadata.dat":
			meta = b
		case "savegame.dat":
			game = b
		default:
			if len(b) >= 24 && string(b[:4]) == "DLEV" {
				i := uintAt(b, 16)
				if strings.EqualFold(leaf, fmt.Sprintf("level%d.dat", i)) {
					levels[i] = sha256.Sum256(b)
				}
			}
		}
		return visit("Game/"+ch.Slot+"/"+leaf, b)
	})
	if err != nil {
		return err
	}
	if len(meta) < 48 {
		return errors.New("missing save metadata")
	}
	var total uint32
	floor, err := savedDirectory(game, field(meta, len(meta)-36), &total)
	if err != nil {
		return err
	}
	for i := uint32(0); i < total; i++ {
		if _, ok := levels[i]; !ok {
			return fmt.Errorf("missing or invalid level%d.dat", i)
		}
	}
	h := sha256.New()
	for _, sum := range [][32]byte{sha256.Sum256(meta), sha256.Sum256(game), levels[floor]} {
		h.Write(sum[:])
	}
	if !legacy {
		for i := uint32(0); i < total; i++ {
			if i != floor {
				sum := levels[i]
				h.Write(sum[:])
			}
		}
	}
	if fmt.Sprintf("%x", h.Sum(nil)) != key {
		return errors.New("save changed while pairing checkpoint")
	}
	return nil
}
