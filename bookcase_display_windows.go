//go:build events && 386

package main

import (
	"image"
	"image/draw"
	"strings"
	"time"
)

func (s *bookService) hide() {
	s.pending, s.loaded, s.mapHits = nil, nil, nil
	s.ui.hide()
	s.blocked = false
}

// When this is the only HUD mod the normal dungeon should not pay for a
// frame hook. Install on entry, retire each hook on its next single-step on
// exit, and leave shared HUD sites alone if another mod still needs them.
func (d *session) scheduleBookcase(inside bool) error {
	p := d.play
	if inside == p.inPocket {
		return nil
	}
	p.inPocket = inside
	d.book.hide()
	if !inside {
		return nil
	}
	return d.pauseDisplay(func() error {
		for i, site := range gameSites {
			if (hudSite(site.handler) || site.handler == bookQueue) && !d.installed[i] && d.wants(site) {
				if err := d.change(i, true); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

func (s *bookService) swallowRelease(regs *[179]uint32) bool {
	if byte(regs[43]) == 6 && byte(regs[43]>>16) == 1 && s.ui.held {
		s.ui.held = false
		regs[43] &= 0xffffff00
		return true
	}
	return false
}

func (d *session) bookScreen() image.Point {
	return image.Pt(int(field(d.hud.header[:], 8)), int(field(d.hud.header[:], 12)))
}

func (d *session) bookBlit(pt image.Point, img *image.RGBA) error {
	bounds := img.Rect.Add(pt)
	rect := bounds.Intersect(image.Rectangle{Max: d.bookScreen()})
	if rect.Empty() {
		return nil
	}
	if rect != bounds {
		dst := image.NewRGBA(image.Rect(0, 0, rect.Dx(), rect.Dy()))
		draw.Draw(dst, dst.Rect, img, rect.Min.Sub(pt), draw.Src)
		img = dst
	}
	at := uintptr(uintAt(d.hud.header[:], 20)) + uintptr(rect.Min.Y*d.hud.pitch+rect.Min.X*4)
	return d.blitPixels(at, rect.Dx(), img.Pix, true)
}

func (d *session) drawBookPanel() error {
	s := &d.book
	u := &s.ui
	if u.snapshot == nil || s.blocked {
		return nil
	}
	if u.page == bookStorage && (s.loaded != u.snapshot || s.viewing != u.focus) {
		s.art.loadIcons(u.snapshot, d.p.read, u.focus)
		s.loaded, s.viewing = u.snapshot, u.focus
	}
	screen := d.bookScreen()
	for _, w := range u.behind {
		w.cursor = u.cursor
		w.frame(&s.art, screen, nil, s.pending != nil)
		if err := d.paintCase(w); err != nil {
			return err
		}
	}
	u.frame(&s.art, screen, s.mapHits, s.pending != nil)
	if err := d.paintCase(u); err != nil {
		return err
	}
	if !u.compact() || u.overCase(u.cursor) {
		return nil
	}
	var grid image.Rectangle
	if s.inventory {
		grid = bookGrid(screen)
	}
	if u.cursor.In(grid) || s.covered(u.cursor) {
		return nil
	}
	name := u.tooltip(grid)
	if name == "" {
		return nil
	}
	return d.drawHoverTip(name, u.cursor)
}
func (d *session) drawHoverTip(name string, cursor image.Point) error {
	s := &d.book
	screen := d.bookScreen()
	width := min(screen.X, max(148, len(name)*11+16))
	if s.tipName != name || s.tip.Rect.Dx() != width {
		c := &bookCanvas{bookArt: &s.art, img: image.NewRGBA(image.Rect(0, 0, width, 30))}
		c.fill(0, 0, width, 30, 0x271b18)
		c.edge(0, 0, width, 30, bookGold, bookBrass)
		c.label(7, 21, width-14, name, c.text, bookGold, 0)
		s.tip, s.tipName = c.img, name
	}
	pt := cursor.Add(image.Pt(16, -37))
	if pt.Y < 0 {
		pt.Y = cursor.Y + 20
	}
	if pt.X+width > screen.X {
		pt.X = max(0, cursor.X-width-9)
	}
	return d.bookBlit(pt, s.tip)
}
func (d *session) paintCase(u *bookUI) error {
	if u.rect.Empty() || !u.rect.In(image.Rectangle{Max: d.bookScreen()}) {
		return nil
	}
	at := uintptr(uintAt(d.hud.header[:], 20)) + uintptr(u.rect.Min.Y*d.hud.pitch+u.rect.Min.X*4)
	if u.compact() {
		return d.blitPixels(at, u.rect.Dx(), u.paint.Pix, true)
	}
	return d.blitUI(at, u.rect.Dx(), u.screenPixels())
}

// Read the same origins and surface sizes as the game's panel hit tests.
func (s *bookService) readPanels(r reader, native bool) bool {
	var flags [0x13c]byte
	s.panels = [2]image.Rectangle{}
	if r(0x6037b0, flags[:]) != nil {
		return false
	}
	for i, a := range [][3]uintptr{{0x5fb2a8, 0x6037a0, 0x5fb2ac}, {0x5fb784, 0x6038dc, 0x5fb7c8}} {
		if flags[i*0x138] == 0 {
			continue
		}
		if !native {
			return false
		}
		var xy, sz [8]byte
		surf, e := r.word(a[1])
		if e != nil || !valid(surf) || r(a[0], xy[:4]) != nil || r(a[2], xy[4:]) != nil || r(uintptr(surf)+8, sz[:]) != nil {
			return false
		}
		x, y, w, h := int(field(xy[:], 0)), int(field(xy[:], 4)), int(field(sz[:], 0)), int(field(sz[:], 4))
		if w <= 0 || h <= 0 || w > 4096 || h > 4096 {
			return false
		}
		s.panels[i] = image.Rect(x, y, x+w+1, y+h+1)
	}
	return true
}
func (s *bookService) covered(pt image.Point) bool { return pt.In(s.panels[0]) || pt.In(s.panels[1]) }

func (d *session) handleBooks(site uint32, regs *[179]uint32, inventory bool) (bool, error) {
	s, p, r := &d.book, d.play, reader(d.p.read)
	s.inventory = inventory
	u := &s.ui
	room := p.hud.world.Load()
	m, me := r.word(mapSlot)
	hand, he := r.word(heldItem)
	screen, se := r.word(0x60551c)
	if room == nil || me != nil || !valid(m) || m != room.area || he != nil || se != nil || screen != d.hud.surface || d.bar.saving || d.bar.busy || p.cast.sp != 0 {
		s.hide()
		return site == hudInput && s.swallowRelease(regs), nil
	}
	depth, e := r.word(uintptr(m) + 0x74)
	if e != nil || int32(depth) != pocketDepth {
		s.hide()
		return site == hudInput && s.swallowRelease(regs), nil
	}
	if (inventory || hand != 0) && !p.capture.nativeStorage() || !s.readPanels(r, p.capture.nativeStorage()) {
		if !s.blocked {
			s.pending, s.mapHits, u.atPress = nil, nil, nil
			u.behind = nil
			u.show(bookRoom, mapTile{})
			s.blocked = true
		}
		if site == bookDraw && u.snapshot != nil && u.snapshot.w.area == m {
			return true, d.drawFurniture(r)
		}
		return site == hudInput && s.swallowRelease(regs), nil
	}
	if s.blocked {
		s.hide()
	}
	if s.pending != nil && time.Since(s.since) > 30*time.Second {
		s.cancel("Confirmation expired. Nothing moved.")
	}
	if site == bookFront {
		if u.snapshot != nil && u.snapshot.w.area == m && u.snapshot.w.player == p.player {
			return true, d.foreground(r)
		}
		return true, nil
	}
	if site == hudInput {
		return d.bookInput(regs)
	}
	if site != bookDraw {
		return false, nil
	}
	s.mapHits = s.mapHits[:0]
	clock, e := r.word(clockSlot)
	selected, selErr := r.word(selectedItem)
	if e != nil || selErr != nil {
		s.hide()
		return true, nil
	}
	// Native Sort can rearrange the backpack without spending a turn.
	grid := bookGrid(d.bookScreen())
	changed := false
	if inventory && u.snapshot != nil && u.cursor.In(grid) {
		pt := u.cursor.Sub(grid.Min)
		i := beltSlots + pt.Y/34*8 + pt.X/34
		ptr, err := r.word(bookSlot(p.player, i))
		changed = err == nil && ptr != u.snapshot.bag[i].ptr
	}
	if changed || u.snapshot == nil || u.snapshot.hand.ptr != hand || u.snapshot.w.area != m || u.snapshot.w.clock != int32(clock) || u.snapshot.selected != selected {
		if time.Now().Before(s.refresh) {
			return true, nil
		}
		w, e := r.worldView()
		if e != nil || w.area != m || w.player != p.player || w.depth != pocketDepth {
			s.hide()
			return true, nil
		}
		b, err := r.bookcases(w, p.catalog)
		recipes := p.capture.bookRecipes()
		if err != nil || len(recipes) == 0 {
			s.hide()
			s.refresh = time.Now().Add(time.Second / 4)
			return true, nil
		}
		u.setWorld(b, recipes)
	}
	return true, d.drawFurniture(r)
}

func (d *session) bookInput(regs *[179]uint32) (bool, error) {
	s, r := &d.book, reader(d.p.read)
	u := &s.ui
	kind := byte(regs[43])
	if kind < 2 || kind > 6 {
		return false, nil
	}
	eat := func() { regs[43] &= 0xffffff00 }
	if kind == 2 || kind == 3 {
		key, e := r.word(uintptr(regs[49]) + 0x20)
		if e != nil {
			return false, e
		}
		if u.editing {
			if kind == 3 {
				mods, _ := r.word(uintptr(regs[49]) + 0x24)
				u.editKey(key, mods&3 != 0)
				if u.saveName {
					d.renameCase(r)
				}
			}
			eat()
			return true, nil
		}
		if key == 27 && (u.page != bookRoom || u.escape || s.pending != nil) {
			if !u.escape {
				if s.pending != nil {
					s.cancel("Cancelled. Nothing moved.")
				}
				u.closePage()
			}
			u.escape = kind == 2
			eat()
			return true, nil
		}
		// Leave inventory, movement and other native shortcuts intact.
		if !u.compact() && u.page != bookRoom && s.pending == nil {
			u.show(bookRoom, mapTile{})
		}
		return false, nil
	}
	if u.snapshot == nil {
		return s.swallowRelease(regs), nil
	}
	xy, e := r.word(uintptr(regs[49]) + 0x1c)
	if e != nil {
		return false, e
	}
	pt := image.Pt(int(xy&65535), int(xy>>16))
	if kind == 4 {
		u.moveWindow(pt)
		u.hover(pt)
		return false, nil
	}
	if byte(regs[43]>>16) != 1 {
		if u.overCase(pt) || !u.compact() && u.page != bookRoom {
			eat()
			return true, nil
		}
		return false, nil
	}
	if !u.held && !u.overCase(pt) && s.covered(pt) {
		return false, nil
	}
	page := u.page
	used, q := u.mouse(pt, kind == 5, s.pending != nil)
	if u.saveName {
		d.renameCase(r)
	}
	if !used {
		return false, nil
	}
	if s.pending != nil && u.page != page {
		s.cancel("Cancelled. Nothing moved.")
	}
	if q.kind != bookNone {
		if err := d.bookPending(q, regs); err != nil {
			return true, err
		}
	}
	// Preserve the verified Wait that replaced a release event.
	if byte(regs[43]) == kind {
		eat()
	}
	return true, nil
}

type bookCamera struct {
	tile   int
	origin image.Point
}

func (r reader) bookCamera() (bookCamera, bool) {
	var scroll [0xe0]byte
	var scale [12]byte
	if r(0x605528, scroll[:]) != nil || r(0x5ff9a4, scale[:]) != nil {
		return bookCamera{}, false
	}
	step := int(field(scale[:], 0))
	if (step != 32 && step != 64) || field(scale[:], 8) != int32(step) {
		return bookCamera{}, false
	}
	x, y := int(field(scroll[:], 0x60)), int(field(scroll[:], 0x54))
	dx, dy := int(field(scroll[:], 0xdc)), int(field(scroll[:], 0))
	if x < -256 || x > 256 || y < -256 || y > 256 || dx < -8192 || dx > 8192 || dy < -8192 || dy > 8192 {
		return bookCamera{}, false
	}
	return bookCamera{step, image.Pt(-x*step-dx, -y*step-dy)}, true
}

func (c bookCamera) tileRect(at mapTile) image.Rectangle {
	x, y := int(at.x)*c.tile+c.origin.X, int(at.y)*c.tile+c.origin.Y
	return image.Rect(x, y, x+c.tile, y+c.tile)
}

// Draw on top of the floor before the native entity, fog and UI passes.
// Use the floor square for hit testing even when the sprite overlaps the next row.
func (d *session) drawFurniture(r reader) error {
	s := &d.book
	u, b := &s.ui, s.ui.snapshot
	cam, ok := r.bookCamera()
	if !ok {
		return nil
	}
	screen := d.bookScreen()
	visible := image.Rect(0, 0, screen.X, screen.Y-106)
	if u.compact() && !s.blocked && b.hand.fixture() && b.hand.canUse() {
		for _, t := range b.free {
			rect := cam.tileRect(t)
			if !rect.In(visible) || rect.Overlaps(image.Rect(screen.X-310, 0, screen.X, 310)) || s.inventory && rect.Overlaps(bookPackBounds(screen)) {
				continue
			}
			s.mapHits = append(s.mapHits, bookHit{rect, bookTarget{action: bookDropTile, tile: t}})
		}
	}
	for _, at := range u.order {
		rect := cam.tileRect(at)
		pt := rect.Min.Add(image.Pt(0, -cam.tile))
		if !rect.Overlaps(visible) {
			continue
		}
		// Claim occupied tiles even while carrying an item. Otherwise
		// the native drop lands underneath the shelf. Only a subsequent
		// slot click may request a deposit.
		if (u.page == bookRoom || u.compact()) && !s.blocked {
			hit := rect.Intersect(visible)
			if (hit.Min.X >= screen.X-310 && hit.Min.Y < 310) || s.inventory && hit.Overlaps(bookPackBounds(screen)) {
				continue
			}
			s.mapHits = append(s.mapHits, bookHit{hit, bookTarget{action: bookOpen, tile: at}})
		}
		hot := u.hot.action == bookOpen && u.hot.tile == at && !u.overCase(u.cursor)
		if err := d.bookBlit(pt, s.art.stamp(cam.tile, len(b.cases[at].items), hot)); err != nil {
			return err
		}
	}
	if u.groundReady() && !s.blocked {
		for t := range b.loose {
			rect := cam.tileRect(t)
			if rect.In(visible) && !(s.inventory && rect.Overlaps(bookPackBounds(screen))) && (rect.Min.X < screen.X-310 || rect.Min.Y >= 310) {
				s.mapHits = append(s.mapHits, bookHit{rect, bookTarget{action: bookGround, tile: t}})
			}
		}
	}
	if !u.placing() {
		return nil
	}
	for _, t := range b.free {
		rect := cam.tileRect(t)
		if !rect.In(visible) {
			continue
		}
		target := bookTarget{action: bookTile, tile: t}
		s.mapHits = append(s.mapHits, bookHit{rect, target})
		dim := cam.tile
		overlay := &bookCanvas{img: image.NewRGBA(image.Rect(0, 0, dim, dim))}
		if u.hot == target {
			overlay.art(s.art.shelf(0), dim/4, dim/6, dim/2, dim*2/3)
			overlay.edge(3, 3, dim-6, dim-6, bookMint, bookMint)
		} else {
			overlay.fill(dim/2-1, dim/2-6, 3, 13, bookGold)
			overlay.fill(dim/2-6, dim/2-1, 13, 3, bookGold)
		}
		overlay.edge(1, 1, dim-2, dim-2, bookDark, bookDark)
		overlay.edge(2, 2, dim-4, dim-4, bookGold, bookGold)
		for _, x := range []int{4, dim - 5} {
			for _, y := range []int{4, dim - 5} {
				overlay.stud(x, y)
			}
		}
		if e := d.bookBlit(rect.Min, overlay.img); e != nil {
			return e
		}
	}
	return nil
}

func (d *session) renameCase(r reader) {
	u := &d.book.ui
	u.saveName, u.editing, u.dirty = false, false, true
	u.notice = "Name unchanged."
	if u.snapshot == nil || u.snapshot.cases[u.focus] == nil || d.book.pending != nil {
		return
	}
	w, e := r.worldView()
	if e != nil || w.player != u.snapshot.w.player || w.area != u.snapshot.w.area {
		return
	}
	b, e := r.bookcases(w, d.play.catalog)
	if e != nil || b.cases[u.focus] == nil || b.cases[u.focus].wood != u.snapshot.cases[u.focus].wood {
		return
	}
	sh := b.cases[u.focus]
	name := strings.TrimSpace(u.draft)
	if len(name) > 11 || strings.Contains(name, "#") {
		return
	}
	words, e := r.titleChanges(sh.wood, name)
	if e != nil || changeBookWords(r, d.writeStat, words) != nil {
		return
	}
	sh.wood.title = name
	u.setWorld(b, u.recipes)
	u.notice = ""
}

// Dredmor quick-equips on right click even for the slotless sleeve
// category. Check the live backpack and its back-reference on every floor.
func (d *session) guardBookEquip(r reader, regs *[179]uint32) bool {
	flags, e := r.word(playerSlot + 0x78)
	if e != nil || flags>>24 == 0 {
		return false
	}
	xy, e := r.word(uintptr(regs[49]) + 0x1c)
	if e != nil {
		return false
	}
	var pos [8]byte
	large, e := r.word(0x60364c)
	if e != nil || r(0x5ff088, pos[:]) != nil {
		return false
	}
	index := bookBagHit(int(xy&65535)-int(field(pos[:], 0)), int(xy>>16)-int(field(pos[:], 4)), large != 0)
	if index < 0 {
		return false
	}
	ptr, e := r.word(bookSlot(d.play.player, index))
	if e != nil || !valid(ptr) {
		return false
	}
	it, e := r.bookObject(ptr, d.play.catalog, 0)
	return e == nil && it.fixture() && it.bagIndex(index)
}

// Repaint only shelves south of the player after the entity pass. Keep
// the north row in the floor pass so the hero covers those shelves.
func (d *session) foreground(r reader) error {
	s := &d.book
	b := s.ui.snapshot
	cam, ok := r.bookCamera()
	if !ok {
		return nil
	}
	for _, t := range s.ui.order {
		if t.y <= b.w.y || t.y > b.w.y+2 || t.x < b.w.x-1 || t.x > b.w.x+1 {
			continue
		}
		hot := s.ui.hot.action == bookOpen && s.ui.hot.tile == t && !s.ui.overCase(s.ui.cursor)
		if err := d.bookBlit(cam.tileRect(t).Min.Sub(image.Pt(0, cam.tile)), s.art.stamp(cam.tile, len(b.cases[t].items), hot)); err != nil {
			return err
		}
	}
	return nil
}
