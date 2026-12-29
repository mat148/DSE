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

func TestCampaignAutoConnect(t *testing.T) {
	l := library{gamePID: 42, launched: "reviewed"}
	for _, auto := range []bool{true, false} {
		if !l.matchesLaunch("reviewed", 42, nil, auto) || l.matchesLaunch("reviewed", 0, errNoGame, auto) != auto {
			t.Fatal("incorrect launch or reconnect behavior", auto)
		}
		if l.matchesLaunch("changed", 42, nil, auto) || l.matchesLaunch("changed", 0, errNoGame, auto) || l.matchesLaunch("reviewed", 43, nil, auto) || l.matchesLaunch("reviewed", 0, filepath.ErrBadPattern, auto) {
			t.Fatal("accepted a different or unverifiable game", auto)
		}
	}
	l.gamePID = 0
	if l.matchesLaunch("reviewed", 0, errNoGame, true) {
		t.Fatal("no staged process")
	}
}

func TestCampaignAutoConnectIdle(t *testing.T) {
	a := newManager(&library{})
	a.startPlay(true)
	if a.active || a.done != nil {
		t.Fatal("started without mods")
	}
	a.active = true
	a.startPlay(true)
	if a.done != nil {
		t.Fatal("started a second worker")
	}
}
