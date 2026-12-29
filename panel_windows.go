//go:build events && alpha && 386

package main

import (
	"fmt"
	"syscall"
	"unsafe"
)

// A companion popup, deliberately independent of the renderer and process.
// Only previews belong to the manager. A live panel is visible exclusively
// over the connected SDL window. Mouse clicks never activate the popup.
const panelWidth = 272
const panelBar = 39

type panelWindow struct {
	corner                        int
	win                           uintptr
	link                          *panelLink
	view                          *panelView
	page                          int
	drawn                         winRect
	shown, hidden, folded, failed bool
	pressed                       string
}

func (a *manager) startPreview(pkgs []modPackage, press *panelClick) {
	a.preview = make(chan previewResult, 1)
	done := a.preview
	a.update()
	if press == nil {
		a.addLine("Preview only. Loading enabled mods with sample data.")
	}
	history := a.sample.history
	go func() { done <- continuePreview(pkgs, history, press) }()
}
func (a *manager) dismissPreview() {
	a.sample = previewResult{}
	if !a.active {
		a.hidePanel()
	}
}
func (a *manager) createPanel() error {
	cur, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	class := winClass{Procedure: syscall.NewCallback(a.panelProc), Name: wide("DSEModPanel022"), Instance: a.module, Cursor: cur}
	class.Size = uint32(unsafe.Sizeof(class))
	if ok, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class))); ok == 0 {
		return err
	}
	w, _, err := user.NewProc("CreateWindowExW").Call(0x08000080, uintptr(unsafe.Pointer(class.Name)), uintptr(unsafe.Pointer(wide("DSE mod panel"))), 0x80000000, 0, 0, 0, 0, 0, 0, a.module, 0)
	if w == 0 {
		return err
	}
	a.hud.win = w
	return nil
}
func (a *manager) destroyPanel() {
	if a.hud.win != 0 {
		user.NewProc("DestroyWindow").Call(a.hud.win)
		user.NewProc("UnregisterClassW").Call(uintptr(unsafe.Pointer(wide("DSEModPanel022"))), a.module)
		a.hud.win = 0
	}
}
func (a *manager) hidePanel() {
	h := &a.hud
	if h.shown && h.win != 0 {
		visible(h.win, false)
	}
	h.pressed = ""
	h.shown = false
}
func (a *manager) panelAnchor(front uintptr, link *panelLink, height int) (winRect, bool) {
	var client winRect
	var pt winPoint
	var empty winRect
	if front == 0 || (front == a.win) != (link == nil) {
		return empty, false
	}
	if iconic, _, _ := user.NewProc("IsIconic").Call(front); iconic != 0 {
		return empty, false
	}
	if visible, _, _ := user.NewProc("IsWindowVisible").Call(front); visible == 0 {
		return empty, false
	}
	if ok, _, _ := user.NewProc("GetClientRect").Call(front, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return empty, false
	}
	if front == a.win {
		// A preview has no game session and uses sample data.
		pt = winPoint{a.px(46), a.px(176)}
	} else {
		if link == nil || link.pid == 0 {
			return empty, false
		}
		var pid uint32
		user.NewProc("GetWindowThreadProcessId").Call(front, uintptr(unsafe.Pointer(&pid)))
		if link.pid != pid {
			return empty, false
		}
		var name [64]uint16
		user.NewProc("GetClassNameW").Call(front, uintptr(unsafe.Pointer(&name[0])), uintptr(len(name)))
		if syscall.UTF16ToString(name[:]) != "SDL_app" {
			return empty, false
		}
		pt = winPoint{a.px(14), a.px(14)}
		if a.hud.corner == 1 || a.hud.corner == 2 {
			pt.X = client.Right - a.px(panelWidth+14)
		}
		if a.hud.corner == 2 || a.hud.corner == 3 {
			pt.Y = max(a.px(14), client.Bottom-a.px(height+108))
		}
	}
	w, h := a.px(panelWidth), a.px(height)
	if pt.X < 0 || pt.Y < 0 || pt.X+w > client.Right || pt.Y+h > client.Bottom {
		return empty, false
	}
	if ok, _, _ := user.NewProc("ClientToScreen").Call(front, uintptr(unsafe.Pointer(&pt))); ok == 0 {
		return empty, false
	}
	return winRect{pt.X, pt.Y, pt.X + w, pt.Y + h}, true
}
func widgetHeight(w widget) int {
	switch w.kind {
	case "meter":
		return 43
	case "button":
		return 39
	}
	return 26
}
func (h *panelWindow) height() int {
	n := panelBar
	if !h.folded && h.view != nil {
		n += 16
		for _, w := range h.view.pages[h.page].widgets {
			n += widgetHeight(w)
		}
	}
	return n
}
func (a *manager) syncPanel() {
	front, _, _ := user.NewProc("GetForegroundWindow").Call()
	a.placePanel(front)
}
func (a *manager) placePanel(front uintptr) {
	h := &a.hud
	link := a.status.panels
	var view *panelView
	if a.active && !a.stopping && link != nil && link.world.Load() != nil {
		view = link.latest.Load()
	} else if !a.active {
		view = a.sample.view
	}
	if h.link != link {
		h.link, h.page, h.folded, h.pressed = link, 0, false, ""
	}
	if h.failed || a.closing || view == nil || (h.hidden && link != nil) {
		a.hidePanel()
		h.view = nil
		return
	}
	changed := view != h.view
	if changed {
		if h.view != nil {
			id := h.view.pages[h.page].mod
			h.page = 0
			for i, p := range view.pages {
				if p.mod == id {
					h.page = i
					break
				}
			}
		} else {
			h.page = 0
		}
		h.view = view
		h.pressed = ""
	}
	rect, ok := a.panelAnchor(front, link, h.height())
	if !ok {
		a.hidePanel()
		return
	}
	if h.win == 0 {
		if err := a.createPanel(); err != nil {
			h.failed = true
			a.addLine("Could not display mod panels. " + err.Error())
			return
		}
	}
	if !h.shown || rect != h.drawn {
		// HWND_TOPMOST, SWP_NOACTIVATE | SWP_SHOWWINDOW.
		ok, _, _ := user.NewProc("SetWindowPos").Call(h.win, ^uintptr(0), uintptr(rect.Left), uintptr(rect.Top), uintptr(rect.Right-rect.Left), uintptr(rect.Bottom-rect.Top), 0x50)
		if ok == 0 {
			a.hidePanel()
			return
		}
		h.drawn, h.shown = rect, true
		changed = true
	}
	if changed {
		refresh(h.win)
	}
}

