package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
)

const (
	containerPermission = "storage.container"
	bookPermission      = "storage.bookcase"
	bookDraw            = 0x488f56
	bookQueue           = 0x462735
	bagBase             = 0x604de8
	bagSlots            = 8 * 6
	beltSlots           = 9
	pocketSide          = 15
	heldItem            = 0x605228
)

// Lua can register recipes. Only the player can spend a material or move a
// stack. The closed set also lets a later version recover an old bookcase
// even after the recipe list is edited.
type bookRecipe struct{ timber, fitting string }

var nativeBook = bookRecipe{"@portable", ""}

func (it bookItem) fixture() bool {
	return it.container != "" && it.name == it.container && it.Kind == 2 && it.Count == 1 && it.cls == armorClass && len(it.title) <= 15
}
func (it bookItem) marker() bool { return it.fixture() || it.timber() }

type bookRule struct {
	label, sprite, panelPath string
	ownItem                  bool
	artwork                  []byte
	panel                    []byte
	recipes                  []bookRecipe
	stopped                  atomic.Bool
}

func timberItem(name string) bool {
	switch name {
	case "Wooden Sword", "Wooden Shield", "Simple Wooden Shield", "Wood Crossbow":
		return true
	}
	return false
}

func (b *bookRule) add(recipe bookRecipe) error {
	if recipe != nativeBook && (!timberItem(recipe.timber) || recipe.fitting != "Iron Ingot") || slices.Contains(b.recipes, recipe) {
		return errors.New("container needs a distinct plain wooden weapon or shield and Iron Ingot")
	}
	b.recipes = append(b.recipes, recipe)
	return nil
}

func (b *bookRule) stop() {
	if b != nil {
		b.stopped.Store(true)
	}
}
func (b *bookRule) same(other *bookRule) bool {
	if b == nil || other == nil {
		return b == other
	}
	return b.label == other.label && b.sprite == other.sprite && b.panelPath == other.panelPath && slices.Equal(b.recipes, other.recipes)
}

// Presentation and input use this check every frame. Only materialize
// the merged recipes on a new snapshot or a confirmed storage action.
func (c capturePlan) hasBooks() bool {
	for _, b := range c.books {
		if b != nil && len(b.recipes) > 0 && !b.stopped.Load() {
			return true
		}
	}
	return false
}

func (c capturePlan) bookRecipes() []bookRecipe {
	var recipes []bookRecipe
	for _, b := range c.books {
		if b == nil || b.stopped.Load() {
			continue
		}
		for _, r := range b.recipes {
			if !slices.Contains(recipes, r) {
				recipes = append(recipes, r)
			}
		}
	}
	if slices.Contains(recipes, nativeBook) {
		return []bookRecipe{nativeBook}
	}
	return recipes
}

// A footprint is always local to the game's 15x15 Pocket Dimension. The
// character's own map owns every object, including the timber marker. Both
// backing cells must be unused rock, well outside the playable room. Native
// saving, loading, rollback and copying need no DSE inventory sidecar.
type bookCell struct {
	at       mapTile
	contents bool
}

func (b bookCell) backing(size int32) mapTile {
	origin := size/2 - pocketSide/2
	x := b.at.x - origin + 2
	if b.contents {
		x += pocketSide + 2
	}
	return mapTile{x, b.at.y - origin + 2}
}
func bookAddress(size int32, t mapTile) (bookCell, bool) {
	origin := size/2 - pocketSide/2
	x, y := t.x-2, t.y-2
	items := x >= pocketSide+2
	if items {
		x -= pocketSide + 2
	}
	return bookCell{mapTile{origin + x, origin + y}, items}, x >= 0 && x < pocketSide && y >= 0 && y < pocketSide
}
func pocketTile(size int32, t mapTile) bool {
	dx, dy := t.x-size/2, t.y-size/2
	return dx >= -6 && dx <= 6 && dy >= -5 && dy <= 6
}
func pocketSize(v state) bool {
	return v.Depth == pocketDepth && (v.Width == 75 || v.Width == 100) && v.Width == v.Height &&
		v.HP > 0 && pocketTile(v.Width, mapTile{v.X, v.Y})
}

type bookItem struct {
	container string
	itemState
	ptr, cls, sprite    uint32
	name, title, locked string
	// A real bag slot is an item back-reference as well as an entry
	// in the global array. Belt items have no such back-reference.
	inBag, bx, by uint32
}

func (it bookItem) label() string {
	if it.title != "" {
		return it.title + " (" + it.name + ")"
	}
	return it.name
}
func (it bookItem) timber() bool {
	return it.Count == 1 && (it.Kind == 1 || it.Kind == 2) && it.title == "" && timberItem(it.name)
}
func (it bookItem) iron() bool   { return it.Kind == 9 && it.name == "Iron Ingot" && it.Count > 0 }
func (it bookItem) canUse() bool { return it.ptr != 0 && it.locked == "" }

