package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var stockComments = regexp.MustCompile("(?s)<!--.*?-->")
var stockRecord = regexp.MustCompile(`(?is)<(item|skill|monster|spell)\s+([^<>]*)>`)
var stockField = regexp.MustCompile(`(?i)\b(name|id)\s*=\s*["']([^"']+)["']`)

// The bundled game databases contain nonstandard XML. Scan only definition
// headers in the relevant table, never references from other tables.
func stockConflict(table string, data []byte, keys map[string]bool) error {
	for _, r := range stockRecord.FindAllSubmatch(stockComments.ReplaceAll(data, nil), -1) {
		tag := strings.ToLower(string(r[1]))
		if !strings.HasPrefix(tables[table], tag) {
			continue
		}
		for _, a := range stockField.FindAllSubmatch(r[2], -1) {
			prefix := tag
			if strings.EqualFold(string(a[1]), "id") {
				if tag != "skill" {
					continue
				}
				prefix = "skill-id"
			}
			if keys[prefix+"/"+strings.ToLower(string(a[2]))] {
				return fmt.Errorf("%s conflicts with game record %s", table, a[2])
			}
		}
	}
	return nil
}

func stageContent(game, base, profile string, pkgs []modPackage) (string, error) {
	files, id, e := mergeContent(pkgs)
	if e != nil {
		return "", e
	}
	marker := filepath.Join(profile, ".dse-content")
	saved, e := os.ReadDir(profile)
	if e != nil {
		return "", e
	}
	for _, f := range saved {
		if strings.HasSuffix(strings.ToLower(f.Name()), ".dredmorsave") {
			b, e := os.ReadFile(marker)
			if e != nil || string(b) != id {
				return "", errors.New("existing saves require their original content set. Use a fresh offline profile")
			}
		}
	}
	if e = assembleContent(game, base, pkgs, files); e != nil {
		return "", e
	}
	dest := filepath.Join(game, "expansion3")
	backup := filepath.Join(game, ".dse-previous")
	if _, err := os.Lstat(backup); !os.IsNotExist(err) {
		if _, err = os.Lstat(dest); os.IsNotExist(err) {
			if e = os.Rename(backup, dest); e != nil {
				return "", e
			}
		} else {
			return "", errors.New("interrupted staging. Check .dse-previous in the offline clone")
		}
	}
	tmp, e := os.MkdirTemp(game, ".dse-stage-")
	if e != nil {
		return "", e
	}
	defer os.RemoveAll(tmp)
	if e = os.CopyFS(tmp, os.DirFS(base)); e != nil {
		return "", e
	}
	for name, data := range files {
		path := filepath.Join(tmp, filepath.FromSlash(name))
		if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
			return "", e
		}
		if e = os.WriteFile(path, data, 0600); e != nil {
			return "", e
		}
	}
	if e = os.Rename(dest, backup); e != nil {
		return "", e
	}
	if e = os.Rename(tmp, dest); e != nil {
		return "", errors.Join(e, os.Rename(backup, dest))
	}
	if e = os.RemoveAll(backup); e != nil {
		return "", e
	}
	m, e := os.CreateTemp(profile, ".dse-marker-")
	if e != nil {
		return "", e
	}
	defer os.Remove(m.Name())
	_, e = m.WriteString(id)
	if e = errors.Join(e, m.Close()); e != nil {
		return "", e
	}
	return id, os.Rename(m.Name(), marker)
}

func assembleContent(game, base string, pkgs []modPackage, files map[string][]byte) error {
	keys := map[string]bool{}
	for _, p := range pkgs {
		for _, f := range p.content {
			for _, k := range f.keys {
				keys[k] = true
			}
		}
	}
	for name, body := range files {
		table := strings.TrimSuffix(filepath.Base(name), ".xml")
		for _, root := range []string{game, filepath.Join(game, "expansion"), filepath.Join(game, "expansion2"), base} {
			path := filepath.Join(root, filepath.FromSlash(name))
			if !strings.HasPrefix(name, "game/") {
				if _, err := os.Lstat(path); !os.IsNotExist(err) {
					return fmt.Errorf("asset collides with game: %s", name)
				}
				continue
			}
			data, err := os.ReadFile(path)
			if os.IsNotExist(err) && root != base {
				continue
			}
			if err != nil {
				return err
			}
			if err = stockConflict(table, data, keys); err != nil {
				return err
			}
			if root == base {
				end := []byte("</" + table + ">")
				if bytes.Count(data, end) != 1 {
					return fmt.Errorf("unexpected base %s", name)
				}
				files[name] = bytes.Replace(data, end, append(bytes.Clone(body), end...), 1)
			}
		}
	}
	return nil
}
