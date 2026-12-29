package main

import (
	"fmt"
	"image"
	"slices"

	xdraw "golang.org/x/image/draw"
)

const (
	bookWidth  = 752
	bookHeight = 440
)

func (c *bookCanvas) frame() {
	w, h := c.img.Rect.Dx(), c.img.Rect.Dy()
	c.fill(0, 0, w, h, bookDark)
	c.fill(1, 1, w-2, h-2, 0x72432e)
	c.edge(1, 1, w-2, h-2, 0xe6b566, 0x4c2d23)
	c.edge(2, 2, w-4, h-4, 0x986035, 0xc08a50)
	for x := 6; x < w-6; x += 12 {
		c.fill(x, 3, 7, 1, 0x9d6136)
		c.fill(x+2, h-5, 7, 1, 0x4c2b1d)
	}
	c.fill(5, 5, w-10, h-10, 0x251b19)
	c.edge(5, 5, w-10, h-10, 0x180e0c, 0xbe8b50)
	for _, x := range []int{5, w - 6} {
		for _, y := range []int{5, h - 6} {
			c.stud(x, y)
		}
	}
}

func (c *bookCanvas) line(x, y, w int) {
	c.fill(x, y, w, 1, 0x130e0e)
	c.fill(x, y+1, w, 1, 0x81502e)
}

func (c *bookCanvas) button(x, y, w, h int, label string, enabled, primary bool, bt bookButton) {
	hot := c.target(x, y, w, h, bookTarget{action: bt})
	bright, fill, ink := uint32(0xc9924f), uint32(0x4a3023), uint32(bookGold)
	if primary {
		bright, fill, ink = 0x6ba590, 0x22463e, bookMint
	}
	if !enabled {
		bright, fill, ink = 0x705848, 0x322b29, 0xb09c85
	} else if hot {
		if primary {
			bright, fill = bookMint, 0x316659
		} else {
			bright, fill = bookGold, 0x7e4b22
		}
		ink = 0xfff8dc
	}
	c.fill(x, y, w, h, bookDark)
	c.fill(x+2, y+2, w-4, h-4, fill)
	c.edge(x+1, y+1, w-2, h-2, bright, 0x875932)
	c.edge(x+2, y+2, w-4, h-4, fill, 0x221712)
	face := c.text
	if bt == bookRename || bt == bookPickup {
		face = c.small
	}
	c.label(x+3, y+h/2+5, w-6, label, face, ink, -1)
}

func (c *bookCanvas) header(s string, back bool) {
	c.fill(9, 8, bookWidth-18, 40, 0x34221b)
	c.line(9, 48, bookWidth-18)
	c.art(c.shelf(48), 20, 11, 26, 34)
	c.label(57, 36, 465, s, c.title, bookGold, 0)
	if back {
		c.button(542, 13, 148, 30, "All bookcases", true, false, bookDesk)
	}
	c.button(703, 13, 30, 30, "X", true, false, bookClose)
	c.fill(375, 62, 1, 321, bookDark)
	c.fill(376, 62, 1, 321, 0x66442f)
}

func (c *bookCanvas) status(s string, ink uint32) {
	c.line(13, 396, bookWidth-26)
	c.fill(14, 399, bookWidth-28, 27, 0x191516)
	c.label(23, 418, bookWidth-46, s, c.text, ink, -1)
}

