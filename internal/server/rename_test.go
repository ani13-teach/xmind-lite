package server

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type renamePicker struct {
	mockPicker
	suggested string
}

func (p *renamePicker) Save(name string) (string, error) {
	p.suggested = name
	return p.mockPicker.Save(name)
}

func renameSession(t *testing.T, a *app, name string) session {
	t.Helper()
	return data(t, perform(a, "POST", "/api/rename", call(a, "", map[string]any{"filename": name}), a.token, nil))
}

func TestRenameNewAndUploadedDocument(t *testing.T) {
	a := profileApp(t, t.TempDir())
	before := newSession(t, a)
	archive, _ := a.doc.Bytes()
	s := renameSession(t, a, "  项目交付计划  ")
	after, _ := a.doc.Bytes()
	if s.Filename != "项目交付计划.xmind" || s.Revision != before.Revision+1 || !s.Dirty || s.CanSave || !bytes.Equal(archive, after) || s.CanUndo {
		t.Fatalf("rename changed content or authorization: %+v", s)
	}
	if e := a.flushRecovery(); e != nil {
		t.Fatal(e)
	}
	record, _, e := a.readRecovery()
	if e != nil || record.Filename != s.Filename {
		t.Fatalf("recovery: %+v %v", record, e)
	}
	response := perform(a, "GET", "/api/export", nil, a.token, nil)
	if !strings.Contains(response.Header().Get("Content-Disposition"), url.PathEscape(s.Filename)) {
		t.Fatal("export filename not updated")
	}
	rev := a.revision
	renameSession(t, a, s.Filename)
	if a.revision != rev {
		t.Fatal("same name changed revision")
	}
	picker := &renamePicker{mockPicker: mockPicker{savePath: filepath.Join(t.TempDir(), s.Filename)}}
	a.picker = picker
	savedSession(t, a)
	if picker.suggested != s.Filename {
		t.Fatalf("save suggestion: %q", picker.suggested)
	}

	b := testApp()
	data(t, perform(b, "POST", "/api/open", archive, b.token, map[string]string{"X-Filename": "upload.xmind"}))
	uploaded := renameSession(t, b, "上传副本")
	if uploaded.Filename != "上传副本.xmind" || uploaded.Dirty || uploaded.CanSave || b.sourcePath != "" {
		t.Fatalf("upload rename: %+v", uploaded)
	}
}

func TestRenameDiskFileAndContinueSaving(t *testing.T) {
	for _, saved := range []bool{false, true} {
		t.Run(map[bool]string{false: "opened", true: "saved"}[saved], func(t *testing.T) {
			dir := t.TempDir()
			a := profileApp(t, filepath.Join(dir, "profile"))
			original, archive := fixture(t, dir, "original.xmind", "磁盘主题")
			picker := &mockPicker{openPath: original, savePath: original}
			a.picker = picker
			before := data(t, perform(a, "POST", "/api/files/open", call(a, "", nil), a.token, nil))
			if saved {
				before = savedSession(t, a)
			}
			editTitle(t, a, "保留未保存编辑")
			revision := a.revision
			undoCount := len(a.undo)
			s := renameSession(t, a, "改名后的项目")
			renamed := filepath.Join(dir, "改名后的项目.xmind")
			disk, e := os.ReadFile(renamed)
			if e != nil || !bytes.Equal(disk, archive) {
				t.Fatal("rename wrote memory over disk", e)
			}
			if _, e = os.Stat(original); !os.IsNotExist(e) {
				t.Fatal("old name still exists", e)
			}
			if s.Revision != revision+1 || s.Document.Sheets[0].Root.Title != "保留未保存编辑" || !s.Dirty || len(a.undo) != undoCount || s.CanSave != saved || s.SavedAt != before.SavedAt || a.sourcePath != renamed {
				t.Fatalf("session lost: %+v", s)
			}
			if saved && s.Path != renamed {
				t.Fatal("save target not renamed")
			}
			if !saved && s.Path != "" {
				t.Fatal("rename authorized overwrite")
			}
			if len(s.RecentFiles) != 1 || s.RecentFiles[0].Path != renamed {
				t.Fatalf("recent: %+v", s.RecentFiles)
			}
			picker.savePath = renamed
			s = savedSession(t, a)
			if s.Dirty || s.Path != renamed {
				t.Fatalf("save after rename: %+v", s)
			}
			disk, e = os.ReadFile(renamed)
			if e != nil || bytes.Equal(disk, archive) {
				t.Fatal("edited content not saved", e)
			}
			data(t, perform(a, "POST", "/api/undo", call(a, "", nil), a.token, nil))
			s = savedSession(t, a)
			if s.Document.Sheets[0].Root.Title != "磁盘主题" || s.Dirty {
				t.Fatal("undo/save after rename failed")
			}
		})
	}
}

