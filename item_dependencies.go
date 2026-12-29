package main

import (
	"archive/zip"
	"bytes"

	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// Only packages whose native changes are limited to items, their assets and
// recipes can use the item proof. Other databases have separate saved IDs.
type itemDependencies struct {
	names map[string]string
	refs  map[string]string
}

func removedItems(old, keep []modPackage) (*itemDependencies, error) {
	retained := map[string]bool{}
	for _, p := range keep {
		retained[p.ID] = true
	}
	d := &itemDependencies{map[string]string{}, map[string]string{}}
	for _, p := range old {
		if retained[p.ID] {
			continue
		}
		for _, f := range p.content {
			switch f.name {
			case "craftDB.xml":
			case "itemDB.xml":
				var db struct {
					Items []struct {
						Name string `xml:"name,attr"`
					} `xml:"item"`
				}
				if e := xml.Unmarshal([]byte("<itemDB>"+string(f.data)+"</itemDB>"), &db); e != nil || len(db.Items) != len(f.keys) {
					return nil, errors.New("cannot verify removed item names")
				}
				for _, it := range db.Items {
					// Only accept names with an unambiguous encoding in the Windows save.
					if !plain(it.Name, 128) || strings.IndexFunc(it.Name, func(c rune) bool { return c > 126 }) >= 0 {
						return nil, errors.New("unsupported saved item name encoding")
					}
					key := strings.ToLower(it.Name)
					d.names[key] = it.Name
					d.refs[key] = it.Name
				}
			default:
				if !safeAsset.MatchString(f.name) {
					return nil, nil
				}
				d.refs[strings.ToLower(f.name)] = f.name
			}
		}
	}
	if len(d.names) == 0 {
		return nil, nil
	}
	for _, p := range keep {
		for _, f := range p.content {
			if strings.HasSuffix(f.name, ".xml") {
				if err := d.xmlRefs(append(append([]byte("<root>"), f.data...), []byte("</root>")...), p.ID); err != nil {
					return nil, err
				}
			}
		}
	}
	return d, nil
}

func (d *itemDependencies) xmlRefs(b []byte, source string) error {
	dec := xml.NewDecoder(bytes.NewReader(b))
	dec.CharsetReader = func(label string, r io.Reader) (io.Reader, error) {
		if strings.EqualFold(label, "us-ascii") {
			return r, nil
		}
		return nil, errors.New("unsupported XML encoding")
	}
	for {
		tok, e := dec.Token()
		if e == io.EOF {
			return nil
		}
		if e != nil {
			return fmt.Errorf("cannot verify XML references in %s: %w", source, e)
		}
		if el, ok := tok.(xml.StartElement); ok {
			for _, a := range el.Attr {
				k := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(a.Value), "\\", "/"))
				if v, ok := d.refs[k]; ok {
					return fmt.Errorf("%s still references %q. Keep the provider enabled", source, v)
				}
			}
		}
	}
}

func (d *itemDependencies) embedded(b []byte, source string) error {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return e
	}
	remaining := int64(16 << 20)
	for _, f := range z.File {
		if !strings.HasSuffix(strings.ToLower(f.Name), ".xml") {
			continue
		}
		if f.UncompressedSize64 > uint64(remaining) {
			return errors.New("embedded XML exceeds inspection limit")
		}
		r, e := f.Open()
		if e != nil {
			return e
		}
		body, e := io.ReadAll(io.LimitReader(r, remaining+1))
		r.Close()
		if e != nil || int64(len(body)) > remaining {
			return errors.New("incomplete embedded XML")
		}
		remaining -= int64(len(body))
		if e = d.xmlRefs(body, source+"/"+f.Name); e != nil {
			return e
		}
	}
	return nil
}

// Observed class tags in 1.1.4. Equipment can omit the class tag, so these
// checks supplement the full-file name scan rather than filtering it.
func checkItemRecords(b []byte) error {
	for i := 0; i <= len(b)-4; i++ {
		var kind uint32
		switch uintAt(b, i) {
		case 0x722c96de:
			kind = 1
		case 0xce657cf4:
			kind = 2
		case 0x228148c7:
			kind = 3
		case 0x517a48fe:
			kind = 4
		case 0xdc067473:
			kind = 5
		case 0x72110b55:
			kind = 7
		case 0x80b16eca:
			kind = 8
		case 0x2a18235b, 0x2a18746f:
			kind = 9
		case 0x1f3a63cb:
			kind = 11
		case 0xde1f6dc2:
			kind = 12
		default:
			continue
		}
		if len(b)-i < 97 || uintAt(b, i+57) > 4096 {
			return errors.New("incomplete item record")
		}
		start := i + 61 + int(uintAt(b, i+57))
		if start > len(b)-36 || uintAt(b, start) != kind {
			return errors.New("unrecognized item record")
		}
		size := uintAt(b, start+32)
		if size == 0 || size > 4096 || int(size) > len(b)-start-36 {
			return errors.New("invalid saved item name")
		}
	}
	return nil
}

