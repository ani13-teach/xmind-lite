package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"xmindlite/internal/core"
)

const recoveryName = "recovery.json"
const maxRecoverySize = (core.MaxArchiveSize * 4 / 3) + (1 << 20)

type recoveryRecord struct {
	Version     int    `json:"version"`
	Filename    string `json:"filename"`
	SavedAt     string `json:"savedAt"`
	Revision    int    `json:"revision"`
	ArchiveHash string `json:"archiveHash"`
	Archive     []byte `json:"archive"`
	Checksum    string `json:"checksum"`
}
type recoveryInfo struct {
	Pending   bool   `json:"pending"`
	Available bool   `json:"available"`
	Filename  string `json:"filename"`
	SavedAt   string `json:"savedAt"`
	Error     string `json:"error,omitempty"`
}

func defaultProfileDir() (string, error) {
	if runtime.GOOS == "windows" {
		base := os.Getenv("LOCALAPPDATA")
		if base == "" {
			return "", appError("PROFILE_ERROR", "无法确定 LOCALAPPDATA，本机恢复目录不可用")
		}
		return filepath.Join(base, "XMindLite"), nil
	}
	base, e := os.UserCacheDir()
	if e != nil {
		return "", e
	}
	return filepath.Join(base, "XMindLite"), nil
}
func (a *app) initProfile(dir string) error {
	var e error
	if dir == "" {
		dir, e = defaultProfileDir()
		if e != nil {
			return e
		}
	}
	dir, e = filepath.Abs(dir)
	if e != nil {
		return e
	}
	if e = os.MkdirAll(dir, 0700); e != nil {
		return appError("PROFILE_ERROR", e.Error())
	}
	st, e := os.Lstat(dir)
	if e != nil {
		return e
	}
	if !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return appError("PROFILE_ERROR", "缓存目录不能是链接或特殊文件")
	}
	lock, e := lockProfile(filepath.Join(dir, "profile.lock"))
	if e != nil {
		return e
	}
	a.profileDir, a.profileLock = dir, lock
	if a.recoveryInterval <= 0 {
		a.recoveryInterval = 750 * time.Millisecond
	}
	if b, e := regularBytes(filepath.Join(dir, "recent.json"), 64<<10); e == nil {
		var list []recentFile
		if e = json.Unmarshal(b, &list); e != nil {
			a.recentError = "最近文件记录损坏：" + e.Error()
		} else {
			seen := map[string]bool{}
			for _, item := range list {
				if len(a.recent) == 10 {
					break
				}
				if filepath.IsAbs(item.Path) && !seen[item.Path] {
					item.Name = cleanFilename(filepath.Base(item.Path))
					a.recent = append(a.recent, item)
					seen[item.Path] = true
				}
			}
		}
	} else if !os.IsNotExist(e) {
		a.recentError = "最近文件记录不可读取：" + e.Error()
	}
	record, _, e := a.readRecovery()
	a.recoveryPending = e == nil || !os.IsNotExist(e)
	if e != nil && !os.IsNotExist(e) {
		a.recoveryError = "恢复缓存不可用：" + e.Error()
	}
	if e == nil {
		record.Archive = nil
		a.recovery = record
	}
	return nil
}
func (a *app) replacementAllowed() error {
	if !a.desktop && a.recoveryPending {
		return appError("RECOVERY_PENDING", "检测到上次未保存的恢复文件，请先恢复或明确丢弃，再新建或打开导图")
	}
	return nil
}
func recordChecksum(record recoveryRecord) string {
	record.Checksum = ""
	b, _ := json.Marshal(record)
	return digest(b)
}
func (a *app) readRecovery() (*recoveryRecord, *core.Document, error) {
	return a.readRecoveryAt(a.recoveryPath())
}
func (a *app) readRecoveryAt(name string) (*recoveryRecord, *core.Document, error) {
	if a.profileDir == "" {
		return nil, nil, appError("RECOVERY_DISABLED", "此服务没有启用本机恢复目录")
	}
	b, e := regularBytes(name, maxRecoverySize)
	if e != nil {
		return nil, nil, e
	}
	if e = core.ValidateJSON(b); e != nil {
		return nil, nil, appError("RECOVERY_INVALID", "恢复元信息不合法："+e.Error())
	}
	var record recoveryRecord
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&record); e != nil {
		return nil, nil, appError("RECOVERY_INVALID", "恢复元信息不可读取："+e.Error())
	}
	if e = dec.Decode(new(any)); e != io.EOF {
		return nil, nil, appError("RECOVERY_INVALID", "恢复文件包含多余内容")
	}
	if record.Version != 1 || record.Revision < 0 || record.Filename == "" || cleanFilename(record.Filename) != record.Filename || record.ArchiveHash != digest(record.Archive) || record.Checksum != recordChecksum(record) {
		return nil, nil, appError("RECOVERY_INVALID", "恢复元信息与完整导图不一致")
	}
	if _, e = time.Parse(time.RFC3339Nano, record.SavedAt); e != nil {
		return nil, nil, appError("RECOVERY_INVALID", "恢复时间不合法")
	}
	d, e := core.Load(record.Archive)
	if e != nil {
		return nil, nil, e
	}
	return &record, d, nil
}

