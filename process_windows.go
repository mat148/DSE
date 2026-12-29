package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

const gameName = "Dungeons of Dredmor.exe"

var kernel = syscall.NewLazyDLL("kernel32.dll")
var queryPath = kernel.NewProc("QueryFullProcessImageNameW")
var readMemory = kernel.NewProc("ReadProcessMemory")
var exitCode = kernel.NewProc("GetExitCodeProcess")

type process struct{ h syscall.Handle }

var errNoGame = errors.New("start Dungeons of Dredmor and load a character first")

func findGame() (uint32, error) {
	snap, e := syscall.CreateToolhelp32Snapshot(2, 0)
	if e != nil {
		return 0, e
	}
	defer syscall.CloseHandle(snap)
	var entry syscall.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var pid uint32
	for e = syscall.Process32First(snap, &entry); e == nil; e = syscall.Process32Next(snap, &entry) {
		if strings.EqualFold(syscall.UTF16ToString(entry.ExeFile[:]), gameName) {
			if pid != 0 {
				return 0, errors.New("multiple game instances, close extras")
			}
			pid = entry.ProcessID
		}
	}
	if e != syscall.ERROR_NO_MORE_FILES {
		return 0, e
	}
	if pid == 0 {
		return 0, errNoGame
	}
	return pid, nil
}
func (p process) read(addr uintptr, b []byte) error {
	var n uintptr
	ok, _, err := readMemory.Call(uintptr(p.h), addr, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return fmt.Errorf("read unavailable (%v)", err)
	}
	if n != uintptr(len(b)) {
		return errors.New("short read")
	}
	return nil
}
func (p process) alive() bool {
	var code uint32
	ok, _, _ := exitCode.Call(uintptr(p.h), uintptr(unsafe.Pointer(&code)))
	return ok != 0 && code == 259
}
func (p process) imagePath() (string, error) {
	name := make([]uint16, 32768)
	n := uint32(len(name))
	ok, _, e := queryPath.Call(uintptr(p.h), 0, uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&n)))
	if ok == 0 {
		return "", fmt.Errorf("cannot identify running game (%v)", e)
	}
	return syscall.UTF16ToString(name[:n]), nil
}
func (p process) verify() error {
	path, e := p.imagePath()
	if e != nil {
		return e
	}
	if !strings.HasSuffix(strings.ToLower(path), "\\"+strings.ToLower(gameName)) {
		return errors.New("unexpected process image")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return errors.New("cannot read installed game file")
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	fmt.Println("Game SHA-256:", hash)
	if hash != buildHash {
		return fmt.Errorf("unrecognized game build. No game memory read. Report this SHA-256 hash: %s", hash)
	}
	// Relocations are stripped on this specific PE. Confirm its mapped header.
	header := make([]byte, 512)
	if err = p.read(0x400000, header); err != nil {
		return err
	}
	if !bytes.Equal(header, data[:len(header)]) {
		return errors.New("loaded image header mismatch")
	}
	return nil
}
