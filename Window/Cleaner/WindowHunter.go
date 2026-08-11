package Cleaner

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	user32                  = syscall.NewLazyDLL("user32.dll")
	procEnumWindows         = user32.NewProc("EnumWindows")
	procGetWindowTextW      = user32.NewProc("GetWindowTextW")
	procGetClassNameW       = user32.NewProc("GetClassNameW")
	procGetWindowThreadPID  = user32.NewProc("GetWindowThreadProcessId")
	procIsWindowVisible     = user32.NewProc("IsWindowVisible")
	procIsWindow            = user32.NewProc("IsWindow")
	procPostMessageW        = user32.NewProc("PostMessageW")
	procSetForegroundWindow = user32.NewProc("SetForegroundWindow")
	procShowWindow          = user32.NewProc("ShowWindow")
)

const (
	wmClose   = 0x0010
	swRestore = 9
	swShow    = 5
)

// EnumerateWindows 枚举所有顶层窗口。
// 仅保留主线程可见、且存在 IsWindow==true 的窗口。
// pf 是可选的进度回调（无法预先知道总数，因此用"已枚举 N 个"风格，
// 让 UI 表现为脉动/渐增的进度条）。
func EnumerateWindows(pf ProgressFunc) []WindowEntry {
	if pf != nil {
		pf(0, "枚举窗口…")
	}
	var entries []WindowEntry
	// 进度平滑更新：每 32 个窗口 tick 一次（避免 callback 洪水）
	tickEvery := uint32(32)
	tickCount := uint32(0)
	cb := syscall.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		// IsWindow 必须为 true
		if r, _, _ := procIsWindow.Call(hwnd); r == 0 {
			return 1
		}
		visible := false
		if r, _, _ := procIsWindowVisible.Call(hwnd); r != 0 {
			visible = true
		}
		// 跳过不可见且无标题的窗口，减少噪声
		title := getWindowText(hwnd)
		if !visible && title == "" {
			return 1
		}
		class := getClassName(hwnd)
		var pid uint32
		_, _, _ = procGetWindowThreadPID.Call(hwnd, uintptr(unsafe.Pointer(&pid)))

		entries = append(entries, WindowEntry{
			HWND:    hwnd,
			PID:     pid,
			Title:   title,
			Class:   class,
			Visible: visible,
		})
		// 节流式进度上报：用 mod 让 UI 不会 1ms 刷一次
		tickCount++
		if pf != nil && tickCount%tickEvery == 0 {
			// 用 0~0.95 段表示枚举中（最后 5% 留给收尾）
			pct := float32(len(entries)%200) / 200.0 * 0.95
			pf(pct, fmt.Sprintf("已枚举 %d 个窗口", len(entries)))
		}
		return 1
	})
	procEnumWindows.Call(cb, 0)
	if pf != nil {
		pf(1, "窗口枚举完成")
	}
	return entries
}

func getWindowText(hwnd uintptr) string {
	buf := make([]uint16, 512)
	r, _, _ := procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

func getClassName(hwnd uintptr) string {
	buf := make([]uint16, 256)
	r, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// CloseWindow 向窗口发送 WM_CLOSE（请求关闭，由窗口自行决定是否退出）。
// 成功返回 true，失败返回 false。
func CloseWindow(hwnd uintptr) bool {
	r, _, _ := procPostMessageW.Call(hwnd, wmClose, 0, 0)
	return r != 0
}

// ForegroundWindow 把窗口置顶并尝试恢复（先 Show SW_RESTORE 再 SetForegroundWindow）。
func ForegroundWindow(hwnd uintptr) bool {
	procShowWindow.Call(hwnd, swRestore)
	procSetForegroundWindow.Call(hwnd)
	return true
}