// Metadata and the entire archive share a single atomically replaced file, so
// a crash cannot pair a new metadata file with an old archive (or vice versa).
func atomicCacheWrite(name string, b []byte) error {
	if st, e := os.Lstat(name); e == nil {
		if !st.Mode().IsRegular() {
			return appError("UNSAFE_PATH", "缓存目标不是普通文件")
		}
	} else if !os.IsNotExist(e) {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(name), ".xmindlite-cache-*.tmp")
	if e != nil {
		return e
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if e = f.Chmod(0600); e == nil {
		_, e = f.Write(b)
	}
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	check, e := regularBytes(tmp, int64(len(b)))
	if e != nil || !bytes.Equal(check, b) {
		return appError("VERIFY_FAILED", "缓存临时文件校验失败")
	}
	return replaceCacheFile(tmp, name)
}
func (a *app) recordRecent(name string) {
	next := []recentFile{{Name: cleanFilename(filepath.Base(name)), Path: name}}
	for _, item := range a.recent {
		if item.Path != name && len(next) < 10 {
			next = append(next, item)
		}
	}
	a.recent = next
	if a.profileDir == "" {
		return
	}
	b, e := json.Marshal(next)
	if e == nil {
		e = atomicCacheWrite(filepath.Join(a.profileDir, "recent.json"), b)
	}
	if e != nil {
		a.recentError = "最近文件记录未能保存：" + e.Error()
	} else {
		a.recentError = ""
	}
}
func (a *app) cacheError() string {
	if a.recoveryError != "" && a.recentError != "" {
		return a.recoveryError + "；" + a.recentError
	}
	if a.recoveryError != "" {
		return a.recoveryError
	}
	return a.recentError
}
func (a *app) recoveryStatus() recoveryInfo {
	s := recoveryInfo{Error: a.cacheError(), Pending: a.recoveryPending}
	if a.recovery != nil {
		s.Available = true
		s.Filename = a.recovery.Filename
		s.SavedAt = a.recovery.SavedAt
	}
	return s
}
func (a *app) stopRecoveryTimer() {
	a.recoveryGeneration++
	if a.recoveryTimer != nil {
		a.recoveryTimer.Stop()
		a.recoveryTimer = nil
	}
}
func (a *app) scheduleRecovery() {
	if a.profileDir == "" || a.closed {
		return
	}
	if a.discardedHash != "" && a.currentHash == a.discardedHash {
		return
	}
	a.discardedHash = ""
	if a.doc == nil || a.currentHash == a.baseline {
		a.stopRecoveryTimer()
		if a.recoveryOwned {
			_ = a.clearRecovery()
		}
		return
	}
	// Throttle (not debounce): continuous typing is still checkpointed at most
	// once per interval. The callback sees the latest session under the same lock.
	if a.recoveryTimer != nil {
		return
	}
	generation := a.recoveryGeneration
	a.recoveryTimer = time.AfterFunc(a.recoveryInterval, func() {
		a.mu.Lock()
		defer a.mu.Unlock()
		if a.closed || generation != a.recoveryGeneration {
			return
		}
		a.recoveryTimer = nil
		_ = a.flushRecovery()
	})
}
func (a *app) flushRecovery() error {
	a.stopRecoveryTimer()
	if a.profileDir == "" || a.doc == nil || a.discardedHash != "" && a.currentHash == a.discardedHash {
		return nil
	}
	if a.currentHash == a.baseline {
		if a.recoveryOwned {
			return a.clearRecovery()
		}
		return nil
	}
	b, e := a.doc.Bytes()
	if e == nil {
		record := recoveryRecord{Version: 1, Filename: a.filename, SavedAt: time.Now().UTC().Format(time.RFC3339Nano), Revision: a.revision, ArchiveHash: digest(b), Archive: b}
		record.Checksum = recordChecksum(record)
		var encoded []byte
		encoded, e = json.Marshal(record)
		if e == nil {
			e = atomicCacheWrite(a.recoveryPath(), encoded)
		}
		if e == nil {
			record.Archive = nil
			a.recovery = &record
			a.recoveryOwned = true
			a.recoveryError = ""
			return nil
		}
	}
	a.recoveryError = "未能保存最新恢复缓存：" + e.Error()
	return appError("RECOVERY_WRITE", a.recoveryError)
}
func (a *app) clearRecovery() error {
	if a.profileDir == "" {
		a.recovery = nil
		a.recoveryOwned = false
		return nil
	}
	if st, e := os.Lstat(a.recoveryPath()); e == nil && !st.Mode().IsRegular() {
		a.recoveryError = "未能清理恢复缓存：目标不是本程序的普通恢复文件"
		return appError("RECOVERY_WRITE", a.recoveryError)
	} else if e != nil && !os.IsNotExist(e) {
		a.recoveryError = "未能清理恢复缓存：" + e.Error()
		return appError("RECOVERY_WRITE", a.recoveryError)
	}
	if e := os.Remove(a.recoveryPath()); e != nil && !os.IsNotExist(e) {
		a.recoveryError = "未能清理恢复缓存：" + e.Error()
		return appError("RECOVERY_WRITE", a.recoveryError)
	}
	a.recovery = nil
	a.recoveryOwned = false
	a.recoveryError = ""
	return nil
}
func (a *app) discardRecovery() error {
	a.stopRecoveryTimer()
	if e := a.clearRecovery(); e != nil {
		return e
	}
	// Explicit discard applies to this snapshot, including the final exit flush.
	// The next successful edit creates a different snapshot and enables recovery.
	a.recoveryPending = false
	a.discardedHash = a.currentHash
	return nil
}
func (a *app) restoreRecovery() error {
	record, d, e := a.readRecovery()
	if e != nil {
		a.recoveryError = "恢复失败：" + e.Error()
		return appError("RECOVERY_INVALID", a.recoveryError)
	}
	a.stopRecoveryTimer()
	a.resetFiles()
	a.doc = d
	a.filename = cleanFilename(record.Filename)
	a.currentHash = record.ArchiveHash
	a.baseline = ""
	a.undo, a.redo = nil, nil
	a.revision++
	record.Archive = nil
	a.recovery = record
	a.recoveryOwned = true
	a.recoveryPending = false
	a.recoveryError = ""
	return nil
}
func (a *app) closeProfile() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return nil
	}
	e := a.flushRecovery()
	a.closed = true
	a.stopRecoveryTimer()
	if a.profileLock != nil {
		if ce := a.profileLock.Close(); e == nil {
			e = ce
		}
		a.profileLock = nil
	}
	return e
}
func profileBusy(e error) error {
	return appError("PROFILE_BUSY", fmt.Sprintf("本机缓存目录正在被另一个 XMind Lite 服务使用；请先退出该实例：%v", e))
}
