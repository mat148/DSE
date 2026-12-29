package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"slices"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const (
	hudLeft   = 84 // leave the native status icons clear
	hudTop    = 110
	hudWidth  = 228
	hudHeader = 28
	hudRow    = 26
)

func samePages(a, b *panelView) bool {
	if a == nil || b == nil {
		return a == b
	}
	return slices.EqualFunc(a.pages, b.pages, func(x, y panelPage) bool {
		return x.mod == y.mod && x.title == y.title && slices.Equal(x.widgets, y.widgets)
	})
}

// Immutable widget snapshots are the only information taken from Lua.
type hudControls struct {
	view          *panelView
	page          int
	pixels        []byte
	visible, held bool
	pressed       int
	pressView     *panelView
	pressWorld    *panelWorld
}

func (h *hudControls) hide() {
	h.visible = false
	h.pressView = nil
}
func (h *hudControls) update(v *panelView) {
	if h.view == v {
		return
	}
	h.pressView = nil
	h.view = v
	if v == nil {
		h.hide()
		h.pixels = nil
		return
	}
	if h.page >= len(v.pages) {
		h.page = 0
	}
	h.pixels = h.paint()
}
func (h *hudControls) hit(x, y int) int {
	x -= hudLeft
	y -= hudTop
	if !h.visible || x < 0 || x >= hudWidth || y < 0 || y >= len(h.pixels)/(4*hudWidth) {
		return -2
	}
	if y < hudHeader {
		return -1
	}
	return (y - hudHeader) / hudRow
}
func (h *hudControls) mouse(l *panelLink, x, y int, down bool) bool {
	hit := h.hit(x, y)
	if down {
		h.held = hit != -2
		h.pressed = hit
		h.pressView = h.view
		h.pressWorld = l.world.Load()
		return h.held
	}
	if !h.held {
		return false
	}
	h.held = false
	if hit == -2 || hit != h.pressed || h.pressView == nil || h.pressView != l.latest.Load() || h.pressWorld == nil || h.pressWorld != l.world.Load() {
		return true
	}
	if hit < 0 {
		h.page = (h.page + 1) % len(h.view.pages)
		h.pixels = h.paint()
	} else {
		page := h.view.pages[h.page]
		l.press(h.view, page.mod, page.widgets[hit].id)
	}
	return true
}
func (h *hudControls) paint() []byte {
	p := h.view.pages[h.page]
	img := image.NewRGBA(image.Rect(0, 0, hudWidth, hudHeader+len(p.widgets)*hudRow))
	// Emit BGRX in the game's channel order.
	ink := func(c uint32) *image.Uniform {
		return image.NewUniform(color.RGBA{byte(c), byte(c >> 8), byte(c >> 16), 255})
	}
	rect := func(x, y, w, n int, c uint32) {
		draw.Draw(img, image.Rect(x, y, x+w, y+n), ink(c), image.Point{}, draw.Src)
	}
	label := func(x, y, limit int, text string, c uint32) {
		runes := []rune(text)
		if len(runes) > limit {
			runes = append(runes[:limit-3], '.', '.', '.')
		}
		d := font.Drawer{Dst: img, Src: ink(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
		d.DrawString(string(runes))
	}
	const gold = 0xffd287
	const mint = 0x86efcb
	rect(0, 0, hudWidth, img.Rect.Dy(), 0x101c26)
	rect(0, 0, hudWidth, hudHeader, 0x223948)
	rect(0, 0, 4, hudHeader, gold)
	label(12, 18, 21, p.title, gold)
	if len(h.view.pages) > 1 {
		label(166, 18, 8, fmt.Sprintf("%d/%d >", h.page+1, len(h.view.pages)), mint)
	}
	for i, w := range p.widgets {
		y := hudHeader + i*hudRow
		switch w.kind {
		case "button":
			bg, fg := uint32(0x233544), uint32(0x99abb9)
			if w.enabled {
				bg, fg = mint, 0x0e2931
			}
			rect(6, y+2, hudWidth-12, hudRow-4, bg)
			label(12, y+17, 29, w.label, fg)
		case "meter":
			s := fmt.Sprintf("%d/%d", w.value, w.max)
			label(12, y+14, 28-len(s), w.label, 0xf5f7fa)
			label(hudWidth-12-7*len(s), y+14, len(s), s, gold)
			rect(12, y+19, 204, 4, 0x385568)
			rect(12, y+19, int(w.value)*204/int(w.max), 4, gold)
		default:
			label(12, y+17, 29, w.label, 0xe2edf4)
		}
	}
	return img.Pix
}

// SDL surfaces can have padded rows. Check the whole allocation range in
// 64-bit arithmetic before doing address math in the 32-bit game.
func hudLayout(b []byte) (int, uintptr, error) {
	w, h := field(b, 8), field(b, 12)
	pitch := int(uintAt(b, 16) & 0xffff)
	pix := uintAt(b, 20)
	if w < hudLeft+hudWidth || h < hudTop+hudHeader+6*hudRow || w > 8192 || h > 8192 || pitch%4 != 0 || pitch < int(w)*4 || pitch > 32768 || !valid(pix) || uint64(pix)+uint64(pitch)*uint64(h) > 1<<32 {
		return 0, 0, fmt.Errorf("unsupported screen %dx%d, pitch %d", w, h, pitch)
	}
	return pitch, uintptr(pix) + uintptr(hudTop*pitch+hudLeft*4), nil
}