type placedBookcase struct {
	at         mapTile
	wood, iron bookItem
	items      []bookItem
}
type bookWorld struct {
	w        worldView
	v        state
	grid     uint32
	selected uint32
	bag      [beltSlots + bagSlots]bookItem
	cases    map[mapTile]*placedBookcase
	free     []mapTile
	loose    map[mapTile]bookItem
	hand     bookItem
	packed   map[mapTile][]bookItem
	vacant   mapTile
}

func (b *bookWorld) ingredients(recipe bookRecipe) (int, int) {
	wood, iron := -1, -1
	// Prefer the pack. Keep the belt intact if loose parts are available.
	for i := range b.bag {
		j := (i + beltSlots) % len(b.bag)
		it := b.bag[j]
		if !it.canUse() {
			continue
		}
		if recipe == nativeBook && it.fixture() {
			return j, -1
		}
		if wood < 0 && it.timber() && it.name == recipe.timber {
			wood = j
		}
		if iron < 0 && it.iron() && it.name == recipe.fitting {
			iron = j
		}
	}
	return wood, iron
}
func (b *bookWorld) emptyPack() int {
	for i := beltSlots; i < len(b.bag); i++ {
		if b.bag[i].ptr == 0 {
			return i
		}
	}
	return -1
}

type bookAction uint8

const (
	bookNone bookAction = iota
	bookBuild
	bookInstall
	bookDirect
	bookLift
	bookDeposit
	bookWithdraw
	bookStore
	bookTake
	bookMove
)

type bookRequest struct {
	kind         bookAction
	at, to       mapTile
	recipe       bookRecipe
	slot         int
	item, extra  bookItem
	anchor       uint32
	player, area uint32
	clock        int32
	x, y         int32
}

func (b *bookWorld) request(kind bookAction, at, to mapTile, recipe bookRecipe, slot int) (bookRequest, string) {
	q := bookRequest{kind: kind, at: at, to: to, recipe: recipe, slot: slot, area: b.w.area, player: b.w.player, clock: b.w.clock, x: b.w.x, y: b.w.y}
	if !pocketSize(b.v) || !pocketTile(b.v.Width, at) {
		return q, "Only in the Pocket Dimension."
	}
	if kind == bookDirect {
		if recipe != nativeBook || !b.hand.fixture() || !b.hand.canUse() || !adjacent(b.v, at) || !slices.Contains(b.free, at) || b.cases[at] != nil || at == (mapTile{b.v.Width / 2, b.v.Height/2 - 3}) {
			return q, "Choose a clear adjacent floor tile."
		}
		q.item = b.hand
		return q, ""
	}
	if b.hand.ptr != 0 && kind != bookDeposit {
		return q, "Put down the held item first."
	}
	if kind == bookInstall {
		q.item = b.loose[at]
		if recipe != nativeBook || !adjacent(b.v, at) || b.cases[at] != nil || !q.item.fixture() || !q.item.canUse() || at == (mapTile{b.v.Width / 2, b.v.Height/2 - 3}) {
			return q, "Drop one Container on an empty adjacent tile."
		}
		return q, ""
	}
	if kind == bookBuild {
		if !slices.Contains(b.free, at) || b.cases[at] != nil {
			return q, "Choose an empty highlighted tile."
		}
		wood, iron := b.ingredients(recipe)
		if recipe == nativeBook {
			if wood < 0 {
				return q, "Bring the storage item."
			}
			q.item = b.bag[wood]
			if _, _, packed := unpackTitle(q.item.title); packed {
				return q, "Place the packed container from your hand."
			}
			return q, ""
		}
		if wood < 0 || iron < 0 {
			return q, "Missing ingredients."
		}
		q.item, q.extra = b.bag[wood], b.bag[iron]
		return q, ""
	}
	shelf := b.cases[at]
	if shelf == nil || !shelf.wood.marker() {
		return q, "Container unavailable."
	}
	q.anchor = shelf.wood.ptr
	switch kind {
	case bookLift:
		if !shelf.wood.fixture() || !shelf.wood.canUse() || len(shelf.wood.title) > 11 {
			return q, "Cannot lift this case."
		}
		if len(shelf.items) > 0 {
			if !carryCell(b.vacant) || len(b.packed[b.vacant]) != 0 || b.carryClaims()[b.vacant] != 0 {
				return q, "No carrying space."
			}
			q.to = b.vacant
		}
		q.item = shelf.wood
	case bookDeposit:
		if slot < 0 || slot >= bagSlots {
			return q, "Invalid slot."
		}
		if len(shelf.items) >= bagSlots {
			return q, "Container full."
		}
		if !b.hand.canUse() || b.hand.fixture() {
			return q, "Cannot store this item."
		}
		q.item = b.hand
	case bookWithdraw:
		if slot < 0 || slot >= len(shelf.items) {
			return q, "Choose an item."
		}
		q.item = shelf.items[slot]
	case bookStore:
		if len(shelf.items) >= bagSlots {
			return q, "Container full. Take something out first."
		}
		if slot < 0 || slot >= len(b.bag) || b.bag[slot].ptr == 0 {
			return q, "Choose a stack."
		}
		q.item = b.bag[slot]
	case bookTake:
		if slot < 0 || slot >= len(shelf.items) {
			return q, "Choose a stack."
		}
		if b.emptyPack() < 0 {
			return q, "Backpack full. Store something first."
		}
		q.item = shelf.items[slot]
	case bookMove:
		if shelf.wood.fixture() {
			return q, "Pick up the case to move it."
		}
		if !slices.Contains(b.free, to) || b.cases[to] != nil {
			return q, "Choose an empty highlighted tile."
		}
		q.item = shelf.wood
	default:
		return q, "Unknown action."
	}
	return q, q.item.locked
}

