//go:build events && alpha && 386

package main

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user      = syscall.NewLazyDLL("user32.dll")
	gdi       = syscall.NewLazyDLL("gdi32.dll")
	shell     = syscall.NewLazyDLL("shell32.dll")
	sendWin   = user.NewProc("SendMessageW")
	drawText  = user.NewProc("DrawTextW")
	chooseGDI = gdi.NewProc("SelectObject")
	delGDI    = gdi.NewProc("DeleteObject")
)

const (
	guiWidth   = 956
	guiHeight  = 520
	windowName = "DSE 0.39.1  |  Dredmor Script Extender"
	winStyle   = 0x02ca0000 // clip children, caption, system menu, minimize
)

type winPoint struct{ X, Y int32 }
type winRect struct{ Left, Top, Right, Bottom int32 }
type winMessage struct {
	Window, Code, WParam, LParam, Time uintptr
	Point                              winPoint
	Private                            uint32
}
type winClass struct {
	Size, Style                        uint32
	Procedure                          uintptr
	ClsExtra, WindowExtra              int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	IconSm                             uintptr
}
type paintInfo struct {
	DC                 uintptr
	Erase              int32
	Area               winRect
	Restore, IncUpdate int32
	Reserved           [32]byte
}
type drawItem struct {
	Kind, ID, Index, Action, State uint32
	Window, DC                     uintptr
	Rect                           winRect
	Data                           uintptr
}
type measureItem struct {
	Kind, ID, Index, Width, Height uint32
	Data                           uintptr
}
type fileDialog struct {
	Size                           uint32
	Owner, Instance                uintptr
	Filter, CustomFilter           *uint16
	MaxCustFilter, FilterIndex     uint32
	File                           *uint16
	MaxFile                        uint32
	FileTitle                      *uint16
	MaxFileTitle                   uint32
	InitialDir, Title              *uint16
	Flags                          uint32
	FileOffset, FileExt            uint16
	DefExt                         *uint16
	Data, Hook, Template, Reserved uintptr
	ReservedWord, FlagsEx          uint32
}

