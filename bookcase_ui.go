package main

import (
	"image"
	"slices"
)

type bookPage int

const (
	bookRoom bookPage = iota
	bookCraft
	bookStorage
	bookPlacing
	bookRelocating
)

const bookListSize = 6

type bookButton int

const (
	bookBackground bookButton = iota
	bookDesk
	bookGround
	bookClose
	bookOpen
	bookChoose
	bookPrev
	bookNext
	bookPlace
	bookRelocate
	bookTile
	bookPack
	bookShelf
)

type bookTarget struct {
	action bookButton
	index  int
	tile   mapTile
}

type bookHit struct {
	rect image.Rectangle
	bookTarget
}

type bookUI struct {
	behind                                  []*bookUI
	slots                                   [bagSlots]int
	positions                               map[uint32]int
	position, grab                          image.Point
	positioned, dragging, editing, saveName bool
	draft                                   string
	snapshot                                *bookWorld
	recipes                                 []bookRecipe
	order                                   []mapTile
	page                                    bookPage
	focus                                   mapTile
	list, recipe                            int
	notice                                  string
	cursor                                  image.Point
	hits, controls                          []bookHit
	hot, pressed                            bookTarget
	held, escape                            bool
	atPress                                 *bookWorld
	paint                                   *image.RGBA
	encoded                                 []byte
	rect                                    image.Rectangle
	dirty                                   bool
	waiting                                 bool
}

func (u *bookUI) invalidate() {
	u.snapshot = nil
	u.hits = nil
	u.atPress = nil
	u.paint = nil
	u.encoded = nil
	u.dirty = true
}

func (u *bookUI) hide() {
	u.invalidate()
	u.behind = nil
	u.dragging, u.editing, u.saveName, u.positioned = false, false, false, false
	u.page, u.notice = bookRoom, ""
	u.order = nil
	u.positions = nil
	u.hot = bookTarget{}
}

func (u *bookUI) show(page bookPage, t mapTile) {
	u.dragging, u.editing, u.saveName, u.positioned = false, false, false, false
	u.focus, u.page, u.notice = t, page, ""
	u.hot, u.hits, u.dirty = bookTarget{}, nil, true
	if page == bookCraft {
		u.chooseMaterial()
	}
}

func (u *bookUI) chooseMaterial() {
	u.recipe = 0
	if u.snapshot == nil {
		return
	}
	for i, recipe := range u.recipes {
		if w, _ := u.snapshot.ingredients(recipe); w >= 0 {
			u.recipe = i
			break
		}
	}
}

func (u *bookUI) setWorld(b *bookWorld, recipes []bookRecipe) {
	u.behind = slices.DeleteFunc(u.behind, func(w *bookUI) bool {
		if b.cases[w.focus] == nil {
			return true
		}
		w.setWorld(b, recipes)
		return false
	})
	u.snapshot, u.recipes = b, recipes
	u.hits, u.atPress, u.dirty = nil, nil, true
	u.order = u.order[:0]
	for t := range b.cases {
		u.order = append(u.order, t)
	}
	slices.SortFunc(u.order, func(a, b mapTile) int {
		if a.y == b.y {
			return int(a.x - b.x)
		}
		return int(a.y - b.y)
	})
	if u.list >= len(u.order) {
		u.list = 0
	}
	if u.recipe >= len(recipes) {
		u.recipe = 0
	}
	if (u.page == bookStorage || u.page == bookRelocating) && b.cases[u.focus] == nil {
		if u.compact() {
			u.closePage()
		} else {
			u.show(bookCraft, mapTile{})
		}
	}
}

func (u *bookUI) completed(q bookRequest, b *bookWorld) {
	if q.kind == bookDeposit && u.positions != nil {
		u.positions[q.item.ptr] = q.slot
	}
	if q.kind == bookWithdraw {
		delete(u.positions, q.item.ptr)
	}
	u.setWorld(b, u.recipes)
	if q.kind == bookInstall && u.compact() {
		return
	}
	if q.kind == bookInstall || q.kind == bookBuild || q.kind == bookMove {
		u.focus = q.at
		if q.kind == bookMove {
			u.focus = q.to
		}
		u.page = bookStorage
		u.list = max(0, slices.Index(u.order, u.focus)/bookListSize*bookListSize)
	}
}

func (u *bookUI) placing() bool { return u.page == bookPlacing || u.page == bookRelocating }

func (u *bookUI) closePage() {
	if u.compact() && len(u.behind) > 0 {
		u.page = bookRoom
		u.raise(len(u.behind) - 1)
		return
	}
	switch u.page {
	case bookPlacing:
		u.show(bookCraft, mapTile{})
	case bookRelocating:
		u.show(bookStorage, u.focus)
	default:
		u.show(bookRoom, mapTile{})
	}
}

