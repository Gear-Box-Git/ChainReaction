package main

import (
	"syscall"
	"unsafe"
)

// reportFailure uses a message box: the released program has no console.
func reportFailure(text string) {
	const iconError = 0x10
	title, _ := syscall.UTF16PtrFromString("Chain Reaction")
	body, err := syscall.UTF16PtrFromString(text)
	if err != nil {
		return
	}
	syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(
		0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), iconError)
}
