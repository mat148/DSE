//go:build events && alpha && 386

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCampaignSteamLibraries(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	if _, err := findSteamLibrary([]string{first}); err == nil {
		t.Fatal("found missing game")
	}
	game := filepath.Join(second, "steamapps", "common", "Dungeons of Dredmor")
	campaignFile(t, filepath.Join(game, gameName), "fixture")
	campaignFile(t, filepath.Join(first, "steamapps", "libraryfolders.vdf"), "\t\"path\"\t\""+strings.ReplaceAll(second, `\`, `\\`)+"\"\r\n")
	if found, e := findSteamLibrary([]string{first}); e != nil || found != game {
		t.Fatal(found, e)
	}
	if e := verifyContentSource(game, filepath.Join(game, "expansion3")); e == nil {
		t.Fatal("accepted unknown executable")
	}
}
