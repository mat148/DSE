//go:build events && alpha && 386

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	uiList = 101 + iota
	uiToggle
	uiImport
	uiRefresh
	uiFolder
	uiStart
	uiSteam
	uiGuide
	uiCombat
	uiDemo
	uiPreview
	uiRandomPeace
	uiBackups
	uiRestore
	uiAbout
	uiModCheck
	uiCheck
)

type latestState struct {
	sync.Mutex
	status displayState
	notes  []string
}

func (m *latestState) note(s string) {
	m.Lock()
	defer m.Unlock()
	if len(m.notes) < 512 {
		m.notes = append(m.notes, s)
	}
}
func (m *latestState) show(d displayState) { m.Lock(); m.status = d; m.Unlock() }
func (m *latestState) take() (displayState, []string) {
	m.Lock()
	defer m.Unlock()
	notes := m.notes
	m.notes = nil
	return m.status, notes
}

type manager struct {
	campaign chan campaignResult
	git      gitPanel
	preview  chan previewResult
	sample   previewResult
	hud      panelWindow

	win, module                                 uintptr
	scale                                       float64
	controls                                    map[uintptr]uintptr
	titles                                      map[uintptr]string
	fonts, brushes                              map[int]uintptr
	lib                                         *library
	index                                       int
	status                                      displayState
	notice                                      string
	active, stopping, closing, problem, consent bool
	stop                                        chan struct{}
	done                                        chan error
	updates                                     *latestState
}

func newManager(lib *library) *manager {
	return &manager{lib: lib, index: -1, controls: map[uintptr]uintptr{}, titles: map[uintptr]string{}, fonts: map[int]uintptr{}, brushes: map[int]uintptr{}}
}
func (a *manager) selected() (modEntry, bool) {
	if a.index < 0 || a.index >= len(a.lib.entries) {
		return modEntry{}, false
	}
	return a.lib.entries[a.index], true
}
func (a *manager) button(id uintptr, title string, x, y, w, h int) error {
	a.titles[id] = title
	_, e := a.child("BUTTON", title, 0x0b, id, x, y, w, h)
	return e
}
func (a *manager) title(id uintptr, s string) {
	if a.titles[id] == s {
		return
	}
	a.titles[id] = s
	setTitle(a.controls[id], s)
	refresh(a.controls[id])
}
func (a *manager) layout() error {
	list, e := a.child("LISTBOX", "Mods", 0x00200151, uiList, 23, 161, 319, 210)
	if e != nil {
		return e
	}
	send(list, 0x1a0, 0, uintptr(a.px(42)))
	for _, b := range []struct {
		id         uintptr
		text       string
		x, y, w, h int
	}{
		{uiModCheck, "Check mod version", 886, 121, 30, 30}, {uiCheck, "Check DSE version", 901, 44, 30, 30},
		{uiImport, "Add ZIP", 35, 383, 84, 35}, {uiRefresh, "Refresh", 126, 383, 82, 35}, {uiFolder, "Open folder", 215, 383, 115, 35},
		{uiToggle, "Enable", 777, 275, 137, 36}, {uiAbout, "Details", 668, 275, 98, 36}, {uiBackups, "Backups", 675, 380, 103, 33}, {uiRestore, "Restore", 788, 380, 126, 33}, {uiPreview, "Preview mods", 686, 380, 121, 32},
		{uiSteam, "Launch game", 22, 467, 153, 40}, {uiStart, "Connect", 186, 467, 150, 40},
		{uiCombat, "Combat details off", 375, 467, 270, 40}, {uiDemo, "Demo source", 573, 467, 185, 40}, {uiGuide, "Player guide", 655, 467, 279, 40},
	} {
		if e = a.button(b.id, b.text, b.x, b.y, b.w, b.h); e != nil {
			return e
		}
	}
	// Native auto-checkbox for keyboard navigation and screen readers.
	if _, e = a.child("BUTTON", "Allow random peaceful monsters", 3, uiRandomPeace, 382, 239, 528, 26); e != nil {
		return e
	}
	if e := a.githubLayout(); e != nil {
		return e
	}
	a.populate(a.lib.initialMod())
	return nil
}

func (a *manager) notify(text string) {
	a.notice = shortText(text, 520)
	a.problem = false
	refresh(a.win)
}

