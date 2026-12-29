package main

import (
	"image"
	"strings"
)

const (
	caseWidth             = 320
	caseHeight            = 310
	bookDrag   bookButton = iota + bookShelf + 1
	bookRename
	bookPickup
	bookInside
	bookSort
	bookDropTile
)

func (u *bookUI) compact() bool              { return len(u.recipes) > 0 && u.recipes[0] == nativeBook }
func (u *bookUI) inside(pt image.Point) bool { return u.page == bookStorage && pt.In(u.rect) }
func (u *bookUI) moveWindow(pt image.Point) {
	if !u.dragging {
		return
	}
	u.position = pt.Sub(u.grab)
	u.dirty = true
}
func (u *bookUI) compactFrame(a *bookArt, screen image.Point, tiles []bookHit, waiting bool) {
	u.hits = append(u.hits[:0], tiles...)
	if u.page != bookStorage || u.snapshot.cases[u.focus] == nil {
		u.rect = image.Rectangle{}
		u.paint = nil
		u.controls = nil
		u.hover(u.cursor)
		return
	}
	if !u.positioned {
		u.position = image.Pt(max(12, (screen.X-1024)/2), max(12, (screen.Y-312)/3))
		for i := range len(u.behind) {
			if u.position.X+2*caseWidth+8 <= screen.X {
				u.position.X += caseWidth + 8
			} else {
				u.position = image.Pt(16+32*i, 20+26*i)
			}
		}
		u.positioned = true
	}
	u.position.X = min(max(0, screen.X-caseWidth), max(0, u.position.X))
	u.position.Y = min(max(0, screen.Y-caseHeight), max(0, u.position.Y))
	u.rect = image.Rectangle{Min: u.position, Max: u.position.Add(image.Pt(caseWidth, caseHeight))}
	if u.dirty || u.paint == nil || waiting != u.waiting {
		c := &bookCanvas{bookArt: a, img: image.NewRGBA(image.Rect(0, 0, caseWidth, caseHeight)), hot: u.hot}
		c.casePanel()
		sh := u.snapshot.cases[u.focus]
		title := sh.wood.container
		if sh.wood.fixture() && sh.wood.title != "" {
			title = sh.wood.title
		}
		if u.editing {
			title = u.draft + "|"
		}
		c.caseText(160, 32, title, c.title, bookGold, true)
		pressed := bookBackground
		if u.held {
			pressed = u.pressed.action
		}
		if sh.wood.fixture() {
			label := "Rename"
			if u.editing {
				label = "Save"
			}
			c.caseButton(34, 67, label, bookRename, !waiting, pressed)
			c.caseButton(116, 66, "Pick up", bookPickup, !waiting && !u.editing && u.snapshot.hand.ptr == 0, pressed)
		}
		u.arrange(sh.items)
		for i, j := range u.slots {
			var it bookItem
			if j >= 0 {
				it = sh.items[j]
			}
			c.caseSlot(i, it, u.snapshot.hand.ptr != 0)
		}
		c.caseButton(234, 52, "Sort!", bookSort, !u.editing && !waiting, pressed)
		u.paint, u.controls, u.encoded = c.img, c.hits, nil
		u.dirty, u.waiting = false, waiting
	}
	for _, h := range u.controls {
		h.rect = h.rect.Add(u.position)
		u.hits = append(u.hits, h)
	}
	u.hover(u.cursor)
}

func (u *bookUI) compactMouse(pt image.Point, down, waiting bool) (bool, bookRequest) {
	if down && !waiting && !u.held && !u.editing && !u.inside(pt) {
		for i := len(u.behind) - 1; i >= 0; i-- {
			if u.behind[i].inside(pt) {
				u.raise(i)
				break
			}
		}
	}
	target := u.hover(pt)
	if target.action.footerButton() || u.held && u.pressed.action.footerButton() {
		u.dirty = true
	}
	var none bookRequest
	if u.dragging {
		u.moveWindow(pt)
		if !down {
			u.dragging, u.held = false, false
			u.atPress = nil
		}
		return true, none
	}
	used := target.action != bookBackground
	if down {
		u.held, u.pressed, u.atPress = used, target, u.snapshot
		if target.action == bookDrag && !waiting {
			u.dragging = true
			u.grab = pt.Sub(u.position)
		}
		return used, none
	}
	ok := u.held && u.snapshot == u.atPress && target == u.pressed && (!waiting || target.action == bookClose)
	used = used || u.held
	u.held, u.atPress = false, nil
	if !ok {
		return used, none
	}
	b := u.snapshot
	u.notice, u.dirty = "", true
	if u.editing && target.action != bookClose && target.action != bookRename {
		return true, none
	}
	switch target.action {
	case bookDropTile:
		q, why := b.request(bookDirect, target.tile, mapTile{}, nativeBook, 0)
		if why != "" {
			u.notice = why
			return true, none
		}
		return true, q
	case bookSort:
		u.sortCase()
	case bookRename:
		if u.editing {
			u.saveName = true
		} else {
			u.editing = true
			u.draft = b.cases[u.focus].wood.title
		}
	case bookShelf, bookPickup:
		kind := bookWithdraw
		if target.action == bookPickup {
			kind = bookLift
		} else if b.hand.ptr != 0 {
			if u.slots[target.index] >= 0 {
				u.notice = "Choose an empty slot."
				return true, none
			}
			kind = bookDeposit
		} else {
			target.index = u.slots[target.index]
		}
		q, why := b.request(kind, u.focus, mapTile{}, nativeBook, target.index)
		if why != "" {
			u.notice = why
			return true, none
		}
		return true, q
	case bookOpen, bookGround, bookClose:
		return true, u.activate(target)
	}
	return true, none
}

func (u *bookUI) editKey(key uint32, shift bool) {
	u.dirty = true
	switch key {
	case 27:
		u.editing = false
	case 13, 271:
		u.saveName = true
	case 8:
		if len(u.draft) > 0 {
			u.draft = u.draft[:len(u.draft)-1]
		}
	default:
		if len(u.draft) >= 11 || key < 32 || key > 126 || key == '#' {
			return
		}
		ch := string(rune(key))
		if shift {
			ch = strings.ToUpper(ch)
		}
		u.draft += ch
	}
}

// Keep manually chosen slots while the room is active. The index always
// addresses the current validated snapshot, never a pointer from a prior turn.
func (u *bookUI) arrange(items []bookItem) {
	if u.positions == nil {
		u.positions = make(map[uint32]int)
	}
	for i := range u.slots {
		u.slots[i] = -1
	}
	for i, it := range items {
		if slot, ok := u.positions[it.ptr]; ok && slot >= 0 && slot < bagSlots && u.slots[slot] < 0 {
			u.slots[slot] = i
		} else {
			delete(u.positions, it.ptr)
		}
	}
	next := 0
	for i, it := range items {
		if _, ok := u.positions[it.ptr]; ok {
			continue
		}
		for u.slots[next] != -1 {
			next++
		}
		u.slots[next] = i
		u.positions[it.ptr] = next
	}
}
