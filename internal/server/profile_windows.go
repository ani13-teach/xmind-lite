//go:build windows

package server

import (
	"io"
	"os"
	"syscall"
	"unsafe"
)

func lockProfile(name string) (io.Closer, error) {
	if st, e := os.Lstat(name); e == nil && !st.Mode().IsRegular() {
		return nil, appError("UNSAFE_PATH", "缓存锁不是普通文件")
	} else if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	p, e := syscall.UTF16PtrFromString(name)
	if e != nil {
		return nil, e
	}
	// No sharing: Windows releases this kernel-owned lock when the process dies,
	// so an old profile.lock file left by a crash does not block recovery startup.
	h, e := syscall.CreateFile(p, syscall.GENERIC_READ|syscall.GENERIC_WRITE, 0, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if e != nil {
		return nil, profileBusy(e)
	}
	return os.NewFile(uintptr(h), name), nil
}

var moveFileExW = syscall.NewLazyDLL("kernel32.dll").NewProc("MoveFileExW")

func replaceCacheFile(from, to string) error {
	src, e := syscall.UTF16PtrFromString(from)
	if e != nil {
		return e
	}
	dst, e := syscall.UTF16PtrFromString(to)
	if e != nil {
		return e
	}
	result, _, err := moveFileExW.Call(uintptr(unsafe.Pointer(src)), uintptr(unsafe.Pointer(dst)), 0x1|0x8)
	if result == 0 {
		return err
	}
	return nil
}
