//go:build events && alpha && 386

package main

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"unsafe"
)

const (
	ink       = 0x1b3442
	slate     = 0x516674
	mute      = 0x667988
	pine      = 0x126953
	lightPine = 0xdaf2e7
	mint      = 0x96e8c9
	amber     = 0xffce7b
	ruby      = 0xa63737
	lightRuby = 0xffeeee
	paper     = 0xf2f5f6
	ruleColor = 0xdce4e7
	white     = 0xffffff
	center    = 0x25 // single line, center on both axes
	right     = 0x26
	middle    = 0x24
	wrap      = 0x10
)

func bgr(color int) uintptr { return uintptr((color&255)<<16 | color&0xff00 | color>>16) }
func (a *manager) font(sz, weight int) uintptr {
	key := sz*1000 + weight
	if h := a.fonts[key]; h != 0 {
		return h
	}
	h, _, _ := gdi.NewProc("CreateFontW").Call(uintptr(-a.px(sz)), 0, 0, 0, uintptr(weight), 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(wide("Segoe UI"))))
	a.fonts[key] = h
	return h
}
func (a *manager) brush(color int) uintptr {
	if h := a.brushes[color]; h != 0 {
		return h
	}
	h, _, _ := gdi.NewProc("CreateSolidBrush").Call(bgr(color))
	a.brushes[color] = h
	return h
}
func (a *manager) release() {
	for _, objects := range []map[int]uintptr{a.brushes, a.fonts} {
		for _, h := range objects {
			delGDI.Call(h)
		}
	}
}
func (a *manager) fill(dc uintptr, rc winRect, color int) {
	user.NewProc("FillRect").Call(dc, uintptr(unsafe.Pointer(&rc)), a.brush(color))
}
func (a *manager) box(dc uintptr, x, y, w, h, color int) { a.fill(dc, a.rect(x, y, w, h), color) }
func (a *manager) panel(dc uintptr, x, y, w, h int) {
	a.box(dc, x, y, w, h, ruleColor)
	a.box(dc, x+1, y+1, w-2, h-2, white)
}
func (a *manager) write(dc uintptr, text string, rc winRect, size, bold, color int, flags uintptr) {
	if text == "" || rc.Right <= rc.Left {
		return
	}
	old, _, _ := chooseGDI.Call(dc, a.font(size, bold))
	gdi.NewProc("SetTextColor").Call(dc, bgr(color))
	gdi.NewProc("SetBkMode").Call(dc, 1)
	drawText.Call(dc, uintptr(unsafe.Pointer(wide(text))), ^uintptr(0), uintptr(unsafe.Pointer(&rc)), flags|0x800|0x8000)
	chooseGDI.Call(dc, old)
}
func (a *manager) label(dc uintptr, text string, x, y, w, h, size, bold, color int, flags uintptr) {
	a.write(dc, text, a.rect(x, y, w, h), size, bold, color, flags)
}
func grantsText(p modPackage) string {
	var names []string
	if len(p.content) > 0 {
		names = append(names, "native game content")
	}
	for _, permission := range p.Permissions {
		names = append(names, map[string]string{objectGrant: "interactive dungeon objects", containerPermission: "portable storage", bookPermission: "craft and store items in the Pocket Dimension", "ui.hud": "in-game HUD", "ui.panel": "floating panel", "ui.hotbar": "spell bar", "player.gold": "gold", "player.health": "healing", "player.shield": "shields", "player.mana": "mana", "monster.pursuit": "monster pursuit", visionPermission: "sight direction", peacePermission: "peaceful starts", "monster.guard": "monster guards", "monster.health": "monster HP", "inventory.stack": "food stacks", "spell.tile": "floor spells", "spell.target": "targeted spells", "spell.self": "self spells", "item.drop": "item drops"}[permission])
	}
	if len(names) == 0 {
		return "Events and private mod data only"
	}
	return "Can change " + strings.Join(names, ", ")
}
func (a *manager) paint(dc uintptr) {
	a.box(dc, 0, 0, guiWidth, guiHeight, paper)
	a.box(dc, 0, 0, guiWidth, 86, ink)
	// Original stair mark.
	a.box(dc, 24, 20, 46, 46, pine)
	for i := 0; i < 3; i++ {
		a.box(dc, 32+i*10, 50-i*10, 9, 8, amber)
	}
	a.label(dc, "Dredmor Script Extender", 86, 12, 450, 36, 26, 700, white, middle)
	a.label(dc, platformLabel(), 88, 48, 410, 22, 12, 600, mint, middle)
	n, b := a.lib.active()
	status := "Ready to connect"
	color := white
	switch {
	case a.stopping:
		status = "Disconnecting..."
		color = amber
	case a.active && a.status.character != "":
		status = "Connected  /  " + a.status.character
		color = mint
	case a.active && a.status.monsterReady:
		status = "Monster rules ready"
		color = mint
	case a.active:
		status = "Waiting for a character"
		color = amber
	case a.preview != nil:
		status = "Previewing mods"
	case a.problem:
		status = "Needs attention"
		color = amber
	case n == 0:
		status = "Choose a mod"
	}
	a.label(dc, status, 505, 16, 425, 27, 18, 600, color, right)
	a.drawVersion(dc, "", alphaVersion, 754, 44, mint)
	if a.active && a.status.stats != "" {
		a.label(dc, a.status.stats, 360, 45, 348, 25, 13, 400, white, right)
	}
	a.panel(dc, 22, 106, 321, 324)
	a.label(dc, "My Mods", 40, 115, 159, 40, 21, 700, ink, middle)
	count := fmt.Sprintf("%d enabled", n)
	if b > 0 {
		count += fmt.Sprintf("  /  %d blocked", b)
	}
	a.label(dc, count, 145, 116, 177, 40, 14, 600, slate, right)
	a.box(dc, 23, 160, 319, 1, ruleColor)
	if len(a.lib.entries) == 0 {
		a.label(dc, "Choose Add ZIP to install a mod.", 43, 184, 264, 100, 16, 400, slate, wrap)
	}
	a.box(dc, 23, 372, 319, 1, ruleColor)
	a.panel(dc, 362, 106, 572, 240)
	if entry, ok := a.selected(); ok {
		p := entry.pkg
		title, version, desc, perms := p.Name, "v"+p.Version, p.Description, grantsText(p)
		if len(perms) > 80 {
			perms = fmt.Sprintf("%d permissions. See Details for the full list.", len(p.Permissions))
		}
		if desc == "" {
			desc = entry.file
		}
		if !entry.valid() {
			title = entry.file
			version = "Blocked"
			desc = entry.problem
			perms = "Check the mod files and refresh."
		}
		if !a.lib.preview && len(p.content) > 0 && entry.valid() {
			perms = "Native content • Start with Launch game."
		} else if a.lib.review(a.index) {
			perms = "Changed since approval. Review before enabling."
		}
		a.label(dc, title, 382, 118, 309, 34, 22, 700, ink, middle)
		if entry.valid() {
			a.drawVersion(dc, p.ID, p.Version, 738, 121, slate)
			a.label(dc, "By "+p.Author, 382, 151, 528, 24, 14, 600, pine, middle)
		} else {
			a.label(dc, version, 730, 119, 180, 32, 14, 600, ruby, right)
		}
		descHeight := 84
		if entry.hasPeaceChoice() {
			descHeight = 54
		}
		a.label(dc, desc, 382, 183, 528, descHeight, 16, 400, slate, wrap)
		a.label(dc, perms, 382, 268, 274, 59, 14, 600, pine, wrap)
	} else {
		a.label(dc, "Select a mod to see its details.", 382, 121, 504, 46, 19, 600, slate, middle)
	}
	a.panel(dc, 362, 362, 572, 68)
	a.label(dc, "Save recovery", 382, 380, 274, 33, 16, 600, ink, middle)
	info := "Start DSE, then launch Dredmor or load a test character."
	if e, ok := a.selected(); ok && e.hasPeaceChoice() && a.lib.choices.selected(e) {
		info = "Start DSE before creating a character. Existing monsters keep their disposition."
	}
	if n == 0 {
		info = "Enable a mod to start a game session."
	}
	if len(a.lib.entries) == 0 {
		info = "Use Add ZIP to install your first mod. Review permissions before enabling it."
	}
	if a.active {
		info = "Keep DSE open during play. Stop before changing mods."
	}
	if s := a.git.checks[""]; s.summary == "Update available" && !a.active {
		info = "DSE " + s.available + " available on GitHub. Installed " + alphaVersion + "."
	}
	if e, ok := a.selected(); ok && !a.lib.preview && len(e.pkg.content) > 0 && !a.active {
		info = "Experimental native content. Close Dredmor, then use Launch game with the same mods each time."
	}
	tone := slate
	if a.notice != "" {
		info = a.notice
	}
	if a.problem {
		tone = ruby
	}
	a.label(dc, info, 23, 432, 908, 33, 15, 500, tone, middle)
}
func shrink(r winRect, n int32) winRect {
	return winRect{r.Left + n, r.Top + n, r.Right - n, r.Bottom - n}
}
func (a *manager) draw(item drawItem) {
	dc, rc := item.DC, item.Rect
	if item.ID == uiList {
		if int32(item.Index) < 0 || int(item.Index) >= len(a.lib.entries) {
			a.fill(dc, rc, white)
			return
		}
		entry := a.lib.entries[item.Index]
		bg, fg := white, ink
		if item.State&1 != 0 {
			bg = 0xe3f0ed
		}
		a.fill(dc, rc, bg)
		if item.State&1 != 0 {
			a.fill(dc, winRect{rc.Left, rc.Top, rc.Left + a.px(3), rc.Bottom}, pine)
		}
		label := entry.pkg.Name
		badge, bc, tc := "Off", paper, mute
		if a.lib.choices.selected(entry) {
			badge, bc, tc = "On", lightPine, pine
		}
		if check, ok := a.git.checks[entry.pkg.ID]; ok && check.installed == entry.pkg.Version && check.summary == "Update available" {
			label = "↑ " + label
		}
		if !entry.valid() {
			badge, bc, tc, label = "Error", lightRuby, ruby, entry.file
			fg = ruby
		} else if !a.lib.preview && len(entry.pkg.content) > 0 && !a.lib.choices.selected(entry) {
			badge, bc, tc = "Native", 0xffefcc, 0x795322
		} else if a.lib.review(int(item.Index)) {
			badge, bc, tc = "Review", 0xffefcc, 0x795322
		}
		x := rc.Right - a.px(72)
		mid := (rc.Top + rc.Bottom) / 2
		a.write(dc, label, winRect{rc.Left + a.px(18), rc.Top, x - a.px(5), rc.Bottom}, 16, 500, fg, middle)
		tag := winRect{x, mid - a.px(11), rc.Right - a.px(12), mid + a.px(11)}
		a.fill(dc, tag, bc)
		a.write(dc, badge, tag, 13, 600, tc, center)
	} else {
		bg, fg, edge := white, ink, 0xc7d4d8
		label := a.titles[uintptr(item.ID)]
		if item.ID == uiStart {
			bg, fg, edge = pine, white, pine
			if a.active {
				bg, edge = ruby, ruby
			}
		} else if item.ID == uiToggle {
			bg, fg, edge = lightPine, pine, 0xb8dfd4
		}
		if item.State&1 != 0 {
			bg, fg, edge = slate, white, slate
		}
		if item.State&4 != 0 {
			bg, fg, edge = paper, 0x84939b, ruleColor
		}
		a.fill(dc, rc, edge)
		a.fill(dc, shrink(rc, max(1, a.px(1))), bg)
		if item.ID == uiCheck || item.ID == uiModCheck {
			if a.git.result != nil && a.git.pending == uintptr(item.ID) {
				label = "×"
			} else {
				label = "↻"
			}
			a.write(dc, label, rc, 23, 600, fg, center)
		} else {
			a.write(dc, label, rc, 15, 600, fg, center)
		}
	}
	if item.State&0x10 != 0 {
		focus := shrink(rc, a.px(4))
		user.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&focus)))
	}
}

func platformLabel() string {
	if slices.Contains(os.Args, "--crossover") || os.Getenv("CX_BOTTLE") != "" {
		return "MAC  ·  CROSSOVER"
	}
	return "WINDOWS"
}

func (a *manager) drawVersion(dc uintptr, id, version string, x, y, color int) {
	if a.git.warning(id, version) != "" {
		color = 0xc55300
		if id == "" {
			color = 0xffaa53
		}
		for i := 0; i < 16; i++ {
			a.box(dc, x+11-i/2, y+7+i, 2+i, 1, color)
		}
		a.box(dc, x+11, y+12, 2, 5, white)
		a.box(dc, x+11, y+19, 2, 2, white)
	}
	a.label(dc, "v"+version, x+24, y, 115, 30, 15, 600, color, right)
}
