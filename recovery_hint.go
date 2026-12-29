package main

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// A hint is advisory. Never use it to select or restore a save automatically.
// Bind the entire checkpoint, including the run ID and Lua values, since even
// two identical native saves can have different mod state.
func checkpointDigest(d saveData) string {
	if !d.valid() || d.RunID == "" || len(d.Fingerprint) != 64 {
		return ""
	}
	b, e := json.Marshal(d)
	if e != nil {
		return ""
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

func (s saveStore) readMarker() map[string]string {
	root, e := os.OpenRoot(filepath.Dir(s.journal()))
	if e != nil {
		return nil
	}
	defer root.Close()
	b, e := readLimited(root, filepath.Base(s.journal()), 4096)
	var m map[string]string
	if e != nil || decodeOne(b, &m) != nil {
		return nil
	}
	return m
}

func (s saveStore) rememberRecovery(slot string, d saveData) error {
	m := s.readMarker()
	if m == nil {
		return fmt.Errorf("cannot read the active session warning")
	}
	m["slot"], m["checkpoint"] = slot, checkpointDigest(d)
	return atomicJSON(s.journal(), m)
}

func (s saveStore) recoveryHint() string {
	m := s.readMarker()
	slot, want := m["slot"], m["checkpoint"]
	if !safeSlot(slot) || len(want) != 64 {
		return ""
	}
	dir := filepath.Join(s.recoveryDir(), slot)
	if _, e := s.recoverySlot(filepath.Join(dir, "check.zip")); e != nil {
		return ""
	}
	files, e := os.ReadDir(dir)
	if e != nil {
		return ""
	}
	// Bound startup work. Older saves remain available through Restore.
	remaining := 32
	for i := len(files) - 1; i >= 0 && remaining > 0; i-- {
		name := files[i].Name()
		if !strings.HasSuffix(name, ".zip") || strings.Trim(name[:len(name)-4], "0123456789-") != "" {
			continue
		}
		remaining--
		if matchesRecovery(filepath.Join(dir, name), want) {
			return "Matching checkpoint from the interrupted session:\n" + slot + " / " + name + "\n\n"
		}
	}
	return ""
}

func matchesRecovery(path, want string) bool {
	st, e := os.Lstat(path)
	if e != nil || !st.Mode().IsRegular() || st.Size() > 3<<30 {
		return false
	}
	z, e := zip.OpenReader(path)
	if e != nil {
		return false
	}
	defer z.Close()
	found := false
	for _, entry := range z.File {
		if !strings.HasPrefix(entry.Name, "Data/Saves/") {
			continue
		}
		if found || entry.UncompressedSize64 > dataLimit {
			return false
		}
		f, e := entry.Open()
		if e != nil {
			return false
		}
		b, e := io.ReadAll(io.LimitReader(f, dataLimit+1))
		f.Close()
		var d saveData
		if e != nil || len(b) > dataLimit || decodeOne(b, &d) != nil || entry.Name != "Data/Saves/"+d.Fingerprint+".json" || checkpointDigest(d) != want {
			return false
		}
		found = true
	}
	return found
}
