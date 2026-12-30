package main

import (
	"image"
	"strings"
)

const (
	containerWidth                = 320
	containerHeight               = 310
	storageDrag     storageButton = iota + storageCellButton + 1
	storageRename
	storagePickup
	storageInside
	storageSort
	storageDropTile
)

func (u *storageUI) inside(pt image.Point) bool { return u.page == storageOpenWindow && pt.In(u.rect) }
func (u *storageUI) moveWindow(pt image.Point) {
	if !u.dragging {
		return
	}
	u.position = pt.Sub(u.grab)
	u.dirty = true
}
func (u *storageUI) frame(a *storageArt, screen image.Point, tiles []storageHit, waiting bool) {
	u.hits = append(u.hits[:0], tiles...)
	if u.page != storageOpenWindow || u.snapshot.containers[u.focus] == nil {
		u.rect = image.Rectangle{}
		u.paint = nil
		u.controls = nil
		u.hover(u.cursor)
		return
	}
	if !u.positioned {
		u.position = image.Pt(max(12, (screen.X-1024)/2), max(12, (screen.Y-312)/3))
		for i := range len(u.behind) {
			if u.position.X+2*containerWidth+8 <= screen.X {
				u.position.X += containerWidth + 8
			} else {
				u.position = image.Pt(16+32*i, 20+26*i)
			}
		}
		u.positioned = true
	}
	u.position.X = min(max(0, screen.X-containerWidth), max(0, u.position.X))
	u.position.Y = min(max(0, screen.Y-containerHeight), max(0, u.position.Y))
	u.rect = image.Rectangle{Min: u.position, Max: u.position.Add(image.Pt(containerWidth, containerHeight))}
	if u.dirty || u.paint == nil || waiting != u.waiting {
		c := &storageCanvas{storageArt: a, img: image.NewRGBA(image.Rect(0, 0, containerWidth, containerHeight)), hot: u.hot}
		c.containerPanel()
		sh := u.snapshot.containers[u.focus]
		title := sh.carrier.container
		if sh.carrier.fixture() && sh.carrier.title != "" {
			title = sh.carrier.title
		}
		if u.editing {
			title = u.draft + "|"
		}
		c.containerText(160, 32, title, c.title, storageGold, true)
		pressed := storageBackground
		if u.held {
			pressed = u.pressed.action
		}
		if sh.carrier.fixture() {
			label := "Rename"
			if u.editing {
				label = "Save"
			}
			c.containerButton(34, 67, label, storageRename, !waiting, pressed)
			c.containerButton(116, 66, "Pick up", storagePickup, !waiting && !u.editing && u.snapshot.hand.ptr == 0, pressed)
		}
		u.arrange(sh.items)
		for i, j := range u.slots {
			var it storageItem
			if j >= 0 {
				it = sh.items[j]
			}
			c.containerSlot(i, it, u.snapshot.hand.ptr != 0)
		}
		c.containerButton(234, 52, "Sort!", storageSort, !u.editing && !waiting, pressed)
		u.paint, u.controls = c.img, c.hits
		u.dirty, u.waiting = false, waiting
	}
	for _, h := range u.controls {
		h.rect = h.rect.Add(u.position)
		u.hits = append(u.hits, h)
	}
	u.hover(u.cursor)
}

func (u *storageUI) mouse(pt image.Point, down, waiting bool) (bool, storageRequest) {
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
	var none storageRequest
	if u.dragging {
		u.moveWindow(pt)
		if !down {
			u.dragging, u.held = false, false
			u.atPress = nil
		}
		return true, none
	}
	used := target.action != storageBackground
	if down {
		u.held, u.pressed, u.atPress = used, target, u.snapshot
		if target.action == storageDrag && !waiting {
			u.dragging = true
			u.grab = pt.Sub(u.position)
		}
		return used, none
	}
	ok := u.held && u.snapshot == u.atPress && target == u.pressed && (!waiting || target.action == storageClose)
	used = used || u.held
	u.held, u.atPress = false, nil
	if !ok {
		return used, none
	}
	b := u.snapshot
	u.notice, u.dirty = "", true
	if u.editing && target.action != storageClose && target.action != storageRename {
		return true, none
	}
	switch target.action {
	case storageDropTile:
		q, why := b.request(storageDirect, target.tile, 0)
		if why != "" {
			u.notice = why
			return true, none
		}
		return true, q
	case storageSort:
		u.sortContainer()
	case storageRename:
		if u.editing {
			u.saveName = true
		} else {
			u.editing = true
			u.draft = b.containers[u.focus].carrier.title
		}
	case storageCellButton, storagePickup:
		kind := storageWithdraw
		if target.action == storagePickup {
			kind = storageLift
		} else if b.hand.ptr != 0 {
			if u.slots[target.index] >= 0 {
				u.notice = "Choose an empty slot."
				return true, none
			}
			kind = storageDeposit
		} else {
			target.index = u.slots[target.index]
		}
		q, why := b.request(kind, u.focus, target.index)
		if why != "" {
			u.notice = why
			return true, none
		}
		return true, q
	case storageOpen:
		if b.containers[target.tile] != nil {
			u.openContainer(target.tile)
		}
	case storageGround:
		q, why := b.request(storageInstall, target.tile, 0)
		if why == "" {
			return true, q
		}
		u.notice = why
	case storageClose:
		u.closePage()
	}
	return true, none
}

func (u *storageUI) editKey(key uint32, shift bool) {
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
func (u *storageUI) arrange(items []storageItem) {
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
