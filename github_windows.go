//go:build events && alpha && 386

package main

import (
	"context"
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"
)

type gitPanel struct {
	token  string
	cancel context.CancelFunc
	result chan func()
	setup  bool
	checks map[string]ghStatus
}

func (a *manager) githubLayout() error {
	field, e := a.child("EDIT", "", 0x00800080, uiRepo, 442, 361, 177, 31)
	if e != nil {
		return e
	}
	send(field, 0xc5, 180, 0)
	a.placeholder("GitHub URL or owner/repo")
	return nil
}
func (a *manager) placeholder(text string) {
	send(a.controls[uiRepo], 0x1501, 1, uintptr(unsafe.Pointer(wide(text))))
}
func (a *manager) gitButtons() {
	busy := a.git.result != nil
	ready := !busy && !a.active && a.preview == nil
	for _, id := range []uintptr{uiRepo, uiGithub, uiCheck, uiSign} {
		enable(a.controls[id], ready)
	}
	if busy {
		for _, id := range []uintptr{uiStart, uiSteam, uiImport, uiRefresh, uiToggle, uiRestore} {
			enable(a.controls[id], false)
		}
		enable(a.controls[uiSign], true)
	}
	label := "Sign in"
	if busy {
		label = "Cancel"
	} else if a.git.token != "" {
		label = "Sign out"
	} else if a.git.setup {
		label = "Connect"
	}
	a.title(uiSign, label)
	a.title(uiGithub, "Add / link")
	if a.git.setup {
		a.title(uiGithub, "Back")
		enable(a.controls[uiCheck], false)
	}
}
func (a *manager) asyncGit(task func(context.Context, githubClient) func()) {
	ctx, cancel := context.WithTimeout(context.Background(), 16*time.Minute)
	ch := make(chan func(), 1)
	a.git.cancel = cancel
	a.git.result = ch
	client := githubClient{token: a.git.token}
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
		done()
		a.update()
	default:
	}
}
func (a *manager) gitClick(id uintptr) {
	var b [182]uint16
	user.NewProc("GetWindowTextW").Call(a.controls[uiRepo], uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	raw := syscall.UTF16ToString(b[:])
	if a.git.result != nil {
		a.stopGit()
		if loginCode.MatchString(raw) {
			a.endSetup()
		}
		a.addLine("GitHub request cancelled.")
		a.update()
		return
	}
	if id == uiSign {
		if a.git.token != "" {
			a.git.token = ""
			a.git.checks = nil
			refresh(a.controls[uiList])
			a.addLine("Signed out of GitHub.")
			a.update()
			return
		}
		client := a.lib.choices.ClientID
		if a.git.setup || publicClient.MatchString(raw) {
			client = raw
		}
		if !publicClient.MatchString(client) {
			a.git.setup = true
			setTitle(a.controls[uiRepo], "")
			a.placeholder("GitHub App client ID")
			a.addLine("Enter your public GitHub App client ID (Iv…) and choose Connect. See Player guide for setup. Never enter a token or secret.")
			a.update()
			return
		}
		a.startLogin(client)
		return
	}
	if a.git.setup {
		a.endSetup()
		a.update()
		return
	}
	if id == uiCheck {
		if e := a.lib.refresh(); e != nil {
			a.error(e)
			return
		}
		current, _ := a.selected()
		a.populate(current.pkg.ID)
		queries := []ghCheck{{"", "DSE", officialRepo, alphaVersion}}
		for _, e := range a.lib.entries {
			if e.valid() {
				p := e.pkg
				queries = append(queries, ghCheck{p.ID, p.Name, a.lib.repository(p), p.Version})
			}
		}
		a.addLine("Checking DSE and linked mods on GitHub, including prereleases…")
		a.asyncGit(func(ctx context.Context, g githubClient) func() {
			out := map[string]ghStatus{}
			for _, q := range queries {
				if ctx.Err() != nil {
					break
				}
				out[q.id] = g.check(ctx, q)
			}
			return func() {
				a.git.checks = out
				for _, q := range queries {
					s, ok := out[q.id]
					if !ok {
						a.addLine("Version check timed out.")
						break
					}
					line := q.name + " " + q.version + "  /  " + s.summary
					if s.available != "" {
						line += "  (" + s.available + ")"
					}
					a.addLine(line)
				}
				refresh(a.controls[uiList])
			}
		})
		return
	}
	repo, e := githubRepo(raw)
	if e != nil {
		a.error(e)
		return
	}
	a.addLine("Reading " + repo + "…")
	a.asyncGit(func(ctx context.Context, g githubClient) func() {
		v, err := g.latest(ctx, repo)
		var x ghInstall
		if err == nil {
			x, err = g.download(ctx, v)
		}
		return func() {
			if err != nil {
				a.error(err)
				return
			}
			p := x.pkg
			prompt := fmt.Sprintf("%s   %s\n%s   /   %s\n%s\n\n%s\n\n", p.Name, p.Version, repo, x.source, p.ID, grantsText(p))
			if e := a.lib.refresh(); e != nil {
				a.error(e)
				return
			}
			if i := a.lib.find(p.ID); i >= 0 {
				old := a.lib.entries[i]
				if !old.valid() {
					a.error(errors.New("resolve duplicate or blocked packages before linking"))
					return
				}
				if msgBox(a.win, "Link GitHub source?", prompt+"Track this source for installed "+old.pkg.Name+" "+old.pkg.Version+"? Existing files will stay in place.", 0x134) != 6 {
					return
				}
				if e := a.lib.linkRepo(p.ID, repo); e != nil {
					a.error(e)
					return
				}
				a.addLine(old.pkg.Name + " linked to " + repo + ". " + versionStatus(old.pkg.Version, p.Version) + " (" + p.Version + ").")
			} else {
				if msgBox(a.win, "Install from GitHub?", prompt+"Install this mod disabled? Only install software from authors you trust.", 0x134) != 6 {
					return
				}
				if e := a.lib.addGithub(repo, x); e != nil {
					a.error(e)
					return
				}
				a.addLine("Installed " + p.Name + " " + p.Version + ". Review and enable it to play.")
			}
			setTitle(a.controls[uiRepo], "")
			delete(a.git.checks, p.ID)
			a.populate(p.ID)
		}
	})
}
func (a *manager) endSetup() {
	a.git.setup = false
	setTitle(a.controls[uiRepo], "")
	a.placeholder("GitHub URL or owner/repo")
}
func (a *manager) startLogin(client string) {
	a.asyncGit(func(ctx context.Context, g githubClient) func() {
		d, e := g.begin(ctx, client)
		deadline := time.Now().Add(time.Duration(d.Expires) * time.Second)
		return func() {
			if e != nil {
				a.error(e)
				return
			}
			if msgBox(a.win, "Connect to GitHub", "Your one-time code is\n\n"+d.Code+"\n\nChoose OK to open "+deviceURL+". Enter the code there and review the app permissions. Keep DSE open.", 0x41) != 1 {
				return
			}
			if e := openTarget(a.win, deviceURL); e != nil {
				a.error(e)
				return
			}
			a.endSetup()
			setTitle(a.controls[uiRepo], d.Code)
			a.addLine("Waiting for GitHub approval. Enter the code shown in the GitHub field.")
			a.asyncGit(func(ctx context.Context, g githubClient) func() {
				ctx, cancel := context.WithDeadline(ctx, deadline)
				defer cancel()
				token, err := g.authorize(ctx, client, d, pauseLogin)
				return func() {
					a.endSetup()
					if err != nil {
						a.error(err)
						return
					}
					c := a.lib.choices
					c.ClientID = client
					if err := a.lib.saveChoices(c); err != nil {
						a.error(err)
					}
					a.git.token = token
					a.addLine("Signed in to GitHub for this session.")
				}
			})
		}
	})
}
