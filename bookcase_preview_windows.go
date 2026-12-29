//go:build events && alpha && 386

package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Only the offline test profile is eligible. This cannot target Steam, install
// a launcher mod or edit a save. No package paths are extracted to disk.
func previewBooks(l *library) error {
	const dir = `C:\DSEOneBook`
	root, e := documentsDir()
	if e != nil || os.Getenv("CX_BOTTLE") != "DSEPathTest" || !strings.EqualFold(root, `C:\users\crossover\Documents\Gaslamp Games\Dungeons of Dredmor`) {
		return errors.New("offline Bookcases profile required")
	}
	if _, e = findGame(); e != errNoGame {
		return errors.New("close the offline game before starting the preview")
	}
	cfg, e := os.ReadFile(filepath.Join(root, "config.xml"))
	mods, me := os.ReadDir(filepath.Join(root, "mods"))
	if e != nil || me != nil || len(mods) != 0 || bytes.Contains(cfg, []byte("<mod ")) || !bytes.Contains(cfg, []byte(`name="enableSteamCloud" value="0"`)) || !bytes.Contains(cfg, []byte(`name="enableSteamWorkshop" value="0"`)) {
		return errors.New("preview requires an offline profile with no native mods")
	}
	pkgs, e := l.pick()
	if e != nil || len(pkgs) != 1 || pkgs[0].ID != "pocket-bookcases" {
		return errors.New("enable only Pocket Bookcases in the preview")
	}
	pkg, e := os.ReadFile(filepath.Join(l.mods(), l.entries[l.find("pocket-bookcases")].file))
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(pkg)) != "f4778f4ffc97f799d595162ef2e19c6be787af206c30cae0c4d9bbf251e3bfcd" {
		return errors.New("expected the verified single ZIP for Pocket Bookcases 4 alpha 1")
	}
	z, e := zip.NewReader(bytes.NewReader(pkg), int64(len(pkg)))
	if e != nil {
		return e
	}
	read := func(name string) ([]byte, error) {
		f, e := z.Open("content/" + name)
		if e != nil {
			return nil, e
		}
		defer f.Close()
		return io.ReadAll(f)
	}
	exe := filepath.Join(dir, gameName)
	data, e := os.ReadFile(exe)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != buildHash {
		return errors.New("unsupported offline game")
	}
	// Always rebuild from a pristine snapshot. Never append to a previous run.
	targets := map[string][]byte{}
	for table, hash := range map[string]string{"itemDB": "ac2cf6d8d3246f8753f7d9d84785ae2ca7d873f09c226ffb8a08a81d79ed1d43", "craftDB": "71a3ff5e14619895a0988f8f52ae2c60c5c8e1585075acc30b235f07222c703d"} {
		base, e := os.ReadFile(filepath.Join(dir, "original", table+".xml"))
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(base)) != hash {
			return fmt.Errorf("unexpected offline %s", table)
		}
		fragment, e := read("mod/" + table + ".xml")
		if e != nil {
			return e
		}
		end := []byte("</" + table + ">")
		body := bytes.TrimSuffix(bytes.TrimPrefix(bytes.TrimSpace(fragment), []byte("<"+table+">")), end)
		targets[filepath.Join(dir, "expansion3", "game", table+".xml")] = bytes.Replace(base, end, append(bytes.Clone(body), end...), 1)
	}
	icon, e := read("items/dse_bookcase.png")
	if e != nil {
		return e
	}
	targets[filepath.Join(dir, "expansion3", "items", "dse_bookcase.png")] = icon
	for path, b := range targets {
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, b) {
			continue
		}
		tmp, e := os.CreateTemp(filepath.Dir(path), ".preview-*")
		if e != nil {
			return e
		}
		defer os.Remove(tmp.Name())
		_, e = tmp.Write(b)
		ce := tmp.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if e = os.Rename(tmp.Name(), path); e != nil {
			return e
		}
	}
	cmd := exec.Command(exe, "-nosound", "-nomusic", "-no-initial-config")
	cmd.Dir = dir
	if e = cmd.Start(); e != nil {
		return e
	}
	return cmd.Process.Release()
}
