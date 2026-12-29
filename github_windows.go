//go:build events && alpha && 386

package main

import (
	"context"

	"fmt"

	"syscall"
	"time"
	"unsafe"
)

type gitPanel struct {
	cancel  context.CancelFunc
	result  chan func()
	checks  map[string]ghStatus
	tip     uintptr
	tips    [4]string
	pending uintptr
}

// Use the native tooltip control so hover never intercepts a click.
type versionTool struct {
	Size, Flags     uint32
	Window, ID      uintptr
	Rect            winRect
	Instance        uintptr
	Text            *uint16
	Param, Reserved uintptr
}

func (a *manager) githubLayout() error {
	syscall.NewLazyDLL("comctl32.dll").NewProc("InitCommonControls").Call()
	tip, _, err := user.NewProc("CreateWindowExW").Call(8, uintptr(unsafe.Pointer(wide("tooltips_class32"))), 0, 0x80000003, 0, 0, 0, 0, a.win, 0, a.module, 0)
	if tip == 0 {
		return err
	}
	a.git.tip = tip
	send(tip, 0x418, 0, uintptr(a.px(400)))
	return nil
}
func (a *manager) versionTip(index int, button uintptr, x, y int, text string) {
	if a.git.tip == 0 || text == a.git.tips[index] {
		return
	}
	t := versionTool{Flags: 16, Window: a.win, ID: uintptr(index + 1), Rect: winRect{a.px(x), a.px(y), a.px(x + 24), a.px(y + 30)}}
	t.Size = uint32(unsafe.Sizeof(t))
	if button != 0 {
		t.Flags |= 1
		t.ID = a.controls[button]
	}
	if a.git.tips[index] != "" {
		send(a.git.tip, 0x433, 0, uintptr(unsafe.Pointer(&t)))
	}
	a.git.tips[index] = text
	if text != "" {
		t.Text = wide(text)
		send(a.git.tip, 0x432, 0, uintptr(unsafe.Pointer(&t)))
	}
}
func (a *manager) gitButtons() {
	e, ok := a.selected()
	busy := a.git.result != nil
	visible(a.controls[uiModCheck], ok && e.valid())
	for i, id := range []uintptr{uiCheck, uiModCheck} {
		pending := busy && a.git.pending == id
		enable(a.controls[id], !busy || pending)
		label := "Check DSE version"
		if i == 1 {
			label = "Check mod version"
		}
		if pending {
			label = "Cancel version check"
		}
		a.title(id, label)
		a.versionTip(i, id, 0, 0, label)
	}
	a.versionTip(2, 0, 754, 44, a.git.warning("", alphaVersion))
	warning := ""
	if ok && e.valid() {
		warning = a.git.warning(e.pkg.ID, e.pkg.Version)
	}
	a.versionTip(3, 0, 738, 121, warning)
}
func (g *gitPanel) warning(id, version string) string {
	s := g.checks[id]
	if s.installed == version && s.summary == "Update available" {
		return "Update available: v" + s.available + " (installed v" + version + ")"
	}
	return ""
}
func (a *manager) asyncGit(task func(context.Context, githubClient) func()) {
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	ch := make(chan func(), 1)
	a.git.cancel = cancel
	a.git.result = ch
	client := githubClient{}
	a.update()
	go func() { ch <- task(ctx, client) }()
}
func (a *manager) stopGit() {
	if a.git.cancel != nil {
		a.git.cancel()
	}
	a.git.cancel = nil
	a.git.result = nil
}
func (a *manager) pollGit() {
	select {
	case done := <-a.git.result:
		a.stopGit()
		a.notice = ""
		done()
		a.update()
	default:
	}
}

func (a *manager) gitClick(id uintptr) {
	if a.git.result != nil {
		a.stopGit()
		a.notify("Version check cancelled.")
		a.update()
		return
	}
	q := ghCheck{"", "DSE", officialRepo, alphaVersion}
	if id == uiModCheck {
		e, ok := a.selected()
		if !ok || !e.valid() {
			return
		}
		p := e.pkg
		q = ghCheck{p.ID, p.Name, p.URL, p.Version}
	}
	a.git.pending = id
	a.notify("Checking " + q.name + " on GitHub…")
	a.asyncGit(func(ctx context.Context, c githubClient) func() {
		result := c.check(ctx, q)
		return func() {
			if a.git.checks == nil {
				a.git.checks = map[string]ghStatus{}
			}
			a.git.checks[q.id] = result
			text := fmt.Sprintf("%s v%s · %s", q.name, q.version, result.summary)
			if result.available != "" && result.available != q.version {
				text += " · GitHub v" + result.available
			}
			a.notify(text)
			refresh(a.controls[uiList])
		}
	})
}
