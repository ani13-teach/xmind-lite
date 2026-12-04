package server

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

func renameFilename(value string) (string, error) {
	name := strings.TrimSpace(value)
	if name == "" || strings.ContainsAny(name, `<>:"/\|?*`) || strings.HasSuffix(name, ".") {
		return "", appError("INVALID_FILENAME", "请输入有效文件名，名称不能包含 < > : \" / \\ | ? *，或以句点结尾")
	}
	for _, r := range name {
		if r < 32 {
			return "", appError("INVALID_FILENAME", "文件名不能包含换行或控制字符")
		}
	}
	if !strings.HasSuffix(strings.ToLower(name), ".xmind") {
		name += ".xmind"
	}
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	device := strings.ToUpper(strings.TrimRight(strings.Split(stem, ".")[0], " "))
	deviceRunes := []rune(device)
	reserved := device == "CON" || device == "PRN" || device == "AUX" || device == "NUL" || (len(deviceRunes) == 4 && (strings.HasPrefix(device, "COM") || strings.HasPrefix(device, "LPT")) && strings.ContainsRune("123456789¹²³", deviceRunes[3]))
	if strings.TrimSpace(stem) == "" || stem == "." || strings.HasSuffix(stem, ".") || strings.HasSuffix(stem, " ") || reserved || len(name) > 240 {
		return "", appError("INVALID_FILENAME", "文件名为空、过长或使用了系统保留名称，请换一个名称")
	}
	return name, nil
}

func (a *app) renameAPI(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ExpectedRevision *int   `json:"expectedRevision"`
		Filename         string `json:"filename"`
	}
	if e := parseBody(w, r, &input); e != nil {
		envelope(w, 400, nil, e)
		return
	}
	if e := a.revisionCheck(input.ExpectedRevision); e != nil {
		envelope(w, 409, nil, e)
		return
	}
	if a.doc == nil {
		envelope(w, 404, nil, appError("NO_DOCUMENT", "尚未打开导图"))
		return
	}
	name, e := renameFilename(input.Filename)
	if e != nil {
		envelope(w, 422, nil, e)
		return
	}
	if e = a.renameDocument(name); e != nil {
		envelope(w, 422, nil, e)
		return
	}
	envelope(w, 200, a.view(), nil)
}

func (a *app) renameDocument(name string) error {
	if name == a.filename {
		return nil
	}
	oldPath := a.sourcePath
	if oldPath != "" {
		if e := verifyFile(oldPath, a.sourceHash); e != nil {
			return e
		}
		if e := verifyFile(a.targetPath, a.targetHash); e != nil {
			return e
		}
		newPath := filepath.Join(filepath.Dir(oldPath), name)
		// Only the current file's directory is writable through this endpoint.
		// The native move also rejects a target created after this existence check.
		caseOnly := runtime.GOOS == "windows" && strings.EqualFold(oldPath, newPath)
		if _, e := os.Lstat(newPath); e == nil && !caseOnly {
			return appError("FILE_EXISTS", "同一文件夹已存在同名文件，请换一个名称")
		} else if e != nil && !os.IsNotExist(e) {
			return appError("FILE_RENAME", e.Error())
		}
		if e := moveWithoutReplace(oldPath, newPath); e != nil {
			return appError("FILE_RENAME", "文件改名失败，原文件未覆盖："+e.Error())
		}
		if e := a.doc.BindSource(newPath, a.sourceHash); e != nil {
			if rollback := moveWithoutReplace(newPath, oldPath); rollback != nil {
				return appError("FILE_RENAME", "改名后校验失败且无法恢复原名，文件位于："+newPath+"；"+e.Error()+"；"+rollback.Error())
			}
			return e
		}
		a.sourcePath = newPath
		if a.targetPath != "" {
			a.targetPath = newPath
		}
		recent := a.recent[:0]
		for _, item := range a.recent {
			if item.Path != oldPath {
				recent = append(recent, item)
			}
		}
		a.recent = recent
		a.recordRecent(newPath)
	}
	a.filename = name
	a.revision++
	a.scheduleRecovery()
	return nil
}
