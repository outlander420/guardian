//go:build windows

package main

import (
	"fmt"
	"os"
	"syscall"
	"unsafe"
)

func reportFatal(msg string) {
	fmt.Fprintf(os.Stderr, "guardian: %s\n", msg)
	caption, _ := syscall.UTF16PtrFromString("Guardian")
	text, _ := syscall.UTF16PtrFromString(msg)
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("MessageBoxW")
	// MB_OK | MB_ICONERROR (0x10)
	_, _, _ = proc.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(caption)), 0x10)
}
