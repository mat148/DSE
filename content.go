package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/xml"
	"fmt"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const contentLimit = 2 << 20

var tables = map[string]string{"itemDB": "item", "craftDB": "craft", "spellDB": "spell", "skillDB": "skill ability", "monDB": "monster"}
var safeAsset = regexp.MustCompile(`^(items|skills|sprites|dungeon|ui)/([a-zA-Z0-9_-]+/)*[a-zA-Z0-9_-]+\.png$`)

type contentFile struct {
	name string
	data []byte
	keys []string
}
type contentSet []contentFile

func (p *modPackage) addContent(name string, data []byte) error {
	name = strings.TrimPrefix(name, "mod/")
	if !fs.ValidPath(name) || !filepath.IsLocal(name) || len(name) > 150 || len(p.content) >= 96 {
		return fmt.Errorf("invalid content path or too many files: %s", name)
	}
	size := len(data)
	for _, f := range p.content {
		if strings.EqualFold(f.name, name) {
			return fmt.Errorf("duplicate content %s", name)
		}
		size += len(f.data)
	}
	if size > contentLimit {
		return fmt.Errorf("expanded content exceeds 2 MiB")
	}
	f := contentFile{name: name, data: data}
	if safeAsset.MatchString(name) {
		cfg, e := png.DecodeConfig(bytes.NewReader(data))
		if e != nil || cfg.Width > 1024 || cfg.Height > 1024 {
			return fmt.Errorf("invalid PNG or too large: %s", name)
		}
		if _, e = png.Decode(bytes.NewReader(data)); e != nil {
			return e
		}
		f.keys = []string{"asset/" + strings.ToLower(name)}
	} else {
		table, ok := strings.CutSuffix(name, ".xml")
		if !ok || tables[table] == "" {
			return fmt.Errorf("unsupported content %s", name)
		}
		body, keys, e := fragment(table, data)
		if e != nil {
			return fmt.Errorf("%s: %w", name, e)
		}
		f.data, f.keys = body, keys
	}
	p.content = append(p.content, f)
	return nil
}

