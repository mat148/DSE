//go:build events && 386

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

func documentsDir() (string, error) {
	var buf [260]uint16
	// Use the shell's Documents folder, including a redirected Windows profile.
	ok, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("SHGetFolderPathW").Call(0, 5, 0, 0, uintptr(unsafe.Pointer(&buf[0])))
	if ok != 0 || buf[0] == 0 {
		return "", errors.New("Windows could not locate your Documents folder")
	}
	return filepath.Join(syscall.UTF16ToString(buf[:]), "Gaslamp Games", "Dungeons of Dredmor"), nil
}
func waitStopped(stop <-chan struct{}, ms int) bool {
	select {
	case <-stop:
		return true
	case <-time.After(time.Duration(ms) * time.Millisecond):
		return false
	}
}

type playOptions struct {
	previewPID uint32
	pkgs       []modPackage
	store      saveStore
	stop       <-chan struct{}
	out        playOutput
	full       bool
}

func (o playOptions) start() error {
	if len(o.pkgs) == 0 {
		return errors.New("enable at least one mod")
	}
	o.out.say("Waiting for Dungeons of Dredmor. Start the game if it is closed.")
	deadline := time.Now().Add(12 * time.Second)
	for !stoppingNow(o.stop) {
		pid, e := findGame()
		if o.previewPID != 0 && errors.Is(e, errNoGame) {
			if !deadline.IsZero() {
				if time.Now().After(deadline) {
					return errors.New("Dredmor did not appear. Choose Connect if it opens, or use Launch game to retry")
				}
				if waitStopped(o.stop, 200) {
					return nil
				}
				continue
			}
			o.out.say("Dredmor closed.")
			return nil
		}
		if o.previewPID != 0 && (e != nil || pid != o.previewPID) {
			return errors.New("DSE-launched game closed. Use Launch game to restart")
		}
		if errors.Is(e, errNoGame) {
			if waitStopped(o.stop, 500) {
				return nil
			}
			continue
		}
		if e != nil {
			return e
		}
		deadline = time.Time{}
		e = o.watchGame(pid)
		if e != nil && e != errNextCharacter {
			return e
		}
		if stoppingNow(o.stop) {
			return nil
		}
		o.out.show(displayState{})
		o.out.say("Waiting for the next character. Load a save or start a new game.")
		if waitStopped(o.stop, 400) {
			return nil
		}
	}
	return nil
}
func (o playOptions) watchGame(pid uint32) error {
	h, e := syscall.OpenProcess(0x1010, false, pid)
	if e != nil {
		if _, err := findGame(); errors.Is(err, errNoGame) {
			return errNextCharacter
		}
		return fmt.Errorf("game access denied, run both programs as the same user. %w", e)
	}
	defer syscall.CloseHandle(h)
	d := session{pid: pid, p: process{h}}
	if e = d.p.verify(); e != nil {
		if !d.p.alive() {
			return errNextCharacter
		}
		return e
	}
	d.log.core = !o.full
	return o.waitCharacter(&d)
}
func (o playOptions) waitCharacter(d *session) error {
	o.out.say("Checking existing saves before connecting. Please wait.")
	backup, err := o.store.backup(o.stop)
	if errors.Is(err, backupCancelled) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("Save backup failed. DSE did not attach. %w", err)
	}
	if backup != "" {
		o.out.say("Verified save backup: " + backup)
		if err = o.store.checkSync(backup, o.stop, func(msg string) { o.out.say(msg) }); errors.Is(err, backupCancelled) {
			return nil
		} else if err != nil {
			return err
		}
	} else {
		o.out.say("No existing save files to back up.")
	}
	if stoppingNow(o.stop) {
		return nil
	}
	if !d.p.alive() {
		return errNextCharacter
	}
	o.out.say("Supported game found. Waiting for a stable character and map.")
	// Load-time declarations can affect the first floor. No events or
	// character data reach the scripts until connect validates the save.
	h := new(scriptHost)
	defer h.close()
	o.out.report(h.start(o.pkgs, newData()))
	if len(h.mods) == 0 {
		return errors.New("no mods could be loaded. See the messages above")
	}
	if err := o.store.beginSession(backup); err != nil {
		return fmt.Errorf("cannot record recovery state before attach: %w", err)
	}
	// Leave the marker in place on a panic as well as an abrupt exit.
	return o.store.endSession(o.monitorCharacter(d, h))
}
func (o playOptions) monitorCharacter(d *session, h *scriptHost) error {
	if err := o.beforeCharacter(d, h.subscriptions()); err != nil {
		return err
	}
	r := reader(d.p.read)
	var last worldView
	var unsupported int
	for !stoppingNow(o.stop) {
		if !d.p.alive() {
			return errNextCharacter
		}
		w, e := r.worldView()
		if e == nil && !w.down && w.equal(last) {
			class, e := r.word(uintptr(w.player))
			if e != nil || class != 0x5bf19c {
				return errors.New("player layout not supported")
			}
			ch, e := r.character(w.player)
			if e != nil && !errors.Is(e, unstable) {
				unsupported++
				if unsupported >= 10 {
					return fmt.Errorf("cannot identify this character. Try a simple name like Ada. %w", e)
				}
			} else {
				unsupported = 0
			}
			if e == nil {
				v, e := d.log.refresh(r)
				if e == nil && v.HP > 0 && v.Clock == w.clock && d.log.tr.player == w.player && d.log.tr.world == w.area {
					return o.connect(d, ch, w, h)
				}
			}
		}
		if e != nil || !w.equal(last) {
			unsupported = 0
		}
		last = w
		if e != nil {
			last = worldView{}
		}
		if waitStopped(o.stop, 200) {
			return nil
		}
	}
	return nil
}
func (o playOptions) connect(d *session, ch character, w worldView, h *scriptHost) error {
	r := reader(d.p.read)
	// A read during a stack change can miss the unique game thread. Retry
	// from a fresh snapshot without weakening the identity checks.
	for attempt := 0; ; attempt++ {
		if !d.p.alive() {
			return errNextCharacter
		}
		base := gameThread(r, d.pid)
		if base != 0 {
			if tid, err := r.word(base + 36); err == nil && tid != 0 {
				d.log.trace.teb, d.tid = base, tid
				break
			}
		}
		if attempt == 9 {
			return errors.New("could not identify the game thread")
		}
		if waitStopped(o.stop, 85) {
			return nil
		}
	}
	data, e := o.store.loadRun(r, ch, w)
	if e != nil {
		return fmt.Errorf("cannot restore mod data. %w", e)
	}
	if e = o.store.rememberRecovery(ch.Slot, data); e != nil {
		return e
	}
	if data.Fingerprint != "" {
		o.out.say("Restored mod data for " + ch.Name + ".")
	} else {
		o.out.say("No matching checkpoint. Starting with fresh mod data.")
	}
	mode := "off"
	if *data.Permadeath {
		mode = "on"
	}
	o.out.say("Permadeath " + mode + ". Character ID " + data.RunID[:12] + ".")
	h.data = data
	active := make([]modPackage, 0, len(h.mods))
	for _, m := range h.mods {
		active = append(active, m.pkg)
	}
	p := newPlay(ch, w.player, active)
	p.permanent = data.Permadeath
	p.out = o.out
	p.track = &d.log.tr
	if p.panels != nil {
		p.panels.pid = d.pid
	}
	if p.hud != nil || p.abilities != nil {
		if err := d.hud.open(d.pid, r); err != nil {
			p.hud = nil
			o.out.say("HUD and mod skill picker off for this session. " + err.Error() + ". Other mod features remain enabled.")
		} else {
			o.out.say(fmt.Sprintf("Game display ready at %dx%d, pitch %d.", field(d.hud.header[:], 8), field(d.hud.header[:], 12), d.hud.pitch))
		}
	}
	p.capture = h.subscriptions()
	p.inPocket = w.depth == pocketDepth
	p.configureSpells(r)
	d.log.catalog = p.catalog
	// Recheck identity after loading files and before attaching.
	current, e := r.worldView()
	if e != nil || current.player != w.player || current.area != w.area || !p.ownsPlayer(r) {
		h.close()
		return errNextCharacter
	}
	p.last, e = p.frame(&d.log, r, current)
	if e != nil || stoppingNow(o.stop) {
		h.close()
		if errors.Is(e, unstable) {
			return errNextCharacter
		}
		return e
	}
	d.play = p
	d.log.enqueue = p.enqueue
	go p.worker(h, o.store, o.out)
	started := time.Now()
	if p.hud != nil && (p.objects != nil || p.capture.hasStorage()) {
		dir, _ := d.p.imagePath()
		if dir != "" {
			dir = filepath.Dir(dir)
		}
		for _, rule := range p.capture.storageRules {
			if rule != nil {
				d.storage.art.artwork = rule.artwork
				d.storage.art.panel = rule.panel
				d.storage.art.sprite = rule.sprite
			}
		}
		d.storage.art.init(dir)
	}
	if p.hud != nil && p.capture.hasStorage() {
		o.out.say(p.capture.storageStatus(p.catalog))
	}
	if p.capture.pursuitMode() != pursuitOff {
		o.out.say("Monster pursuit ready. Waiting for Dredmor to find a detour.")
	}
	if p.capture.wantsAwareness(sightFacing) {
		o.out.say("Horizontal vision correction on.")
	}
	if p.capture.wantsAwareness(randomPeace) {
		o.out.say("Random peaceful starts off for new spawns. Existing monsters keep their state.")
	} else if p.capture.allowsRandomPeace() {
		o.out.say("Random peaceful starts allowed by player preference.")
	}
	loopErr := d.loop(o.stop)
	if p.objects != nil {
		o.out.say(p.barriers.summary())
	}
	if len(p.capture.awareness) != 0 {
		o.out.say(d.awareness.summary())
	}
	if len(p.capture.pursuits) != 0 {
		o.out.say(p.chase.summary())
	}
	if summary := d.perf.summary(); summary != "" {
		o.out.say(summary)
	}
	finishErr := p.finish(time.Since(started).Milliseconds())
	if loopErr == errNextCharacter && finishErr == nil {
		return errNextCharacter
	}
	if loopErr == nil && finishErr == nil {
		if d.p.alive() {
			o.out.say("Stopped. Verified original instructions and debugger disconnect.")
		} else {
			o.out.say("Dredmor closed.")
		}
	}
	return errors.Join(loopErr, finishErr)
}
