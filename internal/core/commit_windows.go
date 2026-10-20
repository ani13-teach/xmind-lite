//go:build windows

package core

import (
	"syscall"
	"unsafe"
)

var moveFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

func commitFile(from, to string, replace bool) error {
	f, e := syscall.UTF16PtrFromString(from)
	if e != nil {
		return e
	}
	t, e := syscall.UTF16PtrFromString(to)
	if e != nil {
		return e
	}
	flags := uintptr(0x8) // MOVEFILE_WRITE_THROUGH
	if replace {
		flags |= 0x1
	} // MOVEFILE_REPLACE_EXISTING
	ok, _, err := moveFileEx.Call(uintptr(unsafe.Pointer(f)), uintptr(unsafe.Pointer(t)), flags)
	if ok == 0 {
		return err
	}
	return nil
}
