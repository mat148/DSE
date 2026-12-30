//go:build events && 386

package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// Restrict a pre-character or isolated research session to its listed
// sites in the hash-verified, non-relocatable x86 game.
type frameProbe struct {
	sites    []gameSite
	visit    func(gameSite, *[179]uint32) error
	ready    func()
	complete func() bool
}

func (d *session) sites() []gameSite {
	if d.probe != nil {
		return d.probe.sites
	}
	return gameSites[:]
}

type session struct {
	hud          hudRenderer
	storage      storageService
	probe        *frameProbe
	armed        chan<- struct{} // Optional one-shot signal for the isolated playtest.
	bar          hotbar
	perf         profile
	awareness    awarenessStats
	p            process
	pid, tid     uint32
	proc, thread uintptr
	installed    [len(gameSites)]bool
	log          eventLog
	actions      *actionGate
	play         *playSession
}

func (d *session) check(i int, armed bool) error {
	s := d.sites()[i]
	b := make([]byte, len(s.instruction))
	if e := d.p.read(uintptr(s.pc), b); e != nil {
		return e
	}
	want := s.instruction
	if armed {
		want = "\xcc" + want[1:]
	}
	if string(b) != want {
		return fmt.Errorf("unexpected instruction at %s", s.name)
	}
	return nil
}
func (d *session) change(i int, armed bool) error {
	if d.installed[i] == armed {
		return d.check(i, armed)
	}
	if e := d.check(i, !armed); e != nil {
		return e
	}
	s := d.sites()[i]
	op := s.instruction[0]
	if armed {
		op = 0xcc
	}
	var n uintptr
	ok, _, e := kernel.NewProc("WriteProcessMemory").Call(d.proc, uintptr(s.pc), uintptr(unsafe.Pointer(&op)), 1, uintptr(unsafe.Pointer(&n)))
	if ok == 0 || n != 1 {
		return fmt.Errorf("breakpoint %s: %v", s.name, e)
	}
	d.installed[i] = armed
	if ok, _, e = kernel.NewProc("FlushInstructionCache").Call(d.proc, uintptr(s.pc), 1); ok == 0 {
		return e
	}
	return d.check(i, armed)
}
func (d *session) restore() error {
	var failures error
	for i := range d.sites() {
		failures = errors.Join(failures, d.change(i, false))
	}
	return failures
}

const (
	bp      = 0x80000003
	single  = 0x80000004
	handled = 0x10002
	pass    = 0x80010001
)

func (d *session) wants(s gameSite) bool {
	if d.play != nil {
		return d.play.wants(s, d.log.core)
	}
	return enabledSite(s, d.log.core, d.actions != nil)
}
func stoppingNow(stop <-chan struct{}) bool {
	select {
	case <-stop:
		return true
	default:
		return false
	}
}

// Stop may arrive during an engine callback. Keep its completion sites
// armed until the game has consumed every temporary value.
func (d *session) draining() bool {
	return d.bar.saving || d.bar.busy || d.storage.turn != nil || d.play != nil && (d.play.cast.sp != 0 || d.play.chase.pending.ptr != 0)
}

func (d *session) verifyDetached() error {
	if !d.p.alive() {
		return nil
	}
	var attached uint32
	ok, _, err := kernel.NewProc("CheckRemoteDebuggerPresent").Call(uintptr(d.p.h), uintptr(unsafe.Pointer(&attached)))
	if ok == 0 {
		return fmt.Errorf("cannot confirm debugger disconnect: %w", err)
	}
	if attached != 0 {
		return errors.New("game still reports a debugger after detach")
	}
	for i := range d.sites() {
		if err := d.check(i, false); err != nil {
			return fmt.Errorf("post-detach verification: %w", err)
		}
	}
	return nil
}

