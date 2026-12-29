package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"path/filepath"
	"slices"
	"strings"
)

// Keep unscaled package images until the mod registers a sprite.
func (p modPackage) loadPNGs(read func(string, int64) ([]byte, error)) (modPackage, error) {
	if len(p.PNGs) == 0 {
		return p, nil
	}
	if len(p.PNGs) > 16 || !slices.Contains(p.Permissions, objectGrant) {
		return modPackage{}, fmt.Errorf("declare up to 16 PNGs with world.objects")
	}
	p.artwork = make(map[string]image.Image)
	h := sha256.New()
	h.Write([]byte(p.digest))
	remaining := 1 << 20
	for _, name := range p.PNGs {
		stem, ok := strings.CutSuffix(name, ".png")
		if !ok || !modID.MatchString(stem) || !filepath.IsLocal(name) || p.artwork[name] != nil {
			return modPackage{}, fmt.Errorf("invalid or repeated PNG filename")
		}
		raw, e := read(name, 128<<10)
		if e != nil {
			return modPackage{}, e
		}
		remaining -= len(raw)
		cfg, e := png.DecodeConfig(bytes.NewReader(raw))
		if e != nil || remaining < 0 || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 96 || cfg.Height > 96 {
			return modPackage{}, fmt.Errorf("%s requires a PNG up to 96x96, 1 MiB total", name)
		}
		img, e := png.Decode(bytes.NewReader(raw))
		if e != nil {
			return modPackage{}, fmt.Errorf("%s: %w", name, e)
		}
		p.artwork[name] = img
		sum := sha256.Sum256(raw)
		h.Write(sum[:])
	}
	p.digest = fmt.Sprintf("%x", h.Sum(nil))
	return p, nil
}

func pngSprite(src image.Image) spritePair {
	var pair spritePair
	for index := range pair {
		scale := index + 1
		dst := image.NewRGBA(image.Rect(0, 0, src.Bounds().Dx()*scale, src.Bounds().Dy()*scale))
		for y := 0; y < dst.Rect.Dy(); y++ {
			for x := 0; x < dst.Rect.Dx(); x++ {
				dst.Set(x, y, src.At(x/scale, y/scale))
			}
		}
		pair[index] = dst
	}
	return pair
}
