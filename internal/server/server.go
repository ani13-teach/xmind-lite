package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"xmindlite/internal/core"
)

//go:embed web/*
var web embed.FS

type Options struct {
	Addr        string
	OpenBrowser bool
	// ProfileDir is injectable so tests never touch the real user cache.
	ProfileDir       string
	Picker           FilePicker
	RecoveryInterval time.Duration
	browserOpener    func(string) error
}
type app struct {
	desktop                bool
	recoveryFile           string
	mu                     sync.Mutex
	token, host            string
	doc                    *core.Document
	filename               string
	revision               int
	baseline, currentHash  string
	undo, redo             [][]byte
	shutdown               func()
	picker                 FilePicker
	sourcePath, sourceHash string
	targetPath, targetHash string
	savedAt                string
	profileDir             string
	profileLock            io.Closer
	recent                 []recentFile
	recovery               *recoveryRecord
	recoveryError          string
	recentError            string
	recoveryOwned          bool
	recoveryPending        bool
	recoveryTimer          *time.Timer
	recoveryGeneration     uint64
	discardedHash          string
	recoveryInterval       time.Duration
	closed                 bool
}
type session struct {
	Document          core.View     `json:"document"`
	Revision          int           `json:"revision"`
	Filename          string        `json:"filename"`
	Dirty             bool          `json:"dirty"`
	CanUndo           bool          `json:"canUndo"`
	CanRedo           bool          `json:"canRedo"`
	Changes           []core.Change `json:"changes,omitempty"`
	Path              string        `json:"path"`
	SavedAt           string        `json:"savedAt"`
	CanSave           bool          `json:"canSave"`
	RecoveryAvailable bool          `json:"recoveryAvailable"`
	RecoveryError     string        `json:"recoveryError,omitempty"`
	RecentFiles       []recentFile  `json:"recentFiles"`
}

