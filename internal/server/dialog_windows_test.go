//go:build windows

package server

import (
	"runtime"
	"testing"
	"unsafe"
)

func TestOPENFILENAMEWABI(t *testing.T) {
	var ofn openFileNameW
	switch runtime.GOARCH {
	case "amd64", "arm64":
		if unsafe.Sizeof(ofn) != 152 || unsafe.Offsetof(ofn.File) != 48 || unsafe.Offsetof(ofn.Flags) != 96 || unsafe.Offsetof(ofn.CustomData) != 112 || unsafe.Offsetof(ofn.Reserved) != 136 {
			t.Fatalf("bad Win64 OPENFILENAMEW ABI: size=%d", unsafe.Sizeof(ofn))
		}
	case "386", "arm":
		if unsafe.Sizeof(ofn) != 88 || unsafe.Offsetof(ofn.File) != 28 || unsafe.Offsetof(ofn.Flags) != 52 || unsafe.Offsetof(ofn.CustomData) != 64 || unsafe.Offsetof(ofn.Reserved) != 76 {
			t.Fatalf("bad Win32 OPENFILENAMEW ABI: size=%d", unsafe.Sizeof(ofn))
		}
	default:
		t.Skip("unknown Windows ABI")
	}
}
