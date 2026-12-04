//go:build windows

package main

import (
	"os"
	"syscall"
	"unsafe"
	"xmindlite/internal/desktop"
)

func main() {
	if err := desktop.Run(os.Args[1:]); err != nil {
		title, _ := syscall.UTF16PtrFromString("XMind Lite")
		message, _ := syscall.UTF16PtrFromString(err.Error())
		syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(message)), uintptr(unsafe.Pointer(title)), 0x10)
		os.Exit(1)
	}
}