func (d *session) loop(stop <-chan struct{}) (loopErr error) {
	if len(d.sites()) > len(d.installed) {
		return errors.New("too many sites")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	k := kernel.NewProc
	for i := range d.sites() {
		if e := d.check(i, false); e != nil {
			return e
		}
	}
	if stoppingNow(stop) {
		return nil
	}
	if ok, _, e := k("DebugActiveProcess").Call(uintptr(d.pid)); ok == 0 {
		return fmt.Errorf("attach: %v", e)
	}
	// Keep Windows' default debugger exit semantics. Never leave an
	// unmonitored game running with breakpoints after a fatal debugger fault.
	d.log.calcs = make(calculations)
	start := time.Now()
	if d.actions != nil {
		defer func() {
			loopErr = errors.Join(loopErr, d.actions.cancel(&d.log, time.Since(start).Milliseconds(), "stopped"))
		}()
	}
	var ev [48]uint32
	pending := -1
	var hit hitStep
	var result error
	ready, stopping := false, false
	var at int64
	var began time.Time
	var world worldTracker
	lastSample := time.Now()
	sample := func() {
		lastSample = time.Now()
		if d.probe == nil && ready && !stopping && pending < 0 && result == nil && (d.play == nil || d.play.cast.sp == 0 && d.play.chase.pending.ptr == 0 && d.storage.turn == nil) {
			w, readErr := reader(d.p.read).worldView()
			ms := time.Since(start).Milliseconds()
			result = world.observe(&d.log, w, readErr, ms)
			if result == nil && d.play != nil {
				result = d.play.idle(&d.log, d.p.read, &world, ms)
				if result == nil && d.play.hud != nil && !d.hud.disabled && len(d.play.capture.storageRules) > 0 && !world.gap && !world.previous.down && world.previous.player != 0 && world.previous.equal(world.candidate) {
					result = d.scheduleContainer(world.previous.depth == pocketDepth)
				}
				if result == nil && d.bar.needsDraw(d.play) {
					result = d.scheduleBar()
				}
			}
			if result == nil && d.actions != nil {
				result = d.actions.poll(&d.log, &world, ms)
			}
		}

	}
	for {
		if ready && !stopping && pending < 0 && !d.draining() {
			select {
			case <-stop:
				stopping = true
			default:
				if d.probe != nil && d.probe.complete != nil && d.probe.complete() {
					stopping = true
				}
			}
			if result != nil {
				stopping = true
			}
			if stopping {
				if d.bar.base != 0 {
					// Do not remove a selected item halfway through rendering it.
					if e := d.scheduleBar(); e != nil {
						return e
					}
				} else if ok, _, e := k("DebugBreakProcess").Call(d.proc); ok == 0 {
					fmt.Println("Stop request failed. Retrying.", e)
					stopping = false
				}
			}
		}
		// With a HUD, presentation events can arrive faster than the idle
		// timeout indefinitely. Sample only between completed debug events.
		if d.play != nil && d.play.hud != nil && !d.hud.disabled && time.Since(lastSample) >= worldInterval*time.Millisecond && pending < 0 && ready && !stopping && result == nil && d.play.cast.sp == 0 && d.play.chase.pending.ptr == 0 && d.storage.turn == nil && !d.bar.saving && !d.bar.busy {
			sample()
		}
		ok, _, err := k("WaitForDebugEvent").Call(uintptr(unsafe.Pointer(&ev)), worldInterval)
		if ok == 0 {
			if err == syscall.Errno(121) {
				if d.play == nil || d.play.hud == nil || d.hud.disabled {
					sample()
				}
				continue
			}
			return fmt.Errorf("debug wait: %v", err)
		}
		tid := ev[2]
		finished := -1
		status := uintptr(handled)
		detach := false
		switch ev[0] {
		case 3:
			if ev[3] != 0 {
				syscall.CloseHandle(syscall.Handle(ev[3]))
			}
			d.proc = uintptr(ev[4])
			if tid == d.tid {
				d.thread = uintptr(ev[5])
			}
		case 2:
			if tid == d.tid {
				d.thread = uintptr(ev[3])
			}
		case 6:
			if ev[3] != 0 {
				syscall.CloseHandle(syscall.Handle(ev[3]))
			}
		case 1:
			code, pc := ev[3], ev[6]
			switch {
			case code == bp && !ready:
				if d.thread == 0 || d.proc == 0 {
					result = errors.New("game thread unavailable")
				} else {
					for i := range d.sites() {
						if d.probe == nil && !d.wants(d.sites()[i]) {
							continue
						}
						if result = d.change(i, true); result != nil {
							break
						}
					}
				}
				if result != nil {
					detach = true
				} else {
					ready = true
					if d.probe != nil && d.probe.ready != nil {
						d.probe.ready()
					}
					if d.armed != nil {
						close(d.armed)
						d.armed = nil
					}
					fmt.Println("Recording. Press Enter here to restore instructions and detach.")
				}
			case code == bp && stopping && tid != d.tid && pending < 0:
				detach = true
			case code == bp && tid == d.tid && pending < 0:
				status = pass
				for i, s := range d.sites() {
					if pc != s.pc || !d.installed[i] {
						continue
					}
					began = time.Now()
					var regs [179]uint32
					regs[0] = 0x10007
					if yes, _, e := k("GetThreadContext").Call(d.thread, uintptr(unsafe.Pointer(&regs))); yes == 0 || regs[46] != pc+1 || regs[48]&0x100 != 0 {
						return fmt.Errorf("unexpected breakpoint context: %v", e)
					}
					quick := d.probe == nil && d.play != nil && d.play.objects != nil && !d.hud.disabled && !stopping && result == nil && (fastWalk(d.p.read, s.handler) || fastSight(d.p.read, s.handler))
					if !quick {
						if e := d.change(i, false); e != nil {
							return e
						}
					}
					at = time.Since(start).Milliseconds()
					if d.probe == nil && hudSite(s.handler) {
						if result == nil && !stopping && !stoppingNow(stop) {
							if !d.hud.disabled {
								if err := d.handleHUD(s.handler, &regs); err != nil {
									d.hud.disabled = true
									d.storage.pending = nil
									d.hud.hide()
									d.play.hud.suspend()
									d.play.out.say("In-game HUD off for this session. " + err.Error() + ". Other mod features remain enabled.")
								}
							}
						}
					} else if d.probe != nil {
						if result == nil && !stopping {
							result = d.probe.visit(s, &regs)
						}
					} else if d.play != nil && s.handler == storageQueue {
						if e := d.storageStep(&regs, stopping || result != nil || stoppingNow(stop)); e != nil {
							if d.storage.turn != nil {
								return e
							}
							result = errors.Join(result, e)
						}
						hit = hitStep{}
					} else if d.play != nil && awarenessSite(s.handler) {
						if result == nil && !stopping && !stoppingNow(stop) {
							d.awareness.apply(d.play.capture, d.p.read, s.handler, &regs)
						}
						hit = hitStep{}
					} else if d.play != nil && pursuitSite(s.handler) {
						if e := d.handlePursuit(s.handler, &regs, stopping || result != nil || stoppingNow(stop)); e != nil {
							result = errors.Join(result, e)
						}
						hit = hitStep{}
					} else if d.play != nil && barSite(s.handler) {
						if err := d.handleBar(s, &regs, at, stopping || result != nil || stoppingNow(stop)); err != nil {
							if result == nil {
								result = err
							} else {
								result = errors.Join(result, err)
							}
							// A save must never resume with unowned data in the slots.
							if s.handler == barSave || s.handler == barDestroy && d.bar.base != 0 || s.handler == barDraw && stopping && d.bar.base != 0 {
								return result
							}
						}
						hit = hitStep{}
					} else if d.play != nil && (castSite(s.handler) || s.handler == saveDone) {
						if err := d.play.before(d.p.read, d.writeStat, s, &regs, at, stopping || result != nil || stoppingNow(stop)); err != nil {
							result = errors.Join(result, err)
						}
						hit = hitStep{}
					} else if s.handler == spellCalc || s.handler == attackCalc {
						d.log.zero = d.log.calcs.observe(d.p.read, s, &regs)
						hit = hitStep{}
					} else {
						hit = readHit(d.p.read, s, &regs)
						if d.play != nil && !stopping && result == nil && !stoppingNow(stop) {
							switch s.handler {
							case hurtPlayer:
								d.play.protect(d.p.read, d.log.trace.teb, &hit, &regs)
							case hurtMonster:
								d.play.protectMonster(d.p.read, d.log.trace.teb, &hit, &regs)
							}
						}
					}
					// Both built-in tooltip helpers return to the same draw loop.
					// The inventory helper uses caller cleanup and preserves the caller's stack.
					// A blocked native path resumes at its own allocation cleanup.
					if quick {
						if s.handler == objectSightCheck {
							regs[46] = sightBranch(regs[44])
						} else {
							regs[46] = walkBranch(s.handler, byte(regs[43]))
						}
						finished = i
					}
					if quick || d.probe == nil && (s.handler == storageWorldTip && regs[46] == inventoryTip || barrierSkip(s.handler, regs[46])) {
						if !quick {
							if e := d.change(i, true); e != nil {
								return e
							}
						}
						if yes, _, e := k("SetThreadContext").Call(d.thread, uintptr(unsafe.Pointer(&regs))); yes == 0 {
							return e
						}
						status = handled
						break
					}
					regs[46] = pc
					regs[48] |= 0x100
					if yes, _, e := k("SetThreadContext").Call(d.thread, uintptr(unsafe.Pointer(&regs))); yes == 0 {
						return e
					}
					pending = i
					status = handled
					break
				}
			case code == single && tid == d.tid && pending >= 0 && pc == d.sites()[pending].pc+uint32(len(d.sites()[pending].instruction)):
				s := d.sites()[pending]
				if d.probe == nil && (s.handler == storageQueue || hudSite(s.handler) || pursuitSite(s.handler) || awarenessSite(s.handler)) {
					// Input, presentation and monster decisions have no post-step event.
				} else if d.probe != nil {
					detach = result != nil
				} else if d.play != nil && barSite(s.handler) {
					if s.handler == barChoose {
						if err := d.bar.unblock(d.p.read, d.writeStat); err != nil {
							result = errors.Join(result, err)
						}
					}
					if (s.handler == barDraw || s.handler == barDestroy) && d.bar.base == 0 && (stopping || result != nil || stoppingNow(stop)) {
						detach = true
					}
				} else if d.play != nil && (s.handler == turnWrite || castSite(s.handler) || s.handler == saveDone) {
					end := stopping || result != nil || stoppingNow(stop)
					if s.handler != turnWrite || d.play.writes {
						result = errors.Join(result, d.play.after(d.p.read, d.writeStat, &d.log.tr, s, at, end))
					}
					if s.handler == turnWrite {
						result = errors.Join(result, d.pursuitTurn(end || result != nil))
					}
					if result != nil {
						detach = true
					}
				} else if s.handler == turnWrite {
					select {
					case <-stop:
						result = d.actions.cancel(&d.log, at, "stopped")
					default:
						result = d.actions.turn(&d.log, d.p.read, d.writeStat, at)
					}
					if result != nil {
						detach = true
					}
				} else if s.handler != spellCalc && s.handler != attackCalc || d.log.zero != nil {
					first := 0
					if (hit.guarded || hit.absorbed > 0) && d.play != nil {
						first = len(d.play.events)
					}
					if e := d.log.capture(d.p.read, s, hit, at); e != nil {
						result = e
						detach = true
					}
					if hit.guarded && d.play != nil {
						d.play.guardResult(hit, first)
					} else if hit.absorbed > 0 && d.play != nil {
						d.play.shieldResult(hit, first)
					}
				}
				if detach && (d.bar.base != 0 || d.draining()) {
					detach = false
				}
				// Movement and turn sites can become unnecessary during this very step.
				rearm := d.probe != nil || !(hudSite(s.handler) || s.handler == storageQueue || pursuitSite(s.handler) || awarenessSite(s.handler) || s.handler == turnWrite) || d.wants(s) || s.handler == storageQueue && d.storage.turn != nil
				if !detach && rearm && s.handler != barDraw && !(d.hud.disabled && hudSite(s.handler)) {
					if e := d.change(pending, true); e != nil {
						result = e
						detach = true
					}
				}
				finished = pending
				pending = -1
			default:
				status = pass
			}
		}
		// Complete the current native iteration before servicing stop or
		// capture errors. The second comparison must see the same end value.
		if detach && (pending >= 0 || d.bar.base != 0 || d.draining()) {
			detach = false
		}
		if detach {
			if e := d.restore(); e != nil {
				return fmt.Errorf("restore failed: %v", e)
			}
		}
		if yes, _, e := k("ContinueDebugEvent").Call(uintptr(d.pid), uintptr(tid), status); yes == 0 {
			return e
		}
		if finished >= 0 {
			d.perf.add(d.sites()[finished], time.Since(began))
		}
		if ev[0] == 5 {
			if ev[3] != 0 && d.play != nil {
				return fmt.Errorf("Dredmor exited unexpectedly (code %x). Check Backups before loading again", ev[3])
			}
			fmt.Println("Game exited.")
			return nil
		}
		if detach {
			if yes, _, e := k("DebugActiveProcessStop").Call(uintptr(d.pid)); yes == 0 {
				return fmt.Errorf("detach: %v", e)
			}
			if e := d.verifyDetached(); e != nil {
				return errors.Join(result, e)
			}
			fmt.Println("Restored and detached.")
			return result
		}
	}
}
func (d *session) writeStat(addr uintptr, value int32) error {
	var n uintptr
	ok, _, err := kernel.NewProc("WriteProcessMemory").Call(d.proc, addr, uintptr(unsafe.Pointer(&value)), 4, uintptr(unsafe.Pointer(&n)))
	if ok == 0 || n != 4 {
		return fmt.Errorf("stat write: %v", err)
	}
	return nil
}
func runEvents(input *bufio.Reader, core, actions bool) error {
	pid, e := findGame()
	if e != nil {
		return e
	}
	h, e := syscall.OpenProcess(0x1010, false, pid)
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(h)
	d := session{pid: pid, p: process{h}}
	d.log.core = core
	if e = d.p.verify(); e != nil {
		return e
	}
	r := reader(d.p.read)
	d.log.trace.teb = gameThread(r, pid)
	if d.log.trace.teb == 0 {
		return errors.New("no unique game thread")
	}
	if d.tid, e = r.word(d.log.trace.teb + 36); e != nil || d.tid == 0 {
		return errors.New("invalid thread ID")
	}
	if _, e = d.log.refresh(r); e != nil {
		return e
	}
	path, e := os.Executable()
	if e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(filepath.Dir(path), time.Now().Format("DSE-20060102-150405-events.csv")), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer f.Close()
	if e = d.log.start(f); e != nil {
		return e
	}
	jf, e := os.OpenFile(strings.TrimSuffix(f.Name(), ".csv")+".jsonl", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer jf.Close()
	if actions {
		d.actions = &actionGate{path: jf.Name(), player: d.log.tr.player}
	}
	stream := newStream(d.log.out, jf, core, filepath.Base(f.Name()))
	d.log.enqueue = stream.push
	stop := make(chan struct{})
	interrupts := make(chan os.Signal, 1)
	signal.Notify(interrupts, os.Interrupt)
	defer signal.Stop(interrupts)
	go func() { input.ReadString('\n'); close(stop) }()
	done := make(chan struct{})
	defer close(done)
	request := make(chan struct{})
	go func() {
		select {
		case <-stop:
		case <-interrupts:
		case <-stream.done:
		case <-done:
			return
		}
		close(request)
	}()
	loopErr := d.loop(request)
	if e = errors.Join(loopErr, stream.finish(loopErr == nil)); e != nil {
		return e
	}
	pf, e := os.OpenFile(strings.TrimSuffix(f.Name(), "-events.csv")+"-profile.csv", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if e != nil {
		return e
	}
	defer pf.Close()
	fmt.Printf("%d events.\n", d.log.seq)
	return d.perf.report(pf)
}
func recorderMain() {
	actions := len(os.Args) == 2 && os.Args[1] == "--actions"
	core := actions || len(os.Args) == 2 && os.Args[1] == "--core"
	if len(os.Args) > 1 && !core {
		fmt.Println("Usage: DSE-Events.exe [--core | --actions]")
		os.Exit(2)
	}
	if core {
		fmt.Println("Core mode: no damage breakdown or zero totals.")
	}
	fmt.Println("DSE Events 0.11.0-dev | Experimental Windows debugger")
	fmt.Println("Use a disposable character. Temporary software breakpoints pause and modify the running game. Closing this window or a debugger failure can terminate the game and lose unsaved progress.")
	confirmation := "EVENTS"
	if actions {
		confirmation = "ACTIONS"
		fmt.Println("Scripts with access to this folder can change gold, HP and MP. Changes can persist in saves. Use trusted scripts and a disposable character.")
	}
	fmt.Println("Type", confirmation, "and press Enter to attach, or press Enter alone to cancel.")
	input := bufio.NewReader(os.Stdin)
	line, e := input.ReadString('\n')
	if e != nil || strings.TrimSpace(line) != confirmation {
		return
	}
	if e = runEvents(input, core, actions); e != nil {
		fmt.Println("Stopped:", e)
		time.Sleep(3 * time.Second)
		os.Exit(1)
	}
}