// Keep the exact validated inner XML so the game receives its own attribute order and text.
func fragment(table string, data []byte) ([]byte, []string, error) {
	d := xml.NewDecoder(bytes.NewReader(data))
	var depth, start, end, count int
	var keys, ingredients []string
	var output, tool string
	fail := func(msg string) ([]byte, []string, error) { return nil, nil, fmt.Errorf("%s", msg) }
	for {
		before := int(d.InputOffset())
		tok, e := d.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, nil, e
		}
		switch t := tok.(type) {
		case xml.Directive:
			return fail("directives are not supported")
		case xml.ProcInst:
			if t.Target != "xml" || before != 0 {
				return fail("unexpected processing instruction")
			}
		case xml.CharData:
			if depth <= 1 && len(bytes.TrimSpace(t)) != 0 {
				return fail("unexpected text")
			}
		case xml.StartElement:
			if depth > 32 || t.Name.Space != "" {
				return fail("invalid XML nesting or namespace")
			}
			a := map[string]string{}
			for _, v := range t.Attr {
				k, s := v.Name.Local, v.Value
				if _, exists := a[k]; exists || v.Name.Space != "" || k == "xmlns" {
					return fail("invalid attribute " + k)
				}
				if strings.ContainsAny(s, "\\\x00") || strings.HasPrefix(s, "/") || strings.Contains(s, "../") || strings.Contains(s, ":/") {
					return fail("unsafe attribute " + k)
				}
				a[k] = s
			}
			tag := t.Name.Local
			if depth == 0 {
				if start != 0 || tag != table || len(a) > 0 {
					return fail("expected one plain " + table + " root")
				}
				start = int(d.InputOffset())
			} else if depth == 1 {
				count++
				if count > 512 || !strings.Contains(" "+tables[table]+" ", " "+tag+" ") {
					return fail("unsupported record " + tag)
				}
				if tag != "craft" && !plain(a["name"], 128) {
					return fail("missing or invalid record name")
				}
				key := tag + "/" + strings.ToLower(a["name"])
				switch tag {
				case "craft":
					output, tool, ingredients = "", "", nil
				case "skill", "ability":
					id := a["id"]
					if tag == "ability" {
						id = a["skill"]
					}
					n, e := strconv.Atoi(id)
					if e != nil || n <= 0 || n > 65535 || strconv.Itoa(n) != id {
						return fail("invalid skill ID")
					}
					if tag == "skill" {
						keys = append(keys, "skill-id/"+id, key)
					} else {
						keys = append(keys, key+"/"+id+"/"+a["level"]+"/"+a["polymorphTag"])
					}
				case "spell":
					if a["type"] == "" {
						return fail("missing spell type")
					}
					keys = append(keys, key)
				default:
					keys = append(keys, key)
				}
			} else if depth == 2 && table == "craftDB" {
				switch tag {
				case "output":
					if output != "" || !plain(a["name"], 128) {
						return fail("invalid recipe output")
					}
					output = a["name"]
				case "tool":
					if tool != "" || !plain(a["tag"], 64) {
						return fail("invalid recipe tool")
					}
					tool = a["tag"]
				case "input":
					if !plain(a["name"], 128) {
						return fail("invalid ingredient")
					}
					ingredients = append(ingredients, a["name"])
				default:
					return fail("unexpected craft element")
				}
			}
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				end = before
			}
			if depth == 1 && table == "craftDB" {
				if len(ingredients) == 0 || len(ingredients) > 6 || tool == "" || output == "" {
					return fail("incomplete recipe")
				}
				sort.Strings(ingredients)
				keys = append(keys, strings.ToLower(fmt.Sprintf("craft/%s/%q/%s", tool, ingredients, output)))
			}
		}
	}
	if end <= start || count == 0 {
		return fail("empty content")
	}
	return data[start:end], keys, nil
}
func (p modPackage) finishContent() (modPackage, error) {
	if len(p.content) == 0 {
		return p, nil
	}
	sort.Slice(p.content, func(i, j int) bool { return p.content[i].name < p.content[j].name })
	h := sha256.New()
	fmt.Fprint(h, p.digest)
	for _, f := range p.content {
		fmt.Fprintf(h, "%s\x00%x", f.name, sha256.Sum256(f.data))
	}
	p.digest = fmt.Sprintf("%x", h.Sum(nil))
	if _, _, e := mergeContent([]modPackage{p}); e != nil {
		return modPackage{}, e
	}
	return p, nil
}
func (p modPackage) zipContent(z *zip.Reader, dir string) (modPackage, error) {
	prefix := path.Join(dir, "content") + "/"
	for _, entry := range z.File {
		name, ok := strings.CutPrefix(entry.Name, prefix)
		if !ok || entry.FileInfo().IsDir() {
			continue
		}
		if !entry.Mode().IsRegular() || entry.UncompressedSize64 > contentLimit {
			return modPackage{}, fmt.Errorf("invalid content %s", name)
		}
		f, e := entry.Open()
		if e != nil {
			return modPackage{}, e
		}
		b, e := io.ReadAll(io.LimitReader(f, contentLimit+1))
		f.Close()
		if e != nil {
			return modPackage{}, e
		}
		if e = p.addContent(name, b); e != nil {
			return modPackage{}, e
		}
	}
	return p.finishContent()
}
func (p modPackage) folderContent(root *os.Root) (modPackage, error) {
	if st, e := root.Lstat("content"); os.IsNotExist(e) {
		return p, nil
	} else if e != nil || !st.IsDir() {
		return modPackage{}, fmt.Errorf("invalid content directory")
	}
	n := 0
	err := fs.WalkDir(root.FS(), "content", func(file string, ent fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		n++
		if n > 128 || ent.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("too many files or link in content")
		}
		if ent.IsDir() {
			return nil
		}
		name := strings.TrimPrefix(file, "content/")
		b, e := readLimited(root, file, contentLimit)
		if e != nil {
			return e
		}
		return p.addContent(name, b)
	})
	if err != nil {
		return modPackage{}, err
	}
	return p.finishContent()
}
func mergeContent(pkgs []modPackage) (map[string][]byte, string, error) {
	out := map[string][]byte{}
	owners := map[string]string{}
	h := sha256.New()
	sorted := append([]modPackage(nil), pkgs...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].ID < sorted[j].ID })
	for _, p := range sorted {
		for _, f := range p.content {
			for _, key := range f.keys {
				if owner, ok := owners[key]; ok {
					return nil, "", fmt.Errorf("%s conflicts with %s on %s", p.ID, owner, key)
				}
				owners[key] = p.ID
			}
			fmt.Fprintf(h, "%s\x00%s\x00%x", p.ID, f.name, sha256.Sum256(f.data))
			if strings.HasSuffix(f.name, ".xml") {
				out["game/"+f.name] = append(append(out["game/"+f.name], f.data...), '\n')
			} else {
				out[f.name] = f.data
			}
		}
	}
	return out, fmt.Sprintf("%x", h.Sum(nil)), nil
}

// A portable storage mod must own the carrier definition. Never treat stock
// equipment as a storage marker merely because its display name matches.
func (p modPackage) declaresContainer(label string) bool {
	for _, f := range p.content {
		if f.name != "itemDB.xml" {
			continue
		}
		d := xml.NewDecoder(bytes.NewReader(f.data))
		for {
			tok, e := d.Token()
			if e != nil {
				return false
			}
			if start, ok := tok.(xml.StartElement); ok {
				var item struct {
					Name   string `xml:"name,attr"`
					Armour []struct {
						Kind string `xml:"type,attr"`
					} `xml:"armour"`
				}
				if d.DecodeElement(&item, &start) != nil {
					return false
				}
				if item.Name == label+" (Unlabeled)" {
					return start.Name.Local == "item" && len(item.Armour) == 1 && item.Armour[0].Kind == "sleeve"
				}
			}
		}
	}
	return false
}