func (c *bookCanvas) workbench(u *bookUI) {
	b := u.snapshot
	c.header("Pocket Bookcases", false)
	portable := len(u.recipes) > 0 && u.recipes[0] == nativeBook
	wood, iron := -1, -1
	if portable {
		wood, _ = b.ingredients(nativeBook)
		c.label(27, 81, 318, "Place a bookcase", c.title, bookPale, 0)
		c.art(c.shelf(24), 38, 116, 82, 106)
		c.label(144, 139, 202, "Smithing anvil", c.title, bookGold, 0)
		c.label(144, 173, 202, "1 Iron Ingot", c.text, bookPale, 0)
		c.label(144, 201, 202, "1 Hefty Stick", c.text, bookPale, 0)
		c.line(26, 249, 323)
		status, ink := "No Bookcase in pack or belt", uint32(bookDim)
		if wood >= 0 {
			status, ink = "Bookcase ready", bookMint
		}
		c.label(25, 282, 325, status, c.title, ink, -1)
		c.label(25, 311, 325, "Placement is permanent.", c.text, bookGold, -1)
	} else {
		c.label(27, 81, 318, "Craft a bookcase", c.title, bookPale, 0)
		c.label(27, 106, 327, "Choose one plain item for timber.", c.text, bookDim, 0)

		for i, recipe := range u.recipes {
			y := 119 + i*40
			choice := bookTarget{action: bookChoose, index: i}
			hot := c.target(25, y, 325, 38, choice)
			a, z := b.ingredients(recipe)
			bg, ink, stroke := uint32(0x191516), uint32(bookPale), uint32(0x523a2d)
			if a < 0 {
				ink = bookDim
			}
			if hot {
				bg = 0x4e3524
			}
			if u.recipe == i {
				wood, iron = a, z
				stroke = bookBrass
				bg = 0x473123
			}
			c.fill(25, y, 325, 38, bg)
			c.edge(25, y, 325, 38, stroke, stroke)
			c.edge(38, y+12, 13, 13, bookDim, 0x9b6841)
			if u.recipe == i {
				c.fill(41, y+15, 7, 7, bookGold)
			}
			c.label(64, y+24, 210, recipe.timber, c.text, ink, 0)
			if a >= 0 {
				c.label(260, y+24, 77, "Ready", c.text, bookMint, 1)
			} else {
				c.label(260, y+24, 77, "Missing", c.text, 0xc89c80, 1)
			}
		}
		c.line(26, 284, 323)
		c.label(38, 311, 196, "+  1 Iron Ingot", c.text, bookGold, 0)
		if iron >= 0 {
			c.label(236, 311, 101, "Ready", c.text, bookMint, 1)
		} else {
			c.label(236, 311, 101, "Missing", c.text, 0xc89c80, 1)
		}
	}
	c.label(401, 81, 320, "In this room", c.title, bookPale, 0)
	c.label(554, 81, 169, fmt.Sprint(len(u.order), " placed"), c.text, bookDim, 1)
	ready := wood >= 0 && (portable || iron >= 0) && len(b.free) != 0
	c.button(25, 334, 325, 43, "Choose a tile", ready, true, bookPlace)
	if len(u.order) == 0 {
		c.fill(402, 101, 323, 276, 0x1d1717)
		c.edge(402, 101, 323, 276, 0x130f11, 0x6c4a33)
		c.art(c.shelf(32), 517, 130, 93, 120)
		c.label(413, 286, 300, "No bookcases yet", c.title, bookGold, -1)
		c.label(413, 318, 300, "Each one holds 48 stacks,", c.text, bookDim, -1)
		c.label(413, 341, 300, "the size of your backpack.", c.text, bookDim, -1)
	} else {
		for j := u.list; j < min(len(u.order), u.list+bookListSize); j++ {
			t := u.order[j]
			y := 97 + (j-u.list)*41
			n := len(b.cases[t].items)
			hot := c.target(400, y, 326, 39, bookTarget{action: bookOpen, tile: t})
			bg, ink := uint32(0x181517), uint32(bookPale)
			if hot {
				bg, ink = 0x533b25, bookGold
			}
			c.fill(400, y, 326, 39, bg)
			c.edge(400, y, 326, 39, 0x684531, 0x432f23)
			c.art(c.shelf(n), 412, y+4, 24, 31)
			c.label(448, y+25, 168, fmt.Sprint("Bookcase ", j+1), c.text, ink, 0)
			c.label(592, y+25, 97, fmt.Sprint(n, " / 48"), c.text, bookMint, 1)
			c.label(694, y+25, 29, ">", c.text, bookGold, -1)
		}
		if len(u.order) > bookListSize {
			c.button(400, 350, 66, 29, "Prev", u.list > 0, false, bookPrev)
			c.label(466, 370, 194, fmt.Sprintf("%d / %d", 1+u.list/bookListSize, 1+(len(u.order)-1)/bookListSize), c.text, bookDim, -1)
			c.button(660, 350, 66, 29, "Next", u.list+bookListSize < len(u.order), false, bookNext)
		} else {
			c.label(401, 368, 325, "Click a bookcase to open it.", c.text, bookDim, -1)
		}
	}
	msg, ink := "Crafting uses both materials and takes one turn.", uint32(bookDim)
	if portable {
		msg = "Choose an empty adjacent tile. Placing a Bookcase takes one turn."
		if wood < 0 {
			msg = "Craft a Bookcase at the anvil, then bring it here."
		} else if len(b.free) == 0 {
			msg = "Move next to a clear floor tile."
		}
	} else if wood < 0 || iron < 0 {
		msg = "Check your backpack and belt. Equipped and named gear are left alone."
	} else if len(b.free) == 0 {
		msg = "Move next to a clear floor tile to craft."
	}
	if u.notice != "" {
		msg, ink = u.notice, bookGold
	}
	c.status(msg, ink)
}

