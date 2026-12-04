package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"
)

// Workspace owns the same document session used by the browser adapter. Desktop
// calls stay in process; creating a workspace never starts an HTTP listener.
type Workspace struct{ a *app }

type WorkspaceState struct {
	Session    *session        `json:"session"`
	Revision   int             `json:"revision"`
	Recent     []recentFile    `json:"recentFiles"`
	Recoveries []RecoveryEntry `json:"recoveries"`
	Error      string          `json:"error,omitempty"`
}

func NewWorkspace(profile string, picker FilePicker) (*Workspace, error) {
	a := &app{desktop: true, picker: picker}
	if err := a.initProfile(profile); err != nil {
		return nil, err
	}
	if err := a.initDesktopRecovery(); err != nil {
		_ = a.closeProfile()
		return nil, err
	}
	return &Workspace{a: a}, nil
}

func (w *Workspace) Close() error { return w.a.closeProfile() }
func (w *Workspace) Assets() fs.FS {
	assets, _ := fs.Sub(web, "web")
	return assets
}

func (w *Workspace) State() WorkspaceState {
	s := w.Status()
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	var err error
	s.Recoveries, err = w.a.desktopRecoveries()
	if err != nil {
		s.Error = err.Error()
	}
	return s
}

func (w *Workspace) Status() WorkspaceState {
	a := w.a
	a.mu.Lock()
	defer a.mu.Unlock()
	s := WorkspaceState{Revision: a.revision, Recent: append([]recentFile{}, a.recent...), Error: a.cacheError()}
	if a.doc != nil {
		v := a.view()
		s.Session = &v
	}
	return s
}

func (w *Workspace) Dirty() bool {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return w.a.doc != nil && w.a.currentHash != w.a.baseline
}
func (w *Workspace) SameFile(name string) bool {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return equalPath(name, w.a.sourcePath)
}

// Only document operations are reachable from the WebView's method bridge.
func (w *Workspace) Dispatch(endpoint string, body json.RawMessage) (json.RawMessage, error) {
	switch endpoint {
	case "/api/document", "/api/recent", "/api/apply", "/api/undo", "/api/redo", "/api/save", "/api/rename":
	default:
		return nil, appError("NOT_FOUND", "此桌面接口不可调用")
	}
	return w.dispatch(endpoint, body), nil
}

type workspaceResponse struct {
	header http.Header
	body   bytes.Buffer
	status int
}

func (r *workspaceResponse) Header() http.Header         { return r.header }
func (r *workspaceResponse) WriteHeader(status int)      { r.status = status }
func (r *workspaceResponse) Write(b []byte) (int, error) { return r.body.Write(b) }

// The browser protocol adapter is retained for existing tests and CLI gui users;
// its validation and mutations execute against this workspace without a socket.
func (w *Workspace) dispatch(endpoint string, body json.RawMessage) json.RawMessage {
	method := http.MethodPost
	if endpoint == "/api/document" || endpoint == "/api/recent" {
		method = http.MethodGet
	}
	if len(body) == 0 {
		body = json.RawMessage(`{}`)
	}
	r, _ := http.NewRequest(method, endpoint, bytes.NewReader(body))
	out := &workspaceResponse{header: http.Header{}}
	w.a.api(out, r)
	return json.RawMessage(out.body.Bytes())
}

func responseError(raw json.RawMessage) error {
	var result struct {
		OK    bool `json:"ok"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return err
	}
	if !result.OK {
		if result.Error != nil {
			return appError(result.Error.Code, result.Error.Message)
		}
		return fmt.Errorf("文档操作未完成")
	}
	return nil
}

func (w *Workspace) OpenPath(name string) error {
	if !strings.EqualFold(filepath.Ext(name), ".xmind") {
		return appError("INVALID_FORMAT", "请选择 .xmind 文件")
	}
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return w.a.openLocal(name)
}
func (w *Workspace) NewDocument(title string) error {
	b, _ := json.Marshal(map[string]any{"title": title, "expectedRevision": w.State().Revision})
	return responseError(w.dispatch("/api/new", b))
}
func (w *Workspace) Save() (bool, error) {
	a := w.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return true, nil
	}
	name := a.targetPath
	if name == "" {
		if err := a.flushRecovery(); err != nil {
			return false, err
		}
		var err error
		name, err = a.getPicker().Save(a.filename)
		if err != nil || name == "" {
			return false, err
		}
	}
	return true, a.saveLocal(name)
}
func (w *Workspace) CloseDocument() error {
	b, _ := json.Marshal(map[string]any{"expectedRevision": w.State().Revision, "discard": true})
	return responseError(w.dispatch("/api/close", b))
}
func (w *Workspace) Restore(id string) error {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return w.a.restoreDesktopRecovery(id)
}
func (w *Workspace) DeleteRecovery(id string) error {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return w.a.deleteDesktopRecovery(id)
}
func (w *Workspace) DiscardActiveRecovery() error {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return w.a.discardRecovery()
}
func (w *Workspace) Checkpoint() error {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return w.a.flushRecovery()
}

func (w *Workspace) ServeResource(out http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(out, "method", 405)
		return
	}
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	w.a.resourceAPI(out, r)
}
func (w *Workspace) Export(format string) ([]byte, string, error) {
	a := w.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.doc == nil {
		return nil, "", appError("NO_DOCUMENT", "尚未打开导图")
	}
	name := a.filename
	if format == "json" {
		b, err := a.doc.ContentJSON()
		return b, strings.TrimSuffix(name, filepath.Ext(name)) + ".json", err
	}
	if format != "xmind" {
		return nil, "", appError("INVALID_FORMAT", "导出格式无效")
	}
	b, err := a.doc.Bytes()
	return b, name, err
}
func (w *Workspace) ReadPreferences() json.RawMessage {
	b, err := regularBytes(filepath.Join(w.a.profileDir, "desktop.json"), 4096)
	if err != nil || !json.Valid(b) {
		return json.RawMessage(`{}`)
	}
	return b
}
func (w *Workspace) WritePreferences(b json.RawMessage) error {
	w.a.mu.Lock()
	defer w.a.mu.Unlock()
	return w.a.writePreferences(b)
}