// Native item records serialize a length-prefixed base name separately from
// their optional object tag. Scan every offset, including nested inventory,
// equipment, shop stock, container contents and inactive Pocket Dimensions.
// Never rely on a subtype number or on the user-visible label.
func (d *itemDependencies) references(b []byte, source string) error {
	for i := 0; i+4 < len(b); i++ {
		if b[i] == 0 || b[i] > 128 || b[i+1] != 0 || b[i+2] != 0 || b[i+3] != 0 {
			continue
		}
		end := i + 4 + int(b[i])
		if end > len(b) {
			continue
		}
		if name, ok := d.names[strings.ToLower(string(b[i+4:end]))]; ok {
			return fmt.Errorf("%s still references %q. Re-enable its mod and clear the item before trying again", source, name)
		}
	}
	return nil
}

func (d *itemDependencies) shared(s saveStore) error {
	root, e := os.OpenRoot(s.gameDir)
	if e != nil {
		return e
	}
	defer root.Close()
	b, e := readLimited(root, "magicbox.dat", 16<<20)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if len(b) < 12 || string(b[:4]) != "DRDM" {
		return errors.New("unsupported magicbox.dat")
	}
	return d.references(b, "magicbox.dat")
}

func (d *itemDependencies) checkpoint(data saveData) error {
	for id, values := range data.Mods {
		for key, value := range values {
			text, _ := value.(string)
			for _, v := range []string{key, text} {
				if name, ok := d.names[strings.ToLower(v)]; ok {
					return fmt.Errorf("saved data for %s references %q", id, name)
				}
			}
		}
	}
	return nil
}

// Validate the 1.1.4 room directory, complete tile grid and variable trailer
// before accepting negative evidence. A truncated floor cannot prove absence.
func completeItemFloor(b []byte, index uint32) bool {
	if len(b) < 24 || string(b[:4]) != "DLEV" || uintAt(b, 4) != 1 || uintAt(b, 8) != 1 || uintAt(b, 12) != 4 || uintAt(b, 16) != index {
		return false
	}
	pos := 24
	skip := func() bool {
		if pos > len(b)-4 {
			return false
		}
		n := uintAt(b, pos)
		if n > 4096 {
			return false
		}
		pos += 4 + int(n)
		return pos <= len(b)
	}
	rooms := uintAt(b, 20)
	if rooms == 0 || rooms > 10000 {
		return false
	}
	for i := range rooms {
		if !skip() || pos > len(b)-8 {
			return false
		}
		links := uintAt(b, pos+4)
		if links >= rooms {
			return false
		}
		pos += 8 + 4*int(links)
		if pos > len(b)-32 || uintAt(b, pos+8) != i {
			return false
		}
		pos += 32
		if !skip() || pos > len(b)-4 || uintAt(b, pos) != 0 {
			return false
		}
		pos += 4
	}
	if pos > len(b)-16 {
		return false
	}
	width := uintAt(b, pos)
	pocket := field(b, pos+8) == pocketDepth
	if (width != 75 && width != 100) || uintAt(b, pos+4) != width {
		return false
	}
	pos += 16
	delim := []byte{13, 240, 173, 186}
	for range width * width {
		n := bytes.Index(b[pos:], delim)
		if n < 45 {
			return false
		}
		cell := b[pos : pos+n]
		objects := uintAt(cell, 37)
		if objects == 0 {
			extra := uintAt(cell, 41)
			if extra > 10000 || n != 45+8*int(extra) {
				return false
			}
		} else if n == 94 && objects == 1 && uintAt(cell, 41) == 0x1371935f && len(b)-pos >= 118 && bytes.Equal(b[pos+114:pos+118], delim) {
			// Observed map fixture with the delimiter embedded in its own fields.
			n = 114
		} else if objects > 4096 || n < 45+57*int(objects) {
			return false
		}
		pos += n + 4
	}
	tail := bytes.Index(b[pos:], []byte{239, 190, 173, 222})
	if tail < 8 {
		return false
	}
	pos += tail
	if pos > len(b)-32 || uintAt(b, pos+4) != 0 {
		return false
	}
	variant, count := uintAt(b, pos+24), uintAt(b, pos+28)
	if variant > 1 || count > 4096 {
		return false
	}
	pos += 32
	for range count {
		if !skip() {
			return false
		}
		pos += 4
	}
	if variant == 0 {
		if pos > len(b)-4 || uintAt(b, pos) > 10000 {
			return false
		}
		// Some Pocket Dimension files retain two coordinate
		// pairs after a zero count. Accept only the observed complete form.
		if pocket && len(b)-pos == 20 && uintAt(b, pos) == 0 && count == 0 {
			for off := pos + 4; off < len(b); off += 4 {
				if uintAt(b, off) >= width {
					return false
				}
			}
			return true
		}
		pos += 4 + 8*int(uintAt(b, pos))
	}
	return pos == len(b)
}