func (a *manager) error(e error) {
	if e == nil {
		return
	}
	a.notify(e.Error())
	a.problem = true
	if len(e.Error()) > 102 || strings.Contains(e.Error(), "\n") {
		msgBox(a.win, "DSE", e.Error(), 0x30)
	}
}
func (a *manager) populate(preferred string) {
	w := a.controls[uiList]
	send(w, 0x184, 0, 0)
	for _, e := range a.lib.entries {
		label := e.pkg.Name + " off"
		if !e.valid() {
			label = e.file + " blocked"
		} else if a.lib.choices.selected(e) {
			label = e.pkg.Name + " on"
		}
		sendWin.Call(w, 0x180, 0, uintptr(unsafe.Pointer(wide(label))))
	}
	a.index = a.lib.find(preferred)
	if a.index < 0 && len(a.lib.entries) > 0 {
		a.index = 0
	}
	if a.index >= 0 {
		send(w, 0x186, uintptr(a.index), 0)
	}
	visible(w, len(a.lib.entries) > 0)
	a.update()
}
func (a *manager) sourceMod() (modEntry, string) {
	if e, ok := a.selected(); ok && e.valid() && e.folder {
		return e, "Mod source"
	}
	if i := a.lib.find("developer-demo"); i >= 0 {
		return a.lib.entries[i], "Demo source"
	}
	return modEntry{}, "Demo source"
}
func (a *manager) update() {
	e, selected := a.selected()
	n, _ := a.lib.active()
	label := "Enable"
	if a.lib.choices.selected(e) {
		label = "Disable"
	}
	a.title(uiToggle, label)
	enable(a.controls[uiToggle], selected && e.valid() && !a.active && a.preview == nil)
	enable(a.controls[uiAbout], selected)
	enable(a.controls[uiRestore], !a.active && a.preview == nil)
	peace := a.controls[uiRandomPeace]
	showPeace := selected && e.hasPeaceChoice()
	visible(peace, showPeace)
	enable(peace, showPeace && !a.active && a.preview == nil)
	var checked uintptr
	if a.lib.choices.AllowRandomPeace {
		checked = 1
	}
	send(peace, 0xf1, checked, 0) // BM_SETCHECK
	visible(a.controls[uiPreview], false)
	visible(a.controls[uiDemo], false)
	source, sourceLabel := a.sourceMod()
	a.title(uiDemo, sourceLabel)
	enable(a.controls[uiDemo], source.valid() && source.folder)
	for _, id := range []uintptr{uiRefresh, uiImport, uiCombat} {
		enable(a.controls[id], !a.active && a.preview == nil)
	}
	enable(a.controls[uiStart], a.preview == nil && !a.stopping && (a.active || n > 0))
	enable(a.controls[uiPreview], a.preview == nil && !a.active && n > 0)
	if a.lib.choices.Full {
		a.title(uiCombat, "Combat details on")
	} else {
		a.title(uiCombat, "Combat details off")
	}
	if a.active {
		a.title(uiStart, "Stop DSE")
		if a.stopping {
			a.title(uiStart, "Stopping...")
		}
	} else {
		a.title(uiStart, "Connect")
	}
	if a.status.panels != nil {
		title := "Hide panels"
		if a.hud.hidden {
			title = "Show panels"
		}
		a.title(uiSteam, title)
	} else {
		a.title(uiSteam, "Launch game")
	}
	enable(a.controls[uiSteam], !a.stopping && !a.status.monsterReady && (a.status.character == "" || a.status.panels != nil))
	a.gitButtons()
	if a.campaign != nil {
		for _, id := range []uintptr{uiStart, uiSteam, uiToggle, uiRestore, uiImport, uiRefresh, uiRandomPeace, uiList, uiCheck, uiModCheck, uiPreview} {
			enable(a.controls[id], false)
		}
	}
	refresh(a.win)
}
func (a *manager) importFile(name string) {
	a.dismissPreview()
	if a.campaign != nil || a.git.result != nil || a.active || a.preview != nil || name == "" {
		return
	}
	id, e := a.lib.importZip(name)
	if e != nil {
		a.error(e)
		return
	}
	a.problem = false
	a.populate(id)
	a.notify("Added " + id + ". Review its permissions and enable it to play.")
}
func (a *manager) details() {
	e, ok := a.selected()
	if !ok {
		return
	}
	if !e.valid() {
		msgBox(a.win, e.file, e.problem, 0x30)
		return
	}
	p := e.pkg
	s := p.Name + "   " + p.Version + "\n" + p.ID + "   /   API 1\n" + e.file
	if p.Author != "" {
		s += "\nBy " + p.Author
	}
	s += "\n\n" + p.Description + "\n\n" + grantsText(p)
	if len(p.SelfSpells) > 0 {
		s += "\nSpells   " + strings.Join(p.SelfSpells, ", ")
	}
	if len(p.TileSpells) > 0 {
		s += "\nFloor spells   " + strings.Join(p.TileSpells, ", ")
	}
	if len(p.TargetSpells) > 0 {
		s += "\nTargeted spells   " + strings.Join(p.TargetSpells, ", ")
	}
	if len(p.Drops) > 0 {
		s += "\nItems   " + strings.Join(p.Drops, ", ")
	}
	if repo := p.URL; repo != "" {
		s += "\n\nGitHub   " + repo
	}
	if check, ok := a.git.checks[p.ID]; ok && check.installed == p.Version {
		s += "\n" + check.summary + "  " + check.available
	}
	s += "\n\nPackage fingerprint\n" + p.digest
	msgBox(a.win, "Mod details", s, 0x40)
}

