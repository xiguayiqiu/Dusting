// Package Cleaner 鼠标追踪：捕获鼠标下的窗口及其所属进程。
package Cleaner

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	user32M   = syscall.NewLazyDLL("user32.dll")
	kernel32M = syscall.NewLazyDLL("kernel32.dll")
	gdi32M    = syscall.NewLazyDLL("gdi32.dll")

	procGetCursorPos               = user32M.NewProc("GetCursorPos")
	procWindowFromPoint            = user32M.NewProc("WindowFromPoint")
	procGetWindowThreadProcessId   = user32M.NewProc("GetWindowThreadProcessId")
	procGetAncestor                = user32M.NewProc("GetAncestor")
	procOpenProcess                = kernel32M.NewProc("OpenProcess")
	procQueryFullProcessImageNameW = kernel32M.NewProc("QueryFullProcessImageNameW")
	procGetModuleFileNameW         = kernel32M.NewProc("GetModuleFileNameW")
	procGetCurrentProcessId        = kernel32M.NewProc("GetCurrentProcessId")
	procSetSystemCursor            = user32M.NewProc("SetSystemCursor")
	procLoadCursorFromFileW        = user32M.NewProc("LoadCursorFromFileW")
	procSystemParametersInfoW      = user32M.NewProc("SystemParametersInfoW")
	procLoadImageW                 = user32M.NewProc("LoadImageW")
	procCopyImage                  = user32M.NewProc("CopyImage")
	procGetDC                      = user32M.NewProc("GetDC")
	procReleaseDC                  = user32M.NewProc("ReleaseDC")
	procGetWindowRect              = user32M.NewProc("GetWindowRect")
	procCreatePen                  = gdi32M.NewProc("CreatePen")
	procSelectObject               = gdi32M.NewProc("SelectObject")
	procRectangle                  = gdi32M.NewProc("Rectangle")
	procDeleteObject               = gdi32M.NewProc("DeleteObject")
	procGetStockObject             = gdi32M.NewProc("GetStockObject")
	procSetBkColor                 = gdi32M.NewProc("SetBkColor")
	procSetTextColor               = gdi32M.NewProc("SetTextColor")
	procExtTextOutW                = gdi32M.NewProc("ExtTextOutW")
	procGetBkMode                  = gdi32M.NewProc("GetBkMode")
	procSetBkMode                  = gdi32M.NewProc("SetBkMode")
	procCreateFontIndirectW        = gdi32M.NewProc("CreateFontIndirectW")
	procGetTextExtentPoint32W      = gdi32M.NewProc("GetTextExtentPoint32W")
	procTextOutW                   = gdi32M.NewProc("TextOutW")
	procDrawFocusRect              = user32M.NewProc("DrawFocusRect")
	procSetRect                    = user32M.NewProc("SetRect")
	procGetWindowLongW             = user32M.NewProc("GetWindowLongW")
	procGetLastActivePopup         = user32M.NewProc("GetLastActivePopup")
	procGetForegroundWindow        = user32M.NewProc("GetForegroundWindow")

	// 覆盖层窗口专用
	procRegisterClassExW           = user32M.NewProc("RegisterClassExW")
	procCreateWindowExW            = user32M.NewProc("CreateWindowExW")
	procDestroyWindow              = user32M.NewProc("DestroyWindow")
	procSetWindowPos               = user32M.NewProc("SetWindowPos")
	procGetSystemMetrics           = user32M.NewProc("GetSystemMetrics")
	procInvalidateRect             = user32M.NewProc("InvalidateRect")
	procGetDCEx                    = user32M.NewProc("GetDCEx")
	procBeginPaint                 = user32M.NewProc("BeginPaint")
	procEndPaint                   = user32M.NewProc("EndPaint")
	procGetClientRect              = user32M.NewProc("GetClientRect")
	procSetLayeredWindowAttributes = user32M.NewProc("SetLayeredWindowAttributes")
	procDefWindowProcW             = user32M.NewProc("DefWindowProcW")
	procUpdateWindow               = user32M.NewProc("UpdateWindow")
)

// POINT 鼠标坐标
type POINT struct {
	X, Y int32
}

// RECT 矩形
type RECT struct {
	Left, Top, Right, Bottom int32
}

