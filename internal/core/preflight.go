package core

import (
	"os"
	"path/filepath"
	"strings"
)

// ValidateSave performs deterministic save checks without creating files, locks,
// backups, or directories. It cannot predict future races or OS-level ACL errors.
func (d *Document) ValidateSave(path string, opt SaveOptions) error {
	if path == "" {
		return problem("OUTPUT_REQUIRED", "必须指定输出文件")
	}
	if !strings.EqualFold(filepath.Ext(path), ".xmind") {
		return problem("INVALID_OUTPUT", "输出文件必须使用 .xmind 扩展名")
	}
	target, e := filepath.Abs(path)
	if e != nil {
		return problem("INVALID_OUTPUT", e.Error())
	}
	inPlace := samePath(target, d.sourcePath)
	if inPlace && !opt.InPlace {
		return problem("IN_PLACE_REQUIRED", "覆盖原文件必须明确指定 --in-place")
	}
	if opt.InPlace && !inPlace {
		return problem("INVALID_OUTPUT", "原地修改的目标必须是读取的原文件")
	}
	if e = d.checkSource(opt.ExpectedHash); e != nil {
		return e
	}
	parent, e := os.Stat(filepath.Dir(target))
	if e != nil {
		return problem("FILE_WRITE", e.Error())
	}
	if !parent.IsDir() {
		return problem("INVALID_OUTPUT", "输出文件的上级路径不是文件夹")
	}
	if _, e = os.Lstat(target + ".xmindlite.lock"); e == nil {
		return problem("FILE_BUSY", "存在保存锁；请确认没有其他任务正在写入")
	}
	if targetInfo, statErr := os.Lstat(target); statErr == nil {
		if targetInfo.Mode().IsRegular() && targetInfo.Mode().Perm()&0222 == 0 {
			return problem("TARGET_READ_ONLY", "目标是只读文件；未创建备份或修改文件，请另存为新文件")
		}
		if !inPlace && !opt.Overwrite {
			return problem("OUTPUT_EXISTS", "输出文件已存在；请选择新路径或明确覆盖")
		}
		if _, e = readRegular(target); e != nil {
			return problem("UNSAFE_PATH", e.Error())
		}
	} else if !os.IsNotExist(statErr) {
		return problem("FILE_WRITE", statErr.Error())
	}
	_, e = d.Bytes()
	return e
}
