//go:build events && alpha && 386

package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"unsafe"
)

func steamGameDir() (string, error) {
	var roots []string
	var key syscall.Handle
	if syscall.RegOpenKeyEx(syscall.HKEY_CURRENT_USER, wide(`Software\Valve\Steam`), 0, syscall.KEY_QUERY_VALUE, &key) == nil {
		defer syscall.RegCloseKey(key)
		var buf [1024]uint16
		n := uint32(len(buf) * 2)
		var kind uint32
		if syscall.RegQueryValueEx(key, wide("SteamPath"), nil, &kind, (*byte)(unsafe.Pointer(&buf[0])), &n) == nil && kind == syscall.REG_SZ {
			roots = append(roots, syscall.UTF16ToString(buf[:]))
		}
	}
	for _, name := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		if dir := os.Getenv(name); dir != "" {
			roots = append(roots, filepath.Join(dir, "Steam"))
		}
	}
	return findSteamLibrary(roots)
}

func findSteamLibrary(roots []string) (string, error) {
	paths := regexp.MustCompile(`(?im)^\s*"path"\s+"([^"]+)"`)
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		b, e := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf"))
		if e != nil {
			continue
		}
		for _, pair := range paths.FindAllSubmatch(b, -1) {
			roots = append(roots, strings.ReplaceAll(string(pair[1]), `\\`, `\`))
		}
	}
	for _, root := range roots {
		if !filepath.IsAbs(root) {
			continue
		}
		game := filepath.Join(root, "steamapps", "common", "Dungeons of Dredmor")
		if _, e := os.Stat(filepath.Join(game, gameName)); e == nil {
			return game, nil
		}
	}
	return "", errors.New("Dredmor was not found in the Windows Steam libraries. Run DSE in the same Steam installation or bottle")
}

type campaignResult struct {
	pid uint32
	id  string
	err error
}

func runCampaign(game, data string, s saveStore, pkgs, installed []modPackage) (uint32, string, error) {
	if _, err := findGame(); err != errNoGame {
		return 0, "", errors.New("close Dredmor before staging native content")
	}
	if err := verifyContentSource(game, filepath.Join(game, "expansion3")); err != nil {
		return 0, "", err
	}
	files, _, err := mergeContent(pkgs)
	if err != nil {
		return 0, "", err
	}
	if len(files) == 0 {
		return 0, "", s.prepareSelection(game, "", pkgs, installed, requireClosedGame)
	}
	dir, id, err := stageCampaign(game, data, pkgs)
	if err != nil {
		return 0, "", err
	}
	started := false
	defer func() {
		if !started {
			os.RemoveAll(dir)
		}
	}()
	if err = s.prepareSelection(game, id, pkgs, installed, requireClosedGame); err != nil {
		return 0, "", err
	}
	if _, err = findGame(); err != errNoGame {
		return 0, "", errors.New("another Dredmor process started during preparation")
	}
	cmd := exec.Command(filepath.Join(game, gameName), "-no-initial-config")
	cmd.Dir = dir
	if err = cmd.Start(); err != nil {
		return 0, "", err
	}
	started = true
	go func() { cmd.Wait(); os.RemoveAll(dir) }()
	return uint32(cmd.Process.Pid), id, nil
}

// Resolve the warning before either native staging or releaseCampaign.
// Neither path can safely proceed while a session journal is active.
func (a *manager) reviewInterrupted(store saveStore) bool {
	if _, err := os.Lstat(store.journal()); os.IsNotExist(err) {
		return true
	}
	if a.active {
		a.notify("Stop DSE and close Dredmor before reviewing recovery.")
		return false
	}
	marker := store.readMarker()
	if marker == nil || marker["version"] == "" {
		a.notify("DSE couldn't read the previous session record. Check Active.json in Backups.")
		a.click(uiBackups)
		return false
	}
	message := "DSE did not record a clean exit."
	if slot := marker["slot"]; safeSlot(slot) {
		message += "\nLast character slot: " + slot
		if _, err := os.Lstat(filepath.Join(store.gameDir, slot)); os.IsNotExist(err) {
			message += "\nThis slot is missing. This can happen after permadeath or if the character was never saved."
		}
	}
	message += "\n\n" + store.recoveryHint() + "Keep the saves currently on this computer?\n\nYes — Back up current files, archive this warning and continue. No save will be restored.\n\nNo — Open Backups and stop. To recover a save, use Restore with a matching ZIP from Recovery.\n\nCancel — Keep the warning and stop."
	switch msgBox(a.win, "Review interrupted Dredmor session", message, 0x133) {
	case 6:
		if err := store.archiveWarning(marker, requireClosedGame); err != nil {
			a.error(err)
			return false
		}
		return true
	case 7:
		a.click(uiBackups)
	}
	return false
}

func (a *manager) campaignLaunch() bool {
	var pkgs []modPackage
	if n, _ := a.lib.active(); n > 0 {
		var err error
		pkgs, err = a.lib.pick()
		if err != nil {
			a.error(err)
			return true
		}
	}
	files, _, err := mergeContent(pkgs)
	if err != nil {
		a.error(err)
		return true
	}
	root, err := documentsDir()
	if err != nil {
		a.error(err)
		return true
	}
	store := saveStore{root, filepath.Join(a.lib.data(), "Saves")}
	if !a.reviewInterrupted(store) {
		return true
	}
	if len(files) == 0 && store.checkCampaign("") == nil {
		if err = store.releaseCampaign(); err != nil {
			a.error(err)
			return true
		}
		a.lib.gamePID = 0
		a.lib.launched = ""
		return !a.confirmPlay(store, "", "")
	}
	if a.active {
		a.notify("Stop DSE before staging native content.")
		return true
	}
	game, err := steamGameDir()
	if err != nil {
		a.error(err)
		return true
	}
	var installed []modPackage
	for _, entry := range a.lib.entries {
		if entry.valid() {
			installed = append(installed, entry.pkg)
		}
	}
	warning := "DSE backs up the profile and updates crafting lists on all supported saves. Recipes from disabled packages, including learned secrets, may be removed. DSE blocks unsafe item removal. Pause Steam Cloud and keep separate backups. Launch through DSE every time. Save and exit Dredmor before stopping DSE. Continue?"
	if !a.confirmPlay(store, "Prepare campaign and apply mod changes?", warning) {
		return true
	}
	ch := make(chan campaignResult, 1)
	a.campaign = ch
	data := a.lib.data()
	a.notify("Preparing native content and verifying save backups…")
	a.update()
	go func() {
		pid, id, e := runCampaign(game, data, store, pkgs, installed)
		ch <- campaignResult{pid, id, e}
	}()
	return true
}

func (a *manager) checkNativeUpdate(old, next modPackage) error {
	_, before, e := mergeContent([]modPackage{old})
	if e != nil {
		return e
	}
	_, after, e := mergeContent([]modPackage{next})
	if e != nil || before == after {
		return e
	}
	root, e := documentsDir()
	if e != nil {
		return e
	}
	store := saveStore{root, filepath.Join(a.lib.data(), "Saves")}
	if err := store.checkCampaign(""); err != nil {
		// Check the entire enabled set, since packages are sorted by ID.
		pkgs, pickErr := a.lib.pick()
		if pickErr != nil {
			return err
		}
		for i, p := range pkgs {
			if p.ID != old.ID || p.digest != old.digest {
				continue
			}
			_, id, e := mergeContent(pkgs)
			if e != nil || store.checkCampaign(id) != nil {
				return err
			}
			before, e := packageRecipes(pkgs)
			if e != nil {
				return e
			}
			pkgs[i] = next
			after, e := packageRecipes(pkgs)
			if e != nil {
				return e
			}
			_, retained := recipePositions(before.keys(), after.keys())
			if retained && len(after.extra) > len(before.extra) && before.other == after.other {
				var prev campaignRecord
				b, e := os.ReadFile(store.campaignPath())
				if e == nil && json.Unmarshal(b, &prev) == nil && prev.Content == id && prev.Other == before.other && slices.Equal(prev.RecipeKeys, before.keys()) {
					return nil
				}
			}
		}
		return err
	}
	return nil
}