func wide(s string) *uint16 {
	b, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", " "))
	return b
}
func msgBox(owner uintptr, title, body string, flags uintptr) uintptr {
	result, _, _ := user.NewProc("MessageBoxW").Call(owner, uintptr(unsafe.Pointer(wide(body))), uintptr(unsafe.Pointer(wide(title))), flags)
	return result
}
func openTarget(owner uintptr, name string) error {
	yes, _, _ := shell.NewProc("ShellExecuteW").Call(owner, 0, uintptr(unsafe.Pointer(wide(name))), 0, 0, 1)
	if yes <= 32 {
		return fmt.Errorf("Windows could not open %s", name)
	}
	return nil
}
func chooseZip(owner uintptr, initial string) (string, error) {
	return pickZip(owner, initial, "Add a DSE mod")
}
func pickZip(owner uintptr, initial, title string) (string, error) {
	filter := []uint16{'Z', 'I', 'P', ' ', '(', '*', '.', 'z', 'i', 'p', ')', 0, '*', '.', 'z', 'i', 'p', 0, 0}
	var name [32768]uint16
	ofn := fileDialog{Owner: owner, Filter: &filter[0], File: &name[0], MaxFile: uint32(len(name)), Title: wide(title), Flags: 0x00080000 | 0x1000 | 0x0800 | 0x08}
	if initial != "" {
		ofn.InitialDir = wide(initial)
	}
	ofn.Size = uint32(unsafe.Sizeof(ofn))
	dll := syscall.NewLazyDLL("comdlg32.dll")
	ok, _, _ := dll.NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&ofn)))
	if ok == 0 {
		if code, _, _ := dll.NewProc("CommDlgExtendedError").Call(); code != 0 {
			return "", fmt.Errorf("file dialog error %d", code)
		}
		return "", nil
	}
	return syscall.UTF16ToString(name[:]), nil
}
func setTitle(w uintptr, s string) {
	user.NewProc("SetWindowTextW").Call(w, uintptr(unsafe.Pointer(wide(s))))
}
func send(w, code, a, b uintptr) uintptr { ret, _, _ := sendWin.Call(w, code, a, b); return ret }
func enable(w uintptr, yes bool) {
	var n uintptr
	if yes {
		n = 1
	}
	user.NewProc("EnableWindow").Call(w, n)
}
func enabled(w uintptr) bool   { r, _, _ := user.NewProc("IsWindowEnabled").Call(w); return r != 0 }
func refresh(w uintptr)        { user.NewProc("InvalidateRect").Call(w, 0, 0) }
func activeWin(w uintptr) bool { ok, _, _ := user.NewProc("IsWindow").Call(w); return ok != 0 }
func visible(w uintptr, yes bool) {
	var cmd uintptr
	if yes {
		cmd = 5
	}
	user.NewProc("ShowWindow").Call(w, cmd)
}
func measureWorkArea() (winRect, float64) {
	var work winRect
	user.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0)
	if work.Right <= work.Left || work.Bottom <= work.Top {
		work = winRect{0, 0, 1024, 768}
	}
	dc, _, _ := user.NewProc("GetDC").Call(0)
	dpi, _, _ := gdi.NewProc("GetDeviceCaps").Call(dc, 88)
	user.NewProc("ReleaseDC").Call(0, dc)
	scale := max(float64(dpi)/96, 1.0)
	scale = min(scale, float64(work.Right-work.Left-30)/guiWidth, float64(work.Bottom-work.Top-58)/guiHeight)
	return work, max(0.62, scale)
}
func (a *manager) px(n int) int32 { return int32(math.Round(float64(n) * a.scale)) }
func (a *manager) rect(x, y, w, h int) winRect {
	return winRect{a.px(x), a.px(y), a.px(x + w), a.px(y + h)}
}
func (a *manager) child(typ, title string, style, id uintptr, x, y, w, h int) (uintptr, error) {
	rc := a.rect(x, y, w, h)
	handle, _, e := user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wide(typ))), uintptr(unsafe.Pointer(wide(title))), 0x50010000|style, uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right-rc.Left), uintptr(rc.Bottom-rc.Top), a.win, id, a.module, 0)
	if handle == 0 {
		return 0, fmt.Errorf("could not create %s control. %w", typ, e)
	}
	send(handle, 0x30, a.font(15, 400), 1)
	a.controls[id] = handle
	return handle, nil
}
func (a *manager) window() error {
	a.module, _, _ = kernel.NewProc("GetModuleHandleW").Call(0)
	cur, _, _ := user.NewProc("LoadCursorW").Call(0, 32512)
	ic, _, _ := user.NewProc("LoadIconW").Call(a.module, 1)
	if ic == 0 {
		ic, _, _ = user.NewProc("LoadIconW").Call(0, 32512)
	}
	class := winClass{Style: 3, Procedure: syscall.NewCallback(a.proc), Name: wide("DSEAlpha022"), Instance: a.module, Icon: ic, IconSm: ic, Cursor: cur}
	class.Size = uint32(unsafe.Sizeof(class))
	ok, _, err := user.NewProc("RegisterClassExW").Call(uintptr(unsafe.Pointer(&class)))
	if ok == 0 {
		return err
	}
	var area winRect
	area, autoScale := measureWorkArea()
	if a.scale == 0 {
		a.scale = autoScale
	}
	rc := a.rect(0, 0, guiWidth, guiHeight)
	user.NewProc("AdjustWindowRectEx").Call(uintptr(unsafe.Pointer(&rc)), winStyle, 0, 0)
	w, h := rc.Right-rc.Left, rc.Bottom-rc.Top
	x, y := (area.Left+area.Right-w)/2, (area.Top+area.Bottom-h)/2
	a.win, _, err = user.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(class.Name)), uintptr(unsafe.Pointer(wide(windowName))), winStyle, uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, a.module, 0)
	if a.win == 0 {
		return err
	}
	if e := a.layout(); e != nil {
		return e
	}
	if timer, _, _ := user.NewProc("SetTimer").Call(a.win, 1, 125, 0); timer == 0 {
		return errors.New("could not start window timer")
	}
	shell.NewProc("DragAcceptFiles").Call(a.win, 1)
	return nil
}
func (a *manager) loop() error {
	visible(a.win, true)
	user.NewProc("UpdateWindow").Call(a.win)
	user.NewProc("SetFocus").Call(a.controls[uiStart])
	var msg winMessage
	get := user.NewProc("GetMessageW")
	translate := user.NewProc("TranslateMessage")
	dispatch := user.NewProc("DispatchMessageW")
	isDialog := user.NewProc("IsDialogMessageW")
	for {
		n, _, err := get.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(n) < 0 {
			return err
		}
		if n == 0 {
			return nil
		}
		if msg.Code == 0x100 && msg.Window == a.controls[uiList] && (msg.WParam == 32 || msg.WParam == 13) {
			a.click(uiToggle)
			continue
		}
		if ok, _, _ := isDialog.Call(a.win, uintptr(unsafe.Pointer(&msg))); ok != 0 {
			continue
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}
