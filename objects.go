package main

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	rt "github.com/arnodel/golua/runtime"
)

const objectGrant = "world.objects"
const objectKey = "DSE.object."
const maxObjects = 8

type spritePair [2]*image.RGBA
type placedObject struct {
	X, Y, Depth int32
	Frames      string
	MS          int32
	Solid       bool
	Width       int32  `json:",omitempty"`
	Tip         string `json:",omitempty"`
	Radius      int32  `json:",omitempty"`
}

func (o placedObject) tile() mapTile { return mapTile{o.X, o.Y} }
func (o placedObject) fields(id string) object {
	return object{"id": id, "x": o.X, "y": o.Y, "floor": o.Depth + 1, "frames": o.Frames, "ms": o.MS, "solid": o.Solid, "width": o.span(), "tooltip": o.Tip, "radius": o.Radius}
}
func validObjectID(id string) bool { return len(id) <= 32 && dataKey.MatchString(id) }

// Rasterize once at registration. Scripts never handle raw surface addresses.
func makeSprite(palette, pixels string) (spritePair, error) {
	var out spritePair
	bad := errors.New("sprite needs 1-16 RGB colors and a 16x16 image using . or 0-f")
	if len(palette) == 0 || len(palette) > 96 || len(palette)%6 != 0 || len(pixels) > 320 {
		return out, bad
	}
	colors, e := hex.DecodeString(palette)
	if e != nil {
		return out, bad
	}
	rows := strings.Fields(pixels)
	if len(rows) != 16 {
		return out, bad
	}
	for i, size := range []int{32, 64} {
		im := image.NewRGBA(image.Rect(0, 0, size, size))
		out[i] = im
		for y, row := range rows {
			if len(row) != 16 {
				return spritePair{}, bad
			}
			for x := 0; x < 16; x++ {
				if row[x] == '.' {
					continue
				}
				j := strings.IndexByte("0123456789abcdef", row[x]) * 3
				if j < 0 || j >= len(colors) {
					return spritePair{}, bad
				}
				col := color.RGBA{colors[j], colors[j+1], colors[j+2], 255}
				scale := size / 16
				for dy := 0; dy < scale; dy++ {
					for dx := 0; dx < scale; dx++ {
						im.SetRGBA(x*scale+dx, y*scale+dy, col)
					}
				}
			}
		}
	}
	return out, nil
}
func (m *luaMod) frames(o placedObject) []spritePair {
	if len(o.Frames) > 263 || o.MS < 100 || o.MS > 10000 {
		return nil
	}
	ids := strings.Split(o.Frames, ",")
	if len(ids) > 8 {
		return nil
	}
	var frames []spritePair
	for _, id := range ids {
		pair, ok := m.sprites[id]
		if !ok {
			return nil
		}
		frames = append(frames, pair)
	}
	return frames
}
func readPlacement(v any) (placedObject, bool) {
	var o placedObject
	text, ok := v.(string)
	if !ok || len(text) > 512 || decodeOne([]byte(text), &o) != nil {
		return o, false
	}
	return o, o.Width >= 0 && o.Width <= 3 && o.Radius >= 0 && o.Radius <= objectRange && (o.Tip == "" || plain(o.Tip, 64))
}
func (m *luaMod) objectAPI(name string, c *rt.GoCont) (rt.Cont, error) {
	r := m.r
	ret := func(v any) (rt.Cont, error) { return c.PushingNext1(r, toLua(r, v)), nil }
	no := func(why string) (rt.Cont, error) {
		return c.PushingNext(r, rt.BoolValue(false), rt.StringValue(why)), nil
	}
	a := m.current
	id, e := c.StringArg(0)
	if !slices.Contains(m.pkg.Permissions, objectGrant) || e != nil || !validObjectID(id) {
		return nil, errors.New("object API requires world.objects and a valid ID up to 32 characters")
	}
	if name == "sprite" || name == "sprite_png" {
		if a != nil || len(m.sprites) >= 16 {
			return nil, errors.New("declare up to 16 sprites at load time")
		}
		if _, ok := m.sprites[id]; ok {
			return nil, errors.New("duplicate sprite ID")
		}
		palette, _ := c.Arg(1).TryString()
		var pair spritePair
		var err error
		if name == "sprite_png" {
			img := m.pkg.artwork[palette]
			if img == nil {
				return nil, errors.New("PNG must be listed in dse.json")
			}
			pair = pngSprite(img)
		} else {
			pixels, _ := c.Arg(2).TryString()
			pair, err = makeSprite(palette, pixels)
		}
		if err != nil {
			return nil, err
		}
		if m.sprites == nil {
			m.sprites = map[string]spritePair{}
		}
		m.sprites[strings.Clone(id)] = pair
		return ret(true)
	}
	if a == nil || a.frame == nil {
		return nil, errors.New("use objects inside a game callback")
	}
	a.objectCalls++
	if a.objectCalls > 64 {
		return nil, errors.New("too many object operations")
	}
	key := objectKey + id
	old, exists := readPlacement(a.data[key])
	if name == "object" {
		if !exists {
			return ret(nil)
		}
		return ret(old.fields(id))
	}
	if a.event == "session.stop" || a.event == "capture.gap" || a.event == "game.saved" {
		return no("event_read_only")
	}
	if name == "remove_object" {
		delete(a.data, key)
		return ret(exists)
	}
	save := func(o placedObject) (rt.Cont, error) {
		encoded, _ := json.Marshal(o)
		if len(encoded) > 512 {
			return no("object_too_large")
		}
		a.data[key] = string(encoded)
		return ret(true)
	}
	if name == "object_info" {
		tip, ok := c.Arg(1).TryString()
		radius, err := intArg(c, 2)
		if !exists || !ok || tip != "" && !plain(tip, 64) || err != nil || radius < 0 || radius > objectRange {
			return no("invalid_object_info")
		}
		old.Tip, old.Radius = tip, radius
		return save(old)
	}
	x, ex := intArg(c, 1)
	y, ey := intArg(c, 2)
	frames, ok := c.Arg(3).TryString()
	ms, em := intArg(c, 4)
	solid, b := c.Arg(5).TryBool()
	o := placedObject{X: x, Y: y, Depth: a.frame.w.depth, Frames: frames, MS: ms, Solid: solid, Tip: old.Tip, Radius: old.Radius}
	if name == "place_wide_object" {
		width, err := intArg(c, 6)
		if err != nil || width < 1 || width > 3 {
			return no("invalid_width")
		}
		o.Width = width
	}
	if ex != nil || ey != nil || em != nil || !ok || !b || len(m.frames(o)) == 0 {
		return no("invalid_sprite_or_arguments")
	}
	if !o.allOpen(a.frame) {
		return no("not_open_adjacent_floor")
	}
	if m.owner != nil {
		otherCount := 0
		for k, v := range a.data {
			if strings.HasPrefix(k, objectKey) && k != key {
				if other, ok := readPlacement(v); ok && other.Depth == o.Depth {
					otherCount++
				}
			}
		}
		for _, mod := range m.owner.mods {
			if mod == m || mod.r == nil || len(mod.sprites) == 0 {
				continue
			}
			for k, v := range m.owner.data.Mods[mod.pkg.ID] {
				if !strings.HasPrefix(k, objectKey) {
					continue
				}
				other, ok := readPlacement(v)
				if !ok || other.Depth != o.Depth || len(mod.frames(other)) == 0 {
					continue
				}
				if o.overlaps(other) {
					return no("occupied")
				}
				otherCount++
			}
		}
		if otherCount >= 32 {
			return no("scene_limit")
		}
	}
	count := 0
	for k, v := range a.data {
		if !strings.HasPrefix(k, objectKey) || k == key {
			continue
		}
		count++
		if other, ok := readPlacement(v); ok && other.Depth == o.Depth && o.overlaps(other) {
			return no("occupied")
		}
	}
	if count >= maxObjects || !exists && len(a.data) >= 64 {
		return no("object_limit")
	}
	return save(o)
}

