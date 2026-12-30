//go:build events && 386

package main

import (
	"errors"
	"fmt"
	"image"
	"time"
	"unsafe"
)

type storageTransfer struct {
	plan           storagePlan
	before         *storageWorld
	base, sp, head uint32
	step           int
}

type storageService struct {
	tipFrame  uint32
	tipItem   uint32
	ui        storageUI
	art       storageArt
	mapHits   []storageHit
	loaded    *storageWorld
	viewing   mapTile
	refresh   time.Time
	blocked   bool
	inventory bool
	panels    [2]image.Rectangle
	openAfter bool
	tipName   string
	tip       *image.RGBA
	pending   *storageRequest
	since     time.Time
	turn      *storageTransfer
}

func (s *storageService) cancel(reason string) {
	s.pending = nil
	s.openAfter = false
	s.ui.notice = reason
	s.ui.invalidate()
}

func (d *session) storagePending(q storageRequest, regs *[179]uint32) error {
	s, r := &d.storage, reader(d.p.read)
	if s.pending != nil || s.turn != nil {
		return nil
	}
	s.pending = &q
	s.openAfter = q.kind == storageInstall
	s.ui.dirty = true
	s.since = time.Now()
	s.ui.notice = "Press your Wait key to confirm. Esc cancels."
	if r.storageSpace() {
		if err := waitOnRelease(r, d.writeStat, regs); err != nil {
			s.cancel("Could not confirm. Nothing moved.")
			return err
		}
		s.ui.notice = "Waiting for Dredmor..."
	}
	return nil
}

func (d *session) reserveStorageMoves(p storagePlan, root uint32) (uint32, error) {
	size := uintptr(len(p.moves) * moveRecordSize)
	if size == 0 || size > (bagSlots+2)*moveRecordSize {
		return 0, unstable
	}
	ptr, _, e := kernel.NewProc("VirtualAllocEx").Call(d.proc, 0, size, 0x3000, 4)
	if ptr == 0 {
		return 0, fmt.Errorf("cannot prepare storage moves. %w", e)
	}
	base := uint32(ptr)
	data, err := p.records(base, root)
	if err == nil {
		var written uintptr
		ok, _, e := kernel.NewProc("WriteProcessMemory").Call(d.proc, ptr, uintptr(unsafe.Pointer(&data[0])), size, uintptr(unsafe.Pointer(&written)))
		if ok != 0 && written == size {
			return base, nil
		}
		err = fmt.Errorf("cannot prepare container data. %v", e)
	}
	return 0, errors.Join(err, d.freeStorageMoves(base))
}
func (d *session) freeStorageMoves(ptr uint32) error {
	ok, _, e := kernel.NewProc("VirtualFreeEx").Call(d.proc, uintptr(ptr), 0, 0x8000)
	if ok == 0 {
		return fmt.Errorf("could not release temporary container data. %w", e)
	}
	return nil
}

// Start only on a verified, empty native Wait. Validate the request a second
// time with the world paused. No use of cached pointers across a save/load.
func (d *session) storageStep(regs *[179]uint32, stop bool) error {
	s, p, r := &d.storage, d.play, reader(d.p.read)
	if t := s.turn; t != nil {
		// At the next comparison ESI has advanced. Every movement runs
		// inside this one synchronous loop, including Stop during a move.
		t.step++
		next := t.head
		if t.step < len(t.plan.moves) {
			next = t.base + uint32(t.step)*moveRecordSize
		}
		if regs[49] != t.sp || regs[44] != t.head || regs[40] != next {
			return errors.New("unexpected native item iteration")
		}
		if t.step < len(t.plan.moves) {
			return nil
		}
		s.turn = nil
		after, verify := r.confirmStoragePlan(t.before, t.plan, p.catalog)
		e := d.freeStorageMoves(t.base)
		if verify != nil {
			p.out.say("Container transfer could not be confirmed. Reload your last save before continuing.")
			return errors.Join(verify, e)
		}
		msg := t.plan.message()
		open := s.openAfter
		s.cancel(msg)
		s.ui.completed(t.plan.request, after)
		if open {
			s.ui.openContainer(t.plan.request.at)
		}
		p.out.say("[Containers] " + msg)
		return e
	}
	if s.pending == nil {
		if stop || s.blocked || !s.ui.groundReady() || !r.storageBoundary(regs) {
			return nil
		}
		// Resolve at most one dropped container on the player's own Wait.
		if q, ok := s.ui.dropped(); ok {
			s.pending = &q
			s.since = time.Now()
		} else {
			return nil
		}
	}
	q := *s.pending
	if stop || time.Since(s.since) > 30*time.Second || !p.ownsPlayer(r) || !r.storageBoundary(regs) {
		s.cancel("Action cancelled. Nothing moved.")
		return nil
	}
	w, e := r.worldView()
	if e != nil || w.area != q.area || w.depth != pocketDepth || w.player != q.player || w.clock != q.clock {
		s.cancel("The character or room changed.")
		return nil
	}
	b, e := r.storageWorldView(w, p.catalog)
	if e != nil || !p.capture.hasStorage() {
		s.cancel("Storage unavailable. Nothing moved.")
		return nil
	}
	plan, why := b.plan(q)
	if why != "" {
		s.cancel(why)
		return nil
	}
	changes, e := b.packChanges(plan)
	if e != nil {
		s.cancel("Inventory changed. Try again.")
		return nil
	}
	if plan.retitle {
		more, e := r.titleChanges(q.item, plan.title)
		if e != nil {
			s.cancel("Cannot update name.")
			return nil
		}
		changes = append(changes, more...)
	}
	base, e := d.reserveStorageMoves(plan, regs[44])
	if e != nil {
		s.cancel("Storage unavailable.")
		return e
	}
	if e = changeStorageWords(r, d.writeStat, changes); e != nil {
		s.cancel("Could not update inventory.")
		return errors.Join(e, d.freeStorageMoves(base))
	}
	s.turn = &storageTransfer{plan, b, base, regs[49], regs[44], 0}
	// The actual list stays empty. Dredmor is already iterating, so
	// its own placement/removal routines handle both native indexes.
	regs[40] = base
	return nil
}
