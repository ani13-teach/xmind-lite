//go:build windows

package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"xmindlite/internal/core"
	"xmindlite/internal/server"
)

type action struct {
	ID       uint64 `json:"id"`
	Kind     string `json:"kind"`
	Argument string `json:"argument"`
}
type preparation struct {
	ID        uint64
	OK, Draft bool
}
type panelState struct {
	Left   string `json:"left"`
	Format bool   `json:"format"`
	Set    bool   `json:"set"`
}
type preferences struct {
	Bounds    application.Rect `json:"bounds"`
	Maximised bool             `json:"maximised"`
	Panels    panelState       `json:"panels"`
}

// Bridge is the only Go service exposed to the embedded interface.
type Bridge struct {
	app        *application.App
	window     *application.WebviewWindow
	workspace  *server.Workspace
	queue      chan action
	prepared   chan preparation
	committed  chan preparation
	ready      chan struct{}
	once       sync.Once
	gate       sync.Mutex
	sequence   atomic.Uint64
	exitQueued atomic.Bool
	allowQuit  atomic.Bool
	active     atomic.Uint64
	prefMu     sync.Mutex
	prefs      preferences
}

type picker struct{ bridge *Bridge }

func (p picker) Open() (string, error) {
	return p.bridge.app.Dialog.OpenFile().SetTitle("打开导图").AddFilter("XMind 导图", "*.xmind").CanChooseFiles(true).AttachToWindow(p.bridge.window).PromptForSingleSelection()
}
func (p picker) Save(name string) (string, error) {
	return p.bridge.chooseSave(name, "XMind 导图", "*.xmind")
}
func (b *Bridge) chooseSave(name, label, filter string) (string, error) {
	name, err := b.app.Dialog.SaveFile().SetFilename(name).AddFilter(label, filter).AttachToWindow(b.window).PromptForSingleSelection()
	return name, err
}

func Run(args []string) error {
	profile, initial, err := parseArgs(args)
	if err != nil {
		return err
	}
	if err = ensureWebView2(); err != nil {
		return err
	}
	b := &Bridge{queue: make(chan action, 64), prepared: make(chan preparation, 1), committed: make(chan preparation, 1), ready: make(chan struct{})}
	unique := "io.xmindlite.desktop"
	if profile != "" {
		hash := sha256.Sum256([]byte(strings.ToLower(profile)))
		unique += "." + hex.EncodeToString(hash[:8])
	}
	b.app = application.New(application.Options{
		Name: "XMind Lite", Description: "XMind Lite", LogLevel: slog.LevelError,
		Services:         []application.Service{application.NewService(b)},
		Assets:           application.AssetOptions{Handler: http.HandlerFunc(b.serveAsset)},
		FileAssociations: []string{".xmind"},
		SingleInstance: &application.SingleInstanceOptions{UniqueID: unique, OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
			_, file, err := parseArgsAt(data.Args[1:], data.WorkingDir)
			if err != nil {
				b.enqueue("error", err.Error())
				return
			}
			if file == "" {
				b.enqueue("activate", "")
			} else {
				b.enqueue("open", file)
			}
		}},
		ShouldQuit: func() bool {
			if b.allowQuit.Load() {
				return true
			}
			b.enqueue("exit", "")
			return false
		},
		OnShutdown: func() {
			if b.workspace != nil {
				b.captureBounds()
				_ = b.persist()
				_ = b.workspace.Close()
			}
		},
		Windows: application.WindowsOptions{WebviewUserDataPath: webviewProfile(profile), AdditionalBrowserArgs: browserArguments(), WndProcInterceptor: func(hwnd uintptr, msg uint32, w, l uintptr) (uintptr, bool) {
			if msg == 0x007E {
				time.AfterFunc(250*time.Millisecond, b.ensureVisible)
			}
			return 0, false
		}},
		MarshalError: func(err error) []byte {
			var e *core.Error
			if errors.As(err, &e) {
				raw, _ := json.Marshal(e)
				return raw
			}
			raw, _ := json.Marshal(map[string]string{"message": err.Error()})
			return raw
		},
	})
	b.workspace, err = server.NewWorkspace(profile, picker{b})
	if err != nil {
		return err
	}
	defer b.workspace.Close()
	_ = json.Unmarshal(b.workspace.ReadPreferences(), &b.prefs)
	initialPreferences := b.prefs
	r := fitBounds(initialPreferences.Bounds, b.app.Screen.GetAll())
	b.window = b.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: "main", Title: "XMind Lite", Width: r.Width, Height: r.Height, MinWidth: 960, MinHeight: 640,
		InitialPosition: application.WindowXY, X: r.X, Y: r.Y, URL: "/", EnableFileDrop: true,
		BackgroundColour: application.NewRGB(248, 250, 252), DefaultContextMenuDisabled: true,
	})
	b.window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if !b.allowQuit.Load() {
			e.Cancel()
			b.enqueue("exit", "")
		}
	})
	b.window.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		files := e.Context().DroppedFiles()
		if len(files) != 1 {
			b.enqueue("error", "一次只能打开一个 .xmind 文件。")
			return
		}
		b.enqueue("open", files[0])
	})
	b.app.Event.OnApplicationEvent(events.Common.ApplicationOpenedWithFile, func(e *application.ApplicationEvent) { b.enqueue("open", e.Context().Filename()) })
	b.window.OnWindowEvent(events.Common.WindowDidMove, func(*application.WindowEvent) { b.captureBounds() })
	b.window.OnWindowEvent(events.Common.WindowDidResize, func(*application.WindowEvent) { b.captureBounds() })
	b.window.OnWindowEvent(events.Common.WindowMinimise, func(*application.WindowEvent) { b.window.EmitEvent("desktop:visibility", false) })
	b.window.OnWindowEvent(events.Common.WindowUnMinimise, func(*application.WindowEvent) { b.window.EmitEvent("desktop:visibility", true) })
	var placement sync.Once
	b.window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) {
		placement.Do(func() {
			b.window.SetBounds(fitBounds(initialPreferences.Bounds, b.app.Screen.GetAll()))
			if initialPreferences.Maximised {
				b.window.Maximise()
			}
		})
	})
	if initial != "" {
		b.enqueue("open", initial)
	}
	go b.work()
	return b.app.Run()
}