func (a *manager) panelHit(x, y int32) string {
	h := &a.hud
	if h.view == nil || x < 0 || y < 0 || x >= a.px(panelWidth) {
		return ""
	}
	if y < a.px(panelBar) {
		if x >= a.px(panelWidth-38) {
			return "@toggle"
		}
		if h.link != nil && x >= a.px(panelWidth-90) {
			return "@move"
		}
		if len(h.view.pages) > 1 {
			return "@next"
		}
		if h.link != nil {
			return "@toggle"
		}
	}
	if h.folded {
		return ""
	}
	top := panelBar + 8
	for _, w := range h.view.pages[h.page].widgets {
		bottom := top + widgetHeight(w)
		if w.kind == "button" && w.enabled && y >= a.px(top+2) && y < a.px(bottom-3) && x >= a.px(12) && x < a.px(panelWidth-12) {
			return w.id
		}
		top = bottom
	}
	return ""
}
func (a *manager) clickPanel(key string) {
	h := &a.hud
	if h.view == nil || key == "" {
		return
	}
	page := h.view.pages[h.page]
	switch key {
	case "@toggle":
		if h.link == nil {
			a.dismissPreview()
			return
		}
		h.folded = !h.folded
	case "@move":
		h.corner = (h.corner + 1) % 4
	case "@next":
		h.page = (h.page + 1) % len(h.view.pages)
	default:
		if !h.view.clickable(page.mod, key) {
			return
		}
		if h.link == nil {
			if a.preview == nil && !a.active && a.sample.view == h.view {
				a.startPreview(a.sample.pkgs, &panelClick{mod: page.mod, id: key})
			}
		} else if h.link == a.status.panels && !a.stopping && a.active {
			h.link.press(h.view, page.mod, key)
		}
	}
	a.syncPanel()
	refresh(h.win)
}
func (a *manager) panelProc(hwnd, code, w, l uintptr) uintptr {
	switch code {
	case 0x21:
		return 3 // MA_NOACTIVATE
	case 0x14:
		return 1
	case 0x10:
		a.hidePanel()
		return 0
	case 0x201, 0x202:
		hit := a.panelHit(int32(int16(l)), int32(int16(l>>16)))
		if code == 0x201 {
			a.hud.pressed = hit
			if hit != "" {
				user.NewProc("SetCapture").Call(hwnd)
			}
		} else {
			prev := a.hud.pressed
			a.hud.pressed = ""
			user.NewProc("ReleaseCapture").Call()
			if hit != "" && hit == prev {
				a.clickPanel(hit)
			}
		}
		refresh(hwnd)
		return 0
	case 0x215:
		a.hud.pressed = ""
		refresh(hwnd)
		return 0
	case 0xf:
		var ps paintInfo
		dc, _, _ := user.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if dc != 0 && a.hud.view != nil {
			a.renderPanel(dc)
		}
		user.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	}
	ret, _, _ := user.NewProc("DefWindowProcW").Call(hwnd, code, w, l)
	return ret
}
func (a *manager) renderPanel(dc uintptr) {
	w, h := uintptr(a.px(panelWidth)), uintptr(a.px(a.hud.height()))
	buf, _, _ := gdi.NewProc("CreateCompatibleDC").Call(dc)
	if buf == 0 {
		a.paintPanel(dc)
		return
	}
	defer gdi.NewProc("DeleteDC").Call(buf)
	bitmap, _, _ := gdi.NewProc("CreateCompatibleBitmap").Call(dc, w, h)
	if bitmap == 0 {
		a.paintPanel(dc)
		return
	}
	defer delGDI.Call(bitmap)
	previous, _, _ := chooseGDI.Call(buf, bitmap)
	defer chooseGDI.Call(buf, previous)
	a.paintPanel(buf)
	gdi.NewProc("BitBlt").Call(dc, 0, 0, w, h, buf, 0, 0, 0x00cc0020)
}
func (a *manager) paintPanel(dc uintptr) {
	h := &a.hud
	p := h.view.pages[h.page]
	const base = 0x142733
	const pale = 0xd6e5e9
	const edge = 0x395561
	const raised = 0x244351
	a.box(dc, 0, 0, panelWidth, h.height(), edge)
	a.box(dc, 1, 1, panelWidth-2, h.height()-2, base)
	a.box(dc, 1, 1, panelWidth-2, panelBar-2, ink)
	a.box(dc, 1, 1, 4, panelBar-2, amber)
	name := p.title
	mark := "–"
	if h.folded {
		mark = "+"
	}
	if h.link == nil {
		name = "Preview  /  " + name
		mark = "×"
	}
	limit := panelWidth - 40
	if h.link != nil {
		limit -= 50
		a.label(dc, "Move", limit, 0, 50, panelBar, 13, 600, mint, center)
	}
	if len(h.view.pages) > 1 {
		limit -= 56
		a.label(dc, fmt.Sprintf("%d/%d  ›", h.page+1, len(h.view.pages)), limit, 0, 53, panelBar, 13, 600, mint, center)
	}
	width := limit - 16
	a.label(dc, name, 14, 0, width, panelBar, 16, 700, white, middle)
	a.label(dc, mark, panelWidth-37, 0, 36, panelBar, 22, 400, pale, center)
	if h.folded {
		return
	}
	y := panelBar + 8
	for _, w := range p.widgets {
		height := widgetHeight(w)
		switch w.kind {
		case "text":
			a.label(dc, w.label, 14, y, panelWidth-28, height, 14, 400, pale, middle)
		case "meter":
			value := fmt.Sprintf("%d / %d", w.value, w.max)
			n := max(62, 9*len(value))
			a.label(dc, w.label, 14, y, panelWidth-32-n, 23, 15, 600, white, middle)
			a.label(dc, value, panelWidth-14-n, y, n, 23, 14, 700, amber, right)
			a.box(dc, 14, y+27, panelWidth-28, 6, edge)
			fill := int(int64(panelWidth-28) * int64(w.value) / int64(w.max))
			if fill > 0 {
				a.box(dc, 14, y+27, fill, 6, amber)
			}
		case "button":
			color, text := mint, base
			if !w.enabled {
				color, text = raised, 0x9bb1ba
			} else if h.pressed == w.id {
				color = 0x53cda3
			}
			a.box(dc, 12, y+2, panelWidth-24, height-5, color)
			if w.spell != nil {
				a.previewGlyph(dc, y+3, *w.spell)
				a.label(dc, w.label, 54, y+2, panelWidth-72, height-5, 15, 600, text, middle)
			} else {
				a.label(dc, w.label, 20, y+2, panelWidth-40, height-5, 15, 600, text, center)
			}
		}
		y += height
	}
}

func (a *manager) previewGlyph(dc uintptr, y int, power ability) {
	var b [32 * 32 * 4]byte
	power.raster(b[:], 32)
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+2] = b[i+2], b[i]
	}
	info := [10]int32{40, 32, -32, 1 | 32<<16}
	size := uintptr(a.px(32))
	gdi.NewProc("StretchDIBits").Call(dc, uintptr(a.px(13)), uintptr(a.px(y)), size, size, 0, 0, 32, 32, uintptr(unsafe.Pointer(&b[0])), uintptr(unsafe.Pointer(&info[0])), 0, 0xcc0020)
}
