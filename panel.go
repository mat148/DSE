package main

import (
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	rt "github.com/arnodel/golua/runtime"
)

// A mod owns one small page. Control IDs are local to the mod and keep their
// place when updated. Only the script worker can edit a page.
type widget struct {
	id, kind, label string
	spell           *ability // launcher preview only
	value, max      int32
	enabled         bool
}
type panelPage struct {
	mod, title string
	widgets    []widget
}
type panelView struct{ pages []panelPage }

func (m *luaMod) editWidget(name string, c *rt.GoCont) error {
	a := m.current
	if !slices.Contains(m.pkg.Permissions, "ui.hud") && !slices.Contains(m.pkg.Permissions, "ui.panel") {
		return errors.New("dse.ui requires ui.panel permission or ui.hud")
	}
	if a.uiEdits >= 12 {
		return errors.New("too many panel updates in one event")
	}
	a.uiEdits++
	id, err := c.StringArg(0)
	if err != nil || !dataKey.MatchString(id) {
		return errors.New("invalid panel control ID")
	}
	w := widget{id: strings.Clone(id), kind: strings.TrimPrefix(name, "ui.")}
	if w.kind != "remove" {
		text, err := c.StringArg(1)
		if err != nil || !plain(text, 128) {
			return errors.New("expected a plain label up to 128 bytes")
		}
		w.label = strings.Clone(text)
	}
	switch w.kind {
	case "meter":
		n, e1 := intArg(c, 2)
		max, e2 := intArg(c, 3)
		if e1 != nil || e2 != nil || n < 0 || n > max || max < 1 || max > 1000000 {
			return errors.New("expected 0 <= value <= maximum and maximum between 1 and 1000000")
		}
		w.value, w.max = n, max
	case "button":
		var ok bool
		w.enabled, ok = c.Arg(2).TryBool()
		if !ok {
			return errors.New("expected enabled to be a boolean")
		}
	}
	index := slices.IndexFunc(a.widgets, func(v widget) bool { return v.id == id })
	if (index < 0 && w.kind == "remove") || (index >= 0 && a.widgets[index] == w) {
		return nil
	}
	if !a.out.uiChanged {
		a.widgets = slices.Clone(a.widgets)
		a.out.uiChanged = true
	}
	switch {
	case w.kind == "remove":
		a.widgets = slices.Delete(a.widgets, index, index+1)
	case index >= 0:
		a.widgets[index] = w
	case len(a.widgets) < 6:
		a.widgets = append(a.widgets, w)
	default:
		return errors.New("panel supports at most six controls")
	}
	return nil
}

// Published pages are immutable, even when the VM is recycled mid-session.
func (h *scriptHost) panelView() *panelView {
	return h.pagesFor(nil)
}
func (h *scriptHost) pagesFor(hud *bool) *panelView {
	v := new(panelView)
	for _, m := range h.mods {
		if hud != nil && slices.Contains(m.pkg.Permissions, "ui.hud") != *hud {
			continue
		}
		if m.r != nil && len(m.widgets) > 0 {
			v.pages = append(v.pages, panelPage{mod: m.pkg.ID, title: m.pkg.Name, widgets: m.widgets})
		}
	}
	if len(v.pages) == 0 {
		return nil
	}
	return v
}
func (v *panelView) clickable(mod, id string) bool {
	if v != nil {
		for _, page := range v.pages {
			if page.mod == mod {
				return slices.ContainsFunc(page.widgets, func(w widget) bool { return w.id == id && w.kind == "button" && w.enabled })
			}
		}
	}
	return false
}

// The manager, sampler and script worker communicate without calling each
// other. Never run Lua or window code in the engine event handler.
type panelLink struct {
	pid     uint32
	latest  atomic.Pointer[panelView]
	world   atomic.Pointer[panelWorld]
	pending atomic.Pointer[panelClick]
}
type panelWorld struct {
	area  uint32
	clock int32
}
type panelClick struct {
	view    *panelView
	world   *panelWorld
	mod, id string
	at      time.Time
}

func (l *panelLink) syncWorld(w worldView) {
	old := l.world.Load()
	if old == nil || old.area != w.area || old.clock != w.clock {
		l.world.Store(&panelWorld{w.area, w.clock})
	}
}
func (l *panelLink) suspend() {
	if l != nil {
		l.world.Store(nil)
		l.pending.Store(nil)
	}
}
func (l *panelLink) press(view *panelView, mod, id string) bool {
	world := l.world.Load()
	if world == nil || view != l.latest.Load() || !view.clickable(mod, id) {
		return false
	}
	return l.pending.CompareAndSwap(nil, &panelClick{view, world, mod, id, time.Now()})
}
func (l *panelLink) valid(c *panelClick) bool {
	return l != nil && c != nil && c.world != nil && l.world.Load() == c.world && l.latest.Load() == c.view && time.Since(c.at) < 2*time.Second
}
func (p *playSession) pollPanel(w worldView) {
	p.pollLink(w, p.panels)
	p.pollLink(w, p.hud)
}
func (p *playSession) pollLink(w worldView, link *panelLink) {
	if link == nil {
		return
	}
	link.syncWorld(w)
	c := link.pending.Swap(nil)
	if !link.valid(c) {
		return
	}
	p.add(delivery{event: object{"type": "ui.clicked", "mod_id": c.mod, "id": c.id}, click: c})
}
