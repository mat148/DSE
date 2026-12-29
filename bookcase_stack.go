package main

import (
	"image"
	"slices"
	"strings"
)

// The front window owns the mouse and keyboard. Background windows keep
// their own paint cache and slot arrangement but share one world snapshot.
func (u *bookUI) raise(i int) {
	stack := u.behind
	next := stack[i]
	stack = slices.Delete(stack, i, i+1)
	if u.page == bookStorage {
		old := *u
		old.behind = nil
		old.held, old.dragging, old.editing, old.dirty = false, false, false, true
		old.atPress = nil
		stack = append(stack, &old)
	}
	*u = *next
	u.behind = stack
	u.dirty = true
}

func (u *bookUI) openCase(at mapTile) {
	if u.page == bookStorage && u.focus == at {
		return
	}
	for i, w := range u.behind {
		if w.focus == at {
			u.raise(i)
			return
		}
	}
	if u.page != bookStorage {
		u.show(bookStorage, at)
		return
	}
	next := new(bookUI)
	next.setWorld(u.snapshot, u.recipes)
	next.show(bookStorage, at)
	u.behind = append(u.behind, next)
	u.raise(len(u.behind) - 1)
}

func (u *bookUI) sortCase() {
	items := u.snapshot.cases[u.focus].items
	order := slices.Clone(items)
	slices.SortStableFunc(order, func(a, b bookItem) int {
		return strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name))
	})
	u.positions = make(map[uint32]int, len(items))
	for i, it := range order {
		u.positions[it.ptr] = i
	}
	u.arrange(items)
	u.dirty = true
}

func caseLabel(it bookItem) string {
	if !it.fixture() {
		return ""
	}
	_, name, _ := unpackTitle(it.title)
	if name == "" {
		return it.container
	}
	return name
}

func (u *bookUI) overCase(pt image.Point) bool {
	return u.topCase(pt) != nil
}

func (u *bookUI) tooltip(grid image.Rectangle) string {
	if u.snapshot == nil || u.editing {
		return ""
	}
	if u.overCase(u.cursor) {
		return ""
	}
	if u.snapshot.hand.ptr != 0 {
		return ""
	}
	if u.cursor.In(grid) {
		p := u.cursor.Sub(grid.Min)
		return caseLabel(u.snapshot.bag[beltSlots+p.Y/34*8+p.X/34])
	}
	t := u.hit(u.cursor)
	if t.action == bookOpen {
		if sh := u.snapshot.cases[t.tile]; sh != nil {
			return caseLabel(sh.wood)
		}
	}
	if t.action == bookGround {
		return caseLabel(u.snapshot.loose[t.tile])
	}
	return ""
}

func (u *bookUI) topCase(pt image.Point) *bookUI {
	if u.inside(pt) {
		return u
	}
	for i := len(u.behind) - 1; i >= 0; i-- {
		if u.behind[i].inside(pt) {
			return u.behind[i]
		}
	}
	return nil
}

func (u *bookUI) slotItem(pt image.Point) bookItem {
	t := u.hit(pt)
	if t.action != bookShelf || t.index < 0 || t.index >= len(u.slots) || u.editing || u.snapshot == nil {
		return bookItem{}
	}
	sh := u.snapshot.cases[u.focus]
	i := u.slots[t.index]
	if sh == nil || i < 0 || i >= len(sh.items) {
		return bookItem{}
	}
	return sh.items[i]
}

// Default 1x backpack layout in the supported game.
func bookGrid(screen image.Point) image.Rectangle {
	x := screen.X - 506
	return image.Rect(x, 56, x+34*8, 56+34*6)
}
func bookPackBounds(screen image.Point) image.Rectangle {
	return image.Rect(screen.X-528, 18, screen.X-208, 308)
}

func bookBagHit(x, y int, large bool) int {
	dx, dy, size := 26, 37, 34
	if large {
		dx, dy, size = 45, 69, 66
	}
	x, y = x-dx, y-dy
	if x < 0 || y < 0 || x >= size*8 || y >= size*6 {
		return -1
	}
	return beltSlots + (y/size)*8 + x/size
}