const (
	processQueryLimitedInfo = 0x1000
	// GA_ROOTOWNER 返回给定窗口的所有者顶层窗口（如果不存在则返回自身）
	gaRootOwner = 3
	// OCR_NORMAL 箭头光标
	ocrNormal = 32512
	// SPI_SETCURSORS = 0x0057，恢复系统光标
	spiSetCursors = 0x0057

	// 覆盖层窗口风格
	wsExLayered       = 0x00080000
	wsExTransparent   = 0x00000020
	wsExToolWindow    = 0x00000080
	wsExTopMost       = 0x00000008
	wsExNoActivate    = 0x08000000
	wsPopup           = 0x80000000
	swpNoActivate     = 0x0010
	swpShowWindow     = 0x0040
	overlayShow       = 5
	lwaColorKey       = 0x00000001
	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCxVirtualScreen = 78
	smCyVirtualScreen = 79
	// 透明色键（magenta，覆盖层中该颜色不可见）
	colorKey = 0x0000FF00
)

// WNDCLASSEX 窗口类
type WNDCLASSEX struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

// PAINTSTRUCT 绘制结构
type PAINTSTRUCT struct {
	HDC         uintptr
	FErase      int32
	RcPaint     RECT
	FRestore    int32
	FIncUpdate  int32
	RgbReserved [32]byte
}

// LOGFONT 字体结构
type LOGFONT struct {
	LfHeight         int32
	LfWidth          int32
	LfEscapement     int32
	LfOrientation    int32
	LfWeight         int32
	LfItalic         byte
	LfUnderline      byte
	LfStrikeOut      byte
	LfCharSet        byte
	LfOutPrecision   byte
	LfClipPrecision  byte
	LfQuality        byte
	LfPitchAndFamily byte
	LfFaceName       [32]uint16
}

// Size 返回窗口客户区大小
func (r RECT) Width() int32  { return r.Right - r.Left }
func (r RECT) Height() int32 { return r.Bottom - r.Top }

var (
	// overlayHWnd 覆盖层窗口句柄
	overlayHWnd uintptr
	// overlayClassRegistered 窗口类是否已注册
	overlayClassRegistered bool
	// highlightRects 当前要绘制的边框矩形列表
	highlightRects []RECT
	// highlightColors 与 highlightRects 对应的颜色
	highlightColors []uint32
	// overlayWndProc 窗口过程回调（必须保持引用）
	overlayWndProc uintptr
	// overlayVisible 覆盖层是否可见
	overlayVisible bool
)

// GetCursorPos 获取当前鼠标屏幕坐标。
func GetCursorPos() (x, y int32) {
	var pt POINT
	r, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	if r == 0 {
		return -1, -1
	}
	return pt.X, pt.Y
}

// WindowFromPoint 获取指定屏幕坐标处的最顶层窗口（子窗口）。
func WindowFromPoint(x, y int32) uintptr {
	r, _, _ := procWindowFromPoint.Call(
		uintptr(uint32(y))<<32 | uintptr(uint32(x)), // MAKELPARAM
	)
	return r
}

// GetRealWindow 把子窗口提升为顶层窗口（GetAncestor GA_ROOTOWNER），
// 这样弹窗/广告窗口能拿到真实的所有者窗口。
func GetRealWindow(hwnd uintptr) uintptr {
	if hwnd == 0 {
		return 0
	}
	// GA_ROOTOWNER = 3
	r, _, _ := procGetAncestor.Call(hwnd, gaRootOwner)
	if r == 0 {
		return hwnd
	}
	return r
}

// WindowInfo 描述一个窗口的基本信息。
type WindowInfo struct {
	HWND    uintptr
	PID     uint32
	Title   string
	Class   string
	Visible bool
}

// GetWindowInfo 获取窗口的标题/类名/PID。
func GetWindowInfo(hwnd uintptr) WindowInfo {
	info := WindowInfo{HWND: hwnd}
	// 标题
	if r, _, _ := procGetWindowTextW.Call(hwnd, 0, 0); r > 0 {
		buf := make([]uint16, int(r)+1)
		procGetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		info.Title = syscall.UTF16ToString(buf)
	}
	// 类名
	classBuf := make([]uint16, 256)
	if r, _, _ := procGetClassNameW.Call(hwnd, uintptr(unsafe.Pointer(&classBuf[0])), uintptr(len(classBuf))); r > 0 {
		info.Class = syscall.UTF16ToString(classBuf)
	}
	// PID
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	info.PID = pid
	// 可见性
	if r, _, _ := procIsWindowVisible.Call(hwnd); r != 0 {
		info.Visible = true
	}
	return info
}

