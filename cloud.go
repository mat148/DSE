package main

import (
	"archive/zip"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
)

// Only a conflict detector. ZIP sizes and CRCs never authorize loading data.
// The normal all-floor fingerprint, run and room checks still apply.
type slotParts map[string]partSignature
type partSignature struct {
	size uint64
	crc  uint32
}

func nativeParts(z *zip.Reader) map[string]slotParts {
	slots := map[string]slotParts{}
	for _, entry := range z.File {
		name, ok := strings.CutPrefix(entry.Name, "Game/")
		if !ok {
			continue
		}
		slot, leaf, ok := strings.Cut(strings.ToLower(name), "/")
		if !ok || !safeSlot(slot) {
			continue
		}
		if leaf != "metadata.dat" && leaf != "savegame.dat" && !(strings.HasPrefix(leaf, "level") && strings.HasSuffix(leaf, ".dat")) {
			continue
		}
		if slots[slot] == nil {
			slots[slot] = slotParts{}
		}
		slots[slot][leaf] = partSignature{entry.UncompressedSize64, entry.CRC32}
	}
	return slots
}

// A known native snapshot whose checkpoint vanished must not silently
// start scripted rewards from scratch. Compare only the verified backup,
// never copy a different revision's JSON into the current slot.
func checkpointParts(z *zip.Reader) slotParts {
	parts := slotParts{}
	for _, f := range z.File {
		if strings.HasPrefix(f.Name, "Data/Saves/") && strings.HasSuffix(f.Name, ".json") {
			parts[f.Name] = partSignature{f.UncompressedSize64, f.CRC32}
		}
	}
	return parts
}

func pairedCheckpoint(z *zip.Reader, local slotParts) bool {
	parts := checkpointParts(z)
	if len(parts) != 1 {
		return false
	}
	for name, part := range parts {
		current, ok := local[name]
		return ok && current == part
	}
	return false
}

func (s saveStore) checkSync(backup string, stop <-chan struct{}, note func(string)) error {
	if backup == "" {
		return nil
	}
	z, e := zip.OpenReader(backup)
	if e != nil {
		return e
	}
	slots := nativeParts(&z.Reader)
	local := checkpointParts(&z.Reader)
	z.Close()
	dirs, e := os.ReadDir(s.recoveryDir())
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	for _, dir := range dirs {
		slot := dir.Name()
		key := strings.ToLower(slot)
		current := slots[key]
		if !dir.IsDir() || len(current) == 0 {
			continue
		}
		folder := filepath.Join(s.recoveryDir(), slot)
		if _, e = s.recoverySlot(filepath.Join(folder, "check.zip")); e != nil {
			return e
		}
		files, err := os.ReadDir(folder)
		if err != nil {
			return err
		}
		seen := slotParts{}
		exact, unpaired := false, false
		checked := 0
		for i := len(files) - 1; i >= 0; i-- {
			select {
			case <-stop:
				return backupCancelled
			default:
			}
			file := files[i]
			if filepath.Ext(file.Name()) != ".zip" || !file.Type().IsRegular() {
				continue
			}
			past, err := zip.OpenReader(filepath.Join(folder, file.Name()))
			if err != nil {
				continue
			}
			parts := nativeParts(&past.Reader)[key]
			paired := pairedCheckpoint(&past.Reader, local)
			past.Close()
			if len(parts) == 0 {
				continue
			}
			if maps.Equal(parts, current) && !paired {
				unpaired = true
			} else if maps.Equal(parts, current) {
				if checked > 0 {
					note(fmt.Sprintf("%s matches an earlier recovery copy (%s). Keeping its items separate from other saves.", slot, file.Name()))
				}
				exact = true
				break
			}
			for name, part := range current {
				if other, ok := parts[name]; ok && other == part {
					seen[name] = part
				}
			}
			checked++
			if checked >= 32 && !unpaired && len(seen) != len(current) {
				break
			}
		}
		if exact || checked == 0 {
			continue
		}
		if unpaired {
			return fmt.Errorf("%s matches an archived save but its DSE checkpoint is missing or different. DSE did not attach. Close Dredmor without saving, pause cloud sync and use Restore to recover the matching save and mod data together", slot)
		}
		if len(seen) == len(current) {
			return fmt.Errorf("%s appears to combine files from different saves or is incomplete. DSE did not attach. Close Dredmor without saving, pause cloud sync and use Restore with one complete recovery ZIP", slot)
		}
		note(fmt.Sprintf("%s differs from recent recovery copies. Check cloud sync before saving.", slot))
	}
	return nil
}