func (u *bookUI) hit(pt image.Point) bookTarget {
	// The last thing painted wins. An open window absorbs clicks on every
	// part of it, including blank grid squares, and outside the window.
	for i := len(u.hits) - 1; i >= 0; i-- {
		if pt.In(u.hits[i].rect) {
			return u.hits[i].bookTarget
		}
	}
	return bookTarget{}
}

func (u *bookUI) hover(pt image.Point) bookTarget {
	u.cursor = pt
	v := u.hit(pt)
	if v != u.hot {
		u.hot, u.dirty = v, true
	}
	return v
}

// Both ends of the click must be on the same control in the same displayed
// snapshot. A refresh, transition or changed item list invalidates the press.
func (u *bookUI) mouse(pt image.Point, down, waiting bool) (bool, bookRequest) {
	if u.compact() {
		return u.compactMouse(pt, down, waiting)
	}
	target := u.hover(pt)
	capture := u.page != bookRoom || target.action != bookBackground || waiting
	if down {
		u.held, u.pressed, u.atPress = capture, target, u.snapshot
		return capture, bookRequest{}
	}
	ok := u.held && (!waiting || target.action == bookClose) && u.snapshot != nil && u.snapshot == u.atPress && target == u.pressed
	capture = capture || u.held
	u.held, u.atPress = false, nil
	if !ok {
		return capture, bookRequest{}
	}
	return true, u.activate(target)
}

func (u *bookUI) activate(t bookTarget) bookRequest {
	b := u.snapshot
	u.dirty, u.notice = true, ""
	var kind bookAction
	var at, to = u.focus, mapTile{}
	var recipe bookRecipe
	switch t.action {
	case bookGround:
		kind, at, recipe = bookInstall, t.tile, nativeBook
	case bookDesk:
		u.show(bookCraft, mapTile{})
	case bookClose:
		u.closePage()
	case bookOpen:
		if b.cases[t.tile] != nil {
			if u.compact() {
				u.openCase(t.tile)
			} else {
				u.show(bookStorage, t.tile)
			}
			u.list = max(0, slices.Index(u.order, t.tile)/bookListSize*bookListSize)
		}
	case bookChoose:
		if t.index >= 0 && t.index < len(u.recipes) {
			u.recipe = t.index
		}
	case bookPrev:
		u.list = max(0, u.list-bookListSize)
	case bookNext:
		if u.list+bookListSize < len(u.order) {
			u.list += bookListSize
		}
	case bookPlace:
		if u.recipe >= len(u.recipes) {
			break
		}
		wood, iron := b.ingredients(u.recipes[u.recipe])
		if u.recipes[u.recipe] == nativeBook && wood < 0 {
			u.notice = "Craft a Bookcase at the anvil first."
		} else if u.recipes[u.recipe] != nativeBook && (wood < 0 || iron < 0) {
			u.notice = "Bring the selected plain item and one Iron Ingot in your pack or belt."
		} else if len(b.free) == 0 {
			u.notice = "Move next to an open floor tile first."
		} else {
			u.show(bookPlacing, mapTile{})
		}
	case bookRelocate:
		if shelf := b.cases[u.focus]; shelf == nil || shelf.wood.fixture() {
			break
		}
		if len(b.free) == 0 {
			u.notice = "Move next to an open floor tile first."
		} else {
			u.show(bookRelocating, u.focus)
		}
	case bookTile:
		if u.page == bookPlacing && u.recipe < len(u.recipes) {
			kind, at, recipe = bookBuild, t.tile, u.recipes[u.recipe]
		} else if u.page == bookRelocating {
			kind, to = bookMove, t.tile
		}
	case bookPack:
		kind = bookStore
	case bookShelf:
		kind = bookTake
	}
	if kind != bookNone {
		q, why := b.request(kind, at, to, recipe, t.index)
		if why == "" {
			return q
		}
		u.notice = why
	}
	return bookRequest{}
}

func (u *bookUI) groundReady() bool {
	return (u.page == bookRoom || u.compact()) && u.snapshot != nil && len(u.snapshot.loose) > 0 && slices.Contains(u.recipes, nativeBook)
}
func (u *bookUI) dropped() (bookRequest, bool) {
	if !u.groundReady() {
		return bookRequest{}, false
	}
	var first mapTile
	for at := range u.snapshot.loose {
		if first == (mapTile{}) || at.y < first.y || at.y == first.y && at.x < first.x {
			first = at
		}
	}
	q, why := u.snapshot.request(bookInstall, first, mapTile{}, nativeBook, 0)
	return q, why == ""
}