// GetProcessPath 根据 PID 获取进程完整路径。
func GetProcessPath(pid uint32) string {
	if pid == 0 {
		return ""
	}
	// 优先用 QueryFullProcessImageNameW
	h, _, _ := procOpenProcess.Call(processQueryLimitedInfo, 0, uintptr(pid))
	if h != 0 {
		defer syscall.CloseHandle(syscall.Handle(h))
		buf := make([]uint16, 1024)
		size := uint32(len(buf))
		r, _, _ := procQueryFullProcessImageNameW.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
		if r != 0 && size > 0 {
			return syscall.UTF16ToString(buf[:size])
		}
	}
	return ""
}

// GetProcessName 从路径中提取进程名（如 chrome.exe）。
func GetProcessName(exePath string) string {
	if exePath == "" {
		return ""
	}
	return filepath.Base(exePath)
}

// IsOwnProcess 判断窗口是否属于当前程序自身。
func IsOwnProcess(pid uint32) bool {
	r, _, _ := procGetCurrentProcessId.Call()
	return uint32(r) == pid
}

// TrackWindow 追踪鼠标当前位置下的窗口，返回其进程信息。
// excludeSelf=true 时跳过属于本程序的窗口。
func TrackWindow(excludeSelf bool) *MouseTrackInfo {
	x, y := GetCursorPos()
	if x < 0 || y < 0 {
		return nil
	}
	hwnd := WindowFromPoint(x, y)
	if hwnd == 0 {
		return nil
	}
	// 提升为顶层所有者窗口，避免拿到控件子窗口
	hwnd = GetRealWindow(hwnd)
	if hwnd == 0 {
		return nil
	}
	return TrackWindowByHWND(hwnd, excludeSelf)
}

// TrackWindowByHWND 根据窗口句柄获取窗口及所属进程信息（实时刷新用）。
// 可用于锁定/选中后持续刷新该窗口的最新信息（进程路径、标题等）。
func TrackWindowByHWND(hwnd uintptr, excludeSelf bool) *MouseTrackInfo {
	if hwnd == 0 {
		return nil
	}
	info := GetWindowInfo(hwnd)
	if excludeSelf && IsOwnProcess(info.PID) {
		return nil
	}
	exePath := GetProcessPath(info.PID)
	return &MouseTrackInfo{
		HWND:        info.HWND,
		PID:         info.PID,
		Title:       info.Title,
		Class:       info.Class,
		ProcessName: GetProcessName(exePath),
		ExePath:     exePath,
	}
}

// --- 覆盖层窗口（平滑描边） -------------------------------------------------
// 用顶层透明窗口绘制高亮边框，避免直接画屏幕导致的闪烁。

const (
	wmPaint          = 0x000F
	wmEraseBkgnd     = 0x0014
	transparentBlack = uint32(0x00000000)
)

// ShowOverlayWindow 显示/创建覆盖层窗口。
// 每次调用会把要绘制的矩形设置进去并触发重绘。
func ShowOverlayWindow() {
	ensureOverlay()
	if overlayHWnd != 0 && !overlayVisible {
		procShowWindow.Call(overlayHWnd, overlayShow)
		overlayVisible = true
	}
}

// HideOverlayWindow 隐藏并销毁覆盖层窗口。
func HideOverlayWindow() {
	if overlayHWnd != 0 {
		procDestroyWindow.Call(overlayHWnd)
		overlayHWnd = 0
	}
	overlayVisible = false
	highlightRects = nil
	highlightColors = nil
}

// SetOverlayHighlights 设置要绘制的高亮矩形列表（屏幕坐标），并刷新覆盖层。
func SetOverlayHighlights(rects []RECT, colors []uint32) {
	highlightRects = rects
	highlightColors = colors
	if overlayHWnd != 0 {
		procInvalidateRect.Call(overlayHWnd, 0, 0) // 全区域失效，触发重绘
	}
}

