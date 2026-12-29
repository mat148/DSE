package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// These original sprites and the short-lived item images belong to the
// renderer. A mod has no filename, pixel buffer or drawing code in the game.
type bookArt struct {
	skin                       caseSkin
	furniture                  map[[3]int]*image.RGBA
	text, title, small, footer font.Face
	icons                      map[uint32]image.Image
	shelves                    [4]*image.RGBA
}

func (a *bookArt) init(dir string) {
	a.text, a.title, a.small = basicfont.Face7x13, basicfont.Face7x13, basicfont.Face7x13
	a.footer = a.text
	for i := range a.shelves {
		a.shelves[i] = drawBookcase(i)
	}
	root, e := os.OpenRoot(dir)
	if e != nil {
		a.skin = loadCaseSkin(nil)
		return
	}
	defer root.Close()
	a.skin = loadCaseSkin(root)
	// Reference the local game installation only. Never package its art.
	if data, err := readLimited(root, "dungeon/bookshelf.spr", 65536); err == nil {
		for i := range a.shelves {
			if img := localShelf(data, i); img != nil {
				a.shelves[i] = img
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

type bookCanvas struct {
	*bookArt
	img  *image.RGBA
	hot  bookTarget
	hits []bookHit
}

func bookInk(c uint32) *image.Uniform {
	return image.NewUniform(color.RGBA{byte(c >> 16), byte(c >> 8), byte(c), 255})
}
func (c *bookCanvas) fill(x, y, w, h int, col uint32) {
	draw.Draw(c.img, image.Rect(x, y, x+w, y+h), bookInk(col), image.Point{}, draw.Src)
}
func (c *bookCanvas) edge(x, y, w, h int, light, dark uint32) {
	c.fill(x, y, w, 1, light)
	c.fill(x, y+1, 1, h-1, light)
	c.fill(x+1, y+h-1, w-1, 1, dark)
	c.fill(x+w-1, y, 1, h-1, dark)
}
func (c *bookCanvas) art(pic image.Image, x, y, w, h int) {
	xdraw.NearestNeighbor.Scale(c.img, image.Rect(x, y, x+w, y+h), pic, pic.Bounds(), draw.Over, nil)
}
func (c *bookCanvas) target(x, y, w, h int, t bookTarget) bool {
	c.hits = append(c.hits, bookHit{image.Rect(x, y, x+w, y+h), t})
	return t == c.hot
}

const (
	bookGold  = 0xffd782
	bookPale  = 0xffefd3
	bookDim   = 0xd2b799
	bookMint  = 0x99e1c1
	bookDark  = 0x130f11
	bookBrass = 0xb68247
)

func (c *bookCanvas) label(x, y, w int, s string, face font.Face, ink uint32, align int) {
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
	d.Dot, d.Src = fixed.P(x+1, y+1), bookInk(0x0c0807)
	d.DrawString(s)
	d.Dot, d.Src = fixed.P(x, y), bookInk(ink)
	d.DrawString(s)
}

func (c *bookCanvas) stud(x, y int) {
	c.fill(x-3, y-1, 7, 3, bookDark)
	c.fill(x-1, y-3, 3, 7, bookDark)
	c.fill(x-2, y-2, 5, 5, 0x794e2a)
	c.fill(x-1, y-2, 3, 4, 0xd8993c)
	c.fill(x-1, y-2, 2, 2, 0xffec9a)
}

// 31 by 40 pixels before scaling. The shelf fills from the bottom up.
func drawBookcase(load int) *image.RGBA {
	p := &bookCanvas{img: image.NewRGBA(image.Rect(0, 0, 31, 40))}
	r := p.fill
	// Plinth, feet and the inset wooden back.
	r(2, 3, 27, 35, 0x1b1011)
	r(3, 37, 5, 3, 0x1b1011)
	r(23, 37, 5, 3, 0x1b1011)
	for _, x := range []int{4, 24} {
		r(x, 37, 3, 2, 0x74402c)
		r(x, 38, 1, 1, 0xd38b49)
	}
	r(4, 4, 23, 31, 0x311a1b)
	for x := 5; x <= 24; x += 4 {
		r(x, 7, 3, 27, 0x48261d)
		r(x, 9, 1, 24, 0x5d3120)
	}
	// Little books of different heights, with gilded bindings.
	books := [][2]uint32{{0x9f4338, 0xdc6f4c}, {0x446481, 0x85a5b2}, {0x29705d, 0x60a977}, {0xa36a24, 0xd99a41}, {0x744268, 0xb57582}}
	for j := 0; j < 3; j++ {
		y := 14 + 10*j
		r(5, y-7, 21, 2, 0x291619)
		n := []int{3, 1, 4}[j]
		if j >= 3-load {
			n = 7
		}
		for i := 0; i < n; i++ {
			x := 5 + i*3
			if j == 1 {
				x = 24 - i*3
			}
			h := 5 + (i*7+j)%3
			b := books[(3*i+j)%len(books)]
			r(x, y-h, 3, h, 0x21171d)
			r(x, y-h, 2, h-1, b[0])
			r(x, y-h, 1, h-2, b[1])
			r(x, y-h+1, 2, 1, 0xf3bf68)
		}
		if j == 0 && n < 7 { // Scrolls in the open end.
			r(19, 11, 6, 3, 0x261816)
			r(19, 11, 5, 2, 0xc28a53)
			r(19, 11, 5, 1, 0xfdd48d)
			r(20, 9, 4, 2, 0xddb16a)
			r(21, 9, 2, 4, 0x9b4930)
		}
		r(4, y, 23, 3, 0x291318)
		r(4, y, 23, 1, 0xe09c55)
		r(4, y+1, 23, 1, 0x91512d)
	}
	// Corner columns, brass bindings and projecting cornice.
	for _, x := range []int{2, 26} {
		r(x, 4, 3, 32, 0x52271d)
		r(x, 5, 1, 30, 0xbc723b)
		r(x+1, 6, 1, 29, 0x95512e)
		for _, y := range []int{6, 24, 34} {
			r(x, y, 3, 2, 0xb57d32)
			r(x, y, 2, 1, 0xffdc6e)
			r(x+1, y+1, 2, 1, 0x613920)
		}
	}
	r(0, 3, 31, 3, 0x201315)
	r(1, 2, 29, 3, 0x8c4d2d)
	r(2, 1, 27, 2, 0x201315)
	r(3, 2, 25, 1, 0xe6b56d)
	r(1, 3, 29, 1, 0xbe7941)
	r(3, 5, 25, 1, 0x562819)
	r(11, 1, 9, 5, 0x532e1e)
	r(13, 0, 5, 7, 0x643e21)
	r(12, 2, 7, 2, 0xecac41)
	r(14, 1, 3, 5, 0xffd365)
	r(14, 2, 3, 3, 0x246956)
	r(14, 2, 2, 1, 0xacffcc)
	r(1, 35, 29, 3, 0x251315)
	r(2, 35, 27, 1, 0xe4a65b)
	r(2, 36, 27, 1, 0x87412c)
	return p.img
}

func (a *bookArt) shelf(n int) *image.RGBA {
	return a.shelves[min(3, (n+15)/16)]
}

// Read only the first 32x32 sprite of a validated item. If the layout
// differs, show a text fallback instead of guessing the format.
func (r reader) bookIcon(sprite uint32) image.Image {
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

func (a *bookArt) loadIcons(b *bookWorld, r reader, shelf mapTile) {
	a.icons = map[uint32]image.Image{}
	add := func(it bookItem) {
		if it.ptr == 0 || !it.canUse() && it.name == "" {
			return
		}
		if _, ok := a.icons[it.sprite]; !ok {
			a.icons[it.sprite] = r.bookIcon(it.sprite)
		}
	}
	if s := b.cases[shelf]; s != nil && !s.wood.fixture() {
		for _, it := range b.bag {
			add(it)
		}
	}
	for at, s := range b.cases {
		if at != shelf && !s.wood.fixture() {
			continue
		}
		for _, it := range s.items {
			add(it)
		}
	}
}

func (c *bookCanvas) slot(x, y, d int, it bookItem, button bookButton, i int) {
	ink, bg := uint32(0x675144), uint32(0x1c1719)
	t := bookTarget{action: button, index: i}
	if it.ptr != 0 {
		bg = 0x281d19
		if it.title != "" {
			ink, bg = 0xb28739, 0x392834
		}
		if it.locked != "" {
			ink, bg = 0xad6556, 0x352428
		}
		if c.target(x, y, d-1, d-1, t) {
			ink, bg = bookGold, 0x5a3920
			if button == bookShelf {
				ink, bg = bookMint, 0x21443d
			}
		}
	}
	d--
	c.fill(x, y, d, d, bookDark)
	c.edge(x+1, y+1, d-2, d-2, ink, ink)
	c.fill(x+2, y+2, d-4, d-4, bg)
	c.edge(x+2, y+2, d-4, d-4, 0x0d0c11, 0x42312a)
	if it.ptr == 0 {
		return
	}
	c.slotContents(x, y, d, it)
}
func (c *bookCanvas) slotContents(x, y, d int, it bookItem) {
	if pic := c.icons[it.sprite]; pic != nil {
		c.art(pic, x+(d-32)/2, y+(d-32)/2, 32, 32)
	} else {
		c.label(x+2, y+d/2+4, d-4, fmt.Sprintf("%.2s", it.name), c.text, bookPale, -1)
	}
	if it.Count > 1 {
		s := fmt.Sprint(it.Count)
		w := min(d-2, font.MeasureString(c.small, s).Ceil()+3)
		c.fill(x+d-w-1, y+d-15, w, 14, 0x170f11)
		c.label(x+d-w-1, y+d-4, w-1, s, c.small, bookPale, 1)
	}
	if it.locked != "" {
		c.fill(x+4, y+5, 8, 6, 0xab6048)
		c.edge(x+5, y+2, 6, 5, 0xf0cc94, 0xf0cc94)
		c.fill(x+7, y+6, 2, 3, bookDark)
	}
}

// Render each size, fill level and hover state only once per connection.
func (a *bookArt) stamp(tile, n int, hot bool) *image.RGBA {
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
	img := a.shelf(n)
	stamp := &bookCanvas{img: image.NewRGBA(image.Rect(0, 0, tile, tile*2))}
	stamp.art(img, 0, 0, stamp.img.Rect.Dx(), stamp.img.Rect.Dy())
	if hot {
		stamp.edge(0, tile/4, tile, tile*3/2, bookGold, bookBrass)
	}
	a.furniture[k] = stamp.img
	return stamp.img
}

// Read one frame of the installed 32x64 indexed SPR. Palette zero is transparent.
func localShelf(data []byte, frame int) *image.RGBA {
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
