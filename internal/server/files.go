package server

import (
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"xmindlite/internal/core"
)

// FilePicker is trusted local UI, not an HTTP path parameter. An empty path
// means cancellation. Save must ask the user before replacing an existing file.
type FilePicker interface {
	Open() (string, error)
	Save(suggestedName string) (string, error)
}

type recentFile struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func safeAsset(name string) bool {
	if name == "" || strings.ContainsAny(name, "\\:\x00") || strings.HasPrefix(name, "/") || path.Clean(name) != name {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == ".." || part == "." || part == "" {
			return false
		}
	}
	switch path.Ext(name) {
	case ".js", ".css", ".html", ".txt":
		return true
	}
	return false
}
func regularBytes(name string, limit int64) ([]byte, error) {
	st, e := os.Lstat(name)
	if e != nil {
		return nil, e
	}
	if !st.Mode().IsRegular() {
		return nil, appError("UNSAFE_PATH", "只允许普通文件，不允许链接或特殊文件")
	}
	if st.Size() > limit {
		return nil, appError("LIMIT_EXCEEDED", "文件超过允许大小")
	}
	f, e := os.Open(name)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	fst, e := f.Stat()
	if e != nil {
		return nil, e
	}
	if !os.SameFile(st, fst) {
		return nil, appError("HASH_CONFLICT", "文件在读取期间被替换")
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, appError("LIMIT_EXCEEDED", "文件超过允许大小")
	}
	return b, e
}
func equalPath(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, _ := filepath.Abs(a)
	bb, _ := filepath.Abs(b)
	if runtime.GOOS == "windows" && strings.EqualFold(aa, bb) || aa == bb {
		return true
	}
	as, ae := os.Stat(aa)
	bs, be := os.Stat(bb)
	return ae == nil && be == nil && os.SameFile(as, bs)
}
func verifyFile(name, expected string) error {
	if name == "" {
		return nil
	}
	b, e := regularBytes(name, core.MaxArchiveSize)
	if e != nil {
		return appError("SOURCE_CHANGED", "已打开或已保存的文件不可读取："+e.Error())
	}
	if digest(b) != expected {
		return appError("HASH_CONFLICT", "磁盘文件已被其他程序修改；未覆盖，请重新打开或导出副本")
	}
	return nil
}
func (a *app) resetFiles() {
	a.sourcePath = ""
	a.sourceHash = ""
	a.targetPath = ""
	a.targetHash = ""
	a.savedAt = ""
	a.discardedHash = ""
}
func (a *app) getPicker() FilePicker {
	if a.picker != nil {
		return a.picker
	}
	return nativePicker{}
}