func (a *manager) click(id uintptr) {
	if a.campaign != nil || a.stopping || a.closing || !enabled(a.controls[id]) {
		return
	}
	current, _ := a.selected()
	switch id {
	case uiStart, uiPreview, uiToggle, uiImport, uiRefresh:
		a.dismissPreview()
	}
	switch id {
	case uiModCheck, uiCheck:
		a.gitClick(id)
	case uiRandomPeace:
		if !a.active && a.preview == nil && current.hasPeaceChoice() {
			allow := send(a.controls[uiRandomPeace], 0xf0, 0, 0) == 1 // BM_GETCHECK
			if err := a.lib.setRandomPeace(allow); err != nil {
				a.update()
				a.error(err)
				return
			}
			if allow {
				a.notify("Random peaceful starts allowed for new monsters. Other mod settings stay the same.")
			} else {
				a.notify("Random peaceful starts off for new monsters. Connect before generating a floor.")
			}
		}
		a.update()
	case uiToggle:
		if !a.active && current.valid() {
			if len(current.pkg.content) > 0 && requireClosedGame() != nil {
				a.notify("Exit Dredmor before changing native mods.")
				return
			}
			if e := a.lib.change(a.index); e != nil {
				a.error(e)
				return
			}
			a.populate(current.pkg.ID)
			if a.lib.choices.selected(current) {
				a.notify(current.pkg.Name + " enabled. " + grantsText(current.pkg) + ".")
			} else {
				if len(current.pkg.content) > 0 {
					a.notify("Disabled for next launch. Keep the mod installed. Use Launch game to check saves before playing.")
				} else {
					a.notify(current.pkg.Name + " disabled.")
				}
			}
		}
	case uiImport:
		file, err := chooseZip(a.win, "")
		if err != nil {
			a.error(err)
			return
		}
		a.importFile(file)
	case uiRefresh:
		if e := a.lib.refresh(); e != nil {
			a.error(e)
			return
		}
		a.problem = false
		a.populate(current.pkg.ID)
		n, b := a.lib.active()
		a.notify(fmt.Sprintf("List refreshed. %d enabled, %d blocked.", n, b))
	case uiFolder:
		a.error(openTarget(a.win, a.lib.mods()))
	case uiGuide:
		a.error(openTarget(a.win, filepath.Join(a.lib.home, "START HERE.txt")))
	case uiRestore:
		if !a.active && a.preview == nil {
			a.error(a.restoreSave())
		}
	case uiBackups:
		dir := filepath.Join(a.lib.data(), "Backups")
		if e := os.MkdirAll(dir, 0700); e != nil {
			a.error(e)
			return
		}
		a.error(openTarget(a.win, dir))
	case uiPreview:
		pkgs, e := a.lib.pick()
		a.populate(current.pkg.ID)
		if e != nil {
			a.error(e)
			return
		}
		a.problem = false
		a.startPreview(pkgs, nil)
	case uiAbout:
		a.details()
	case uiCombat:
		if e := a.lib.change(-1); e != nil {
			a.error(e)
			return
		}
		a.update()
		if a.lib.choices.Full {
			a.notify("Combat details on. Includes critical hits, mitigation and zero damage. May slow combat.")
		} else {
			a.notify("Combat details off. Basic damage and death events remain on.")
		}
	case uiSteam:
		if a.status.panels != nil {
			a.hud.hidden = !a.hud.hidden
			a.syncPanel()
			a.update()
			return
		}
		if _, e := findGame(); !errors.Is(e, errNoGame) {
			a.notify("Dredmor may already be open. Check the game window.")
			return
		}
		if a.lib.preview {
			if a.active {
				a.notify("Stop DSE before staging content.")
				return
			}
			root, err := documentsDir()
			if err != nil {
				a.error(err)
				return
			}
			if a.confirmPlay(saveStore{root, filepath.Join(a.lib.data(), "Saves")}, "Launch offline content?", "Only use trusted mods. Dredmor loads enabled content before Lua starts. Use disposable saves in this isolated game.") {
				if err := launchContent(a.lib); err != nil {
					a.error(err)
				} else {
					a.startPlay(true)
				}
			}
			return
		}
		if a.campaignLaunch() {
			return
		}
		a.launchSteam()
	case uiDemo:
		entry, _ := a.sourceMod()
		path, err := a.lib.sourceDir(entry)
		if err == nil {
			err = openTarget(a.win, path)
		}
		a.error(err)
	case uiStart:
		if a.active {
			a.stopPlay()
		} else {
			a.startPlay(false)
		}
	}
}

