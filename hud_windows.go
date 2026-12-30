//go:build events && 386

package main

import (
	"crypto/sha256"
	"fmt"
	"image"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

type hudRenderer struct {
	hudControls
	disabled bool
	pitch    int
	surface  uint32
	header   [32]byte
	addr     uintptr
	scratch  []byte
}

func (h *hudRenderer) open(pid uint32, r reader) error {
	type modEntry struct {
		Size, ModuleID, PID, Usage, ProcUsage uint32
		Base                                  uintptr
		SizeBytes                             uint32
		Handle                                uintptr
		Name                                  [256]uint16
		File                                  [260]uint16
	}
	snap, e := syscall.CreateToolhelp32Snapshot(0x8|0x10, pid)
	if e != nil {
		return e
	}
	defer syscall.CloseHandle(snap)
	var item modEntry
	item.Size = uint32(unsafe.Sizeof(item))
	var module uintptr
	for ok, _, _ := kernel.NewProc("Module32FirstW").Call(uintptr(snap), uintptr(unsafe.Pointer(&item))); ok != 0; ok, _, _ = kernel.NewProc("Module32NextW").Call(uintptr(snap), uintptr(unsafe.Pointer(&item))) {
		if strings.EqualFold(syscall.UTF16ToString(item.Name[:]), "SDL.dll") {
			data, err := os.ReadFile(syscall.UTF16ToString(item.File[:]))
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(data)) != "d0ec36883984665fe069301eddc2e2bd5fb345c0cec0c84537c187c9527d09af" {
				return fmt.Errorf("unsupported SDL.dll for HUD")
			}
			module = item.Base
		}
	}
	if module == 0 {
		return fmt.Errorf("No game SDL")
	}
	dev, e := r.word(module + 0x5b4cc)
	if e != nil || !valid(dev) {
		return fmt.Errorf("no device")
	}
	surface, e := r.word(uintptr(dev) + 0x13c)
	if e != nil || !valid(surface) {
		return fmt.Errorf("no screen")
	}
	var b [32]byte
	if e = r(uintptr(surface), b[:]); e != nil {
		return e
	}
	format := uintAt(b[:], 4)
	var pixelFormat [32]byte
	if !valid(format) || r(uintptr(format), pixelFormat[:]) != nil || pixelFormat[4] != 32 || pixelFormat[5] != 4 || uintAt(pixelFormat[:], 16) != 0xff0000 || uintAt(pixelFormat[:], 20) != 0xff00 || uintAt(pixelFormat[:], 24) != 0xff {
		return fmt.Errorf("expected 32-bit BGR screen")
	}
	pitch, addr, err := hudLayout(b[:])
	if err != nil {
		return err
	}
	h.surface = surface
	h.header = b
	h.pitch = pitch
	h.addr = addr
	h.scratch = make([]byte, pitch*(hudHeader+6*hudRow))
	return nil
}

