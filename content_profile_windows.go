//go:build events && alpha && 386

package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"

	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Only the offline test profile is eligible. This cannot target Steam, install
// a launcher mod or edit a save. Only validated assets and table fragments are staged.
func launchContent(l *library) error {
	const dir = `C:\ContentGame`
	root, e := documentsDir()
	if e != nil || os.Getenv("CX_BOTTLE") != "DSEContent" || !strings.EqualFold(root, `C:\users\crossover\Documents\Gaslamp Games\Dungeons of Dredmor`) {
		return errors.New("offline content profile required")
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
	if e != nil {
		return e
	}
	exe := filepath.Join(dir, gameName)
	if e = verifyContentSource(dir, `C:\ContentBase`); e != nil {
		return e
	}
	id, e := stageContent(dir, `C:\ContentBase`, root, pkgs)
	if e != nil {
		return e
	}
	cmd := exec.Command(exe, "-nosound", "-nomusic", "-no-initial-config")
	cmd.Dir = dir
	if e = cmd.Start(); e != nil {
		return e
	}
	l.launched = id
	l.gamePID = uint32(cmd.Process.Pid)
	return cmd.Process.Release()
}

func verifyContentSource(dir, base string) error {
	exe := filepath.Join(dir, gameName)
	data, e := os.ReadFile(exe)
	if e != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != buildHash {
		return errors.New("unsupported Dredmor executable")
	}
	for table, want := range map[string]string{
		"itemDB.xml":  "ac2cf6d8d3246f8753f7d9d84785ae2ca7d873f09c226ffb8a08a81d79ed1d43",
		"craftDB.xml": "71a3ff5e14619895a0988f8f52ae2c60c5c8e1585075acc30b235f07222c703d",
		"monDB.xml":   "14c823b0e36c60ab5d217944e3c410d061cefe53a1913cd62a54a8a135fe0124",
		"spellDB.xml": "4d902b800e31133c4cf84ffff41b5beb0fae0b9e9b535d492e789a8e6f9ee7e4",
		"skillDB.xml": "e216fde0d170ab5531e728aa6d5e5493ae661b4057b7726ba1277762ea42e0c3",
	} {
		data, e := os.ReadFile(filepath.Join(base, "game", table))
		if e != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != want {
			return fmt.Errorf("unexpected original %s", table)
		}
	}
	return nil
}
