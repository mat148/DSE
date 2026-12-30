package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"regexp"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

type containerSkin struct {
	panel               image.Image
	sort                [3]image.Image
	closeIdle, closeHot image.Image
	metal               [3]*image.RGBA
}

func containerPNG(root *os.Root, file string, w, h int) image.Image {
	data, err := readLimited(root, "ui/"+file+".png", 512<<10)
	if err != nil {
		return nil
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != w || cfg.Height != h {
		return nil
	}
	pic, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	return pic
}

var localStorageSprite = regexp.MustCompile(`^dungeon/[a-zA-Z0-9_-]+\.spr$`)

func (b *storageRule) appearance(p modPackage, panel, sprite string) bool {
	if sprite != "" && !localStorageSprite.MatchString(sprite) {
		for _, f := range p.content {
			if f.name == sprite && safeAsset.MatchString(sprite) {
				cfg, e := png.DecodeConfig(bytes.NewReader(f.data))
				if e != nil || cfg.Width != 32 || cfg.Height != 64 {
					return false
				}
				b.artwork = f.data
			}
		}
		if len(b.artwork) == 0 {
			return false
		}
	}
	b.sprite = sprite
	b.panelPath = panel
	if panel == "" {
		return true
	}
	for _, f := range p.content {
		if f.name == panel && safeAsset.MatchString(panel) {
			cfg, e := png.DecodeConfig(bytes.NewReader(f.data))
			if e != nil || cfg.Width != containerWidth || cfg.Height != containerHeight {
				return false
			}
			b.panel = f.data
			return true
		}
	}
	return false
}
func loadContainerSkin(root *os.Root, panelPNG []byte) containerSkin {
	var skin containerSkin
	if pic, err := png.Decode(bytes.NewReader(panelPNG)); err == nil && pic.Bounds() == image.Rect(0, 0, containerWidth, containerHeight) {
		skin.panel = pic
	}
	if root == nil {
		return skin
	}
	skin.closeIdle = containerPNG(root, "button_xclose0", 20, 20)
	skin.closeHot = containerPNG(root, "button_xclose1", 20, 20)
	for i, file := range []string{"inventory_sort0", "inventory_sort1", "inventory_sort2"} {
		skin.sort[i] = containerPNG(root, "gameplay/"+file, 52, 22)
	}
	return skin
}

func (c *storageCanvas) containerPanel() {
	c.target(0, 0, containerWidth, containerHeight, storageTarget{action: storageInside})
	c.target(6, 2, 292, 49, storageTarget{action: storageDrag})
	if c.skin.panel == nil {
		c.frame()
	} else {
		// Keep the recesses opaque when dragged over a bright floor or another container.
		c.fill(24, 51, 272, 204, 0x160d07)
		c.art(c.skin.panel, 0, 0, containerWidth, containerHeight)
	}
	if c.skin.closeIdle == nil {
		c.button(298, 0, 22, 22, "X", true, false, storageClose)
		return
	}
	pic := c.skin.closeIdle
	if c.target(298, 0, 22, 22, storageTarget{action: storageClose}) && c.skin.closeHot != nil {
		pic = c.skin.closeHot
	}
	c.art(pic, 298, 0, 20, 20)
}

func (b storageButton) footerButton() bool {
	return b == storageSort || b == storageRename || b == storagePickup
}

func (c *storageCanvas) containerText(x, y int, s string, face font.Face, col uint32, shadow bool) {
	box, _ := font.BoundString(face, s)
	x -= (box.Min.X + box.Max.X).Round() / 2
	y -= (box.Min.Y + box.Max.Y).Round() / 2
	t := font.Drawer{Dst: c.img, Face: face}
	if shadow {
		t.Src = storageInk(0x0c0602)
		t.Dot = fixed.P(x+1, y+1)
		t.DrawString(s)
	}
	t.Src = storageInk(col)
	t.Dot = fixed.P(x, y)
	t.DrawString(s)
}

func (c *storageCanvas) containerButton(x, w int, label string, action storageButton, enabled bool, pressed storageButton) {
	const y = 268
	c.fill(x-3, y-3, w+7, 30, 0x1a0c04)
	c.fill(x-4, y-4, w+8, 30, 0x27150b)
	c.fill(x-3, y-3, w+6, 28, 0xa07343)
	c.fill(x-2, y-2, w+4, 26, 0x573b20)
	c.fill(x-1, y-1, w+2, 24, 0x231306)
	if c.skin.sort[0] == nil {
		c.button(x, y, w, 22, label, enabled, false, action)
		return
	}
	state := 0
	if c.target(x, y, w, 22, storageTarget{action: action}) && enabled {
		state = 1
		if pressed == action {
			state = 2
		}
	}
	pic := c.skin.sort[state]
	if pic == nil {
		pic = c.skin.sort[0]
	}
	if action == storageSort {
		c.art(pic, x, y, w, 22)
		return
	}
	if c.skin.metal[state] == nil {
		c.skin.metal[state] = blankContainerButton(pic)
	}
	face := c.skin.metal[state]
	// Keep the bevels at their original width and stretch the face only once.
	xdraw.Draw(c.img, image.Rect(x, y, x+5, y+22), face, image.Point{}, xdraw.Src)
	xdraw.BiLinear.Scale(c.img, image.Rect(x+5, y, x+w-5, y+22), face, image.Rect(5, 0, 47, 22), xdraw.Src, nil)
	xdraw.Draw(c.img, image.Rect(x+w-5, y, x+w, y+22), face, image.Pt(47, 0), xdraw.Src)
	dy := 0
	if action == storagePickup {
		dy = 1
	}
	ink := uint32(0x16100b)
	if !enabled {
		ink = 0x655e57
	}
	c.containerText(x+w/2, y+11+dy, label, c.footer, ink, false)
}

func (c *storageCanvas) containerSlot(i int, it storageItem, holding bool) {
	const size = 34
	x, y := 25+i%8*size, 52+i/8*size
	if c.skin.panel == nil {
		c.fill(x, y, size, size, 0x1c1411)
		c.edge(x-1, y-1, size+1, size+1, 0x756c66, 0x756c66)
	}
	hot := c.target(x, y, size, size, storageTarget{action: storageCellButton, index: i})
	if hot && (holding || it.ptr != 0) {
		c.edge(x, y, 32, 32, storageGold, storageGold)
	}
	if it.ptr != 0 {
		c.slotContents(x, y, size, it)
	}
}

// Remove the native lettering while retaining the full top and bottom
// highlights. The pressed sprite shifts its lettering down by one pixel.
// Interpolate between clear rows with a gradual change in brightness.
func blankContainerButton(pic image.Image) *image.RGBA {
	face := image.NewRGBA(pic.Bounds())
	xdraw.Draw(face, face.Bounds(), pic, image.Point{}, xdraw.Src)
	const top, bottom = 4, 18
	for x := 6; x < 47; x++ {
		a, b := face.RGBAAt(x, top), face.RGBAAt(x, bottom)
		for y := top + 1; y < bottom; y++ {
			t := float64(y-top) / (bottom - top)
			t = t * t * (3 - 2*t)
			blend := func(l, r uint8) uint8 { return uint8(float64(l)*(1-t) + float64(r)*t + 0.5) }
			face.SetRGBA(x, y, color.RGBA{blend(a.R, b.R), blend(a.G, b.G), blend(a.B, b.B), 255})
		}
	}
	return face
}
