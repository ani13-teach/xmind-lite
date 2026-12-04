//go:build windows

package server

import (
	"syscall"
	"unsafe"
)

func moveWithoutReplace(from, to string) error {
	src, e := syscall.UTF16PtrFromString(from)
	if e != nil {
		return e
	}
	dst, e := syscall.UTF16PtrFromString(to)
	if e != nil {
		return e
	}
	// MOVEFILE_WRITE_THROUGH, without MOVEFILE_REPLACE_EXISTING.
	result, _, err := moveFileExW.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(dst)), 0x8)
	if result == 0 {
		return err
	}
	return nil
}
