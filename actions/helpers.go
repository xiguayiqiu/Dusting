package actions

import (
	"syscall"
	"unsafe"

	"github.com/pkg/browser"
)

// OpenInExplorer 用资源管理器打开 path（目录或文件）。
func OpenInExplorer(path string) error {
	if path == "" {
		return nil
	}
	return browser.OpenFile(path)
}

// OpenURL 在默认浏览器中打开链接。
func OpenURL(url string) error {
	if url == "" {
		return nil
	}
	return browser.OpenURL(url)
}

// CopyToClipboard 把文本写入 Windows 剪贴板。
// 使用 user32.dll 的 OpenClipboard / SetClipboardData / CloseClipboard。
func CopyToClipboard(text string) error {
	const (
		cfUnicodeText = 13
		gmemMoveable  = 0x0002
	)
	user32 := syscall.NewLazyDLL("user32.dll")
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	procOpenClipboard := user32.NewProc("OpenClipboard")
	procCloseClipboard := user32.NewProc("CloseClipboard")
	procEmptyClipboard := user32.NewProc("EmptyClipboard")
	procSetClipboardData := user32.NewProc("SetClipboardData")
	procGlobalAlloc := kernel32.NewProc("GlobalAlloc")
	procGlobalLock := kernel32.NewProc("GlobalLock")
	procGlobalUnlock := kernel32.NewProc("GlobalUnlock")

	r, _, _ := procOpenClipboard.Call(0)
	if r == 0 {
		return syscall.GetLastError()
	}
	defer procCloseClipboard.Call()

	procEmptyClipboard.Call()

	// UTF-16 编码（包含终止符）
	utf16, _ := syscall.UTF16FromString(text)
	allocLen := len(utf16) + 1
	buf := make([]uint16, allocLen)
	copy(buf, utf16)
	buf[len(utf16)] = 0

	hMem, _, _ := procGlobalAlloc.Call(gmemMoveable, uintptr(allocLen*2))
	if hMem == 0 {
		return syscall.GetLastError()
	}
	ptr, _, _ := procGlobalLock.Call(hMem)
	if ptr == 0 {
		return syscall.GetLastError()
	}
	// 将 UTF-16 写入全局内存：通过 RtlMoveMemory（memmove）拷贝源 buf。
	procRtlMoveMemory := kernel32.NewProc("RtlMoveMemory")
	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&buf[0])), uintptr(allocLen*2))
	procGlobalUnlock.Call(hMem)

	procSetClipboardData.Call(cfUnicodeText, hMem)
	return nil
}
