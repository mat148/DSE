package main

import (
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
)

const (
	containerPermission = "storage.container"
	storageDraw         = 0x488f56
	storageQueue        = 0x462735
	bagBase             = 0x604de8
	bagSlots            = 8 * 6
	beltSlots           = 9
	pocketSide          = 15
	heldItem            = 0x605228
)

func (it storageItem) fixture() bool {
	return it.container != "" && it.name == it.container && it.Kind == 2 && it.Count == 1 && it.cls == armorClass && len(it.title) <= 15
}

type storageRule struct {
	label, sprite, panelPath string
	artwork                  []byte
	panel                    []byte
	stopped                  atomic.Bool
}

func (b *storageRule) stop() {
	if b != nil {
		b.stopped.Store(true)
	}
}
func (b *storageRule) same(other *storageRule) bool {
	if b == nil || other == nil {
		return b == other
	}
	return b.label == other.label && b.sprite == other.sprite && b.panelPath == other.panelPath
}

func (c capturePlan) hasStorage() bool {
	for _, b := range c.storageRules {
		if b != nil && !b.stopped.Load() {
			return true
		}
	}
	return false
}

// A footprint is always local to the game's 15x15 Pocket Dimension. The
// character's own map owns every object, including the carrier. Both
// backing cells must be unused rock, well outside the playable room. Native
// saving, loading, rollback and copying need no DSE inventory sidecar.
type storageCell struct {
	at       mapTile
	contents bool
}

func (b storageCell) backing(size int32) mapTile {
	origin := size/2 - pocketSide/2
	x := b.at.x - origin + 2
	if b.contents {
		x += pocketSide + 2
	}
	return mapTile{x, b.at.y - origin + 2}
}
func storageAddress(size int32, t mapTile) (storageCell, bool) {
	origin := size/2 - pocketSide/2
	x, y := t.x-2, t.y-2
	items := x >= pocketSide+2
	if items {
		x -= pocketSide + 2
	}
	return storageCell{mapTile{origin + x, origin + y}, items}, x >= 0 && x < pocketSide && y >= 0 && y < pocketSide
}
func pocketTile(size int32, t mapTile) bool {
	dx, dy := t.x-size/2, t.y-size/2
	return dx >= -6 && dx <= 6 && dy >= -5 && dy <= 6
}
func pocketSize(v state) bool {
	return v.Depth == pocketDepth && (v.Width == 75 || v.Width == 100) && v.Width == v.Height &&
		v.HP > 0 && pocketTile(v.Width, mapTile{v.X, v.Y})
}

type storageItem struct {
	container string
	itemState
	ptr, cls, sprite    uint32
	name, title, locked string
	// A real bag slot is an item back-reference as well as an entry
	// in the global array. Belt items have no such back-reference.
	inBag, bx, by uint32
}

func (it storageItem) label() string {
	if it.title != "" {
		return it.title + " (" + it.name + ")"
	}
	return it.name
}
func (it storageItem) canUse() bool { return it.ptr != 0 && it.locked == "" }

type placedContainer struct {
	at      mapTile
	carrier storageItem
	items   []storageItem
}
type storageWorld struct {
	w          worldView
	v          state
	grid       uint32
	selected   uint32
	bag        [beltSlots + bagSlots]storageItem
	containers map[mapTile]*placedContainer
	free       []mapTile
	loose      map[mapTile]storageItem
	hand       storageItem
	packed     map[mapTile][]storageItem
	vacant     mapTile
}

type storageAction uint8

const (
	storageNone storageAction = iota
	storageInstall
	storageDirect
	storageLift
	storageDeposit
	storageWithdraw
)

type storageRequest struct {
	kind         storageAction
	at, to       mapTile
	slot         int
	item         storageItem
	anchor       uint32
	player, area uint32
	clock        int32
	x, y         int32
}

