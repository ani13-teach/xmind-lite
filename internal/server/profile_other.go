//go:build !windows

package server

import (
	"io"
	"os"
	"path/filepath"
	"syscall"
)

func lockProfile(name string) (io.Closer, error) {
	if st, e := os.Lstat(name); e == nil && !st.Mode().IsRegular() {
		return nil, appError("UNSAFE_PATH", "缓存锁不是普通文件")
	} else if e != nil && !os.IsNotExist(e) {
		return nil, e
	}
	f, e := os.OpenFile(name, os.O_CREATE|os.O_RDWR, 0600)
	if e != nil {
		return nil, e
	}
	if e = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		f.Close()
		return nil, profileBusy(e)
	}
	return f, nil
}
func replaceCacheFile(from, to string) error {
	if e := os.Rename(from, to); e != nil {
		return e
	}
	f, e := os.Open(filepath.Dir(to))
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