type sceneItem struct {
	placedObject
	mod, id string
	frames  []spritePair
}
type objectScene struct {
	sight                *sightWindow
	area                 uint32
	depth, width, height int32
	items                []sceneItem
}
type objectLink struct {
	cursor     image.Point
	latest     atomic.Pointer[objectScene]
	pressed    *sceneItem
	pressWorld *panelWorld
}

func (h *scriptHost) scene(f *gameFrame) *objectScene {
	s := &objectScene{sight: f.sight, area: f.w.area, depth: f.w.depth, width: f.v.Width, height: f.v.Height}

	for _, m := range h.mods {
		if m.r == nil || len(m.sprites) == 0 {
			continue
		}
		data := h.data.Mods[m.pkg.ID]
		var keys []string
		for k := range data {
			if strings.HasPrefix(k, objectKey) {
				keys = append(keys, k)
			}
		}
		slices.Sort(keys)
	nextObject:
		for _, key := range keys {
			id := strings.TrimPrefix(key, objectKey)
			o, ok := readPlacement(data[key])
			if !ok || !validObjectID(id) || o.Depth != s.depth || o.X < 0 || o.Y < 0 || o.X >= s.width || o.Y >= s.height || o.span() > s.width-o.X {
				continue
			}
			frames := m.frames(o)
			if len(frames) == 0 {
				continue
			}
			for _, prior := range s.items {
				if o.overlaps(prior.placedObject) {
					continue nextObject
				}
			}
			s.items = append(s.items, sceneItem{o, m.pkg.ID, id, frames})
			if len(s.items) >= 32 {
				return s
			}
		}
	}
	return s
}
func (it sceneItem) image(size int, now time.Time) *image.RGBA {
	i := now.UnixMilli() / int64(it.MS) % int64(len(it.frames))
	return it.frames[i][size/32-1]
}

// Width zero is a single tile in alpha 1 saves.
func (o placedObject) span() int32 { return max(1, o.Width) }
func (o placedObject) overlaps(b placedObject) bool {
	return o.Y == b.Y && o.X < b.X+b.span() && b.X < o.X+o.span()
}
func (o placedObject) allOpen(f *gameFrame) bool {
	for i := int32(0); i < o.span(); i++ {
		if !f.canPlace(mapTile{o.X + i, o.Y}) {
			return false
		}
	}
	return true
}
func (o placedObject) distance(x, y int32) int32 {
	return max(0, o.X-x, x-o.X-o.span()+1, o.Y-y, y-o.Y)
}

type proximityKey struct {
	mod, id                    string
	depth, x, y, width, radius int32
}
type proximityTracker map[proximityKey]bool

// A new placement, floor, or session starts silently, including a reload inside the radius.
func (t *proximityTracker) update(s *objectScene, v state) []object {
	next := proximityTracker{}
	var events []object
	for _, it := range s.items {
		if it.Radius == 0 {
			continue
		}
		key := proximityKey{it.mod, it.id, it.Depth, it.X, it.Y, it.span(), it.Radius}
		distance := it.distance(v.X, v.Y)
		inside := distance <= it.Radius && s.inReach(it.placedObject, mapTile{v.X, v.Y})
		next[key] = inside
		if was, ok := (*t)[key]; ok && was != inside {
			kind := "object.leave"
			if inside {
				kind = "object.enter"
			}
			ev := it.fields(it.id)
			ev["type"], ev["mod_id"], ev["distance"] = kind, it.mod, distance
			events = append(events, ev)
		}
	}
	*t = next
	return events
}
