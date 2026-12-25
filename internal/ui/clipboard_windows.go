package ui

import (
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	cfUnicodeText = 13
	gmemMoveable  = 0x0002
	maxClipboard  = 1 << 16 // characters worth reading; addresses are far shorter
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	openClipboard    = user32.NewProc("OpenClipboard")
	closeClipboard   = user32.NewProc("CloseClipboard")
	emptyClipboard   = user32.NewProc("EmptyClipboard")
	getClipboardData = user32.NewProc("GetClipboardData")
	setClipboardData = user32.NewProc("SetClipboardData")

	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	globalAlloc  = kernel32.NewProc("GlobalAlloc")
	globalFree   = kernel32.NewProc("GlobalFree")
	globalLock   = kernel32.NewProc("GlobalLock")
	globalUnlock = kernel32.NewProc("GlobalUnlock")
	globalSize   = kernel32.NewProc("GlobalSize")
	moveMemory   = kernel32.NewProc("RtlMoveMemory")
)

func clipboardAvailable() bool { return true }

// readClipboard returns the text on the clipboard, or "" if there is none.
func readClipboard() string {
	runtime.LockOSThread() // the clipboard belongs to the thread that opened it
	defer runtime.UnlockOSThread()
	if ok, _, _ := openClipboard.Call(0); ok == 0 {
		return ""
	}
	defer closeClipboard.Call()
	h, _, _ := getClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return ""
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		return ""
	}
	defer globalUnlock.Call(h)
	size, _, _ := globalSize.Call(h)
	buf := make([]uint16, min(size/2, maxClipboard))
	if len(buf) == 0 {
		return ""
	}
	moveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), p, uintptr(len(buf)*2))
	return syscall.UTF16ToString(buf)
}

// writeClipboard replaces the clipboard with s and reports whether it worked.
func writeClipboard(s string) bool {
	runtime.LockOSThread() // the clipboard belongs to the thread that opened it
	defer runtime.UnlockOSThread()
	buf := append(utf16.Encode([]rune(s)), 0)
	size := uintptr(len(buf) * 2)
	h, _, _ := globalAlloc.Call(gmemMoveable, size)
	if h == 0 {
		return false
	}
	p, _, _ := globalLock.Call(h)
	if p == 0 {
		globalFree.Call(h)
		return false
	}
	moveMemory.Call(p, uintptr(unsafe.Pointer(&buf[0])), size)
	globalUnlock.Call(h)
	if ok, _, _ := openClipboard.Call(0); ok == 0 {
		globalFree.Call(h)
		return false
	}
	defer closeClipboard.Call()
	emptyClipboard.Call()
	// On success the system owns the memory.
	if ok, _, _ := setClipboardData.Call(cfUnicodeText, h); ok == 0 {
		globalFree.Call(h)
		return false
	}
	return true
}
