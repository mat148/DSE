package main

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// These original sprites and the short-lived item images belong to the
// renderer. A mod has no filename, pixel buffer or drawing code in the game.
type storageArt struct {
	artwork                    []byte
	panel                      []byte
	sprite                     string
	skin                       containerSkin
	furniture                  map[[3]int]*image.RGBA
	text, title, small, footer font.Face
	icons                      map[uint32]image.Image
	frames                     [4]*image.RGBA
}

func (a *storageArt) init(dir string) {
	a.text, a.title, a.small = basicfont.Face7x13, basicfont.Face7x13, basicfont.Face7x13
	a.footer = a.text
	for i := range a.frames {
		a.frames[i] = drawContainer(i)
	}
	if pic, e := png.Decode(bytes.NewReader(a.artwork)); e == nil && pic.Bounds() == image.Rect(0, 0, 32, 64) {
		img := image.NewRGBA(pic.Bounds())
		draw.Draw(img, img.Bounds(), pic, image.Point{}, draw.Src)
		for i := range a.frames {
			a.frames[i] = img
		}
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		a.skin = loadContainerSkin(nil, a.panel)
		return
	}
	defer root.Close()
	a.skin = loadContainerSkin(root, a.panel)
	// Reference the local game installation only. Never package its art.
	if localStorageSprite.MatchString(a.sprite) {
		if data, err := readLimited(root, a.sprite, 65536); err == nil {
			for i := range a.frames {
				if img := localStorageFrame(data, i); img != nil {
					a.frames[i] = img
				}
			}
		}
	}
	// Use the player's local typefaces if present. The portable package
	// includes neither the game fonts nor the item art.
	face := func(name string, size float64) font.Face {
		if data, e := readLimited(root, "fonts/"+name+".ttf", 256<<10); e == nil {
			if f, e := opentype.Parse(data); e == nil {
				if v, e := opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingFull}); e == nil {
					return v
				}
			}
		}
		return basicfont.Face7x13
	}
	a.footer = face("Austin", 16)
	a.text, a.title, a.small = face("Austin", 17), face("Austin", 23), face("UrsulaLight", 14)
}

type storageCanvas struct {
	*storageArt
	img  *image.RGBA
	hot  storageTarget
	hits []storageHit
}

func storageInk(c uint32) *image.Uniform {
	return image.NewUniform(color.RGBA{byte(c >> 16), byte(c >> 8), byte(c), 255})
}
func (c *storageCanvas) fill(x, y, w, h int, col uint32) {
	draw.Draw(c.img, image.Rect(x, y, x+w, y+h), storageInk(col), image.Point{}, draw.Src)
}
func (c *storageCanvas) edge(x, y, w, h int, light, dark uint32) {
	c.fill(x, y, w, 1, light)
	c.fill(x, y+1, 1, h-1, light)
	c.fill(x+1, y+h-1, w-1, 1, dark)
	c.fill(x+w-1, y, 1, h-1, dark)
}
func (c *storageCanvas) art(pic image.Image, x, y, w, h int) {
	xdraw.NearestNeighbor.Scale(c.img, image.Rect(x, y, x+w, y+h), pic, pic.Bounds(), draw.Over, nil)
}
func (c *storageCanvas) target(x, y, w, h int, t storageTarget) bool {
	c.hits = append(c.hits, storageHit{image.Rect(x, y, x+w, y+h), t})
	return t == c.hot
}

const (
	storageGold  = 0xffd782
	storagePale  = 0xffefd3
	storageMint  = 0x99e1c1
	storageDark  = 0x130f11
	storageBrass = 0xb68247
)

func (c *storageCanvas) label(x, y, w int, s string, face font.Face, ink uint32, align int) {
	if s == "" || w <= 0 {
		return
	}
	d := font.Drawer{Dst: c.img, Face: face}
	if d.MeasureString(s).Ceil() > w {
		dots := d.MeasureString("...").Ceil()
		for i := range s {
			if d.MeasureString(s[:i]).Ceil()+dots > w {
				r := []rune(s[:i])
				s = string(r[:max(0, len(r)-1)]) + "..."
				break
			}
		}
	}
	if align != 0 {
		gap := w - d.MeasureString(s).Ceil()
		if align > 0 {
			x += gap
		} else {
			x += gap / 2
		}
	}
	d.Dot, d.Src = fixed.P(x+1, y+1), storageInk(0x0c0807)
	d.DrawString(s)
	d.Dot, d.Src = fixed.P(x, y), storageInk(ink)
	d.DrawString(s)
}

func (c *storageCanvas) stud(x, y int) {
	c.fill(x-3, y-1, 7, 3, storageDark)
	c.fill(x-1, y-3, 3, 7, storageDark)
	c.fill(x-2, y-2, 5, 5, 0x794e2a)
	c.fill(x-1, y-2, 3, 4, 0xd8993c)
	c.fill(x-1, y-2, 2, 2, 0xffec9a)
}

// Neutral fallback when a package provides no usable world sprite.
func drawContainer(load int) *image.RGBA {
	c := &storageCanvas{img: image.NewRGBA(image.Rect(0, 0, 32, 64))}
	c.fill(2, 34, 28, 28, 0x442f20)
	c.edge(2, 34, 28, 28, 0xcd9956, 0x221712)
	c.fill(3, 42, 26, 2, 0x231910)
	c.fill(14, 40, 4, 6, 0xedba5d)
	for i := 0; i < load; i++ {
		c.fill(6+i*7, 55, 5, 2, 0xd3b179)
	}
	return c.img
}