// overlayProc 覆盖层窗口的窗口过程。
// 用 colorKey 作为透明色，绘制矩形边框。
func overlayProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmEraseBkgnd:
		return 1 // 阻止擦除背景（避免闪烁）
	case wmPaint:
		var ps PAINTSTRUCT
		hdc, _, _ := procBeginPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		if hdc != 0 {
			// 背景用透明色键填充（先清屏）
			procSetBkColor.Call(hdc, colorKey)
			// 用透明色填充整个客户区，实现"擦除"
			whitePen, _, _ := procCreatePen.Call(0, 1, uintptr(colorKey))
			if whitePen != 0 {
				oldPen, _, _ := procSelectObject.Call(hdc, whitePen)
				// 用透明色矩形覆盖全屏
				scrW, _, _ := procGetSystemMetrics.Call(smCxVirtualScreen)
				scrH, _, _ := procGetSystemMetrics.Call(smCyVirtualScreen)
				brush, _, _ := procGetStockObject.Call(5) // NULL_BRUSH
				oldBrush, _, _ := procSelectObject.Call(hdc, brush)
				procRectangle.Call(hdc, 0, 0, scrW, scrH)
				procSelectObject.Call(hdc, oldBrush)
				procSelectObject.Call(hdc, oldPen)
				procDeleteObject.Call(whitePen)
			}
			// 绘制所有高亮边框
			for i := range highlightRects {
				rc := highlightRects[i]
				col := uint32(0x0000FF)
				if i < len(highlightColors) {
					col = highlightColors[i]
				}
				pen, _, _ := procCreatePen.Call(0, 2, uintptr(col))
				if pen == 0 {
					continue
				}
				oldPen, _, _ := procSelectObject.Call(hdc, pen)
				brush, _, _ := procGetStockObject.Call(5) // NULL_BRUSH 空心
				oldBrush, _, _ := procSelectObject.Call(hdc, brush)
				procRectangle.Call(hdc,
					uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom))
				procSelectObject.Call(hdc, oldBrush)
				procSelectObject.Call(hdc, oldPen)
				procDeleteObject.Call(pen)
			}
			procEndPaint.Call(hwnd, uintptr(unsafe.Pointer(&ps)))
		}
		return 0
	}
	return 0 // 不调用 DefWindowProc（避免系统擦除背景）
}

// ensureOverlay 创建覆盖层窗口（懒创建，只创建一次）。
func ensureOverlay() {
	if overlayHWnd != 0 {
		return
	}
	// 注册窗口类
	if !overlayClassRegistered {
		className, _ := syscall.UTF16PtrFromString("DustingOverlay")
		wndProc := syscall.NewCallback(overlayProc)
		overlayWndProc = wndProc
		wc := WNDCLASSEX{
			CbSize:        uint32(unsafe.Sizeof(WNDCLASSEX{})),
			LpfnWndProc:   wndProc,
			HInstance:     0,
			LpszClassName: className,
		}
		r, _, _ := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		if r == 0 {
			return
		}
		overlayClassRegistered = true
	}
	// 获取虚拟屏幕尺寸（支持多显示器）
	scrX, _, _ := procGetSystemMetrics.Call(smXVirtualScreen)
	scrY, _, _ := procGetSystemMetrics.Call(smYVirtualScreen)
	scrW, _, _ := procGetSystemMetrics.Call(smCxVirtualScreen)
	scrH, _, _ := procGetSystemMetrics.Call(smCyVirtualScreen)

	className, _ := syscall.UTF16PtrFromString("DustingOverlay")
	// 分层透明置顶窗口
	h, _, _ := procCreateWindowExW.Call(
		wsExLayered|wsExTransparent|wsExTopMost|wsExToolWindow|wsExNoActivate,
		uintptr(unsafe.Pointer(className)),
		0, // 标题
		wsPopup,
		scrX, scrY, scrW, scrH,
		0, // 父窗口
		0, // 菜单
		0, // 实例
		0, // 参数
	)
	if h == 0 {
		return
	}
	overlayHWnd = h
	// 设置透明色键：colorKey 的颜色会被视为透明
	procSetLayeredWindowAttributes.Call(h, colorKey, 255, lwaColorKey)
	// 置顶显示且不激活
	procSetWindowPos.Call(h, 1 /*HWND_TOPMOST=1*/, 0, 0, 0, 0, swpNoActivate|swpShowWindow)
	procShowWindow.Call(h, overlayShow)
	overlayVisible = true
}

// GetWindowScreenRect 获取窗口在屏幕上的坐标。
func GetWindowScreenRect(hwnd uintptr) (RECT, bool) {
	var rc RECT
	r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
	if r == 0 {
		return RECT{}, false
	}
	return rc, true
}

// LoadCursorFromFile 加载自定义光标文件，返回 HCURSOR。
func loadCursorFromFile(path string) uintptr {
	ptr, _ := syscall.UTF16PtrFromString(path)
	r, _, _ := procLoadCursorFromFileW.Call(uintptr(unsafe.Pointer(ptr)))
	return r
}

const (
	imageCursor   = 2
	lrShared      = 0x00000020
	lrDefaultSize = 0x00000040
)