// Each record is a native object move. A nil destination lets the engine
// remove the item from both indexes before we return it to the backpack.
type bookMoveRecord struct {
	it       bookItem
	from, to mapTile
	slot     int // -1 for relocating a shelf and its contents
}
type bookPlan struct {
	request bookRequest
	moves   []bookMoveRecord
	consume bookItem
	title   string
	retitle bool
}

func (b *bookWorld) plan(q bookRequest, recipes []bookRecipe) (bookPlan, string) {
	p := bookPlan{request: q}
	if b.entries() == nil {
		return p, "Inconsistent storage. Transfer cancelled."
	}
	check, why := b.request(q.kind, q.at, q.to, q.recipe, q.slot)
	if why != "" {
		return p, why
	}
	if (q.kind == bookLift || q.kind == bookDeposit || q.kind == bookWithdraw) && !slices.Contains(recipes, nativeBook) {
		return p, "Storage disabled."
	}
	if q != check || (q.kind == bookBuild || q.kind == bookDirect || q.kind == bookInstall) && !slices.Contains(recipes, q.recipe) {
		return p, "Items changed. Try again."
	}
	cell := func(at mapTile, items bool) mapTile { return (bookCell{at, items}).backing(b.v.Width) }
	anchor := cell(q.at, false)
	stash := cell(q.at, true)
	empty := mapTile{}
	move := func(it bookItem, from, to mapTile, i int) {
		p.moves = append(p.moves, bookMoveRecord{it, from, to, i})
	}
	switch q.kind {
	case bookDeposit:
		move(q.item, empty, stash, bookHand)
	case bookWithdraw:
		move(q.item, stash, empty, bookHand)
	case bookLift:
		if q.to != empty {
			p.retitle, p.title = true, carryTitle(q.item.title, q.to)
			for _, it := range b.cases[q.at].items {
				move(it, stash, q.to, -1)
			}
		}
		move(q.item, anchor, empty, bookHand)
	case bookDirect, bookInstall:
		if q.kind == bookDirect {
			move(q.item, empty, anchor, bookHand)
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
	case bookBuild:
		wood, iron := b.ingredients(q.recipe)
		move(q.item, empty, anchor, wood)
		if q.recipe == nativeBook {
			break
		}
		if q.extra.Count == 1 {
			move(q.extra, empty, anchor, iron)
		} else {
			p.consume = q.extra
		}
	case bookTake:
		move(q.item, stash, empty, b.emptyPack())
	case bookStore:
		if q.item.fixture() {
			return p, "Cannot store a container."
		}
		move(q.item, empty, stash, q.slot)
	case bookMove:
		old := b.cases[q.at]
		next := cell(q.to, false)
		move(old.wood, anchor, next, -1)
		if old.iron.ptr != 0 {
			move(old.iron, anchor, next, -1)
		}
		for _, it := range old.items {
			move(it, stash, cell(q.to, true), -1)
		}
	}
	return p, ""
}
func (p bookPlan) message() string {
	switch p.request.kind {
	case bookLift:
		return "Picked up Container."
	case bookBuild, bookDirect, bookInstall:
		if p.request.recipe == nativeBook {
			return "Placed Container."
		}
		return "Built a container with " + p.request.item.name + " and " + p.request.extra.name + "."
	case bookMove:
		return "Moved container and contents."
	}
	verb := "Stored"
	if p.request.kind == bookTake || p.request.kind == bookWithdraw {
		verb = "Took"
	}
	it := p.request.item
	return fmt.Sprintf("%s %s x%d.", verb, strings.TrimSpace(it.label()), it.Count)
}

func (c capturePlan) nativeStorage() bool {
	for _, b := range c.books {
		if b != nil && !b.stopped.Load() && slices.Contains(b.recipes, nativeBook) {
			return true
		}
	}
	return false
}

// The live item catalog does not establish that an anvil recipe is available.
func (c capturePlan) bookStatus(items itemCatalog) string {
	if !c.nativeStorage() {
		return "Container storage interface loaded."
	}
	if len(items.byID) == 0 {
		return "Could not verify container crafting for this character. Item list unavailable."
	}
	for _, name := range []string{items.container + " (Unlabeled)", items.container} {
		if it, ok := items.byName[name]; ok && it.kind == 2 && items.describe(it.kind, it.subtype) == name {
			return "Storage item detected: " + items.container + "."
		}
	}
	return "Storage item missing or ambiguous for this character."
}
