//go:build windows

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"
)

func webViewInstalled() bool {
	const base = `Software\Microsoft\EdgeUpdate\ClientState\`
	for _, id := range []string{"{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}", "{2CD8A007-E189-409D-A2C8-9AF4EF3C72AA}", "{0D50BFEC-CD6A-4F9A-964C-C7416E3ACB10}", "{65C35B14-6C1D-4122-AC46-7148CC9D6497}"} {
		for _, root := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
			key, err := registry.OpenKey(root, base+id, registry.READ|registry.WOW64_32KEY)
			if err != nil {
				continue
			}
			dir, _, err := key.GetStringValue("EBWebView")
			key.Close()
			if err != nil {
				continue
			}
			if info, err := os.Stat(filepath.Join(dir, "msedge.dll")); err == nil && info.Mode().IsRegular() {
				return true
			}
			if info, err := os.Stat(filepath.Join(dir, "EBWebView", "x64", "EmbeddedBrowserWebView.dll")); err == nil && info.Mode().IsRegular() {
				return true
			}
		}
	}
	return false
}

func ensureWebView2() error {
	if webViewInstalled() {
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	installer := filepath.Join(filepath.Dir(exe), "MicrosoftEdgeWebView2RuntimeInstallerX64.exe")
	if info, err := os.Lstat(installer); err == nil && info.Mode().IsRegular() {
		if nativeQuestion("缺少 WebView2 运行时", "是否运行程序目录中的 WebView2 离线安装程序？") {
			cmd := exec.Command(installer)
			if err = cmd.Run(); err != nil {
				return fmt.Errorf("WebView2 安装未完成：%w", err)
			}
			if webViewInstalled() {
				return nil
			}
		}
	} else if nativeQuestion("缺少 WebView2 运行时", "是否打开微软 WebView2 下载页面？离线安装时，将 x64 独立安装程序放在本程序旁边后重试。") {
		cmd := exec.Command("rundll32.exe", "url.dll,FileProtocolHandler", "https://developer.microsoft.com/microsoft-edge/webview2/")
		if err := cmd.Start(); err == nil {
			go func() { _ = cmd.Wait() }()
		}
	}
	return fmt.Errorf("请安装 Microsoft Edge WebView2 Runtime 后重新打开 XMind Lite")
}
func nativeQuestion(title, message string) bool {
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(message)
	result, _, _ := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), 0x24|0x100)
	return result == 6
}
