package main

import (
	"archive/zip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

func (s saveStore) recoveryDir() string { return filepath.Join(filepath.Dir(s.journal()), "Recovery") }

// Only the one-slot archive format is eligible for guided restoration.
// The slot comes from the local recovery directory, never from the ZIP.
func (s saveStore) recoverySlot(path string) (string, error) {
	slot := filepath.Base(filepath.Dir(path))
	if !safeSlot(slot) || !strings.EqualFold(filepath.Dir(filepath.Dir(path)), s.recoveryDir()) || filepath.Ext(path) != ".zip" {
		return "", errors.New("select a DSE recovery ZIP inside its original slot folder")
	}
	for _, dir := range []string{s.recoveryDir(), filepath.Dir(path)} {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			return "", errors.New("invalid recovery directory")
		}
	}
	return slot, nil
}

func unpackSlot(path, slot, stage string) (saveData, error) {
	var data saveData
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() > 3<<30 {
		return data, errors.New("expected an ordinary recovery archive")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return data, err
	}
	defer z.Close()
	if len(z.File) > 50001 {
		return data, errors.New("too many recovery entries")
	}
	prefix := "Game/" + slot + "/"
	var total int64
	for _, entry := range z.File {
		if !fs.ValidPath(entry.Name) || strings.ContainsAny(entry.Name, "\\:") || !entry.Mode().IsRegular() {
			return data, errors.New("invalid recovery entry")
		}
		native := strings.HasPrefix(entry.Name, prefix)
		limit := int64(dataLimit)
		if native {
			limit = 64 << 20
		}
		if entry.UncompressedSize64 > uint64(limit) {
			return data, errors.New("oversized recovery file")
		}
		f, e := entry.Open()
		if e != nil {
			return data, e
		}
		b, e := io.ReadAll(io.LimitReader(f, limit+1))
		f.Close()
		total += int64(len(b))
		if e != nil || int64(len(b)) > limit || total > 2<<30 {
			return data, errors.New("damaged or oversized recovery copy")
		}
		if !native {
			if data.Fingerprint != "" || decodeOne(b, &data) != nil || !data.valid() || len(data.Fingerprint) != 64 || entry.Name != "Data/Saves/"+data.Fingerprint+".json" {
				return data, errors.New("unexpected checkpoint entry")
			}
			continue
		}
		leaf := strings.TrimPrefix(entry.Name, prefix)
		if !filepath.IsLocal(leaf) || strings.Contains(leaf, "/") || strings.TrimRight(leaf, " .") != leaf {
			return data, errors.New("unexpected save filename")
		}
		if e = writeNew(filepath.Join(stage, slot, leaf), b); e != nil {
			return data, e
		}
	}
	temp := saveStore{gameDir: stage}
	meta, e := os.ReadFile(filepath.Join(stage, slot, "metadata.dat"))
	if e != nil || len(meta) < 48 || uintAt(meta, 8) > uint32(len(meta)-12) {
		return data, errors.New("damaged recovery metadata")
	}
	ch := character{string(meta[12 : 12+uintAt(meta, 8)]), slot}
	key, e := temp.fingerprint(ch)
	completeKey := key
	legacy := false
	if e == nil && key != data.Fingerprint && data.RunID == "" {
		legacy = true
		key, e = temp.saveKey(ch, true, nil)
	}
	if e != nil || key != data.Fingerprint {
		return data, errors.New("save and checkpoint do not match")
	}
	if e := temp.checkFloors(ch, key, legacy, func(string, []byte) error { return nil }); e != nil {
		return data, e
	}
	data.Fingerprint = completeKey
	return data, nil
}

// A sync client may replace a file without changing its size or timestamp.
func (s saveStore) slotSnapshot(slot string) (snapshot, error) {
	files := snapshot{}
	err := s.scanSaves(nil, slot, func(name string, b []byte) error {
		files[name] = sha256.Sum256(b)
		return nil
	})
	return files, err
}

// Validate outside the live slot. Keep a displaced slot as a whole, never
// merge floors. If activation fails, put the previous directory back.
func (s saveStore) restoreSlot(path string, offline func() error) (string, error) {
	if err := offline(); err != nil {
		return "", err
	}
	slot, err := s.recoverySlot(path)
	if err != nil {
		return "", err
	}
	live := filepath.Join(s.gameDir, slot)
	st, e := os.Lstat(live)
	if !os.IsNotExist(e) && (e != nil || !st.IsDir()) {
		return "", errors.New("unsupported existing save path")
	}
	before, err := s.slotSnapshot(slot)
	if err != nil {
		return "", err
	}
	stage, err := os.MkdirTemp(s.gameDir, "DSE-restore-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)
	if err = os.Mkdir(filepath.Join(stage, slot), 0700); err != nil {
		return "", err
	}
	data, err := unpackSlot(path, slot, stage)
	if err != nil {
		return "", err
	}
	if err = os.MkdirAll(s.dataDir, 0700); err != nil {
		return "", err
	}
	if err = offline(); err != nil {
		return "", err
	}
	checkpoint := filepath.Join(s.dataDir, data.Fingerprint+".json")
	// Preserve a conflicting DSE checkpoint before replacing it.
	if info, e := os.Lstat(checkpoint); !os.IsNotExist(e) {
		if e != nil || !info.Mode().IsRegular() || info.Size() > dataLimit {
			return "", errors.New("unexpected checkpoint path")
		}
		old, e := os.ReadFile(checkpoint)
		if e != nil {
			return "", e
		}
		prior, e := os.MkdirTemp(filepath.Dir(s.journal()), "Previous-checkpoint-")
		if e != nil {
			return "", e
		}
		if e = writeNew(filepath.Join(prior, filepath.Base(checkpoint)), old); e != nil {
			return "", e
		}
	}
	after, err := s.slotSnapshot(slot)
	if err != nil {
		return "", err
	}
	now, e := os.Lstat(live)
	if !maps.Equal(before, after) || (st == nil && !os.IsNotExist(e)) || (st != nil && (e != nil || !os.SameFile(st, now))) {
		return "", errors.New("the destination save changed during recovery. Pause cloud sync and check both copies before trying again")
	}
	previous := ""
	if st != nil {
		previous, err = os.MkdirTemp(s.gameDir, "DSE-previous-")
		if err != nil {
			return "", err
		}
		if err = os.Rename(live, filepath.Join(previous, slot)); err != nil {
			return "", err
		}
	}
	if err = os.Rename(filepath.Join(stage, slot), live); err != nil {
		if previous != "" {
			if e = os.Rename(filepath.Join(previous, slot), live); e != nil {
				return previous, fmt.Errorf("original save preserved in %s: %w", previous, e)
			}
		}
		return "", err
	}
	// A failed checkpoint publication must leave the old checkpoint and
	// its native directory together. Never delete the displaced directory.
	if err = atomicJSON(checkpoint, data); err != nil {
		if e = os.Rename(live, filepath.Join(stage, slot)); e != nil {
			return previous, fmt.Errorf("checkpoint failed (%v), could not roll back save. Check %s: %w", err, previous, e)
		}
		if previous != "" {
			if e = os.Rename(filepath.Join(previous, slot), live); e != nil {
				return previous, fmt.Errorf("previous save is in %s: %w", previous, e)
			}
		}
		return "", err
	}
	return previous, nil
}
