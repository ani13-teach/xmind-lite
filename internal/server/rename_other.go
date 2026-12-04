//go:build !windows

package server

import "os"

func moveWithoutReplace(from, to string) error {
	// Link creates the new directory entry only if the target is absent.
	if e := os.Link(from, to); e != nil {
		return e
	}
	if e := os.Remove(from); e != nil {
		if rollback := os.Remove(to); rollback != nil {
			return appError("FILE_RENAME", e.Error()+"；清理新名称失败："+rollback.Error())
		}
		return e
	}
	return nil
}
