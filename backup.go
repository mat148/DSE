package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

var backupCancelled = errors.New("save backup cancelled")

type snapshot map[string][sha256.Size]byte

// Include every floor, embedded mod and autosave, even if the character has
// not yet been selected. Never follow a link into another profile.
func (s saveStore) scanSaves(stop <-chan struct{}, slot string, visit func(string, []byte) error) error {
	var total int64
	count := 0
	for _, source := range []struct{ dir, prefix string }{{s.gameDir, "Game/"}, {s.dataDir, "Data/Saves/"}} {
		if slot != "" && source.prefix != "Game/" {
			continue
		}
		err := func() error {
			info, err := os.Lstat(source.dir)
			if os.IsNotExist(err) && source.prefix != "Game/" {
				return nil
			}
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return errors.New("save root must be a directory without links")
			}
			root, err := os.OpenRoot(source.dir)
			if err != nil {
				return err
			}
			defer root.Close()
			return fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, err error) error {
				if err != nil {
					return err
				}
				select {
				case <-stop:
					return backupCancelled
				default:
				}
				if name == "." {
					return nil
				}
				if source.prefix == "Game/" && !strings.Contains(name, "/") {
					if (slot != "" && !strings.EqualFold(name, slot)) || !strings.HasSuffix(strings.ToLower(name), ".dredmorsave") {
						if d.IsDir() {
							return fs.SkipDir
						}
						return nil
					}
					if !safeSlot(name) || !d.IsDir() {
						return fmt.Errorf("unexpected save slot %q", name)
					}
				}
				if d.IsDir() {
					return nil
				}
				if !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") || d.Type()&fs.ModeSymlink != 0 {
					return fmt.Errorf("unsafe save entry %q", name)
				}
				count++
				if count > 50000 {
					return errors.New("too many save files")
				}
				b, err := readLimited(root, filepath.FromSlash(name), 64<<20)
				if err != nil {
					return fmt.Errorf("reading %s: %w", name, err)
				}
				total += int64(len(b))
				if total > 2<<30 {
					return errors.New("save backup exceeds 2 GiB")
				}
				return visit(source.prefix+name, b)
			})
		}()
		if err != nil {
			return err
		}
	}
	return nil
}

func verifyBackup(path string, want snapshot, stop <-chan struct{}) error {
	r, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer r.Close()
	seen := map[string]bool{}
	for _, entry := range r.File {
		select {
		case <-stop:
			return backupCancelled
		default:
		}
		sum, ok := want[entry.Name]
		if !ok || seen[entry.Name] {
			return errors.New("unexpected backup entry")
		}
		f, err := entry.Open()
		if err != nil {
			return err
		}
		h := sha256.New()
		_, err = io.Copy(h, io.LimitReader(f, (64<<20)+1))
		f.Close()
		if err != nil || [32]byte(h.Sum(nil)) != sum {
			return fmt.Errorf("backup verification failed for %s", entry.Name)
		}
		seen[entry.Name] = true
	}
	if len(seen) != len(want) {
		return errors.New("incomplete backup")
	}
	return nil
}

// Publish only a fully closed, reread archive that matches a second pass over
// the sources. Neither failure nor cancellation replaces an earlier backup.
func (s saveStore) backup(stop <-chan struct{}) (string, error) {
	if s.gameDir == "" || s.dataDir == "" {
		return "", errors.New("missing save location")
	}
	return writeBackup(filepath.Join(filepath.Dir(s.dataDir), "Backups"), stop, func(visit func(string, []byte) error) error { return s.scanSaves(stop, "", visit) })
}

func writeBackup(dir string, stop <-chan struct{}, scan func(func(string, []byte) error) error) (string, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, time.Now().UTC().Format("20060102-150405-")+"*.partial")
	if err != nil {
		return "", err
	}
	defer os.Remove(f.Name())
	archiveHash := sha256.New()
	z := zip.NewWriter(io.MultiWriter(f, archiveHash))
	sums := snapshot{}
	err = scan(func(name string, b []byte) error {
		sums[name] = sha256.Sum256(b)
		w, e := z.Create(name)
		if e != nil {
			return e
		}
		_, e = w.Write(b)
		return e
	})
	if err == nil {
		err = z.Close()
	}
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return "", err
	}
	if err = verifyBackup(f.Name(), sums, stop); err != nil {
		return "", err
	}
	count := 0
	changed := errors.New("save files changed during backup. Wait for saving or sync to finish and restart DSE")
	err = scan(func(name string, b []byte) error {
		if sum, ok := sums[name]; !ok || sum != sha256.Sum256(b) {
			return changed
		}
		count++
		return nil
	})
	if err != nil {
		return "", err
	}
	if count != len(sums) {
		return "", changed
	}
	if count == 0 {
		return "", nil
	}
	// Reconnecting to the same saves should not accumulate identical archives.
	// Compare actual bytes, never trust a filename or an old manifest.
	if previous := sameBackup(dir, archiveHash.Sum(nil)); previous != "" {
		return previous, nil
	}
	target := strings.TrimSuffix(f.Name(), ".partial") + ".zip"
	if _, err = os.Lstat(target); !os.IsNotExist(err) {
		return "", errors.New("backup path already occupied")
	}
	if err = os.Rename(f.Name(), target); err != nil {
		return "", err
	}
	return target, nil
}

func sameBackup(dir string, sum []byte) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	var newest string
	var modified time.Time
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".zip") {
			continue
		}
		info, e := entry.Info()
		if e == nil && info.Mode().IsRegular() && info.ModTime().After(modified) {
			newest, modified = filepath.Join(dir, entry.Name()), info.ModTime()
		}
	}
	if newest == "" {
		return ""
	}
	f, err := os.Open(newest)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err == nil && bytes.Equal(h.Sum(nil), sum) {
		return newest
	}
	return ""
}
