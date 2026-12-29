package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Dredmor 1.1.4 records seven lists of global craftDB indices, in this order.
var recipeTools = [...]string{"alchemy", "still", "grinder", "ingot", "tinkerer", "smithing", "lathe"}

type recipeDef struct {
	tool   int
	hidden bool
	key    string
}
type recipeLists [len(recipeTools)][]int
type recipeLayout struct {
	items                  *itemDependencies
	stock, extra, previous []recipeDef
	packages               []string
	requireSource          bool
	other                  string
}

func parseRecipes(data []byte) ([]recipeDef, error) {
	var db struct {
		XMLName xml.Name `xml:"craftDB"`
		Recipes []struct {
			Hidden string `xml:"hidden,attr"`
			Tool   []struct {
				Tag string `xml:"tag,attr"`
			} `xml:"tool"`
			Body string `xml:",innerxml"`
		} `xml:"craft"`
	}
	if err := xml.Unmarshal(data, &db); err != nil {
		return nil, err
	}
	if len(db.Recipes) > 16384 {
		return nil, errors.New("too many recipes")
	}
	var out []recipeDef
	for _, r := range db.Recipes {
		if len(r.Tool) != 1 || (r.Hidden != "" && r.Hidden != "1" && r.Hidden != "0") {
			return nil, errors.New("unsupported craftDB entry")
		}
		t := slices.Index(recipeTools[:], strings.ToLower(r.Tool[0].Tag))
		if t < 0 {
			return nil, fmt.Errorf("unknown recipe tool %q", r.Tool[0].Tag)
		}
		out = append(out, recipeDef{t, r.Hidden == "1", fmt.Sprintf("%x", sha256.Sum256([]byte(r.Hidden+"\x00"+r.Body)))})
	}
	return out, nil
}

func packageRecipes(pkgs []modPackage) (recipeLayout, error) {
	files, _, err := mergeContent(pkgs)
	if err != nil {
		return recipeLayout{}, err
	}
	var r recipeLayout
	for _, p := range pkgs {
		if len(p.content) > 0 {
			r.packages = append(r.packages, p.ID)
		}
	}
	h := sha256.New()
	var names []string
	for name := range files {
		if name != "game/craftDB.xml" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		fmt.Fprintf(h, "%s\x00%x", name, sha256.Sum256(files[name]))
	}
	r.other = fmt.Sprintf("%x", h.Sum(nil))
	body := files["game/craftDB.xml"]
	if len(body) == 0 {
		return r, nil
	}
	r.extra, err = parseRecipes([]byte("<craftDB>" + string(body) + "</craftDB>"))
	if err != nil {
		return r, err
	}
	return r, nil
}

func campaignRecipes(game string, pkgs []modPackage) (recipeLayout, error) {
	r, err := packageRecipes(pkgs)
	if err != nil || len(r.extra) == 0 {
		return r, err
	}
	for _, sub := range []string{"", "expansion", "expansion2", "expansion3"} {
		b, e := os.ReadFile(filepath.Join(game, sub, "game", "craftDB.xml"))
		if e != nil {
			return r, e
		}
		defs, e := parseRecipes(b)
		if e != nil {
			return r, fmt.Errorf("%s craftDB: %w", sub, e)
		}
		r.stock = append(r.stock, defs...)
	}
	return r, nil
}

func embeddedRecipes(data []byte) ([]recipeDef, error) {
	z, e := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if e != nil {
		return nil, e
	}
	var found bool
	var defs []recipeDef
	for _, f := range z.File {
		name := strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))
		if name != "craftdb.xml" && !strings.HasSuffix(name, "/craftdb.xml") {
			continue
		}
		if found || name != "mod/craftdb.xml" || f.UncompressedSize64 > 2<<20 {
			return nil, errors.New("unsupported embedded craftDB layout")
		}
		found = true
		src, e := f.Open()
		if e != nil {
			return nil, e
		}
		b, e := io.ReadAll(io.LimitReader(src, (2<<20)+1))
		src.Close()
		if e != nil || len(b) > 2<<20 {
			return nil, errors.New("invalid embedded craftDB")
		}
		defs, e = parseRecipes(b)
		if e != nil {
			return nil, e
		}
	}
	return defs, nil
}

type recipeBlock struct {
	start, end int
	rows       recipeLists
}

func encodeRecipes(rows recipeLists) []byte {
	var b []byte
	for _, ids := range rows {
		b = binary.LittleEndian.AppendUint32(b, uint32(len(ids)))
		for _, id := range ids {
			b = binary.LittleEndian.AppendUint32(b, uint32(id))
		}
	}
	return b
}