func webviewProfile(profile string) string {
	if profile == "" {
		profile = filepath.Join(os.Getenv("LOCALAPPDATA"), "XMindLite")
	}
	return filepath.Join(profile, "WebView2")
}
func parseArgs(args []string) (string, string, error) {
	cwd, _ := os.Getwd()
	return parseArgsAt(args, cwd)
}
func parseArgsAt(args []string, cwd string) (profile, file string, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--profile-dir" && i+1 < len(args) {
			i++
			profile = args[i]
			continue
		}
		if strings.HasPrefix(arg, "-") || file != "" {
			return "", "", fmt.Errorf("请指定一个 .xmind 文件")
		}
		file = arg
	}
	absolute := func(name string) (string, error) {
		if name == "" {
			return "", nil
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(cwd, name)
		}
		return filepath.Abs(name)
	}
	if profile, err = absolute(profile); err != nil {
		return
	}
	file, err = absolute(file)
	if err == nil && file != "" && !strings.EqualFold(filepath.Ext(file), ".xmind") {
		err = fmt.Errorf("请选择 .xmind 文件")
	}
	return
}

func (b *Bridge) Ready() map[string]any {
	state := b.workspace.State()
	b.prefMu.Lock()
	panels := b.prefs.Panels
	b.prefMu.Unlock()
	return map[string]any{"state": state, "panels": panels}
}
func (b *Bridge) Started() { b.once.Do(func() { close(b.ready) }) }

func (b *Bridge) Dispatch(endpoint string, body json.RawMessage) (json.RawMessage, error) {
	b.gate.Lock()
	defer b.gate.Unlock()
	raw, err := b.workspace.Dispatch(endpoint, body)
	b.updateTitle(false)
	return raw, err
}
func (b *Bridge) Queue(kind, argument string) (uint64, error) {
	switch kind {
	case "open", "new", "close", "exit", "restore", "deleteRecovery", "reload":
	default:
		return 0, fmt.Errorf("操作无效")
	}
	if len(argument) > 32768 {
		return 0, fmt.Errorf("参数过长")
	}
	return b.enqueue(kind, argument)
}
func (b *Bridge) enqueue(kind, argument string) (uint64, error) {
	if kind == "exit" && !b.exitQueued.CompareAndSwap(false, true) {
		return 0, nil
	}
	a := action{ID: b.sequence.Add(1), Kind: kind, Argument: argument}
	select {
	case b.queue <- a:
		return a.ID, nil
	default:
		if kind == "exit" {
			b.exitQueued.Store(false)
		}
		return 0, fmt.Errorf("打开请求过多，请稍后重试")
	}
}
func (b *Bridge) Prepared(id uint64, ok, draft bool) {
	if b.active.Load() != id {
		return
	}
	select {
	case b.prepared <- preparation{ID: id, OK: ok, Draft: draft}:
	default:
	}
}
func (b *Bridge) Committed(id uint64, ok bool) {
	if b.active.Load() != id {
		return
	}
	select {
	case b.committed <- preparation{ID: id, OK: ok}:
	default:
	}
}
func (b *Bridge) Panels(left string, format bool) error {
	if left != "" && left != "outline" && left != "search" {
		return fmt.Errorf("面板状态无效")
	}
	b.prefMu.Lock()
	b.prefs.Panels = panelState{Left: left, Format: format, Set: true}
	b.prefMu.Unlock()
	return b.persist()
}
func (b *Bridge) Title(draft bool) { b.updateTitle(draft) }
func (b *Bridge) updateTitle(draft bool) {
	s := b.workspace.Status()
	title := "XMind Lite"
	if s.Session != nil {
		title = s.Session.Filename + " · XMind Lite"
		if s.Session.Dirty || draft {
			title = "● " + title
		}
	}
	b.window.SetTitle(title)
}
func (b *Bridge) OpenLink(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return fmt.Errorf("链接只支持 HTTP 或 HTTPS")
	}
	return b.app.Browser.OpenURL(u.String())
}

