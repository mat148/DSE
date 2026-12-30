package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReviewSession(t *testing.T) {
	for _, test := range []string{"closed", "running", "changed", "unreadable", "failed backup"} {
		t.Run(test, func(t *testing.T) {
			s := saveStore{t.TempDir(), filepath.Join(t.TempDir(), "Saves")}
			path := filepath.Join(s.gameDir, "Ada.dredmorsave", "metadata.dat")
			campaignFile(t, path, "current")
			if err := s.beginSession("before.zip"); err != nil {
				t.Fatal(err)
			}
			if test == "unreadable" {
				campaignFile(t, s.journal(), "invalid")
			}
			marker := s.readMarker()
			if test == "failed backup" {
				campaignFile(t, filepath.Join(s.gameDir, "Bad.dredmorsave"), "invalid")
			}
			checks := 0
			err := s.archiveWarning(marker, func() error {
				checks++
				if checks == 2 {
					if test == "running" {
						return errors.New("game running")
					}
					if test == "changed" {
						return s.beginSession("new.zip")
					}
				}
				return nil
			})
			if b, e := os.ReadFile(path); e != nil || string(b) != "current" {
				t.Fatal("save changed")
			}
			if test != "closed" {
				if err == nil {
					t.Fatal("unsafe acknowledgement")
				}
				if _, e := os.Stat(s.journal()); e != nil {
					t.Fatal("lost warning")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, e := os.Stat(s.journal()); !os.IsNotExist(e) {
				t.Fatal("warning still blocks campaign")
			}
			dir := filepath.Dir(s.journal())
			archived, _ := filepath.Glob(filepath.Join(dir, "Reviewed-session-*", "Active.json"))
			backups, _ := filepath.Glob(filepath.Join(dir, "*.zip"))
			if len(archived) != 1 || len(backups) != 1 {
				t.Fatal("missing archive or backup")
			}
		})
	}
}
