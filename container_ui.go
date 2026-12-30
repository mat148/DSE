package main

import (
	"image"
	"slices"
)

type storagePage int

const (
	storageRoom storagePage = iota
	storageOpenWindow
)

type storageButton int

const (
	storageBackground storageButton = iota
	storageGround
	storageClose
	storageOpen

	storageCellButton
)

type storageTarget struct {
	action storageButton
	index  int
	tile   mapTile
}

type storageHit struct {
	rect image.Rectangle
	storageTarget
}

type storageUI struct {
	behind                                  []*storageUI
	slots                                   [bagSlots]int
	positions                               map[uint32]int
	position, grab                          image.Point
	positioned, dragging, editing, saveName bool
	draft                                   string
	snapshot                                *storageWorld
	order                                   []mapTile
	page                                    storagePage
	focus                                   mapTile
	notice                                  string
	cursor                                  image.Point
	hits, controls                          []storageHit
	hot, pressed                            storageTarget
	held, escape                            bool
	atPress                                 *storageWorld
	paint                                   *image.RGBA
	rect                                    image.Rectangle
	dirty                                   bool
	waiting                                 bool
}

func (u *storageUI) invalidate() {
	u.snapshot = nil
	u.hits = nil
	u.atPress = nil
	u.paint = nil

	u.dirty = true
}

func (u *storageUI) hide() {
	u.invalidate()
	u.behind = nil
	u.dragging, u.editing, u.saveName, u.positioned = false, false, false, false
	u.page, u.notice = storageRoom, ""
	u.order = nil
	u.positions = nil
	u.hot = storageTarget{}
}

func (u *storageUI) show(page storagePage, t mapTile) {
	u.dragging, u.editing, u.saveName, u.positioned = false, false, false, false
	u.focus, u.page, u.notice = t, page, ""
	u.hot, u.hits, u.dirty = storageTarget{}, nil, true
}
func (u *storageUI) setWorld(b *storageWorld) {
	u.behind = slices.DeleteFunc(u.behind, func(w *storageUI) bool {
		if b.containers[w.focus] == nil {
			return true
		}
		w.setWorld(b)
		return false
	})
	u.snapshot = b
	u.hits, u.atPress, u.dirty = nil, nil, true
	u.order = u.order[:0]
	for t := range b.containers {
		u.order = append(u.order, t)
	}
	slices.SortFunc(u.order, func(a, b mapTile) int {
		if a.y == b.y {
			return int(a.x - b.x)
		}
		return int(a.y - b.y)
	})
	if u.page == storageOpenWindow && b.containers[u.focus] == nil {
		u.closePage()
	}
}

func (u *storageUI) completed(q storageRequest, b *storageWorld) {
	if q.kind == storageDeposit && u.positions != nil {
		u.positions[q.item.ptr] = q.slot
	}
	if q.kind == storageWithdraw {
		delete(u.positions, q.item.ptr)
	}
	u.setWorld(b)
}

func (u *storageUI) closePage() {
	if len(u.behind) > 0 {
		u.page = storageRoom
		u.raise(len(u.behind) - 1)
		return
	}
	u.show(storageRoom, mapTile{})
}

func (u *storageUI) hit(pt image.Point) storageTarget {
	// The last thing painted wins. An open window absorbs clicks on every
	// part of it, including blank grid squares, and outside the window.
	for i := len(u.hits) - 1; i >= 0; i-- {
		if pt.In(u.hits[i].rect) {
			return u.hits[i].storageTarget
		}
	}
	return storageTarget{}
}

func (u *storageUI) hover(pt image.Point) storageTarget {
	u.cursor = pt
	v := u.hit(pt)
	if v != u.hot {
		u.hot, u.dirty = v, true
	}
	return v
}

func (u *storageUI) groundReady() bool {
	return u.snapshot != nil && len(u.snapshot.loose) > 0
}
func (u *storageUI) dropped() (storageRequest, bool) {
	if !u.groundReady() {
		return storageRequest{}, false
	}
	var first mapTile
	for at := range u.snapshot.loose {
		if first == (mapTile{}) || at.y < first.y || at.y == first.y && at.x < first.x {
			first = at
		}
	}
	q, why := u.snapshot.request(storageInstall, first, 0)
	return q, why == ""
}

// Each sprite is two tiles high, anchored on its lower tile. The player
// extends one row north of their feet and can cover that lower tile.
func containerRows(base, player mapTile, front bool, tile int) (int, int) {
	split := 2 * tile
	if base.x == player.x && base.y == player.y-1 {
		split = tile
	}
	if front {
		return 0, split
	}
	return split, 2 * tile
}