// loadStandardArrow 从系统资源中加载标准箭头光标（独立副本，可供 SetSystemCursor 使用）。
// 通过 LoadImage + CopyImage 生成完整的彩色副本。
func loadStandardArrow() uintptr {
	// 1. 从系统资源加载共享句柄（LR_SHARED 确保拿到系统缓存的彩色光标）
	shared, _, _ := procLoadImageW.Call(
		0,
		uintptr(ocrNormal),
		imageCursor,
		0, 0,
		lrShared|lrDefaultSize,
	)
	if shared == 0 {
		return 0
	}
	// 2. 用 CopyImage 创建一个独立副本（供 SetSystemCursor 销毁）
	copied, _, _ := procCopyImage.Call(shared, imageCursor, 0, 0, 0)
	return copied
}

// SetTrackingCursor 设置全局箭头光标为自定义光标。
// 成功后返回 true。
func SetTrackingCursor(cursorPath string) bool {
	hcursor := loadCursorFromFile(cursorPath)
	if hcursor == 0 {
		return false
	}
	// SetSystemCursor(OCR_NORMAL, hcursor)：替换全系统的箭头光标。
	// 注意：成功后 hcursor 会被系统销毁，无需（也不能）再释放。
	r, _, _ := procSetSystemCursor.Call(hcursor, ocrNormal)
	return r != 0
}

// RestoreSystemCursor 恢复系统默认箭头光标。
// 每次调用都从系统资源重新加载标准箭头（确保拿到正确的彩色光标副本），
// 然后用 SetSystemCursor 替换回去。
func RestoreSystemCursor() {
	arrow := loadStandardArrow()
	if arrow == 0 {
		// 兜底：触发系统从注册表重新加载光标方案
		procSystemParametersInfoW.Call(spiSetCursors, 0, 0, 2) // SPIF_SENDCHANGE=2
		return
	}
	r, _, _ := procSetSystemCursor.Call(arrow, ocrNormal)
	if r == 0 {
		// SetSystemCursor 失败，用系统参数信息兜底
		procSystemParametersInfoW.Call(spiSetCursors, 0, 0, 2)
	}
}

// --- 高亮绘制 ---------------------------------------------------------------

// HighlightWindow 在屏幕上为指定窗口绘制一个虚线高亮框。
// 每帧调用即可维持高亮效果。
func HighlightWindow(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return
	}
	defer procReleaseDC.Call(0, dc)

	var rc RECT
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); r == 0 {
		return
	}
	// DrawFocusRect 是虚线框（经典选中样式）
	procDrawFocusRect.Call(dc, uintptr(unsafe.Pointer(&rc)))
}

// DrawWindowBorder 用指定 RGB 颜色绘制一个实心边框高亮窗口。
// color: RGB 打包值（如 0x00FF0000 = 红色）。thickness 为边框像素宽度。
// 返回后立即释放，每帧重绘即可保持。
func DrawWindowBorder(hwnd uintptr, rgb uint32, thickness int) {
	if hwnd == 0 || thickness <= 0 {
		return
	}
	dc, _, _ := procGetDC.Call(0)
	if dc == 0 {
		return
	}
	defer procReleaseDC.Call(0, dc)

	var rc RECT
	if r, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc))); r == 0 {
		return
	}
	// 使用画笔绘制边框
	// PS_INSIDEFRAME=6, PS_SOLID=0; 风格 0=SOLID
	pen, _, _ := procCreatePen.Call(0, uintptr(thickness), uintptr(rgb))
	if pen == 0 {
		return
	}
	defer procDeleteObject.Call(pen)
	old, _, _ := procSelectObject.Call(dc, pen)
	defer procSelectObject.Call(dc, old)

	// 用 Rectangle 只画边框（空心）：先用 NULL_BRUSH（空心刷子）
	// 通过 GetStockObject(NULL_BRUSH=5)
	stockNullBrush, _, _ := procGetStockObject.Call(5)
	oldBrush, _, _ := procSelectObject.Call(dc, stockNullBrush)
	defer procSelectObject.Call(dc, oldBrush)

	procRectangle.Call(dc,
		uintptr(rc.Left), uintptr(rc.Top), uintptr(rc.Right), uintptr(rc.Bottom))
}

// IsWindowVisibleEx 判断窗口是否可见。
func IsWindowVisibleEx(hwnd uintptr) bool {
	r, _, _ := procIsWindowVisible.Call(hwnd)
	return r != 0
}

// FormatHWND 返回窗口句柄的十六进制字符串。
func FormatHWND(hwnd uintptr) string {
	return fmt.Sprintf("0x%X", hwnd)
}

// ExeDir 返回 exe 所在目录；不存在则返回空。
func ExeDir(exePath string) string {
	if exePath == "" {
		return ""
	}
	dir := filepath.Dir(exePath)
	if _, err := os.Stat(dir); err != nil {
		return ""
	}
	return dir
}