// Confirm before launching so cancellation never leaves an unattended native game.
func (a *manager) confirmPlay(store saveStore, title, prompt string) bool {
	n, _ := a.lib.active()
	if n > 0 && !a.active {
		if _, err := os.Lstat(store.journal()); !os.IsNotExist(err) {
			warning := store.recoveryHint() + "The previous session did not finish cleanly. If saving was interrupted, close Dredmor and check Backups before loading. Recovery contains copies by save slot. Choose No to open Backups, then use Restore with Dredmor closed. Choose Yes only after checking your saves. Continue?"
			if msgBox(a.win, "Check your Dredmor saves", warning, 0x134) != 6 {
				a.click(uiBackups)
				return false
			}
		}

		if !a.consent {
			if prompt == "" {
				title = "Start the DSE alpha?"
			} else {
				prompt = prompt + "\n\n"
			}
			prompt += "Use a disposable character and trusted mods. DSE copies local saves and checkpoints to Data/Backups before attaching. Keep your own backups too.\n\nDSE temporarily attaches a debugger to the supported single-player game. A crash or forced close can end the game and lose unsaved progress. Mod changes can persist in saves.\n\nDSE reconnects when you switch characters. With native mods, save and exit Dredmor before stopping DSE. Continue?"
		}
	}
	if prompt != "" && msgBox(a.win, title, prompt, 0x134) != 6 {
		return false
	}
	if n > 0 && !a.active {
		a.consent = true
	}
	return true
}

func (a *manager) launchSteam() {
	if err := openTarget(a.win, "steam://rungameid/98800"); err != nil {
		a.error(err)
		return
	}
	a.notify("Steam launch requested. Wait for Dredmor to open.")
	a.startPlay(true)
}

// Only a just-launched game may be missing from the process list.
// The session worker must still find this exact PID before it attaches.
func (l *library) matchesLaunch(id string, pid uint32, err error, auto bool) bool {
	if l.gamePID == 0 || id == "" || id != l.launched {
		return false
	}
	return (auto && errors.Is(err, errNoGame)) || (err == nil && pid == l.gamePID)
}

