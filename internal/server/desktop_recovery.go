package server

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type RecoveryEntry struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	SavedAt  string `json:"savedAt"`
	Error    string `json:"error,omitempty"`
}

func (a *app) recoveryPath() string {
	if a.desktop && a.recoveryFile != "" {
		return filepath.Join(a.profileDir, "recoveries", a.recoveryFile+".json")
	}
	return filepath.Join(a.profileDir, recoveryName)
}

func (a *app) newRecoverySlot() error {
	if !a.desktop {
		return nil
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	a.recoveryFile = hex.EncodeToString(id[:])
	a.recovery, a.recoveryOwned, a.recoveryPending = nil, false, false
	return nil
}

// Called only after the replacement document has passed validation.
func (a *app) prepareReplacement() error {
	if !a.desktop {
		return nil
	}
	if a.recoveryOwned {
		if err := a.clearRecovery(); err != nil {
			return err
		}
	}
	a.stopRecoveryTimer()
	return a.newRecoverySlot()
}

func (a *app) initDesktopRecovery() error {
	dir := filepath.Join(a.profileDir, "recoveries")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return appError("UNSAFE_PATH", "恢复目录不是普通目录")
	}
	legacy := filepath.Join(a.profileDir, recoveryName)
	if raw, err := regularBytes(legacy, maxRecoverySize); err == nil {
		if _, _, err = a.readRecoveryAt(legacy); err == nil {
			name := filepath.Join(dir, digest(raw)+".json")
			if err = atomicCacheWrite(name, raw); err != nil {
				return err
			}
			if _, _, err = a.readRecoveryAt(name); err != nil {
				return err
			}
			if err = os.Remove(legacy); err != nil {
				return err
			}
			a.recoveryError = ""
		}
	} else if !os.IsNotExist(err) {
		a.recoveryError = "旧恢复记录不可读取：" + err.Error()
	}
	return a.newRecoverySlot()
}

func validRecoveryID(id string) bool {
	if id == "legacy" {
		return true
	}
	b, err := hex.DecodeString(id)
	return err == nil && (len(b) == 16 || len(b) == 32) && strings.ToLower(id) == id
}

func (a *app) recoveryEntryPath(id string) (string, error) {
	if !validRecoveryID(id) {
		return "", appError("RECOVERY_INVALID", "恢复记录标识无效")
	}
	if id == "legacy" {
		return filepath.Join(a.profileDir, recoveryName), nil
	}
	return filepath.Join(a.profileDir, "recoveries", id+".json"), nil
}

func (a *app) desktopRecoveries() ([]RecoveryEntry, error) {
	entries, err := os.ReadDir(filepath.Join(a.profileDir, "recoveries"))
	if err != nil {
		return nil, err
	}
	list := []RecoveryEntry{}
	for _, entry := range entries {
		id := strings.TrimSuffix(entry.Name(), ".json")
		if !strings.HasSuffix(entry.Name(), ".json") || !validRecoveryID(id) || id == a.recoveryFile && a.recoveryOwned {
			continue
		}
		name, _ := a.recoveryEntryPath(id)
		list = append(list, a.describeRecovery(id, name))
	}
	legacy := filepath.Join(a.profileDir, recoveryName)
	if _, err := os.Lstat(legacy); err == nil {
		list = append(list, a.describeRecovery("legacy", legacy))
	}
	sort.Slice(list, func(i, j int) bool { return list[i].SavedAt > list[j].SavedAt })
	return list, nil
}

func (a *app) describeRecovery(id, name string) RecoveryEntry {
	item := RecoveryEntry{ID: id, Filename: "恢复记录"}
	record, _, err := a.readRecoveryAt(name)
	if err != nil {
		item.Error = err.Error()
	} else {
		item.Filename, item.SavedAt = record.Filename, record.SavedAt
	}
	return item
}

func (a *app) restoreDesktopRecovery(id string) error {
	if id == a.recoveryFile && a.recoveryOwned {
		return appError("RECOVERY_ACTIVE", "此恢复记录正在编辑")
	}
	name, err := a.recoveryEntryPath(id)
	if err != nil {
		return err
	}
	// Validate before touching the current session or its checkpoint.
	if _, _, err = a.readRecoveryAt(name); err != nil {
		return err
	}
	if err = a.prepareReplacement(); err != nil {
		return err
	}
	if id == "legacy" {
		raw, err := regularBytes(name, maxRecoverySize)
		if err != nil {
			return err
		}
		if err = atomicCacheWrite(a.recoveryPath(), raw); err != nil {
			return err
		}
		if _, _, err = a.readRecovery(); err != nil {
			return err
		}
		if err = os.Remove(name); err != nil {
			return err
		}
	} else {
		a.recoveryFile = id
	}
	return a.restoreRecovery()
}

func (a *app) deleteDesktopRecovery(id string) error {
	if id == a.recoveryFile && a.recoveryOwned {
		return appError("RECOVERY_ACTIVE", "正在编辑的恢复记录不能从列表删除")
	}
	name, err := a.recoveryEntryPath(id)
	if err != nil {
		return err
	}
	st, err := os.Lstat(name)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return appError("UNSAFE_PATH", "恢复记录不是普通文件")
	}
	return os.Remove(name)
}

func (a *app) writePreferences(data json.RawMessage) error {
	if len(data) > 4096 || !json.Valid(data) {
		return appError("INVALID_REQUEST", "窗口设置无效")
	}
	return atomicCacheWrite(filepath.Join(a.profileDir, "desktop.json"), data)
}
