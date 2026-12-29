package main

// Original two-tone tile backgrounds with hand-drawn pixel glyphs. The
// native bar uses 32px and 64px RGBA surfaces. Charge indicators sit below
// the silhouette, away from the game key label and selection frame.
type glyph struct {
	dark, glow uint32
	colors     [7]uint32
	rows       [14]string
}

var barGlyphs = map[string]glyph{
	"ward": {0x10152b, 0x326fb0, [7]uint32{0x0a1428, 0x556b9a, 0xb0c7db, 0xf9ffff, 0x183d75, 0x2a88aa, 0x9df8ff}, [14]string{
		"......##......",
		"....##WW##....",
		".###WWccWW###.",
		"#WWcbbaabbccW#",
		"#c#bbaWWaab#c#",
		"#c#baWWWaaa#c#",
		"#c#bb#WW#aa#c#",
		".#c#b#WW#a#c#.",
		".#c#b#Wa#a#c#.",
		"..#c#aaWa#c#..",
		"...#c#ba#c#...",
		"....#c##c#....",
		".....#cc#.....",
		"......##......",
	}},
	"forge": {0x2a0d21, 0xbc3911, [7]uint32{0x200e21, 0x803830, 0xfba934, 0xfff8d0, 0x70819c, 0xb0c4cb, 0xffeca0}, [14]string{
		"...........###",
		"..c.......#WW#",
		".........#Wba#",
		"....b...#Wba#.",
		".......#Wba#..",
		".b....#Wba#...",
		"..##.#Wba#..c.",
		".#Wb#Wba#.....",
		"..#cbba#...b..",
		"...#bWb#......",
		"..#a##cb#.....",
		".#a#..#W#..c..",
		"#Wb#...#......",
		".##...........",
	}},
	"aura": {0x1d1244, 0x914369, [7]uint32{0x310f41, 0xe0972c, 0xffca50, 0xffffe8, 0x953958, 0xfc7920, 0xfff691}, [14]string{
		"......cc......",
		"..W...cc...W..",
		"...c.bWWb.c...",
		"..#bWWccWWb#..",
		"...Wc.aa.cW...",
		"..bc.aWWa.cb..",
		"ccWbaWWWWabWcc",
		"ccWbaWWWWabWcc",
		"..bc.aWWa.cb..",
		"...Wc.aa.cW...",
		"..#bWWccWWb#..",
		"...c.bWWb.c...",
		"..W...cc...W..",
		"......cc......",
	}},
	"slime": {0x12273c, 0x23745c, [7]uint32{0x09191f, 0x397b47, 0x75c943, 0xf5ffc2, 0x188058, 0x89d72e, 0xcafa46}, [14]string{
		"....##.....cc.",
		"...#Wc#....cc.",
		"....##........",
		"......####....",
		"....##Wccc#...",
		"...#WWccccb#..",
		"...#Wccbbbb#..",
		"..#cc#bb#bbb#.",
		"..#cb#bb#bbb#.",
		".#cbbbbbbbbba#",
		".#bbbbaaabbba#",
		"#cbbaaabaaaab#",
		"#aaaaaaaaaaa#.",
		".###########..",
	}},
	"mend": {0x201438, 0x8c2a4d, [7]uint32{0x240e23, 0x983045, 0xec3d54, 0xfff6da, 0xff9392, 0xff5362, 0x8effbb}, [14]string{
		"..............",
		"..###....###..",
		".#aaa#..#aaa#.",
		"#aWWab##abbbb#",
		"#aWbbbWWbbbbb#",
		"#abbbbWWbbbbb#",
		"#bbbWWWWWWbbb#",
		".#bbWWWWWWbb#.",
		".#bbbbWWbbb1#.",
		"..#bbbWWbb1#..",
		"...#bbbbb1#...",
		"....#bbb1#....",
		".....#11#.....",
		"......##......",
	}},
}

func knownGlyph(k string) bool { _, ok := barGlyphs[k]; return ok }

func tintPixel(dark, light uint32, n int) uint32 {
	var rgb uint32
	for _, shift := range [...]uint{0, 8, 16} {
		r, g := int(dark>>shift&255), int(light>>shift&255)
		rgb |= uint32((r*(64-n)+g*n)/64) << shift
	}
	return rgb
}
func (a ability) raster(dst []byte, n int) {
	glyph := barGlyphs[a.icon]
	scale := n / 32
	var colors [128]uint32
	for i, v := range []byte("#12Wabc") {
		colors[v] = glyph.colors[i]
	}
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			dx, dy := x-15, y-14
			level := max(0, 62-(dx*dx+dy*dy)/5)
			if ((x+2*y)%11 == 0 || (2*x-y)%17 == 0) && level > 8 {
				level += 2
			}
			rgb := tintPixel(glyph.dark, glyph.glow, level)
			gy := (y - 2) / 2
			if a.capacity > 0 {
				gy = y / 2
			}
			if x >= 2 && x < 30 && gy >= 0 && gy < 14 && (y >= 2 || a.capacity > 0) {
				if c := colors[glyph.rows[gy][(x-2)/2]]; c != 0 {
					rgb = c
				}
			}
			if !a.enabled {
				rgb = tintPixel(0x08142c, rgb, 43)
			}
			if a.capacity > 0 && y >= 27 {
				rgb = 0x10111f
				width := min(8, 28/int(a.capacity))
				u := x - (32-width*int(a.capacity))/2
				if u >= 0 && u < width*int(a.capacity) && u%width < width-1 && y >= 28 && y <= 30 {
					rgb = 0x48546c
					if u/width < int(a.charges) {
						rgb = 0xf19520
						if y == 28 {
							rgb = 0xfff8ad
						} else if y == 29 {
							rgb = 0xffcd46
						}
					}
				}
			}
			for v := 0; v < scale; v++ {
				for u := 0; u < scale; u++ {
					i := 4 * ((y*scale+v)*n + x*scale + u)
					dst[i], dst[i+1], dst[i+2], dst[i+3] = byte(rgb>>16), byte(rgb>>8), byte(rgb), 0xff
				}
			}
		}
	}
}
