//go:build windows

package desktop

import (
	"bytes"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"path/filepath"
)

func writeExportFile(target string, data []byte) error {
	var original os.FileInfo
	if st, err := os.Lstat(target); err == nil {
		if !st.Mode().IsRegular() {
			return fmt.Errorf("导出目标不是普通文件")
		}
		original = st
	} else if !os.IsNotExist(err) {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(target), ".xmindlite-export-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	check, err := os.ReadFile(tmp)
	if err != nil {
		return err
	}
	if !bytes.Equal(check, data) {
		return fmt.Errorf("导出临时文件校验失败")
	}
	st, err := os.Lstat(target)
	if original == nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("导出目标已变化，请重新导出")
		}
	} else if err != nil || !os.SameFile(original, st) || st.Size() != original.Size() || !st.ModTime().Equal(original.ModTime()) {
		return fmt.Errorf("导出目标已变化，请重新导出")
	}
	src, err := windows.UTF16PtrFromString(tmp)
	if err != nil {
		return err
	}
	dst, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return err
	}
	return windows.MoveFileEx(src, dst, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
}
