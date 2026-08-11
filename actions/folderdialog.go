// Package actions 提供 UI 触发的操作。
// folderdialog.go: 用 Windows API 弹出系统"选择文件夹"对话框。
package actions

import (
	"syscall"
	"unsafe"
)

var (
	shell32Dlg = syscall.NewLazyDLL("shell32.dll")
	ole32Dlg   = syscall.NewLazyDLL("ole32.dll")

	procSHBrowseForFolder   = shell32Dlg.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDList = shell32Dlg.NewProc("SHGetPathFromIDListW")
	procCoTaskMemFree       = ole32Dlg.NewProc("CoTaskMemFree")
)

const (
	bifReturnOnlyFSDirs = 0x00000001 // 只允许选文件系统目录
	bifNewDialogStyle   = 0x00000040 // 使用新式对话框
)

// browseInfo 对应 Windows BROWSEINFO 结构。
type browseInfo struct {
	HwndOwner      uintptr
	PidlRoot       uintptr
	PszDisplayName *uint16
	LpszTitle      *uint16
	UlFlags        uint32
	Lpfn           uintptr
	LParam         uintptr
	IImage         int32
}

// ChooseScanFolder 弹出系统"选择文件夹"对话框，返回用户选择的绝对路径。
// 用户取消时返回空字符串。必须在 UI 主线程调用。
func ChooseScanFolder(title string) string {
	display := make([]uint16, 260)
	titlePtr, _ := syscall.UTF16PtrFromString(title)
	bi := browseInfo{
		PszDisplayName: &display[0],
		LpszTitle:      titlePtr,
		UlFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle,
	}
	pidl, _, _ := procSHBrowseForFolder.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "" // 用户取消
	}
	defer procCoTaskMemFree.Call(pidl)

	var path [260]uint16
	r, _, _ := procSHGetPathFromIDList.Call(pidl, uintptr(unsafe.Pointer(&path[0])))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(path[:])
}