func (c *bookCanvas) storage(u *bookUI) {
	b := u.snapshot
	s := b.cases[u.focus]
	c.header(fmt.Sprint("Bookcase ", slices.Index(u.order, u.focus)+1), true)
	pack := 0
	for _, it := range b.bag[beltSlots:] {
		if it.ptr != 0 {
			pack++
		}
	}
	c.label(27, 81, 220, "Backpack", c.title, bookPale, 0)
	c.label(248, 81, 101, fmt.Sprint(pack, " / 48"), c.text, bookGold, 1)
	c.label(404, 81, 209, "Stored", c.title, bookPale, 0)
	c.label(625, 81, 100, fmt.Sprint(len(s.items), " / 48"), c.text, bookMint, 1)
	for i := 0; i < bagSlots; i++ {
		x, y := i%8*40, 91+i/8*40
		c.slot(27+x, y, 40, b.bag[beltSlots+i], bookPack, i+beltSlots)
		var it bookItem
		if i < len(s.items) {
			it = s.items[i]
		}
		c.slot(405+x, y, 40, it, bookShelf, i)
	}
	c.label(27, 349, 190, "Belt", c.text, bookDim, 0)
	for i := 0; i < beltSlots; i++ {
		c.slot(25+36*i, 354, 36, b.bag[i], bookPack, i)
	}
	if b.cases[u.focus].wood.fixture() {
		c.label(405, 372, 150, "Permanent", c.text, bookDim, -1)
	} else {
		c.button(405, 347, 150, 38, "Move bookcase", len(b.free) > 0, false, bookRelocate)
		c.label(567, 371, 158, "Contents move too", c.text, bookDim, 1)
	}
	summary, ink := "Click a stack to store or take it. Each transfer takes one turn.", uint32(bookDim)
	if u.notice != "" {
		summary, ink = u.notice, bookGold
	}
	var hover bookItem
	if u.hot.action == bookPack && u.hot.index < len(b.bag) {
		hover = b.bag[u.hot.index]
		summary, ink = "Store", bookGold
	} else if u.hot.action == bookShelf && u.hot.index < len(s.items) {
		hover = s.items[u.hot.index]
		summary, ink = "Take", bookMint
	}
	if hover.ptr != 0 {
		summary = fmt.Sprintf("%s   %s   x%d", summary, hover.label(), hover.Count)
		if hover.locked != "" {
			summary, ink = hover.label()+"   /   "+hover.locked, 0xffb98a
		} else if u.hot.action == bookPack && len(s.items) >= bagSlots {
			summary = "Bookcase full. Take something out first."
		} else if u.hot.action == bookShelf && b.emptyPack() < 0 {
			summary = "Backpack full. Store something first."
		}
	}
	c.status(summary, ink)
}

