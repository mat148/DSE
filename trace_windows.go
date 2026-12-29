package main

import (
	"syscall"
	"unsafe"
)

// Only query the verified game's threads. No context capture, suspension,
// debug attachment, writes or process-wide searches.
func gameThread(r reader, pid uint32) uintptr {
	snap, e := syscall.CreateToolhelp32Snapshot(4, 0)
	if e != nil {
		return 0
	}
	defer syscall.CloseHandle(snap)
	var entry [7]uint32
	entry[0] = 28
	next := kernel.NewProc("Thread32First")
	query := syscall.NewLazyDLL("ntdll.dll").NewProc("NtQueryInformationThread")
	if query.Find() != nil {
		return 0
	}
	var found uintptr
	for {
		ok, _, _ := next.Call(uintptr(snap), uintptr(unsafe.Pointer(&entry[0])))
		if ok == 0 {
			break
		}
		next = kernel.NewProc("Thread32Next")
		if entry[3] != pid {
			continue
		}
		th, _, _ := kernel.NewProc("OpenThread").Call(0x40, 0, uintptr(entry[2]))
		if th == 0 {
			continue
		}
		var info [7]uint32
		code, _, _ := query.Call(th, 0, uintptr(unsafe.Pointer(&info[0])), 28, 0)
		syscall.CloseHandle(syscall.Handle(th))
		if code != 0 || info[2] != pid || info[3] != entry[2] || !valid(info[1]) {
			continue
		}
		base := uintptr(info[1])
		self, e := r.word(base + 24)
		if e != nil || uintptr(self) != base {
			continue
		}
		if r.mainChain(base) {
			if found != 0 {
				return 0
			}
			found = base
		}
	}
	return found
}