func (a *manager) startPlay(auto bool) {
	if n, _ := a.lib.active(); a.active || n == 0 {
		return
	}
	current, _ := a.selected()
	pkgs, e := a.lib.pick()
	a.populate(current.pkg.ID)
	if e != nil {
		a.error(e)
		return
	}
	files, id, err := mergeContent(pkgs)
	if err != nil {
		a.error(err)
		return
	}
	if a.lib.preview || len(files) > 0 {
		pid, err := findGame()
		if !a.lib.matchesLaunch(id, pid, err, auto) {
			a.error(errors.New("Close Dredmor and use Launch game in DSE to load the enabled content."))
			return
		}
	} else if a.lib.gamePID != 0 {
		if pid, err := findGame(); err == nil && pid == a.lib.gamePID {
			a.notify("Restart Dredmor after changing native content.")
			return
		}
		a.lib.gamePID = 0
	}
	root, e := documentsDir()
	if e != nil {
		a.error(e)
		return
	}
	store := saveStore{root, filepath.Join(a.lib.data(), "Saves")}
	if !a.lib.preview && len(files) == 0 {
		// A restarted manager cannot identify an already running native game.
		// Only an explicit closed-game launch may release the binding.
		if _, err := os.Lstat(store.campaignPath()); !os.IsNotExist(err) {
			a.notify("Close Dredmor and use Launch game to verify the previous native content selection.")
			return
		}
	}
	if (!auto || !a.consent) && !a.confirmPlay(store, "", "") {
		return
	}
	a.stop = make(chan struct{})
	a.done = make(chan error, 1)

	a.updates = &latestState{}
	a.active = true
	a.problem = false
	a.notice = ""
	a.update()
	opt := playOptions{previewPID: a.lib.gamePID, pkgs: pkgs, store: store, stop: a.stop, full: a.lib.choices.Full, out: playOutput{a.updates.note, a.updates.show}}
	done := a.done
	go func() { done <- opt.start() }()
}
func (a *manager) protectNative() bool {
	if a.lib.gamePID == 0 || a.lib.launched == "" {
		return false
	}
	pid, e := findGame()
	if errors.Is(e, errNoGame) || e == nil && pid != a.lib.gamePID {
		return false
	}
	msgBox(a.win, "Native mods are still loaded", "Dredmor keeps native items and recipes until it exits. Save while connected, wait for Mod data saved, then quit Dredmor before closing or stopping DSE.", 0x30)
	return true
}
func (a *manager) stopPlay() {
	if !a.active || a.stopping {
		return
	}
	if a.protectNative() {
		a.closing = false
		return
	}
	a.stopping = true
	a.hidePanel()
	close(a.stop)
	a.notify("Stopping. Keep DSE open until it disconnects.")
	a.update()
}
func (a *manager) poll() {
	defer a.syncPanel()
	a.pollGit()
	select {
	case result := <-a.campaign:
		a.campaign = nil
		if result.err != nil {
			a.error(result.err)
		} else if result.pid == 0 {
			a.lib.gamePID = 0
			a.lib.launched = ""
			if e := requireClosedGame(); e != nil {
				a.error(e)
			} else {
				a.launchSteam()
			}
		} else {
			a.lib.gamePID = result.pid
			a.lib.launched = result.id
			a.startPlay(true)
		}
		a.update()
	default:
	}
	if a.preview != nil {
		select {
		case sample := <-a.preview:
			a.preview = nil
			a.sample = sample
			a.update()
		default:
		}
	}
	if !a.active {
		return
	}
	pull := func() {
		state, notes := a.updates.take()
		if a.status != state {
			a.status = state
			a.update()
		}
		for _, s := range notes {
			if strings.HasPrefix(s, "Mod data saved for ") || strings.HasPrefix(s, "Checking existing saves") || strings.HasPrefix(s, "Verified save backup") || strings.HasPrefix(s, "No existing save") || strings.HasPrefix(s, "No matching checkpoint") || strings.HasPrefix(s, "Waiting for the next character") || strings.HasPrefix(s, "Connected to ") || strings.HasPrefix(s, "Character defeated") || strings.HasPrefix(s, "Dredmor closed") || strings.HasPrefix(s, "Stopped.") {
				a.notify(s)
			}
		}
	}
	pull()
	select {
	case e := <-a.done:
		pull()
		if e != nil {
			a.closing = false // Keep the error visible even on window close.
			a.error(e)
		} else if a.status.character == "" {
			a.notify("Stopped.")
		}
		a.active = false
		a.stopping = false
		a.status = displayState{}
		a.done = nil
		a.updates = nil
		if a.closing {
			user.NewProc("DestroyWindow").Call(a.win)
		} else {
			a.update()
		}
	default:
	}
}
func (a *manager) proc(hwnd, code, w, l uintptr) uintptr {
	switch code {
	case 0x14:
		return 1
	case 0xf:
		var ps paintInfo
		dc, _, _ := user.NewProc("BeginPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if a.win != 0 {
			a.paint(dc)
		}
		user.NewProc("EndPaint").Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 0x2c: // WM_MEASUREITEM
		if w == uiList && l != 0 {
			height := uint32(a.px(42))
			kernel.NewProc("RtlMoveMemory").Call(l+unsafe.Offsetof(measureItem{}.Height), uintptr(unsafe.Pointer(&height)), 4)
			return 1
		}
	case 0x2b:
		if l != 0 && w >= uiList && w <= uiCheck {
			var item drawItem
			kernel.NewProc("RtlMoveMemory").Call(uintptr(unsafe.Pointer(&item)), l, unsafe.Sizeof(item))
			a.draw(item)
			return 1
		}
	case 0x138, 0x133, 0x134, 0x135:
		gdi.NewProc("SetTextColor").Call(w, bgr(ink))
		gdi.NewProc("SetBkColor").Call(w, bgr(white))
		return a.brush(white)
	case 0x111:
		id, event := w&0xffff, w>>16
		if id == uiList && (event == 1 || event == 2) {
			if !a.active && !a.problem {
				a.notice = ""
			}
			a.index = int(int32(send(a.controls[uiList], 0x188, 0, 0)))
			a.update()
			if event == 2 {
				a.click(uiToggle)
			}
		} else if event == 0 && id > uiList && id <= uiCheck {
			a.click(id)
		}
		return 0
	case 0x233:
		defer shell.NewProc("DragFinish").Call(w)
		query := shell.NewProc("DragQueryFileW")
		n, _, _ := query.Call(w, ^uintptr(0), 0, 0)
		if a.active {
			a.notify("Stop DSE before adding mods.")
			return 0
		}
		if n > 32 {
			a.notify("Drop up to 32 ZIPs together.")
			return 0
		}
		for i := uintptr(0); i < n; i++ {
			var file [32768]uint16
			query.Call(w, i, uintptr(unsafe.Pointer(&file[0])), uintptr(len(file)))
			a.importFile(syscall.UTF16ToString(file[:]))
		}
		return 0
	case 0x113:
		a.poll()
		return 0
	case 0x10:
		if a.campaign != nil {
			return 0
		}
		if !a.active && a.protectNative() {
			return 0
		}
		if a.active {
			a.closing = true
			a.stopPlay()
			return 0
		}
		user.NewProc("DestroyWindow").Call(hwnd)
		return 0
	case 0x02:
		a.stopGit()
		a.destroyPanel()
		user.NewProc("PostQuitMessage").Call(0)
		return 0
	}
	v, _, _ := user.NewProc("DefWindowProcW").Call(hwnd, code, w, l)
	return v
}
func runManager() error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	home := filepath.Dir(exe)
	preview := len(os.Args) == 3 && os.Args[2] == "--content-preview" && os.Getenv("CX_BOTTLE") == "DSEContent"
	if preview {
		home = filepath.Join(home, "ContentPreview")
	}
	// Share the 0.18 mutex to prevent two launchers attaching to one game.
	mutex, _, e := kernel.NewProc("CreateMutexW").Call(0, 0, uintptr(unsafe.Pointer(wide("Local\\DSEAlpha018SingleInstance"))))
	if mutex == 0 {
		return e
	}
	defer syscall.CloseHandle(syscall.Handle(mutex))
	if e == syscall.Errno(183) {
		return errors.New("DSE is already open. Use its existing window")
	}
	lib, e := loadLibrary(home)
	if e != nil {
		return e
	}
	if preview {
		lib.preview = true
	}
	a := newManager(lib)
	defer a.release()
	if e = a.window(); e != nil {
		return e
	}
	return a.loop()
}
func main() {
	runtime.LockOSThread()
	user.NewProc("SetProcessDPIAware").Call()
	if e := runManager(); e != nil {
		msgBox(0, windowName, e.Error(), 0x10)
	}
}

