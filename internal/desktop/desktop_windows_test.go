//go:build windows

package desktop

import (
	"github.com/wailsapp/wails/v3/pkg/application"
	"os"
	"path/filepath"
	"testing"
)

func TestFitBounds(t *testing.T) {
	screens := []*application.Screen{{IsPrimary: true, WorkArea: application.Rect{Width: 1920, Height: 1040}}, {WorkArea: application.Rect{X: -1280, Width: 1280, Height: 984}}}
	for _, r := range []application.Rect{{}, {X: 4000, Y: 3000, Width: 1280, Height: 800}, {X: -1200, Y: 0, Width: 1100, Height: 700}, {X: 0, Y: 0, Width: 4000, Height: 4000}} {
		next := fitBounds(r, screens)
		visible := false
		for _, s := range screens {
			if next.Intersect(s.WorkArea) == next {
				visible = true
			}
		}
		if !visible || next.Width < 960 || next.Height < 640 {
			t.Fatalf("invisible: %+v", next)
		}
	}
	if next := fitBounds(application.Rect{X: -1200, Y: 20, Width: 1100, Height: 700}, screens); next.X >= 0 {
		t.Fatal("valid secondary monitor position lost")
	}
}
func TestDesktopArgs(t *testing.T) {
	cwd := t.TempDir()
	profile, file, err := parseArgsAt([]string{"--profile-dir", "配置", "中文 空格.xmind"}, cwd)
	if err != nil || profile != filepath.Join(cwd, "配置") || file != filepath.Join(cwd, "中文 空格.xmind") {
		t.Fatalf("args %s %s %v", profile, file, err)
	}
	for _, args := range [][]string{{"a.xmind", "b.xmind"}, {"--unknown"}, {"a.txt"}, {"--profile-dir"}} {
		if _, _, err := parseArgsAt(args, cwd); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
}
func TestAtomicExport(t *testing.T) {
	target := filepath.Join(t.TempDir(), "中文.svg")
	first := []byte("<svg>first</svg>")
	second := []byte("<svg>second</svg>")
	if err := writeExportFile(target, first); err != nil {
		t.Fatal(err)
	}
	if err := writeExportFile(target, second); err != nil {
		t.Fatal(err)
	}
	actual, err := os.ReadFile(target)
	if err != nil || string(actual) != string(second) {
		t.Fatal("export not persisted")
	}
	if err := writeExportFile(filepath.Dir(target), first); err == nil {
		t.Fatal("directory accepted")
	}
	entries, _ := os.ReadDir(filepath.Dir(target))
	if len(entries) != 1 {
		t.Fatal("temporary export left behind")
	}
}
func TestQueueBoundsAndExitCoalescing(t *testing.T) {
	b := &Bridge{queue: make(chan action, 2)}
	if _, err := b.enqueue("exit", ""); err != nil {
		t.Fatal(err)
	}
	if id, err := b.enqueue("exit", ""); err != nil || id != 0 {
		t.Fatal("duplicate exit queued")
	}
	if _, err := b.enqueue("open", "a.xmind"); err != nil {
		t.Fatal(err)
	}
	if _, err := b.enqueue("open", "b.xmind"); err == nil {
		t.Fatal("unbounded queue")
	}
}
