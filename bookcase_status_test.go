package main

import (
	"strings"
	"testing"
)

const bookDefaultTitle = "Bookcase (Unlabeled)"
const lenDefault = uint32(len(bookDefaultTitle))

func TestBookStatus(t *testing.T) {
	c := capturePlan{books: []*bookRule{{recipes: []bookRecipe{nativeBook}}}}
	if !strings.Contains(c.bookStatus(itemCatalog{}), "unavailable") {
		t.Fatal("empty catalog")
	}
	for _, tc := range []struct {
		name  string
		kind  uint32
		ready bool
	}{
		{"Iron Ingot", 5, false}, {bookDefaultTitle, 1, false}, {bookDefaultTitle, 2, true}, {"Bookcase", 2, true},
	} {
		it := itemInfo{tc.name, tc.kind, 1}
		cat := itemCatalog{"Bookcase", map[uint32]itemInfo{1: it}, map[string]itemInfo{it.name: it}}
		if strings.Contains(c.bookStatus(cat), "detected") != tc.ready {
			t.Fatal(tc, c.bookStatus(cat))
		}
		delete(cat.byName, it.name)
		if strings.Contains(c.bookStatus(cat), "detected") {
			t.Fatal("ambiguous item")
		}
	}
}
