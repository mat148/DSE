package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"debug/pe"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func updateDirectory(home, prefix string) (string, error) {
	parent := filepath.Join(home, "Update backups")
	if e := os.Mkdir(parent, 0700); e != nil && !os.IsExist(e) {
		return "", e
	}
	if st, e := os.Lstat(parent); e != nil || !st.IsDir() {
		return "", errors.New("expected a local Update backups directory")
	}
	return os.MkdirTemp(parent, prefix+"-")
}

func validatedMod(q ghCheck, version string, b []byte) (modPackage, error) {
	p, e := readModZip("update.zip", b)
	if e != nil {
		return p, e
	}
	if q.id == "" || p.ID != q.id || !strings.EqualFold(p.URL, q.repo) || p.Version != version || versionStatus(q.version, version) != "Update available" {
		return modPackage{}, errors.New("mod ID, repository or version mismatch")
	}
	return p, nil
}

func (l *library) installMod(old modEntry, version string, b []byte) (string, error) {
	p := old.pkg
	if !old.valid() || old.folder || filepath.Base(old.file) != old.file || !strings.HasSuffix(strings.ToLower(old.file), ".zip") {
		return "", errors.New("only installed ZIPs can be replaced")
	}
	if _, e := validatedMod(ghCheck{p.ID, p.Name, p.URL, p.Version}, version, b); e != nil {
		return "", e
	}
	if e := l.refresh(); e != nil {
		return "", e
	}
	i := l.find(p.ID)
	if i < 0 || !l.entries[i].valid() || l.entries[i].file != old.file || l.entries[i].pkg.digest != p.digest {
		return "", errors.New("installed mod changed. Refresh and retry")
	}
	root, e := os.OpenRoot(l.mods())
	if e != nil {
		return "", e
	}
	defer root.Close()
	original, e := readLimited(root, old.file, maxZip)
	if e != nil {
		return "", e
	}
	parsed, e := readModZip(old.file, original)
	if e != nil || parsed.digest != p.digest {
		return "", errors.New("mod changed before update")
	}
	backup, e := updateDirectory(l.home, p.ID)
	if e != nil {
		return "", e
	}
	if e = writeNew(filepath.Join(backup, old.file), original); e != nil {
		return "", e
	}
	stage := filepath.Join(backup, "download.tmp")
	if e = writeNew(stage, b); e != nil {
		return "", e
	}
	defer os.Remove(stage)
	current, e := readLimited(root, old.file, maxZip)
	if e != nil || !bytes.Equal(current, original) {
		return "", errors.New("mod ZIP changed during update")
	}
	// Keep the local filename. Replace in one rename and retain the old approval
	// digest so a changed package must be reviewed again before it can run.
	if e = os.Rename(stage, filepath.Join(l.mods(), old.file)); e != nil {
		return "", e
	}
	l.launched = ""
	return backup, l.refresh()
}

// No extraction of archive paths. Accept only the files shipped by packaging/build.go.
var coreNames = []string{"START HERE.txt", "MODDING.md", "Licenses/DSE.txt", "Licenses/Go.txt", "Licenses/Notices.txt", "Licenses/golua.txt", "Licenses/x-image.txt", "Licenses/x-text.txt", "DSE.exe"}