func (b *Bridge) await(stage string, a action, ch <-chan preparation) (preparation, bool) {
	b.active.Store(a.ID)
	b.window.EmitEvent("desktop:"+stage, a)
	for {
		select {
		case r := <-ch:
			if r.ID == a.ID {
				return r, r.OK
			}
		case <-b.app.Context().Done():
			return preparation{}, false
		}
	}
}
func (b *Bridge) work() {
	select {
	case <-b.ready:
	case <-b.app.Context().Done():
		return
	}
	for {
		select {
		case a := <-b.queue:
			b.process(a)
		case <-b.app.Context().Done():
			return
		}
	}
}
func (b *Bridge) process(a action) {
	defer func() {
		b.active.Store(0)
		if a.Kind == "exit" {
			b.exitQueued.Store(false)
		}
	}()
	if b.window.IsMinimised() {
		b.window.UnMinimise()
	}
	b.window.Show()
	b.window.Focus()
	if a.Kind == "activate" || a.Kind == "open" && a.Argument != "" && b.workspace.SameFile(a.Argument) {
		return
	}
	p, ok := b.await("prepare", a, b.prepared)
	if !ok {
		b.finish(a, false, false, nil)
		return
	}
	if a.Kind == "error" {
		b.finish(a, false, false, fmt.Errorf("%s", a.Argument))
		return
	}
	if a.Kind == "open" && a.Argument == "" {
		b.gate.Lock()
		name, err := (picker{b}).Open()
		b.gate.Unlock()
		if err != nil || name == "" {
			b.finish(a, false, false, err)
			return
		}
		a.Argument = name
	}
	if a.Kind == "open" && b.workspace.SameFile(a.Argument) {
		b.finish(a, true, false, nil)
		return
	}
	if a.Kind == "reload" {
		s := b.workspace.State()
		if s.Session == nil || s.Session.Path == "" {
			b.finish(a, false, false, fmt.Errorf("当前文档没有磁盘路径"))
			return
		}
		a.Argument = s.Session.Path
	}
	// No document operations can run between the save decision and replacement.
	// Draft commit itself is allowed through Dispatch before this lock is taken.
	if a.Kind != "deleteRecovery" && (b.workspace.Dirty() || p.Draft) {
		if err := b.workspace.Checkpoint(); err != nil {
			b.finish(a, false, false, err)
			return
		}
		choice := b.confirm("保存当前导图？", "保存成功后继续；不保存会放弃当前更改。", []string{"保存", "不保存", "取消"})
		if choice == "取消" || choice == "" {
			b.finish(a, false, false, nil)
			return
		}
		if choice == "保存" {
			if _, ok := b.await("commit", a, b.committed); !ok {
				b.finish(a, false, false, nil)
				return
			}
			b.gate.Lock()
			saved, err := b.workspace.Save()
			b.gate.Unlock()
			if err != nil || !saved {
				b.finish(a, false, false, err)
				return
			}
		}
	}
	b.gate.Lock()
	var err error
	switch a.Kind {
	case "open", "reload":
		err = b.workspace.OpenPath(a.Argument)
	case "new":
		err = b.workspace.NewDocument(a.Argument)
	case "restore":
		err = b.workspace.Restore(a.Argument)
	case "deleteRecovery":
		if b.confirm("删除恢复记录？", "所选未保存内容将被删除。", []string{"删除", "取消"}) != "删除" {
			b.gate.Unlock()
			b.finish(a, false, false, nil)
			return
		}
		err = b.workspace.DeleteRecovery(a.Argument)
	case "close":
		err = b.workspace.CloseDocument()
	case "exit":
		err = b.workspace.DiscardActiveRecovery()
	}
	b.gate.Unlock()
	b.finish(a, err == nil, a.Kind != "deleteRecovery", err)
	if err == nil && a.Kind == "exit" {
		b.allowQuit.Store(true)
		b.app.Quit()
	}
}
func (b *Bridge) confirm(title, message string, labels []string) string {
	result := "取消"
	d := b.app.Dialog.Question().SetTitle(title).SetMessage(message).AttachToWindow(b.window)
	for _, label := range labels {
		label := label
		button := d.AddButton(label).OnClick(func() { result = label })
		if label == "取消" {
			button.SetAsCancel().SetAsDefault()
		}
	}
	d.Show()
	return result
}
func (b *Bridge) finish(a action, ok, reset bool, err error) {
	message := ""
	if err != nil {
		message = err.Error()
	}
	b.updateTitle(false)
	b.window.EmitEvent("desktop:finished", map[string]any{"id": a.ID, "kind": a.Kind, "ok": ok, "reset": ok && reset, "error": message, "state": b.workspace.State()})
}

