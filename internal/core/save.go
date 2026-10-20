package core

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

func readRegular(path string) ([]byte, error) {
	st, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() {
		return nil, problem("UNSAFE_PATH", "不允许覆盖链接、目录或特殊文件")
	}
	if st.Size() > MaxArchiveSize {
		return nil, problem("LIMIT_EXCEEDED", "目标文件过大，拒绝覆盖")
	}
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	opened, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !opened.Mode().IsRegular() || !os.SameFile(st, opened) {
		return nil, problem("UNSAFE_PATH", "读取期间目标身份发生变化")
	}
	b, e := io.ReadAll(io.LimitReader(f, MaxArchiveSize+1))
	if len(b) > MaxArchiveSize {
		return nil, problem("LIMIT_EXCEEDED", "文件超过限制")
	}
	if e != nil {
		return nil, e
	}
	current, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !current.Mode().IsRegular() || !os.SameFile(opened, current) {
		return nil, problem("UNSAFE_PATH", "读取期间目标被替换为其他文件或链接")
	}
	return b, nil
}
func samePath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	if runtime.GOOS == "windows" {
		if strings.EqualFold(aa, bb) {
			return true
		}
	} else if aa == bb {
		return true
	}
	as, ae := os.Stat(aa)
	bs, be := os.Stat(bb)
	return ae == nil && be == nil && os.SameFile(as, bs)
}

// BindSource binds this snapshot to a verified ordinary disk file, without
// replacing its content or resources. Snapshot Hash and sourceHash may differ
// after undo/recovery. A failed verification leaves the previous binding intact.
func (d *Document) BindSource(path string, expectedHash string) error {
	if path == "" || expectedHash == "" {
		return problem("HASH_CONFLICT", "绑定源文件必须提供路径和已验证的指纹")
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return problem("FILE_READ", err.Error())
	}
	data, err := readRegular(absolute)
	if err != nil {
		return problem("SOURCE_CHANGED", "源文件无法安全读取："+err.Error())
	}
	if hash(data) != expectedHash {
		return problem("HASH_CONFLICT", "源文件指纹与绑定版本不一致")
	}
	d.sourcePath, d.sourceHash = absolute, expectedHash
	return nil
}

func (d *Document) checkSource(expected string) error {
	baseline := d.sourceHash
	if baseline == "" {
		baseline = d.Hash()
	}
	if expected != "" && expected != baseline {
		return problem("HASH_CONFLICT", "预期文件指纹与读取版本不一致")
	}
	if d.sourcePath != "" {
		b, e := readRegular(d.sourcePath)
		if e != nil {
			return problem("SOURCE_CHANGED", "原文件已不可读取："+e.Error())
		}
		if hash(b) != baseline {
			return problem("HASH_CONFLICT", "原文件在编辑期间发生变化，请重新读取")
		}
	}
	return nil
}

// Save defaults to a new destination. Existing destinations require explicit
// replacement and a durable backup. Lock coordinates our writers only.
func (d *Document) Save(path string, opt SaveOptions) (SaveResult, error) {
	var result SaveResult
	if e := d.ValidateSave(path, opt); e != nil {
		return result, e
	}
	if path == "" {
		return result, problem("OUTPUT_REQUIRED", "必须指定输出文件")
	}
	if !strings.EqualFold(filepath.Ext(path), ".xmind") {
		return result, problem("INVALID_OUTPUT", "输出文件必须使用 .xmind 扩展名")
	}
	target, e := filepath.Abs(path)
	if e != nil {
		return result, problem("INVALID_OUTPUT", e.Error())
	}
	inPlace := samePath(target, d.sourcePath)
	if inPlace && !opt.InPlace {
		return result, problem("IN_PLACE_REQUIRED", "覆盖原文件必须明确指定 --in-place")
	}
	if opt.InPlace && !inPlace {
		return result, problem("INVALID_OUTPUT", "原地修改的目标必须是读取的原文件")
	}
	if e = d.checkSource(opt.ExpectedHash); e != nil {
		return result, e
	}
	lockPath := target + ".xmindlite.lock"
	lock, e := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		if os.IsExist(e) {
			return result, problem("FILE_BUSY", "另一个编辑任务可能正在保存；如程序曾异常退出，确认没有运行任务后再移除同名 .xmindlite.lock 文件")
		}
		return result, problem("FILE_WRITE", e.Error())
	}
	_, _ = fmt.Fprintf(lock, "pid=%d\n", os.Getpid())
	_ = lock.Close()
	defer os.Remove(lockPath)
	var old []byte
	_, statErr := os.Lstat(target)
	exists := statErr == nil
	if statErr != nil && !os.IsNotExist(statErr) {
		return result, problem("FILE_WRITE", statErr.Error())
	}
	if exists {
		if !inPlace && !opt.Overwrite {
			return result, problem("OUTPUT_EXISTS", "输出文件已存在；请换文件名或明确指定 --overwrite")
		}
		old, e = readRegular(target)
		if e != nil {
			return result, problem("FILE_WRITE", e.Error())
		}
	}
	data, e := d.Bytes()
	if e != nil {
		return result, e
	}
	tmp, e := os.CreateTemp(filepath.Dir(target), ".xmindlite-*.tmp")
	if e != nil {
		return result, problem("FILE_WRITE", e.Error())
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, e = tmp.Write(data); e == nil {
		e = tmp.Sync()
	}
	closeErr := tmp.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return result, problem("FILE_WRITE", e.Error())
	}
	verify, e := readRegular(tmpPath)
	if e != nil || !bytes.Equal(verify, data) {
		return result, problem("VERIFY_FAILED", "临时文件校验失败，未改动目标")
	}
	if exists {
		backup := target + "." + time.Now().UTC().Format("20060102T150405.000000000Z") + "." + newID()[:8] + ".bak"
		f, e := os.OpenFile(backup, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return result, problem("BACKUP_FAILED", e.Error())
		}
		if _, e = f.Write(old); e == nil {
			e = f.Sync()
		}
		ce := f.Close()
		if e == nil {
			e = ce
		}
		if e != nil {
			_ = os.Remove(backup)
			return result, problem("BACKUP_FAILED", "备份失败："+e.Error())
		}
		b, e := readRegular(backup)
		if e != nil || !bytes.Equal(b, old) {
			_ = os.Remove(backup)
			return result, problem("BACKUP_FAILED", "备份校验失败")
		}
		result.Backup = backup
	}
	// Final conflict checks; external applications that ignore our lock may still
	// race between this check and OS replacement. Prefer new files for safety.
	if e = d.checkSource(opt.ExpectedHash); e != nil {
		return result, e
	}
	if exists {
		now, e := readRegular(target)
		if e != nil || !bytes.Equal(now, old) {
			return result, problem("HASH_CONFLICT", "目标在保存期间发生变化；未覆盖，备份已保留")
		}
	} else if _, e = os.Lstat(target); !os.IsNotExist(e) {
		return result, problem("OUTPUT_EXISTS", "目标在保存期间被创建；未覆盖")
	}
	if e = commitFile(tmpPath, target, exists); e != nil {
		return result, problem("COMMIT_FAILED", "无法提交文件；原文件及备份保持不变："+e.Error())
	}
	result.Path = target
	result.Hash = hash(data)
	return result, nil
}