func (a *storageArt) frameForLoad(n int) *image.RGBA {
	return a.frames[min(3, (n+15)/16)]
}

// Read only the first 32x32 sprite of a validated item. If the layout
// differs, show a text fallback instead of guessing the format.
func (r reader) storageIcon(sprite uint32) image.Image {
	if !valid(sprite) {
		return nil
	}
	at, e := r.word(uintptr(sprite) + 0x320)
	if e != nil || !valid(at) {
		return nil
	}
	p, e := r.word(uintptr(at))
	var h, f [32]byte
	if e != nil || !valid(p) || r(uintptr(p), h[:]) != nil || uintAt(h[:], 8) != 32 || uintAt(h[:], 12) != 32 || uintAt(h[:], 16)&65535 != 128 {
		return nil
	}
	format, pixels := uintAt(h[:], 4), uintAt(h[:], 20)
	if !valid(format) || !valid(pixels) || r(uintptr(format), f[:]) != nil || f[4] != 32 || f[5] != 4 || uintAt(f[:], 16) != 255 || uintAt(f[:], 20) != 0xff00 || uintAt(f[:], 24) != 0xff0000 || uintAt(f[:], 28) != 0xff000000 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	if r(uintptr(pixels), img.Pix) != nil {
		return nil
	}
	return img
}

func (a *storageArt) loadIcons(b *storageWorld, r reader) {
	a.icons = map[uint32]image.Image{}
	add := func(it storageItem) {
		if it.ptr == 0 || !it.canUse() && it.name == "" {
			return
		}
		if _, ok := a.icons[it.sprite]; !ok {
			a.icons[it.sprite] = r.storageIcon(it.sprite)
		}
	}
	for _, s := range b.containers {
		for _, it := range s.items {
			add(it)
		}
	}
}

func (c *storageCanvas) slotContents(x, y, d int, it storageItem) {
	if pic := c.icons[it.sprite]; pic != nil {
		c.art(pic, x+(d-32)/2, y+(d-32)/2, 32, 32)
	} else {
		c.label(x+2, y+d/2+4, d-4, fmt.Sprintf("%.2s", it.name), c.text, storagePale, -1)
	}
	if it.Count > 1 {
		s := fmt.Sprint(it.Count)
		w := min(d-2, font.MeasureString(c.small, s).Ceil()+3)
		c.fill(x+d-w-1, y+d-15, w, 14, 0x170f11)
		c.label(x+d-w-1, y+d-4, w-1, s, c.small, storagePale, 1)
	}
	if it.locked != "" {
		c.fill(x+4, y+5, 8, 6, 0xab6048)
		c.edge(x+5, y+2, 6, 5, 0xf0cc94, 0xf0cc94)
		c.fill(x+7, y+6, 2, 3, storageDark)
	}
}

// Render each size, fill level and hover state only once per connection.
func (a *storageArt) stamp(tile, n int, hot bool) *image.RGBA {
	if a.furniture == nil {
		a.furniture = map[[3]int]*image.RGBA{}
	}
	k := [3]int{tile, (n + 15) / 16, 0}
	if hot {
		k[2] = 1
	}
	if cached := a.furniture[k]; cached != nil {
		return cached
	}
	img := a.frameForLoad(n)
	stamp := &storageCanvas{img: image.NewRGBA(image.Rect(0, 0, tile, tile*2))}
	stamp.art(img, 0, 0, stamp.img.Rect.Dx(), stamp.img.Rect.Dy())
	if hot {
		stamp.edge(0, tile/4, tile, tile*3/2, storageGold, storageBrass)
	}
	a.furniture[k] = stamp.img
	return stamp.img
}

// Read one frame of the installed 32x64 indexed SPR. Palette zero is transparent.
func localStorageFrame(data []byte, frame int) *image.RGBA {
	if frame < 0 || frame >= 4 || len(data) != 9+4*(2+768+2048) || string(data[:9]) != "SPR\x04\x00\x20\x00\x40\x00" {
		return nil
	}
	img := image.NewRGBA(image.Rect(0, 0, 32, 64))
	data = data[frame*2818:]
	for i, n := range data[779 : 779+2048] {
		if n == 0 {
			continue
		}
		j := 11 + 3*int(n)
		img.SetRGBA(i%32, i/32, color.RGBA{data[j], data[j+1], data[j+2], 255})
	}
	return img
}
func (c *storageCanvas) frame() {
	w, h := c.img.Rect.Dx(), c.img.Rect.Dy()
	c.fill(0, 0, w, h, storageDark)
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

func (c *storageCanvas) button(x, y, w, h int, label string, enabled, primary bool, bt storageButton) {
	hot := c.target(x, y, w, h, storageTarget{action: bt})
	bright, fill, ink := uint32(0xc9924f), uint32(0x4a3023), uint32(storageGold)
	if primary {
		bright, fill, ink = 0x6ba590, 0x22463e, storageMint
	}
	if !enabled {
		bright, fill, ink = 0x705848, 0x322b29, 0xb09c85
	} else if hot {
		if primary {
			bright, fill = storageMint, 0x316659
		} else {
			bright, fill = storageGold, 0x7e4b22
		}
		ink = 0xfff8dc
	}
	c.fill(x, y, w, h, storageDark)
	c.fill(x+2, y+2, w-4, h-4, fill)
	c.edge(x+1, y+1, w-2, h-2, bright, 0x875932)
	c.edge(x+2, y+2, w-4, h-4, fill, 0x221712)
	face := c.text
	if bt == storageRename || bt == storagePickup {
		face = c.small
	}
	c.label(x+3, y+h/2+5, w-6, label, face, ink, -1)
}