func digest(b []byte) string              { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func appError(code, message string) error { return &core.Error{Code: code, Message: message} }
func envelope(w http.ResponseWriter, status int, data any, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if err != nil {
		var e *core.Error
		if !errors.As(err, &e) {
			e = &core.Error{Code: "INTERNAL_ERROR", Message: err.Error()}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": e})
	} else {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": data})
	}
}
func (a *app) view() session {
	s := session{Document: a.doc.View(), Revision: a.revision, Filename: a.filename, Dirty: a.currentHash != a.baseline, CanUndo: len(a.undo) > 0, CanRedo: len(a.redo) > 0, Path: a.targetPath, SavedAt: a.savedAt, CanSave: a.targetPath != "", RecoveryAvailable: a.recovery != nil, RecoveryError: a.cacheError(), RecentFiles: append([]recentFile{}, a.recent...)}
	return s
}
func parseBody(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 16<<20)
	body, e := io.ReadAll(r.Body)
	if e != nil {
		return appError("INVALID_REQUEST", "请求过大或不可读取")
	}
	if e = core.ValidateJSON(body); e != nil {
		return appError("INVALID_REQUEST", e.Error())
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.DisallowUnknownFields()
	if e := dec.Decode(v); e != nil {
		return appError("INVALID_REQUEST", "请求内容不合法："+e.Error())
	}
	var extra any
	if e := dec.Decode(&extra); e != io.EOF {
		return appError("INVALID_REQUEST", "请求尾部包含多余内容")
	}
	return nil
}
func (a *app) revisionCheck(n *int) error {
	if n == nil || *n != a.revision {
		return appError("REVISION_CONFLICT", "导图已被其他窗口修改；请重新读取后再操作")
	}
	return nil
}
func trimHistory(history [][]byte) [][]byte {
	const maxBytes = 64 << 20
	if len(history) > 30 {
		history = history[len(history)-30:]
	}
	total := 0
	start := len(history)
	for i := len(history) - 1; i >= 0; i-- {
		if total+len(history[i]) > maxBytes {
			break
		}
		total += len(history[i])
		start = i
	}
	// Clone slice so removed snapshots do not remain referenced by its backing array.
	return append([][]byte(nil), history[start:]...)
}
func (a *app) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	if r.Host != a.host {
		envelope(w, 403, nil, appError("FORBIDDEN_HOST", "拒绝非本机服务地址"))
		return
	}
	if origin := r.Header.Get("Origin"); origin != "" && origin != "http://"+a.host {
		envelope(w, 403, nil, appError("FORBIDDEN_ORIGIN", "拒绝跨站请求"))
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		token := r.Header.Get("X-XMind-Token")
		if subtle.ConstantTimeCompare([]byte(token), []byte(a.token)) != 1 {
			envelope(w, 403, nil, appError("UNAUTHORIZED", "缺少有效本机会话凭证"))
			return
		}
		a.api(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		envelope(w, 405, nil, appError("METHOD_NOT_ALLOWED", "此资源只接受 GET"))
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	// Only embedded browser assets are served. Never normalize traversal into
	// another valid resource, including percent-decoded backslashes on Windows.
	if !safeAsset(name) {
		http.NotFound(w, r)
		return
	}
	b, e := web.ReadFile("web/" + name)
	if e != nil {
		http.NotFound(w, r)
		return
	}
	switch path.Ext(name) {
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		b = []byte(strings.ReplaceAll(string(b), "__XMIND_TOKEN__", a.token))
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".txt":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	default:
		w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	}
	if r.Method != http.MethodHead {
		_, _ = w.Write(b)
	}
}
func cleanFilename(s string) string {
	s = strings.ReplaceAll(s, "\\", "/")
	s = filepath.Base(s)
	s = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune("<>:\"/\\|?*", r) {
			return '_'
		}
		return r
	}, s)
	if s == "" || s == "." || len(s) > 240 {
		return "导图.xmind"
	}
	if !strings.EqualFold(filepath.Ext(s), ".xmind") {
		s += ".xmind"
	}
	if len(s) > 240 {
		return "导图.xmind"
	}
	return s
}
func (a *app) api(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		envelope(w, 503, nil, appError("SERVER_CLOSED", "服务正在退出，请勿继续编辑"))
		return
	}
	path := r.URL.Path
	method := http.MethodPost
	if path == "/api/document" || path == "/api/export" || path == "/api/recent" || path == "/api/resource" || path == "/api/instance" {
		method = http.MethodGet
	}
	if r.Method != method {
		envelope(w, 405, nil, appError("METHOD_NOT_ALLOWED", "请求方法不正确"))
		return
	}
	switch path {
	case "/api/instance":
		envelope(w, 200, map[string]int{"pid": os.Getpid()}, nil)
	case "/api/rename":
		a.renameAPI(w, r)
	case "/api/resource":
		a.resourceAPI(w, r)
	case "/api/recent":
		envelope(w, 200, map[string]any{"recentFiles": append([]recentFile{}, a.recent...), "revision": a.revision, "recoveryError": a.cacheError()}, nil)
	case "/api/close":
		var input struct {
			ExpectedRevision *int `json:"expectedRevision"`
			Discard          bool `json:"discard,omitempty"`
		}
		if e := parseBody(w, r, &input); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		if e := a.revisionCheck(input.ExpectedRevision); e != nil {
			envelope(w, 409, nil, e)
			return
		}
		if a.doc != nil && a.currentHash != a.baseline && !input.Discard {
			envelope(w, 409, nil, appError("UNSAVED_CHANGES", "有未保存更改，请先保存或明确放弃"))
			return
		}
		if a.recoveryPending {
			envelope(w, 409, nil, appError("RECOVERY_PENDING", "请先处理已有恢复内容，不能通过关闭清除"))
			return
		}
		if a.recoveryOwned {
			if e := a.discardRecovery(); e != nil {
				envelope(w, 422, nil, e)
				return
			}
		}
		a.stopRecoveryTimer()
		a.doc = nil
		a.undo = nil
		a.redo = nil
		a.filename = ""
		a.baseline = ""
		a.currentHash = ""
		a.resetFiles()
		a.revision++
		envelope(w, 200, map[string]any{"closed": true, "revision": a.revision}, nil)
	case "/api/files/open", "/api/files/recent", "/api/save", "/api/recovery/status", "/api/recovery/restore", "/api/recovery/discard":
		a.fileAPI(w, r)
	case "/api/new":
		var input struct {
			Title            string `json:"title"`
			ExpectedRevision *int   `json:"expectedRevision,omitempty"`
		}
		if e := parseBody(w, r, &input); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		if a.doc != nil || input.ExpectedRevision != nil {
			if e := a.revisionCheck(input.ExpectedRevision); e != nil {
				envelope(w, 409, nil, e)
				return
			}
		}
		if e := a.replacementAllowed(); e != nil {
			envelope(w, 409, nil, e)
			return
		}
		d := core.New(input.Title)
		b, e := d.Bytes()
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		if e := a.prepareReplacement(); e != nil {
			envelope(w, 422, nil, e)
			return
		}
		a.resetFiles()
		a.doc = d
		a.filename = "新建导图.xmind"
		a.revision++
		a.undo = nil
		a.redo = nil
		a.baseline = ""
		a.currentHash = digest(b)
		a.scheduleRecovery()
		envelope(w, 200, a.view(), nil)
	case "/api/open":
		// A revision header protects destructive session replacement across tabs.
		if a.doc != nil && r.Header.Get("X-XMind-Revision") == "" {
			envelope(w, 409, nil, appError("REVISION_CONFLICT", "替换当前导图必须提供会话版本"))
			return
		}
		if h := r.Header.Get("X-XMind-Revision"); h != "" {
			n, e := strconv.Atoi(h)
			if e != nil {
				envelope(w, 400, nil, appError("INVALID_REQUEST", "会话版本不是整数"))
				return
			}
			if e = a.revisionCheck(&n); e != nil {
				envelope(w, 409, nil, e)
				return
			}
		}
		if e := a.replacementAllowed(); e != nil {
			envelope(w, 409, nil, e)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, core.MaxArchiveSize)
		b, e := io.ReadAll(r.Body)
		if e != nil {
			envelope(w, 413, nil, appError("LIMIT_EXCEEDED", "文件读取失败或超过 64 MiB"))
			return
		}
		d, e := core.Load(b)
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		name, e := url.PathUnescape(r.Header.Get("X-Filename"))
		if e != nil {
			name = "导图.xmind"
		}
		a.resetFiles()
		a.doc = d
		a.filename = cleanFilename(name)
		a.revision++
		a.undo = nil
		a.redo = nil
		a.baseline = digest(b)
		a.currentHash = a.baseline
		a.scheduleRecovery()
		envelope(w, 200, a.view(), nil)
	case "/api/document":
		if a.doc == nil {
			envelope(w, 404, nil, appError("NO_DOCUMENT", "尚未打开导图"))
			return
		}
		envelope(w, 200, a.view(), nil)
	case "/api/apply":
		if a.doc == nil {
			envelope(w, 404, nil, appError("NO_DOCUMENT", "尚未打开导图"))
			return
		}
		var input struct {
			Operations       []core.Operation `json:"operations"`
			ExpectedRevision *int             `json:"expectedRevision"`
		}
		if e := parseBody(w, r, &input); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		if e := a.revisionCheck(input.ExpectedRevision); e != nil {
			envelope(w, 409, nil, e)
			return
		}
		before, e := a.doc.Bytes()
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		next, e := core.Load(before)
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		changes, e := next.Apply(input.Operations)
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		after, e := next.Bytes()
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		if len(changes) > 0 {
			a.undo = trimHistory(append(a.undo, before))
			a.redo = nil
			a.doc = next
			a.currentHash = digest(after)
			a.revision++
			a.scheduleRecovery()
		}
		s := a.view()
		s.Changes = changes
		envelope(w, 200, s, nil)
	case "/api/undo", "/api/redo":
		if a.doc == nil {
			envelope(w, 404, nil, appError("NO_DOCUMENT", "尚未打开导图"))
			return
		}
		var input struct {
			ExpectedRevision *int `json:"expectedRevision"`
		}
		if e := parseBody(w, r, &input); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		if e := a.revisionCheck(input.ExpectedRevision); e != nil {
			envelope(w, 409, nil, e)
			return
		}
		history := a.undo
		if path == "/api/redo" {
			history = a.redo
		}
		if len(history) == 0 {
			envelope(w, 409, nil, appError("NO_HISTORY", "没有可撤销或重做的操作"))
			return
		}
		previous := history[len(history)-1]
		next, e := core.Load(previous)
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		current, e := a.doc.Bytes()
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		if path == "/api/undo" {
			a.undo = append([][]byte(nil), history[:len(history)-1]...)
			a.redo = trimHistory(append(a.redo, current))
		} else {
			a.redo = append([][]byte(nil), history[:len(history)-1]...)
			a.undo = trimHistory(append(a.undo, current))
		}
		a.doc = next
		a.currentHash = digest(previous)
		a.revision++
		a.scheduleRecovery()
		envelope(w, 200, a.view(), nil)
	case "/api/export":
		if a.doc == nil {
			envelope(w, 404, nil, appError("NO_DOCUMENT", "尚未打开导图"))
			return
		}
		var b []byte
		var e error
		name := a.filename
		switch r.URL.Query().Get("format") {
		case "":
			b, e = a.doc.Bytes()
			w.Header().Set("Content-Type", "application/octet-stream")
		case "json":
			b, e = a.doc.ContentJSON()
			name = strings.TrimSuffix(a.filename, filepath.Ext(a.filename)) + ".json"
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
		default:
			envelope(w, 400, nil, appError("INVALID_FORMAT", "只支持 XMind 和 JSON 导出"))
			return
		}
		if e != nil {
			envelope(w, 422, nil, e)
			return
		}
		w.Header().Set("Content-Disposition", "attachment; filename=\"mindmap"+filepath.Ext(name)+"\"; filename*=UTF-8''"+url.PathEscape(name))
		w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		_, _ = w.Write(b)
	case "/api/shutdown":
		var input struct {
			ExpectedRevision *int `json:"expectedRevision"`
		}
		if e := parseBody(w, r, &input); e != nil {
			envelope(w, 400, nil, e)
			return
		}
		if a.doc != nil || input.ExpectedRevision != nil {
			if e := a.revisionCheck(input.ExpectedRevision); e != nil {
				envelope(w, 409, nil, e)
				return
			}
		}
		if e := a.flushRecovery(); e != nil {
			envelope(w, 500, nil, e)
			return
		}
		envelope(w, 200, map[string]any{}, nil)
		if a.shutdown != nil {
			time.AfterFunc(200*time.Millisecond, a.shutdown)
		}
	default:
		envelope(w, 404, nil, appError("NOT_FOUND", "没有此接口"))
	}
}
func Run(options Options) (runErr error) {
	addr := options.Addr
	if addr == "" {
		addr = "127.0.0.1:0"
	}
	host, _, e := net.SplitHostPort(addr)
	if e != nil {
		return e
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("界面服务只允许绑定本机回环地址")
	}
	token := make([]byte, 32)
	if _, e = rand.Read(token); e != nil {
		return e
	}
	a := &app{token: hex.EncodeToString(token), picker: options.Picker, recoveryInterval: options.RecoveryInterval}
	if e = a.initProfile(options.ProfileDir); e != nil {
		return reuseRunningInstance(options, e)
	}
	registered := false
	defer func() {
		if registered {
			_ = os.Remove(filepath.Join(a.profileDir, instanceName))
		}
		if e := a.closeProfile(); e != nil {
			fmt.Fprintln(os.Stderr, "恢复缓存未能保存：", e)
			runErr = errors.Join(runErr, e)
		}
	}()
	listener, e := net.Listen("tcp", addr)
	if e != nil {
		return e
	}
	actual := listener.Addr().String()
	a.host = actual
	srv := &http.Server{Handler: a, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, IdleTimeout: 90 * time.Second, MaxHeaderBytes: 16 << 10}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	done := make(chan struct{})
	var once sync.Once
	a.shutdown = func() { once.Do(func() { close(done) }) }
	go func() {
		select {
		case <-ctx.Done():
		case <-done:
		}
		c, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(c)
	}()
	address := "http://" + actual + "/"
	if e = a.registerInstance(address); e != nil {
		_ = listener.Close()
		a.shutdown()
		return fmt.Errorf("无法记录本机运行实例：%w", e)
	}
	registered = true
	serveError := make(chan error, 1)
	go func() { serveError <- srv.Serve(listener) }()
	fmt.Fprintln(os.Stderr, "XMind Lite 本机界面："+address)
	fmt.Fprintln(os.Stderr, "关闭网页不会结束程序；请点击界面中的「退出程序」，或在终端按 Ctrl+C。")
	if options.OpenBrowser {
		if e = options.openPage(address); e != nil {
			fmt.Fprintln(os.Stderr, "无法自动打开浏览器，请打开上方本机地址：", e)
		}
	}
	e = <-serveError
	a.shutdown()
	if errors.Is(e, http.ErrServerClosed) {
		return nil
	}
	return e
}
func openBrowser(address string) error {
	var c *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		c = exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", address)
	case "darwin":
		c = exec.Command("open", address)
	default:
		c = exec.Command("xdg-open", address)
	}
	if e := c.Start(); e != nil {
		return e
	}
	go func() { _ = c.Wait() }()
	return nil
}