func unpackCore(data []byte, version string) (map[string][]byte, error) {
	bad := errors.New("unexpected DSE package layout or executable")
	r, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil || len(r.File) != len(coreNames) {
		return nil, bad
	}
	prefix := "DSE " + strings.SplitN(version, "-", 2)[0] + "/"
	out := map[string][]byte{}
	for _, f := range r.File {
		name, ok := strings.CutPrefix(f.Name, prefix)
		if !ok || !f.Mode().IsRegular() || out[name] != nil {
			return nil, bad
		}
		limit := int64(1 << 20)
		if name == "DSE.exe" {
			limit = 32 << 20
		}
		if f.UncompressedSize64 == 0 || f.UncompressedSize64 > uint64(limit) {
			return nil, bad
		}
		stream, e := f.Open()
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(stream, limit+1))
		stream.Close()
		if e != nil || uint64(len(b)) != f.UncompressedSize64 {
			return nil, bad
		}
		out[name] = b
	}
	for _, name := range coreNames {
		if out[name] == nil {
			return nil, bad
		}
	}
	exe, e := pe.NewFile(bytes.NewReader(out["DSE.exe"]))
	if e != nil || exe.Machine != pe.IMAGE_FILE_MACHINE_I386 {
		return nil, bad
	}
	exe.Close()
	return out, nil
}

func hashCore(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

// The executable is committed last. Keep the old tree outside Mods and Data.
// On Windows a running image may be renamed but cannot be overwritten.
func installCore(home string, files map[string][]byte) (string, error) {
	return replaceCore(home, files, os.Rename)
}

func replaceCore(home string, files map[string][]byte, move func(string, string) error) (string, error) {
	root, e := os.OpenRoot(home)
	if e != nil {
		return "", e
	}
	defer root.Close()
	if st, e := root.Lstat("Licenses"); e != nil || !st.IsDir() {
		return "", errors.New("expected a complete DSE installation")
	}
	names := append([]string(nil), coreNames...)
	prior := map[string]string{}
	const manifest = ".bundled.json"
	raw, e := readLimited(root, manifest, 16384)
	if e == nil {
		if json.Unmarshal(raw, &prior) != nil || prior["DSE.exe"] == "" {
			return "", errors.New("invalid Mac installation record")
		}
		next := map[string]string{"base": prior["base"]}
		if next["base"] == "" {
			next["base"] = prior["DSE.exe"]
		}
		for _, name := range names {
			next[name] = hashCore(files[name])
		}
		files[manifest], _ = json.Marshal(next)
		names = append(names[:len(names)-1], manifest, "DSE.exe")
	} else if !os.IsNotExist(e) {
		return "", e
	}
	backup, e := updateDirectory(home, "DSE-"+alphaVersion)
	if e != nil {
		return "", e
	}
	stage, e := os.MkdirTemp(home, ".dse-update-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(stage)
	for _, dir := range []string{backup, stage} {
		if e = os.Mkdir(filepath.Join(dir, "Licenses"), 0700); e != nil {
			return "", e
		}
	}
	var changed []string
	for _, name := range names {
		old, e := readLimited(root, name, 32<<20)
		if e != nil {
			return "", e
		}
		if name != manifest && len(prior) > 0 && hashCore(old) != prior[name] {
			return "", fmt.Errorf("local changes preserved in %s", name)
		}
		b := files[name]
		if len(b) == 0 {
			return "", errors.New("incomplete update")
		}
		if name != "DSE.exe" {
			if e = writeNew(filepath.Join(backup, name), old); e != nil {
				return "", e
			}
		}
		if bytes.Equal(old, b) {
			continue
		}
		if e = writeNew(filepath.Join(stage, name), b); e != nil {
			return "", e
		}
		changed = append(changed, name)
	}
	var committed []string
	for _, name := range changed {
		dst := filepath.Join(home, name)
		if name == "DSE.exe" {
			e = move(dst, filepath.Join(backup, name))
			if e == nil {
				committed = append(committed, name)
			}
		}
		if e == nil {
			e = move(filepath.Join(stage, name), dst)
		}
		if e != nil {
			for i := len(committed) - 1; i >= 0; i-- {
				n := committed[i]
				if err := os.Rename(filepath.Join(backup, n), filepath.Join(home, n)); err != nil {
					e = errors.Join(e, fmt.Errorf("restore %s from %s: %w", n, backup, err))
				}
			}
			return "", e
		}
		if name != "DSE.exe" {
			committed = append(committed, name)
		}
	}
	return backup, nil
}