func (b *storageWorld) request(kind storageAction, at mapTile, slot int) (storageRequest, string) {
	q := storageRequest{kind: kind, at: at, slot: slot, area: b.w.area, player: b.w.player, clock: b.w.clock, x: b.w.x, y: b.w.y}
	if !pocketSize(b.v) || !pocketTile(b.v.Width, at) {
		return q, "Only in the Pocket Dimension."
	}
	if kind == storageDirect {
		if !b.hand.fixture() || !b.hand.canUse() || !adjacent(b.v, at) || !slices.Contains(b.free, at) || b.containers[at] != nil || at == (mapTile{b.v.Width / 2, b.v.Height/2 - 3}) {
			return q, "Choose a clear adjacent floor tile."
		}
		q.item = b.hand
		return q, ""
	}
	if b.hand.ptr != 0 && kind != storageDeposit {
		return q, "Put down the held item first."
	}
	if kind == storageInstall {
		q.item = b.loose[at]
		if !adjacent(b.v, at) || b.containers[at] != nil || !q.item.fixture() || !q.item.canUse() || at == (mapTile{b.v.Width / 2, b.v.Height/2 - 3}) {
			return q, "Drop one container on an empty adjacent tile."
		}
		return q, ""
	}
	placed := b.containers[at]
	if placed == nil || !placed.carrier.fixture() {
		return q, "Container unavailable."
	}
	q.anchor = placed.carrier.ptr
	switch kind {
	case storageLift:
		if !placed.carrier.fixture() || !placed.carrier.canUse() || len(placed.carrier.title) > 11 {
			return q, "Cannot lift this container."
		}
		if len(placed.items) > 0 {
			if !carryCell(b.vacant) || len(b.packed[b.vacant]) != 0 || b.carryClaims()[b.vacant] != 0 {
				return q, "No carrying space."
			}
			q.to = b.vacant
		}
		q.item = placed.carrier
	case storageDeposit:
		if slot < 0 || slot >= bagSlots {
			return q, "Invalid slot."
		}
		if len(placed.items) >= bagSlots {
			return q, "Container full."
		}
		if !b.hand.canUse() || b.hand.fixture() {
			return q, "Cannot store this item."
		}
		q.item = b.hand
	case storageWithdraw:
		if slot < 0 || slot >= len(placed.items) {
			return q, "Choose an item."
		}
		q.item = placed.items[slot]
	default:
		return q, "Unknown action."
	}
	return q, q.item.locked
}

// Each record is a native object move. A nil destination lets the engine
// remove the item from both indexes before we return it to the backpack.
type storageMoveRecord struct {
	it       storageItem
	from, to mapTile
	slot     int // -1 for relocating a container and its contents
}
type storagePlan struct {
	request storageRequest
	moves   []storageMoveRecord
	title   string
	retitle bool
}

func (b *storageWorld) plan(q storageRequest) (storagePlan, string) {
	p := storagePlan{request: q}
	if b.entries() == nil {
		return p, "Inconsistent storage. Transfer cancelled."
	}
	check, why := b.request(q.kind, q.at, q.slot)
	if why != "" {
		return p, why
	}
	if q != check {
		return p, "Items changed. Try again."
	}
	cell := func(at mapTile, items bool) mapTile { return (storageCell{at, items}).backing(b.v.Width) }
	anchor := cell(q.at, false)
	stash := cell(q.at, true)
	empty := mapTile{}
	move := func(it storageItem, from, to mapTile, i int) {
		p.moves = append(p.moves, storageMoveRecord{it, from, to, i})
	}
	switch q.kind {
	case storageDeposit:
		move(q.item, empty, stash, storageHand)
	case storageWithdraw:
		move(q.item, stash, empty, storageHand)
	case storageLift:
		if q.to != empty {
			p.retitle, p.title = true, carryTitle(q.item.title, q.to)
			for _, it := range b.containers[q.at].items {
				move(it, stash, q.to, -1)
			}
		}
		move(q.item, anchor, empty, storageHand)
	case storageDirect, storageInstall:
		if q.kind == storageDirect {
			move(q.item, empty, anchor, storageHand)
		} else {
			move(q.item, q.at, anchor, -1)
		}
		if key, title, ok := unpackTitle(q.item.title); ok {
			if len(b.packed[key]) == 0 || b.carryClaims()[key] != 1 {
				return p, "Contents unavailable."
			}
			p.retitle, p.title = true, title
			for _, it := range b.packed[key] {
				move(it, key, stash, -1)
			}
		} else if len(q.item.title) > 11 {
			return p, "Unknown container."
		}
	}
	return p, ""
}
func (p storagePlan) message() string {
	switch p.request.kind {
	case storageLift:
		return "Picked up container."
	case storageDirect, storageInstall:
		return "Placed container."
	}
	verb := "Stored"
	if p.request.kind == storageWithdraw {
		verb = "Took"
	}
	it := p.request.item
	return fmt.Sprintf("%s %s x%d.", verb, strings.TrimSpace(it.label()), it.Count)
}

// The live item catalog does not establish that an anvil recipe is available.
func (c capturePlan) storageStatus(items itemCatalog) string {
	if !c.hasStorage() {
		return "Container storage interface loaded."
	}
	if len(items.byID) == 0 {
		return "Could not verify container crafting for this character. Item list unavailable."
	}
	if items.container != "" {
		name := items.container + " (Unlabeled)"
		if it, ok := items.byName[name]; ok && it.kind == 2 && items.describe(it.kind, it.subtype) == name {
			return "Storage item detected: " + items.container + "."
		}
	}
	return "Storage item missing or ambiguous for this character."
}
