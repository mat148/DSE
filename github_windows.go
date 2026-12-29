//go:build events && alpha && 386

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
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
	if busy {
		for _, id := range []uintptr{uiStart, uiSteam, uiToggle, uiRestore, uiImport, uiRefresh, uiRandomPeace, uiList} {
			enable(a.controls[id], false)
		}
	} else {
		enable(a.controls[uiList], true)
	}
	visible(a.controls[uiModCheck], ok && e.valid())
	for i, id := range []uintptr{uiCheck, uiModCheck} {
		pending := busy && a.git.pending == id
		enable(a.controls[id], !busy || pending)
		label := "Check DSE version"
		if i == 1 {
			label = "Check mod version"
		}
		if pending {
			label = "Cancel request"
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
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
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
		a.notify("Request cancelled.")
		a.update()
		return
	}
	q := ghCheck{"", "DSE", officialRepo, alphaVersion}
	var old modEntry
	if id == uiModCheck {
		e, ok := a.selected()
		if !ok || !e.valid() {
			return
		}
		old = e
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
			if result.summary == "Update available" {
				a.update()
				a.offerUpdate(q, old, result.available)
			}
		}
	})
}

func (a *manager) canUpdate(core bool) error {
	if a.active || a.preview != nil || a.stopping {
		return errors.New("stop DSE before installing updates")
	}
	if core && a.lib.preview {
		return errors.New("use the main launcher to update DSE")
	}
	if _, err := findGame(); !errors.Is(err, errNoGame) {
		return errors.New("close Dredmor before updating")
	}
	return nil
}

func (a *manager) offerUpdate(q ghCheck, old modEntry, v string) {
	core := q.id == ""
	if old.folder {
		a.notify("Update available. Editable folders are preserved. Update the source manually.")
		return
	}
	if e := a.canUpdate(core); e != nil {
		a.notify("Update available. " + e.Error() + " and check again.")
		return
	}
	prompt := fmt.Sprintf("%s\n%s → %s\n%s\n\n", q.name, q.version, v, q.repo)
	if strings.Contains(v, "-") {
		prompt += "This is a prerelease.\n\n"
	}
	if core {
		prompt += "Install the DSE core and close the launcher? Reopen DSE to use the new version. Mods and Data stay in place."
	} else {
		prompt += "Download the ZIP for review? You can check permissions before installing."
	}
	prompt += "\n\nOnly update from trusted repositories. Keep independent copies of your saves and DSE Data."
	if msgBox(a.win, "Update available", prompt, 0x124) != 6 {
		return
	}
	a.notify("Downloading and verifying " + q.name + " " + v + "…")
	a.asyncGit(func(ctx context.Context, c githubClient) func() {
		b, err := c.download(ctx, q, v)
		var next modPackage
		var files map[string][]byte
		if err == nil {
			if core {
				files, err = unpackCore(b, v)
			} else {
				next, err = validatedMod(q, v, b)
			}
		}
		return func() {
			if err != nil {
				a.error(err)
				return
			}
			if !core {
				review := fmt.Sprintf("%s %s by %s\n%s\n\n%s\n\nReplace %s? The previous ZIP will be saved in Update backups. Review and re-enable the new version before playing.", next.Name, next.Version, next.Author, next.URL, grantsText(next), old.file)
				if len(next.content) > 0 || len(old.pkg.content) > 0 {
					if !a.lib.preview {
						if err := a.checkNativeUpdate(old.pkg, next); err != nil {
							a.error(err)
							return
						}
					}
					review += "\n\nKeep the original native package with its saves. A different content set can change item IDs."
				}
				if msgBox(a.win, "Install mod update?", review, 0x134) != 6 {
					a.notify("Update cancelled.")
					return
				}
			}
			if e := a.canUpdate(core); e != nil {
				a.error(e)
				return
			}
			if !core {
				_, e := a.lib.installMod(old, v, b)
				if e != nil {
					a.error(e)
					return
				}
				delete(a.git.checks, q.id)
				a.populate(q.id)
				a.notify(q.name + " updated to " + v + ". Review Details before enabling.")
				return
			}
			exe, e := os.Executable()
			if e != nil || !strings.EqualFold(filepath.Base(exe), "DSE.exe") || filepath.Dir(exe) != a.lib.home {
				a.error(errors.New("open the original DSE.exe to update"))
				return
			}
			backup, e := installCore(a.lib.home, files)
			if e != nil {
				a.error(e)
				return
			}
			msgBox(a.win, "DSE updated", "Installed DSE "+v+". Reopen DSE after this window closes.\n\nPrevious files: "+backup, 0x40)
			user.NewProc("PostMessageW").Call(a.win, 0x10, 0, 0)
		}
	})
}