func (b *Bridge) Export(format string) (map[string]any, error) {
	b.gate.Lock()
	defer b.gate.Unlock()
	data, name, err := b.workspace.Export(format)
	if err != nil {
		return nil, err
	}
	return b.writeExport(name, data)
}
func (b *Bridge) ExportVisual(name string, data []byte) (map[string]any, error) {
	if len(data) > 128<<20 {
		return nil, fmt.Errorf("导出内容超过 128 MiB")
	}
	ext := strings.ToLower(filepath.Ext(name))
	if ext != ".svg" && ext != ".png" {
		return nil, fmt.Errorf("导出格式无效")
	}
	if ext == ".png" && (len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n") {
		return nil, fmt.Errorf("PNG 内容无效")
	}
	if ext == ".svg" && !bytesContainSVG(data) {
		return nil, fmt.Errorf("SVG 内容无效")
	}
	b.gate.Lock()
	defer b.gate.Unlock()
	return b.writeExport(filepath.Base(name), data)
}
func bytesContainSVG(data []byte) bool {
	return strings.Contains(string(data[:min(len(data), 4096)]), "<svg")
}
func (b *Bridge) writeExport(name string, data []byte) (map[string]any, error) {
	ext := strings.ToLower(filepath.Ext(name))
	target, err := b.chooseSave(name, strings.ToUpper(strings.TrimPrefix(ext, "."))+" 文件", "*"+ext)
	if err != nil {
		return nil, err
	}
	if target == "" {
		return map[string]any{"cancelled": true}, nil
	}
	if !strings.EqualFold(filepath.Ext(target), ext) {
		return nil, fmt.Errorf("导出文件必须使用 %s 扩展名", ext)
	}
	if err = writeExportFile(target, data); err != nil {
		return nil, err
	}
	return map[string]any{"path": target}, nil
}

func (b *Bridge) serveAsset(out http.ResponseWriter, r *http.Request) {
	out.Header().Set("X-Content-Type-Options", "nosniff")
	out.Header().Set("Referrer-Policy", "no-referrer")
	out.Header().Set("Cache-Control", "no-store")
	out.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-src 'none'; form-action 'self'")
	if r.URL.Path == "/api/resource" {
		b.workspace.ServeResource(out, r)
		return
	}
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead || !fs.ValidPath(name) || strings.ContainsAny(name, "\\:") {
		http.NotFound(out, r)
		return
	}
	assets := b.workspace.Assets()
	data, err := fs.ReadFile(assets, name)
	if err != nil {
		http.NotFound(out, r)
		return
	}
	if name == "index.html" {
		data = []byte(strings.Replace(string(data), "__XMIND_TOKEN__", "desktop", 1))
	}
	switch filepath.Ext(name) {
	case ".html":
		out.Header().Set("Content-Type", "text/html; charset=utf-8")
	case ".js":
		out.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	case ".css":
		out.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".txt":
		out.Header().Set("Content-Type", "text/plain; charset=utf-8")
	default:
		http.NotFound(out, r)
		return
	}
	if r.Method == http.MethodGet {
		_, _ = out.Write(data)
	}
}
func (b *Bridge) captureBounds() {
	if b.window == nil || b.window.IsMinimised() {
		return
	}
	maximised := b.window.IsMaximised()
	b.prefMu.Lock()
	defer b.prefMu.Unlock()
	b.prefs.Maximised = maximised
	if !maximised && !b.window.IsFullscreen() {
		b.prefs.Bounds = b.window.Bounds()
	}
}
func (b *Bridge) ensureVisible() {
	if b.window == nil || b.window.IsMinimised() || b.window.IsMaximised() {
		return
	}
	current := b.window.Bounds()
	next := fitBounds(current, b.app.Screen.GetAll())
	if next != current {
		b.window.SetBounds(next)
	}
}
func (b *Bridge) persist() error {
	b.prefMu.Lock()
	defer b.prefMu.Unlock()
	data, err := json.Marshal(b.prefs)
	if err != nil {
		return err
	}
	return b.workspace.WritePreferences(data)
}