func TestRenameCollisionConflictAndValidation(t *testing.T) {
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "profile"))
	original, archive := fixture(t, dir, "original.xmind", "原件")
	collision, other := fixture(t, dir, "existing.xmind", "同名目标")
	a.picker = &mockPicker{openPath: original, savePath: original}
	data(t, perform(a, "POST", "/api/files/open", call(a, "", nil), a.token, nil))
	savedSession(t, a)
	revision := a.revision
	for _, name := range []string{"existing.xmind", "", " ", ".xmind", "..", "../outside", "C:\\outside", "a/b", "bad:name", "bad?name", "bad\nname", "trailing.", "CON", "NUL.txt", "COM1", "LPT²", "COM¹", "a .xmind", strings.Repeat("长", 81)} {
		w := perform(a, "POST", "/api/rename", call(a, "", map[string]any{"filename": name}), a.token, nil)
		expected := "INVALID_FILENAME"
		if name == "existing.xmind" {
			expected = "FILE_EXISTS"
		}
		if w.Code != 422 {
			t.Fatalf("accepted %q: %s", name, w.Body.String())
		}
		assertCode(t, w.Body.Bytes(), expected)
		if a.revision != revision || a.filename != "original.xmind" || a.sourcePath != original || a.targetPath != original {
			t.Fatal("failure changed session")
		}
	}
	disk, _ := os.ReadFile(original)
	target, _ := os.ReadFile(collision)
	if !bytes.Equal(disk, archive) || !bytes.Equal(target, other) {
		t.Fatal("collision overwrote file")
	}
	if e := moveWithoutReplace(original, collision); e == nil {
		t.Fatal("native move overwrote existing target")
	}
	disk, _ = os.ReadFile(original)
	target, _ = os.ReadFile(collision)
	if !bytes.Equal(disk, archive) || !bytes.Equal(target, other) {
		t.Fatal("native collision changed files")
	}
	if e := os.WriteFile(original, other, 0600); e != nil {
		t.Fatal(e)
	}
	w := perform(a, "POST", "/api/rename", call(a, "", map[string]any{"filename": "changed"}), a.token, nil)
	assertCode(t, w.Body.Bytes(), "HASH_CONFLICT")
	if a.revision != revision {
		t.Fatal("conflict changed revision")
	}
}

func TestRenameStrictRequestAndRevision(t *testing.T) {
	a := testApp()
	w := perform(a, "POST", "/api/rename", call(a, "", map[string]any{"filename": "new"}), a.token, nil)
	assertCode(t, w.Body.Bytes(), "NO_DOCUMENT")
	newSession(t, a)
	for _, body := range []map[string]any{
		{"filename": "new"},
		{"filename": "new", "expectedRevision": a.revision - 1},
	} {
		w = perform(a, "POST", "/api/rename", jsonBody(body), a.token, nil)
		assertCode(t, w.Body.Bytes(), "REVISION_CONFLICT")
	}
	w = perform(a, "POST", "/api/rename", call(a, "", map[string]any{"filename": "new", "path": "C:/outside.xmind"}), a.token, nil)
	assertCode(t, w.Body.Bytes(), "INVALID_REQUEST")
	if perform(a, "POST", "/api/rename", call(a, "", map[string]any{"filename": "new"}), "", nil).Code != 403 {
		t.Fatal("unauthenticated rename")
	}
	if perform(a, "GET", "/api/rename", nil, a.token, nil).Code != 405 {
		t.Fatal("GET rename accepted")
	}
}

func TestRenameCleanAndCaseOnly(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows case-only rename")
	}
	dir := t.TempDir()
	a := profileApp(t, filepath.Join(dir, "profile"))
	original, archive := fixture(t, dir, "Project.xmind", "原件")
	a.picker = &mockPicker{openPath: original, savePath: original}
	data(t, perform(a, "POST", "/api/files/open", call(a, "", nil), a.token, nil))
	before := savedSession(t, a)
	s := renameSession(t, a, "PROJECT.xmind")
	if s.Dirty || s.SavedAt != before.SavedAt || s.Path != filepath.Join(dir, "PROJECT.xmind") {
		t.Fatalf("clean case rename: %+v", s)
	}
	disk, e := os.ReadFile(s.Path)
	if e != nil || !bytes.Equal(disk, archive) {
		t.Fatal("clean file changed", e)
	}
}
