//go:build !windows

package server

type nativePicker struct{}

func (nativePicker) Open() (string, error) {
	return "", appError("UNSUPPORTED_DIALOG", "此系统不支持本机文件对话框，请使用上传打开和导出副本")
}
func (nativePicker) Save(string) (string, error) {
	return "", appError("UNSUPPORTED_DIALOG", "此系统不支持本机文件对话框，请使用导出副本")
}