// Draw in game pixels. Preserve the 32px native icons at standard sizes
// and scale both drawing and hit rectangles together on compact displays.
func (u *bookUI) frame(a *bookArt, screen image.Point, tiles []bookHit, waiting bool) {
	if u.compact() {
		u.compactFrame(a, screen, tiles, waiting)
		return
	}
	if u.dirty || u.paint == nil || u.waiting != waiting {
		w, h := bookWidth, bookHeight
		if u.page == bookRoom {
			w, h = 175, 39
			if u.groundReady() {
				w = 390
			}
		} else if u.placing() {
			w, h = 506, 50
		}
		c := &bookCanvas{bookArt: a, img: image.NewRGBA(image.Rect(0, 0, w, h)), hot: u.hot}
		c.frame()
		switch u.page {
		case bookRoom:
			if u.groundReady() {
				c.label(178, 25, 202, "Wait to place dropped case", a.text, bookGold, 0)
			}
			if c.target(0, 0, 175, h, bookTarget{action: bookDesk}) {
				c.fill(9, 7, 175-18, h-14, 0x543627)
			}
			c.art(a.shelf(24), 14, 5, 22, 28)
			c.label(43, 25, 100, "Bookcases", a.text, bookGold, 0)
			c.label(130, 25, 32, fmt.Sprint(len(u.order)), a.small, bookMint, 1)
		case bookCraft:
			c.workbench(u)
		case bookStorage:
			c.storage(u)
		case bookPlacing, bookRelocating:
			text := "Place on a highlighted tile."
			if u.page == bookRelocating {
				text = "Move to a highlighted tile."
			}
			if u.notice != "" {
				text = u.notice
			}
			c.art(a.shelf(17), 16, 9, 25, 32)
			c.label(53, 31, 341, text, a.text, bookGold, 0)
			c.button(401, 10, 90, 30, "Cancel", true, false, bookClose)
		}
		if waiting && !u.placing() {
			c.status(u.notice, bookGold)
		}
		width := min(w, screen.X-12, (screen.Y-8)*w/h)
		height := width * h / w
		x, y := (screen.X-width)/2, (screen.Y-height)/2-min(38, max(0, (screen.Y-height)/2-4))
		if u.page == bookRoom {
			x, y = max(8, (screen.X-1024)/2), screen.Y-height-112
		}
		if u.placing() {
			y = min(88, max(8, screen.Y/2-212))
		}
		u.rect = image.Rect(x, y, x+width, y+height)
		u.encoded = u.encoded[:0]
		u.paint = c.img
		if width != w {
			u.paint = image.NewRGBA(image.Rect(0, 0, width, height))
			xdraw.NearestNeighbor.Scale(u.paint, u.paint.Rect, c.img, c.img.Rect, xdraw.Src, nil)
		}
		u.controls = c.hits
		for i, hb := range u.controls {
			v := hb.rect
			u.controls[i].rect = image.Rect(x+v.Min.X*width/w, y+v.Min.Y*height/h, x+v.Max.X*width/w, y+v.Max.Y*height/h)
		}
		u.dirty, u.waiting = false, waiting
	}
	u.hits = u.hits[:0]
	if u.page == bookRoom || u.placing() {
		u.hits = append(u.hits, tiles...)
	}
	u.hits = append(u.hits, u.controls...)
	u.hover(u.cursor)
}

// The framed panels are opaque and remain unchanged between interactions.
// Reuse the screen's BGRX layout until frame draws new artwork. World
// sprites still use transparency against the current dungeon pixels.
func (u *bookUI) screenPixels() []byte {
	if len(u.encoded) == 0 {
		src := u.paint.Pix
		if cap(u.encoded) < len(src) {
			u.encoded = make([]byte, len(src))
		}
		u.encoded = u.encoded[:len(src)]
		for i := 0; i < len(src); i += 4 {
			u.encoded[i], u.encoded[i+1], u.encoded[i+2] = src[i+2], src[i+1], src[i]
		}
	}
	return u.encoded
}