// Require every public recipe, correct tool membership, and no repeated index.
// The first three IDs filter candidates before allocating or decoding the lists.
func locateRecipes(level []byte, defs []recipeDef) (*recipeBlock, error) {
	var hit *recipeBlock
	var minimum [len(recipeTools)]int
	for _, d := range defs {
		if !d.hidden {
			minimum[d.tool]++
		}
	}
	if minimum[0] < 3 || len(defs) > 32768 {
		return nil, errors.New("unsupported recipe database size")
	}
	seen := make([]int, len(defs))
	candidates := 0
scan:
	for start := 24; start+16 <= len(level); start++ {
		if level[start+2] != 0 || level[start+3] != 0 {
			continue
		}
		n := int(uintAt(level, start))
		if n < minimum[0] || n > len(defs) {
			continue
		}
		for p := start + 4; p < start+16; p += 4 {
			id := uintAt(level, p)
			if id >= uint32(len(defs)) || defs[id].tool != 0 {
				continue scan
			}
		}
		candidates++
		if candidates > 4096 {
			return nil, errors.New("excessive potential recipe lists")
		}
		pos := start
		var rows recipeLists
		for t, min := range minimum {
			if pos+4 > len(level) {
				continue scan
			}
			count := uintAt(level, pos)
			pos += 4
			if count < uint32(min) || count > uint32(len(defs)) || int(count) > (len(level)-pos)/4 {
				continue scan
			}
			public := 0
			for range count {
				id := uintAt(level, pos)
				pos += 4
				if id >= uint32(len(defs)) || defs[id].tool != t || seen[id] == start {
					continue scan
				}
				seen[id] = start
				if !defs[id].hidden {
					public++
				}
				rows[t] = append(rows[t], int(id))
			}
			if public != min {
				continue scan
			}
		}
		if hit != nil {
			return nil, errors.New("ambiguous saved recipe lists")
		}
		hit = &recipeBlock{start, pos, rows}
	}
	return hit, nil
}

// DSE definitions are appended to expansion3, before embedded Steam mods.
// Never infer a different layout from the character name or a fixed offset.
// A newly enabled package can sort before an older package. Identify old
// entries by definition, requiring their relative order to remain intact.
func recipePositions(old, next []string) ([]int, bool) {
	var positions []int
	for i, key := range next {
		if len(positions) < len(old) && old[len(positions)] == key {
			positions = append(positions, i)
		}
	}
	return positions, len(positions) == len(old)
}

func (r recipeLayout) migrate(level []byte, embedded []recipeDef, prior []int) ([]byte, error) {
	if len(r.previous) > 0 {
		return r.reverse(level, embedded)
	}
	next := slices.Concat(r.stock, r.extra, embedded)
	current, err := locateRecipes(level, next)
	if err != nil {
		return nil, err
	}
	var result []byte
	layouts := [][]int{nil}
	if len(prior) > 0 {
		layouts = append(layouts, prior)
	}
	for _, positions := range layouts {
		existing := make([]recipeDef, len(positions))
		added := make([]bool, len(r.extra))
		for i := range added {
			added[i] = true
		}
		for i, k := range positions {
			if k < 0 || k >= len(r.extra) || i > 0 && positions[i-1] >= k {
				return nil, errors.New("invalid recipe positions")
			}
			added[k] = false
			existing[i] = r.extra[k]
		}
		old := slices.Concat(r.stock, existing, embedded)
		block, err := locateRecipes(level, old)
		if err != nil {
			return nil, err
		}
		if block == nil {
			continue
		}
		var rows recipeLists
		for j, d := range r.extra {
			if added[j] && !d.hidden {
				rows[d.tool] = append(rows[d.tool], len(r.stock)+j)
			}
		}
		for t, ids := range block.rows {
			for _, id := range ids {
				k := id
				if idx := id - len(r.stock); idx >= len(positions) {
					k += len(r.extra) - len(positions)
				} else if idx >= 0 {
					k = len(r.stock) + positions[idx]
				}
				if old[id] != next[k] {
					return nil, errors.New("recipe identity changed")
				}
				rows[t] = append(rows[t], k)
			}
		}
		out := slices.Concat(level[:block.start], encodeRecipes(rows), level[block.end:])
		if current != nil && !bytes.Equal(level, out) || result != nil && !bytes.Equal(result, out) {
			return nil, errors.New("ambiguous recipe history")
		}
		check, err := locateRecipes(out, next)
		if err != nil || check == nil || check.start != block.start || !bytes.Equal(encodeRecipes(check.rows), encodeRecipes(rows)) {
			return nil, errors.New("recipe verification failed")
		}
		result = out
	}
	if current != nil {
		if r.requireSource && result == nil {
			return nil, errors.New("existing recipes have no matching campaign history. Restore the original DSE Data folder or a pre-content backup")
		}
		return nil, nil
	}
	if result == nil {
		return nil, errors.New("cannot identify saved recipes safely")
	}
	return result, nil
}

func (r recipeLayout) keys() []string {
	var keys []string
	for _, d := range r.extra {
		keys = append(keys, d.key)
	}
	return keys
}