// api holds a.mu across the dialog and IO: another window cannot alter the
// snapshot while an authorization dialog is pending. Successful save increments
// revision, so already queued stale requests are rejected after the dialog.
func (a *app) fileAPI(w http.ResponseWriter, r *http.Request) {
	var input struct {
		ExpectedRevision *int   `json:"expectedRevision"`
		Path             string `json:"path,omitempty"`
		SaveAs           bool   `json:"saveAs,omitempty"`
	}
	endpoint := r.URL.Path
	// Distinct request types retain strict field whitelists.
	switch endpoint {
	case "/api/recovery/status":
		var empty struct{}
		if e := parseBody(w, r, &empty); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		envelope(w, 200, a.recoveryStatus(), nil)
		return
	case "/api/files/recent":
		var v struct {
			ExpectedRevision *int   `json:"expectedRevision"`
			Path             string `json:"path"`
		}
		if e := parseBody(w, r, &v); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		input.ExpectedRevision, input.Path = v.ExpectedRevision, v.Path
	case "/api/save":
		var v struct {
			ExpectedRevision *int `json:"expectedRevision"`
			SaveAs           bool `json:"saveAs,omitempty"`
		}
		if e := parseBody(w, r, &v); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		input.ExpectedRevision, input.SaveAs = v.ExpectedRevision, v.SaveAs
	default:
		var v struct {
			ExpectedRevision *int `json:"expectedRevision"`
		}
		if e := parseBody(w, r, &v); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		input.ExpectedRevision = v.ExpectedRevision
	}
	if e := a.revisionCheck(input.ExpectedRevision); e != nil {
		envelope(w, 409, nil, e)
		return
	}
	var e error
	switch endpoint {
	case "/api/files/open", "/api/files/recent":
		if e := a.replacementAllowed(); e != nil {
			envelope(w, 409, nil, e)
			return
		}
		name := input.Path
		if endpoint == "/api/files/recent" {
			allowed := false
			for _, item := range a.recent {
				if name == item.Path {
					allowed = true
					break
				}
			}
			if !allowed {
				envelope(w, 403, nil, appError("RECENT_NOT_ALLOWED", "只能打开本程序记录的最近文件"))
				return
			}
		} else {
			// A modal native dialog holds the session lock. Checkpoint first so a
			// pending recovery timer is not blocked for the entire user interaction.
			if a.doc != nil && a.currentHash != a.baseline {
				_ = a.flushRecovery()
			}
			name, e = a.getPicker().Open()
			if e != nil {
				envelope(w, 422, nil, e)
				return
			}
			if name == "" {
				envelope(w, 200, map[string]bool{"cancelled": true}, nil)
				return
			}
		}
		e = a.openLocal(name)
	case "/api/save":
		if a.doc == nil {
			envelope(w, 404, nil, appError("NO_DOCUMENT", "尚未打开导图"))
			return
		}
		name := a.targetPath
		if name == "" || input.SaveAs {
			if a.currentHash != a.baseline {
				_ = a.flushRecovery()
			}
			name, e = a.getPicker().Save(a.filename)
			if e != nil {
				envelope(w, 422, nil, e)
				return
			}
			if name == "" {
				envelope(w, 200, map[string]bool{"cancelled": true}, nil)
				return
			}
		}
		e = a.saveLocal(name)
	case "/api/recovery/restore":
		e = a.restoreRecovery()
	case "/api/recovery/discard":
		e = a.discardRecovery()
		if e == nil {
			envelope(w, 200, map[string]bool{"available": false}, nil)
			return
		}
	}
	if e != nil {
		envelope(w, 422, nil, e)
		return
	}
	envelope(w, 200, a.view(), nil)
}
func (a *app) openLocal(name string) error {
	name, e := filepath.Abs(name)
	if e != nil {
		return appError("FILE_READ", e.Error())
	}
	b, e := regularBytes(name, core.MaxArchiveSize)
	if e != nil {
		return appError("FILE_READ", e.Error())
	}
	d, e := core.Load(b)
	if e != nil {
		return e
	}
	if e = d.BindSource(name, digest(b)); e != nil {
		return e
	}
	if e = a.prepareReplacement(); e != nil {
		return e
	}
	a.resetFiles()
	a.doc = d
	if a.desktop {
		a.targetPath, a.targetHash = name, digest(b)
	}
	a.sourcePath = name
	a.sourceHash = digest(b)
	a.filename = cleanFilename(filepath.Base(name))
	a.currentHash = digest(b)
	a.baseline = a.currentHash
	a.undo, a.redo = nil, nil
	a.revision++
	a.recordRecent(name)
	a.scheduleRecovery()
	return nil
}
func (a *app) saveLocal(name string) error {
	target, e := filepath.Abs(name)
	if e != nil {
		return appError("INVALID_OUTPUT", e.Error())
	}
	if !strings.EqualFold(filepath.Ext(target), ".xmind") {
		return appError("INVALID_OUTPUT", "保存文件必须使用 .xmind 扩展名")
	}
	// Recheck both the opened source and the authorized target, even for Save As.
	copyOnly := a.desktop && !equalPath(target, a.sourcePath) && !equalPath(target, a.targetPath)
	if !copyOnly {
		if e = verifyFile(a.sourcePath, a.sourceHash); e != nil {
			return e
		}
		if e = verifyFile(a.targetPath, a.targetHash); e != nil {
			return e
		}
	}
	b, e := a.doc.Bytes()
	if e != nil {
		return e
	}
	next, e := core.Load(b)
	if e != nil {
		return e
	}
	if a.sourcePath != "" && !copyOnly {
		if e = next.BindSource(a.sourcePath, a.sourceHash); e != nil {
			return e
		}
	}
	result, e := next.Save(target, core.SaveOptions{InPlace: equalPath(target, a.sourcePath), Overwrite: true})
	if e != nil {
		return e
	}
	// Binding does not replace edited content. A rare external replacement after
	// commit is surfaced as an error rather than falsely marking this session clean.
	if e = next.BindSource(result.Path, result.Hash); e != nil {
		return appError("SAVE_VERIFY", "文件已提交，但提交后的磁盘校验失败；当前会话仍保留未保存状态："+e.Error())
	}
	a.doc = next
	a.sourcePath, a.sourceHash = result.Path, result.Hash
	a.targetPath, a.targetHash = result.Path, result.Hash
	a.filename = cleanFilename(filepath.Base(result.Path))
	a.currentHash = result.Hash
	a.baseline = result.Hash
	a.savedAt = time.Now().UTC().Format(time.RFC3339Nano)
	a.revision++
	a.recordRecent(result.Path)
	// A successful disk save stays successful if recovery cleanup fails, with an
	// explicit recoveryError attached to the Session (never a fake available=false).
	a.scheduleRecovery()
	return nil
}