func requireClosedGame() error {
	_, e := findGame()
	if errors.Is(e, errNoGame) {
		return nil
	}
	return errors.New("Close Dredmor before restoring a save. DSE must confirm the game is closed.")
}

func (a *manager) restoreSave() error {
	if err := requireClosedGame(); err != nil {
		return err
	}
	root, err := documentsDir()
	if err != nil {
		return err
	}
	s := saveStore{root, filepath.Join(a.lib.data(), "Saves")}
	if _, err = os.Stat(s.recoveryDir()); os.IsNotExist(err) {
		return errors.New("No completed recovery saves yet. Use Backups for manual recovery from a pre-session ZIP.")
	}
	path, err := pickZip(a.win, s.recoveryDir(), "Choose a verified DSE recovery ZIP")
	if err != nil || path == "" {
		return err
	}
	slot, err := s.recoverySlot(path)
	if err != nil {
		return err
	}
	warning := fmt.Sprintf("Restore %s from %s?\n\nPause Steam Cloud first. Use only your own recovery ZIP. This will roll back the entire slot, including storage containers and mod data. DSE keeps the displaced save in a separate DSE-previous folder.", slot, filepath.Base(path))
	if msgBox(a.win, "Restore saved progress?", warning, 0x134) != 6 {
		return nil
	}
	previous, err := s.restoreSlot(path, requireClosedGame)
	if err != nil {
		return err
	}
	message := "Restored " + slot + ". Verify the save before resuming cloud sync."
	if previous != "" {
		message += " Previous slot: " + previous
	}
	a.notify(message)
	msgBox(a.win, "Save restored", message, 0x40)
	return nil
}
