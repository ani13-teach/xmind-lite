//go:build windows

package server

import (
	"fmt"
	"runtime"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

type nativePicker struct{}

// OPENFILENAMEW uses native pointer alignment. In particular DWORD remains
// uint32 on win64 while handles, LPARAM and function pointers are uintptr.
type openFileNameW struct {
	StructSize      uint32
	Owner           uintptr
	Instance        uintptr
	Filter          *uint16
	CustomFilter    *uint16
	MaxCustomFilter uint32
	FilterIndex     uint32
	File            *uint16
	MaxFile         uint32
	FileTitle       *uint16
	MaxFileTitle    uint32
	InitialDir      *uint16
	Title           *uint16
	Flags           uint32
	FileOffset      uint16
	FileExtension   uint16
	DefaultExt      *uint16
	CustomData      uintptr
	Hook            uintptr
	TemplateName    *uint16
	Reserved        unsafe.Pointer
	ReservedDWORD   uint32
	FlagsEx         uint32
}

var commonDialogs = syscall.NewLazyDLL("comdlg32.dll")
var getOpenFileNameW = commonDialogs.NewProc("GetOpenFileNameW")
var getSaveFileNameW = commonDialogs.NewProc("GetSaveFileNameW")
var commDlgExtendedError = commonDialogs.NewProc("CommDlgExtendedError")

func (nativePicker) Open() (string, error)            { return nativeDialog(false, "") }
func (nativePicker) Save(name string) (string, error) { return nativeDialog(true, cleanFilename(name)) }
func nativeDialog(save bool, suggested string) (string, error) {
	// Win32 common dialogs are thread-bound; keep creation, message loop and
	// extended-error retrieval on one OS thread throughout the blocking call.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	buffer := make([]uint16, 32768)
	copy(buffer, utf16.Encode([]rune(suggested)))
	filter := utf16.Encode([]rune("XMind 导图 (*.xmind)\x00*.xmind\x00\x00"))
	ext, _ := syscall.UTF16PtrFromString("xmind")
	titleText := "打开 XMind 导图"
	if save {
		titleText = "保存 XMind 导图（覆盖前将自动备份）"
	}
	title, _ := syscall.UTF16PtrFromString(titleText)
	ofn := openFileNameW{StructSize: uint32(unsafe.Sizeof(openFileNameW{})), Filter: &filter[0], FilterIndex: 1, File: &buffer[0], MaxFile: uint32(len(buffer)), DefaultExt: ext, Title: title,
		Flags: 0x00080000 | 0x00000008 | 0x00000800 | 0x02000000}
	proc := getOpenFileNameW
	if save {
		proc = getSaveFileNameW
		ofn.Flags |= 0x00000002
	} else {
		ofn.Flags |= 0x00001000
	}
	result, _, _ := proc.Call(uintptr(unsafe.Pointer(&ofn)))
	runtime.KeepAlive(ofn)
	runtime.KeepAlive(filter)
	runtime.KeepAlive(buffer)
	runtime.KeepAlive(ext)
	runtime.KeepAlive(title)
	if result == 0 {
		code, _, _ := commDlgExtendedError.Call()
		if code == 0 {
			return "", nil
		}
		return "", appError("DIALOG_ERROR", fmt.Sprintf("Windows 文件对话框失败（%#x）；当前导图保持不变", code))
	}
	return syscall.UTF16ToString(buffer), nil
}