// Only the original software screen is supported. No addresses, drawing
// commands or event records are exposed to the script runtime.
func (d *session) handleHUD(site uint32, regs *[179]uint32) error {
	h, l, r := &d.hud, d.play.hud, reader(d.p.read)
	storageActive := d.play.inPocket && d.play.capture.hasStorage()
	if storageTipSite(site) {
		return d.handleStorageTip(r, site, regs)
	}
	if site == hudInput && d.play.objects != nil && byte(regs[43]) == 6 && byte(regs[43]>>16) == 1 && d.play.objects.pressed != nil {
		defer func() { d.play.objects.pressed = nil; d.play.objects.pressWorld = nil; regs[43] &= 0xffffff00 }()
	}
	if site == storageWalk && d.play.objects != nil {
		d.handleObjects(site, regs, r)
	}
	if site == storageWalk {
		if storageActive {
			d.storage.ui.snapshot.blockContainerStep(regs, d.play.player)
		}
		return nil
	}
	if site == storageName {
		if storageActive && d.storage.inventory && !d.bar.saving {
			if it, err := r.storageObject(regs[39], d.play.catalog, 0); err == nil && it.title != "" {
				if changes, e := r.storageDisplayName(it, regs[40]); e == nil {
					return changeStorageWords(r, d.writeStat, changes)
				}
			}
		}
		return nil
	}
	if site == hudInput && byte(regs[43]>>16) == 3 && (byte(regs[43]) == 5 || byte(regs[43]) == 6) && d.play.capture.hasStorage() && d.guardStorageEquip(r, regs) {
		regs[43] &= 0xffffff00
		return nil
	}
	if site == hudInput && d.play.objects != nil && byte(regs[43]) >= 4 && byte(regs[43]) <= 6 {
		if xy, e := r.word(uintptr(regs[49]) + 0x1c); e == nil {
			d.play.objects.cursor = image.Pt(int(xy&65535), int(xy>>16))
		}
	}
	if (site == hudInput || site == hudPresent) && d.play.capture.party.active() {
		if consumed, err := d.handleCompanions(site, regs, r); err != nil || consumed {
			return err
		}
	}
	if site == hudInput && !storageActive {
		kind := byte(regs[43])
		if kind != 5 && kind != 6 || byte(regs[43]>>16) != 1 {
			return nil
		}
	}
	var flags [0x7c]byte
	if err := r(playerSlot, flags[:]); err != nil {
		return err
	}
	// The final byte is the inventory-open flag at 0x606cdf.
	inventory := flags[0x7b] != 0
	if d.play.objects != nil && uintAt(flags[:], 0) == d.play.player && (!inventory || site == storageDraw) {
		if handled, e := d.handleObjects(site, regs, r); handled || e != nil {
			return e
		}
	}
	if uintAt(flags[:], 0) != d.play.player || inventory && !storageActive || l.world.Load() == nil {
		h.hide()
		l.suspend()
		if storageActive {
			d.storage.hide()
			if site == hudInput && d.storage.swallowRelease(regs) {
				return nil
			}
		}
		if site == hudInput && byte(regs[43]) == 6 && h.held {
			regs[43] &= 0xffffff00
			h.held = false
		}
		return nil
	}
	if storageActive {
		handled, err := d.handleStorage(site, regs, inventory)
		if site == hudPresent && err == nil {
			if e := d.prepareStorageTip(r, regs); e != nil {
				return e
			}
		}
		if inventory && !d.storage.blocked && site == hudPresent {
			h.hide()
			l.pending.Store(nil)
			return d.drawStoragePanel()
		}
		if inventory || d.storage.blocked {
			h.hide()
			l.pending.Store(nil)
			if site == hudInput && byte(regs[43]) == 6 && h.held {
				regs[43] &= 0xffffff00
				h.held = false
			}
			return err
		}
		if handled || err != nil {
			return err
		}
	}
	if site == storageDraw {
		return nil
	}
	if site == hudInput {
		if kind := byte(regs[43]); kind != 5 && kind != 6 || byte(regs[43]>>16) != 1 {
			return nil
		}
		xy, e := r.word(uintptr(regs[49]) + 0x1c)
		if e != nil {
			return e
		}
		if h.mouse(l, int(xy&65535), int(xy>>16), byte(regs[43]) == 5) {
			regs[43] &= 0xffffff00
		}
		return nil
	}
	h.update(l.latest.Load())
	if h.view == nil && !storageActive {
		return nil
	}
	if screen, err := r.word(0x60551c); err != nil || screen != h.surface {
		h.hide()
		return nil
	}
	if h.view != nil {
		if err := d.blitUI(h.addr, hudWidth, h.pixels); err != nil {
			return err
		}
		h.visible = true
	}
	if storageActive {
		return d.drawStoragePanel()
	}
	return nil
}

func (d *session) blitUI(addr uintptr, width int, pixels []byte) error {
	return d.blitPixels(addr, width, pixels, false)
}

func (d *session) blitPixels(addr uintptr, width int, pixels []byte, rgba bool) error {
	h, r := &d.hud, reader(d.p.read)
	var b [32]byte
	if err := r(uintptr(h.surface), b[:]); err != nil {
		return err
	}
	if string(b[4:24]) != string(h.header[4:24]) {
		return fmt.Errorf("HUD screen changed")
	}
	pitch := h.pitch
	row := width * 4
	if width <= 0 || width > int(field(h.header[:], 8)) || len(pixels) == 0 || len(pixels)%row != 0 {
		return fmt.Errorf("invalid UI image")
	}
	rows := len(pixels) / row
	start := uintptr(uintAt(h.header[:], 20))
	offset := addr - start
	if addr < start || int(offset%uintptr(pitch))+row > int(field(h.header[:], 8))*4 || uint64(offset/uintptr(pitch))+uint64(rows) > uint64(field(h.header[:], 12)) {
		return fmt.Errorf("UI outside screen")
	}
	// Preserve the gaps between rows in one read/modify/write while the game is paused.
	nbytes := (rows-1)*pitch + row
	if nbytes > len(h.scratch) {
		h.scratch = make([]byte, nbytes)
	}
	buf := h.scratch[:nbytes]
	if err := r(addr, buf); err != nil {
		return err
	}
	for j := 0; j < rows; j++ {
		src, dst := pixels[j*row:(j+1)*row], buf[j*pitch:j*pitch+row]
		if !rgba {
			copy(dst, src)
			continue
		}
		// Container art uses Go's premultiplied RGBA, not screen BGRX.
		for i := 0; i < row; i += 4 {
			if src[i+3] == 255 {
				dst[i], dst[i+1], dst[i+2] = src[i+2], src[i+1], src[i]
			} else if src[i+3] != 0 {
				inv := uint32(255 - src[i+3])
				for k := 0; k < 3; k++ {
					dst[i+k] = src[i+2-k] + byte(uint32(dst[i+k])*inv/255)
				}
			}
		}
	}
	var n uintptr
	ok, _, err := kernel.NewProc("WriteProcessMemory").Call(d.proc, addr, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&n)))
	if ok == 0 || n != uintptr(len(buf)) {
		return fmt.Errorf("HUD draw %d bytes: %v", n, err)
	}
	return nil
}
