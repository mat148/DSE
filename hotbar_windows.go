//go:build events && 386

package main

import (
	"errors"
	"fmt"
	"unsafe"
)

// All native data is private to this one debug session. Use ordinary RW
// pages, no executable allocation, new thread, module or on-disk patch.
func (d *session) openBar() error {
	const size = barStride * spellSlots
	r := reader(d.p.read)
	if d.play == nil || d.play.abilities == nil || !d.play.ownsPlayer(r) {
		return errNextCharacter
	}
	if fn, e := r.word(barClass + 0xd4); e != nil || fn != barActivate {
		return errors.New("spell item class mismatch")
	}
	ptr, _, err := kernel.NewProc("VirtualAllocEx").Call(d.proc, 0, size, 0x3000, 4)
	if ptr == 0 {
		return fmt.Errorf("cannot reserve temporary spell display data: %v", err)
	}
	d.bar = hotbar{base: uint32(ptr), player: d.play.player}
	if !valid(d.bar.base) || uint64(ptr)+size > 0xffff0000 {
		return errors.New("spell bar allocation outside supported range")
	}
	return nil
}
func (d *session) displayRecord(i int, data []byte, initial bool) error {
	if d.bar.base == 0 || i < 0 || i >= len(d.bar.entries) || len(data) != barStride {
		return errors.New("invalid spell slot")
	}
	ptr := uintptr(d.bar.item(i))
	// Keep the renderer-owned SDL blit cache intact on status changes.
	write := func(offset, end int) error {
		var count uintptr
		n := uintptr(end - offset)
		ok, _, err := kernel.NewProc("WriteProcessMemory").Call(d.proc, ptr+uintptr(offset), uintptr(unsafe.Pointer(&data[offset])), n, uintptr(unsafe.Pointer(&count)))
		if ok == 0 || count != n {
			return fmt.Errorf("cannot update spell display data: %v", err)
		}
		return nil
	}
	if initial {
		return write(0, barStride)
	}
	if err := write(barSpell, barSmall); err != nil {
		return err
	}
	return write(barPixels, barStride)
}
func (d *session) closeBar() error {
	b := &d.bar
	if b.base == 0 {
		return nil
	}
	r := reader(d.p.read)
	if err := b.hide(r, d.writeStat, true); err != nil {
		return err
	}
	// Recheck all pages and both selection globals before freeing the block.
	cells, err := b.read(r)
	if err != nil {
		return err
	}
	for _, ptr := range cells {
		if b.index(ptr) >= 0 {
			return errors.New("temporary spell still in the bar")
		}
	}
	item, e1 := r.word(selectedItem)
	spell, e2 := r.word(selectedSpell)
	if e1 != nil || e2 != nil || b.index(item) >= 0 || b.index(spell-barSpell) >= 0 {
		return errors.New("temporary spell still selected")
	}
	ok, _, e := kernel.NewProc("VirtualFreeEx").Call(d.proc, uintptr(b.base), 0, 0x8000)
	*b = hotbar{}
	if ok == 0 {
		return fmt.Errorf("temporary spell data release: %v", e)
	}
	return nil
}

// A single frame boundary, only when a new view is ready or at Stop. An
// always-on render trap would both cost frames and starve the idle sampler.
func (d *session) scheduleBar() (err error) {
	for i, s := range gameSites {
		if s.handler == barDraw {
			if d.installed[i] {
				return nil
			}
			return d.pauseDisplay(func() error { return d.change(i, true) })
		}
	}
	return errors.New("spell bar frame boundary unavailable")
}

func (d *session) pauseDisplay(fn func() error) (err error) {
	// The idle sampler and Stop both run outside debug events. The
	// renderer can already be executing on the same page. CrossOver
	// briefly changes page protection during an instruction write.
	// Confirm suspension before changing that page, then balance
	// exactly our suspend count even if validation or the write fails.
	const failed = uintptr(0xffffffff)
	if n, _, e := kernel.NewProc("SuspendThread").Call(d.thread); n == failed {
		return fmt.Errorf("cannot pause the game for a display update: %w", e)
	}
	defer func() {
		if n, _, e := kernel.NewProc("ResumeThread").Call(d.thread); n == failed {
			err = errors.Join(err, fmt.Errorf("cannot resume the game after a display update: %w", e))
		}
	}()
	var regs [179]uint32
	regs[0] = 0x10001 // CONTEXT_CONTROL on x86
	if ok, _, e := kernel.NewProc("GetThreadContext").Call(d.thread, uintptr(unsafe.Pointer(&regs))); ok == 0 {
		return fmt.Errorf("cannot verify the paused game thread: %w", e)
	}
	return fn()
}

func (d *session) handleBar(site gameSite, regs *[179]uint32, ms int64, stopping bool) error {
	b, p, r := &d.bar, d.play, reader(d.p.read)
	switch site.handler {
	case pickerDraw, pickerClick:
		if !stopping && b.base != 0 && !b.saving && !b.busy && d.hud.surface != 0 && !d.hud.disabled {
			return d.handlePicker(site.handler, regs)
		}

	case barDraw:
		if b.saving || b.busy {
			return nil
		}
		if stopping {
			return d.closeBar()
		}
		if !b.needsDraw(p) {
			return nil
		}
		if !p.ownsPlayer(r) {
			return errNextCharacter
		}
		view := p.abilities.latest.Load()
		if view == nil || view.frame != p.last {
			return nil
		}
		if b.base == 0 {
			if err := d.openBar(); err != nil {
				return err
			}
		}
		return b.refresh(r, d.writeStat, view, d.displayRecord, p.out)
	case barDestroy:
		if regs[39] == p.player {
			if err := d.closeBar(); err != nil {
				return err
			}
			return errNextCharacter
		}
	case barSave:
		if b.base != 0 && regs[45] == b.player {
			if b.saving {
				return errors.New("nested spell bar save")
			}
			b.saving = true
			return b.hide(r, d.writeStat, false)
		}
	case barSaved:
		if b.saving && regs[45] == b.player {
			b.saving = false
			if !stopping {
				return b.publish(r, d.writeStat)
			}
		}
	case barLearn:
		if b.base != 0 && !b.saving {
			// The four observed first-empty searches use different player registers.
			holder := map[uint32]int{0x40256f: 41, 0x4026d5: 45, 0x406d90: 44, 0x4d97e5: 43}[site.pc]
			if regs[holder] == b.player {
				return b.hide(r, d.writeStat, false)
			}
		}
	case barReplace:
		if b.base != 0 && regs[42] == b.player {
			b.dirty = true
		}
	case barChoose:
		return b.choose(p, r, d.writeStat, regs, ms, stopping)
	case barCommit:
		if b.index(regs[44]-barSpell) >= 0 {
			b.busy = true
		}
		b.commit(p, r, regs, ms, stopping)
	case barReturn:
		b.busy = false
		b.request = proposal{}
	}
	return nil
}
