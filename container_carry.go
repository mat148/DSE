package main

import (
	"encoding/binary"
	"fmt"
	"strconv"
	"strings"
)

const storageHand = -2

// Only while packed, reserve a separate rock cell for the contents. The
// short suffix travels on the actual item through native saves and drops.
func carryAt(i int) mapTile    { return mapTile{2 + int32(i%15), 19 + int32(i/15)} }
func carryCell(t mapTile) bool { return t.x >= 2 && t.x < 17 && t.y >= 19 && t.y < 34 }
func carryTitle(title string, t mapTile) string {
	return fmt.Sprintf("%s #%02X", title, (t.y-19)*15+t.x-2)
}
func unpackTitle(s string) (mapTile, string, bool) {
	n := len(s) - 4
	if n >= 0 && s[n:n+2] == " #" {
		i, e := strconv.ParseUint(s[n+2:], 16, 8)
		if e == nil && i < 225 {
			return carryAt(int(i)), s[:n], true
		}
	}
	return mapTile{}, s, false
}

// Never allocate or modify a heap-backed C++ string. Include its size and
// every old word in the checked transaction, leaving capacity untouched.
func (r reader) titleChanges(it storageItem, name string) ([]storageWord, error) {
	if !it.fixture() || !it.canUse() || len(name) > 15 || strings.IndexByte(name, 0) >= 0 {
		return nil, unstable
	}
	// The common object tag is serialized even on ordinary items.
	// Never change equipment flags or overwrite another tag.
	previous := containerTag(it.title)
	return r.shortStorageString(uintptr(it.ptr)+0x78, previous, containerTag(name))
}
func containerTag(name string) string {
	if name == "" {
		return ""
	}
	if t, plain, ok := unpackTitle(name); ok {
		return fmt.Sprintf("B%02X:", (t.y-19)*15+t.x-2) + plain
	}
	return "B--:" + name
}
func containerName(tag string) (string, bool) {
	if tag == "" {
		return "", true
	}
	if len(tag) < 4 || len(tag) > 15 || tag[0] != 'B' || tag[3] != ':' || strings.Contains(tag[4:], "#") {
		return "", false
	}
	title := tag[4:]
	if tag[1:3] != "--" {
		title += " #" + tag[1:3]
	}
	return title, containerTag(title) == tag
}
func (r reader) shortStorageString(at uintptr, previous, name string) ([]storageWord, error) {
	if len(previous) > 15 || len(name) > 15 {
		return nil, unstable
	}
	var old [24]byte
	if r(at, old[:]) != nil || uintAt(old[:], 20) != 15 || uintAt(old[:], 16) != uint32(len(previous)) || string(old[:len(previous)]) != previous {
		return nil, unstable
	}
	var next [20]byte
	copy(next[:], name)
	binary.LittleEndian.PutUint32(next[16:], uint32(len(name)))
	var words []storageWord
	for i := 0; i < 20; i += 4 {
		words = append(words, storageWord{at + uintptr(i), uintAt(old[:], i), uintAt(next[:], i)})
	}
	return words, nil
}

// Armor builds a temporary display string in the caller's output buffer.
// Only customize an exact Container result for a tagged live bag item.
// Leave the item definition and the saved instance untouched.
func (r reader) storageDisplayName(it storageItem, out uint32) ([]storageWord, error) {
	if !it.fixture() || !it.canUse() || it.inBag != 1 || it.bx >= 8 || it.by >= 6 || !valid(out) || out%4 != 0 || out > 0xffffffe0 {
		return nil, unstable
	}
	name := containerLabel(it)
	if name == it.container || len(name) > 11 || strings.ContainsAny(name, "%#\x00\r\n") {
		return nil, unstable
	}
	slot := beltSlots + int(it.by*8+it.bx)
	ptr, e := r.word(storageSlot(0, slot))
	if e != nil || ptr != it.ptr {
		return nil, unstable
	}
	// New companion uses a long default title so the game allocates
	// enough space for all 11 characters. Never resize or replace its buffer.
	at := uintptr(out) + 4
	var hdr [24]byte
	if r(at, hdr[:]) != nil {
		return nil, unstable
	}
	if uintAt(hdr[:], 20) == 15 {
		return r.shortStorageString(at, it.container, name)
	} // legacy shield
	buf := uintAt(hdr[:], 0)
	storageDefaultTitle := it.container + " (Unlabeled)"
	lenDefault := uint32(len(storageDefaultTitle))
	title := it.container + " (" + name + ")"
	if lenDefault >= 24 || !valid(buf) || buf%4 != 0 || buf > 0xffffffdf || uintAt(hdr[:], 16) != lenDefault || uintAt(hdr[:], 20) != 31 || len(title) > 22 {
		return nil, unstable
	}
	var old, next [24]byte
	if r(uintptr(buf), old[:]) != nil || string(old[:lenDefault]) != storageDefaultTitle || old[lenDefault] != 0 {
		return nil, unstable
	}
	copy(next[:], title)
	var words []storageWord
	for i := 0; i < len(next); i += 4 {
		words = append(words, storageWord{uintptr(buf) + uintptr(i), uintAt(old[:], i), uintAt(next[:], i)})
	}
	return append(words, storageWord{at + 16, lenDefault, uint32(len(title))}), nil
}

// A saved carrier can outlive its contents. Never reuse a cell claimed
// by a visible carrier, even when the tile currently looks empty.
func (b *storageWorld) carryClaims() map[mapTile]int {
	var claims map[mapTile]int
	add := func(it storageItem) {
		if it.fixture() {
			if key, _, ok := unpackTitle(it.title); ok {
				if claims == nil {
					claims = make(map[mapTile]int)
				}
				claims[key]++
			}
		}
	}
	add(b.hand)
	for _, it := range b.bag {
		add(it)
	}
	for _, it := range b.loose {
		add(it)
	}
	return claims
}
