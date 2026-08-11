// Package actions 鼠标追踪功能的管理动作。
package actions

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"Dusting/Window/Cleaner"
	"Dusting/state"
)

const cursorImagePath = "image/Cursor.png"

var (
	// mouseBtnWasDown / mouseRBtnWasDown 用于检测"按下 → 松开"的点击动作（通过轮询 GetAsyncKeyState）
	mouseBtnWasDown  bool
	mouseRBtnWasDown bool
	// mouseTrackingActive 是否正在追踪（防止重复启动/停止）
	mouseTrackingActive bool

	kernel32T              = syscall.NewLazyDLL("kernel32.dll")
	user32T                = syscall.NewLazyDLL("user32.dll")
	procGetAsyncKeyState   = user32T.NewProc("GetAsyncKeyState")
	procGetModuleFileNameW = kernel32T.NewProc("GetModuleFileNameW")
)

const (
	vkLButton = 0x01
	vkRButton = 0x02
)

// resolveCursorImage 定位光标图片的绝对路径：
// 优先当前工作目录，其次 exe 所在目录。
// PNG 会被动态转换成 .cur（Windows 光标文件），以便 LoadCursorFromFile 加载。
func resolveCursorImage() string {
	pngPath := ""
	if _, err := os.Stat(cursorImagePath); err == nil {
		if abs, aerr := filepath.Abs(cursorImagePath); aerr == nil {
			pngPath = abs
		} else {
			pngPath = cursorImagePath
		}
	} else {
		// exe 目录
		exeDir := currentExeDir()
		if exeDir != "" {
			p := filepath.Join(exeDir, cursorImagePath)
			if _, err := os.Stat(p); err == nil {
				pngPath = p
			}
		}
	}
	if pngPath == "" {
		return ""
	}
	// 转成 .cur：在 exe 目录生成 Cursor.cur（或已存在则直接复用）
	curPath := filepath.Join(filepath.Dir(pngPath), "Cursor.cur")
	if _, err := os.Stat(curPath); err != nil {
		if err := pngToCur(pngPath, curPath); err != nil {
			AppendLog(fmt.Sprintf("[鼠标追踪] PNG 转 CUR 失败: %v", err))
			return pngPath // 兜底返回原 PNG（LoadCursorFromFile 会失败）
		}
	}
	return curPath
}

// pngToCur 把 PNG 图片转换为 Windows 光标文件 .cur。
// Windows Vista+ 支持 .cur 内嵌 PNG 数据；热点默认取图片中心。
func pngToCur(pngPath, curPath string) error {
	f, err := os.Open(pngPath)
	if err != nil {
		return err
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		return fmt.Errorf("无法解析 PNG: %v", err)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	// 重新编码为 PNG 字节（取原始数据，避免再次读取文件）
	f.Seek(0, 0)
	var buf bytes.Buffer
	f.Seek(0, 0)
	if _, err := buf.ReadFrom(f); err != nil {
		return err
	}
	pngData := buf.Bytes()

	// 构建 CUR 文件：
	// ICONDIR (6 bytes) + ICONDIRENTRY (16 bytes) + PNG data
	out := &bytes.Buffer{}
	writeU16 := func(v uint16) { binary.Write(out, binary.LittleEndian, v) }
	writeU32 := func(v uint32) { binary.Write(out, binary.LittleEndian, v) }
	writeU8 := func(v byte) { out.WriteByte(v) }

	// ICONDIR
	writeU16(0) // Reserved
	writeU16(2) // Type = 2 (cursor)
	writeU16(1) // Count = 1
	// ICONDIRENTRY
	imgW := byte(w)
	if imgW == 0 || w >= 256 {
		imgW = 0 // 0 表示 256
	}
	imgH := byte(h)
	if imgH == 0 || h >= 256 {
		imgH = 0
	}
	writeU8(imgW)
	writeU8(imgH)
	writeU8(0) // ColorCount
	writeU8(0) // Reserved
	// 热点：居中
	hotX := uint16(w / 2)
	hotY := uint16(h / 2)
	writeU16(hotX)
	writeU16(hotY)
	writeU32(uint32(len(pngData)))
	writeU32(22) // 偏移：6 + 16
	// PNG 数据
	out.Write(pngData)

	return os.WriteFile(curPath, out.Bytes(), 0644)
}

func currentExeDir() string {
	buf := make([]uint16, 1024)
	r, _, _ := procGetModuleFileNameW.Call(0, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	if r == 0 {
		return ""
	}
	return filepath.Dir(syscall.UTF16ToString(buf))
}

// StartMouseTracking 启动鼠标追踪：加载自定义光标 + 创建覆盖层 + 进入追踪模式。
func StartMouseTracking() {
	if mouseTrackingActive {
		return
	}
	path := resolveCursorImage()
	if path == "" {
		AppendLog("[鼠标追踪] 未找到光标图片: " + cursorImagePath)
		AppendLog("        请确认 image/Cursor.png 存在")
	} else if !Cleaner.SetTrackingCursor(path) {
		AppendLog("[鼠标追踪] 加载光标失败（仅支持 .cur/.ani，PNG 可能不被接受）")
	} else {
		AppendLog("[鼠标追踪] 已启用自定义光标")
	}
	mouseTrackingActive = true
	state.State.MouseTracking = true
	state.State.MouseTrackPreview = nil
	state.State.MouseTrackSelected = nil
	state.State.MouseTrackLocked = nil
	state.State.MouseTrackLockedHWND = 0
	mouseBtnWasDown = false
	mouseRBtnWasDown = false
	// 创建透明覆盖层窗口用于平滑描边
	Cleaner.ShowOverlayWindow()
	AppendLog("[鼠标追踪] 已启动：移动鼠标实时预览；左键选中窗口，右键锁定窗口")
}

// StopMouseTracking 停止鼠标追踪：恢复系统光标 + 销毁覆盖层 + 退出追踪模式。
// 保留当前锁定/选中结果（供面板继续显示和操作）。
func StopMouseTracking() {
	if !mouseTrackingActive {
		return
	}
	mouseTrackingActive = false
	state.State.MouseTracking = false
	state.State.MouseTrackPreview = nil
	Cleaner.RestoreSystemCursor()
	Cleaner.HideOverlayWindow()
	AppendLog("[鼠标追踪] 已停止，光标已恢复")
}

// ShutdownRestore 程序退出前的清理：无论是否处于追踪模式，
// 都尝试恢复系统光标 + 销毁覆盖层（防止残留）。
func ShutdownRestore() {
	if state.State.MouseTracking || mouseTrackingActive {
		mouseTrackingActive = false
		state.State.MouseTracking = false
	}
	Cleaner.RestoreSystemCursor()
	Cleaner.HideOverlayWindow()
}

// ToggleMouseTracking 切换追踪模式。
func ToggleMouseTracking() {
	if state.State.MouseTracking {
		StopMouseTracking()
	} else {
		StartMouseTracking()
	}
}

// UpdateMouseTracking 每帧由主循环调用：
//  1. 实时更新鼠标下的窗口预览（排除本程序自身）
//  2. 左键点击 → 选中窗口（锁定预览，停止实时跟随）
//  3. 右键点击 → 最终锁定窗口（退出追踪、恢复光标）
//  4. 用覆盖层窗口绘制平滑高亮边框（不再直接画屏幕，无闪烁）
func UpdateMouseTracking() {
	if !state.State.MouseTracking {
		return
	}

	// 左键/右键状态
	lBtnDown := false
	rBtnDown := false
	if r, _, _ := procGetAsyncKeyState.Call(vkLButton); r&0x8000 != 0 {
		lBtnDown = true
	}
	if r, _, _ := procGetAsyncKeyState.Call(vkRButton); r&0x8000 != 0 {
		rBtnDown = true
	}

	// 实时预览：鼠标当前悬停的窗口（始终实时更新）
	preview := Cleaner.TrackWindow(true) // excludeSelf=true
	state.State.MouseTrackPreview = preview

	// 选中/锁定的窗口持续实时刷新信息（进程路径、标题、PID 可能变化）
	if state.State.MouseTrackSelected != nil {
		if fresh := Cleaner.TrackWindowByHWND(state.State.MouseTrackSelected.HWND, true); fresh != nil {
			state.State.MouseTrackSelected = fresh
		}
	}
	if state.State.MouseTrackLockedHWND != 0 && state.State.MouseTrackLocked != nil {
		if fresh := Cleaner.TrackWindowByHWND(state.State.MouseTrackLocked.HWND, true); fresh != nil {
			state.State.MouseTrackLocked = fresh
		}
	}

	// 右键锁定：按下瞬间锁定当前悬停窗口，然后退出追踪、恢复光标
	if rBtnDown && !mouseRBtnWasDown {
		lock := Cleaner.TrackWindow(true)
		if lock != nil {
			state.State.MouseTrackLocked = lock
			state.State.MouseTrackLockedHWND = lock.HWND
			AppendLog(fmt.Sprintf("[鼠标追踪] 已锁定: 0x%X %s（%s）",
				lock.HWND, displayTitle(lock), lock.ProcessName))
			// 锁定后立即结束追踪，恢复鼠标正常使用
			StopMouseTracking()
			mouseRBtnWasDown = true
			return
		}
	}

	// 左键选中：按下瞬间选中当前悬停窗口（停止实时跟随，固定显示该窗口信息）
	if lBtnDown && !mouseBtnWasDown {
		sel := Cleaner.TrackWindow(true)
		if sel != nil {
			state.State.MouseTrackSelected = sel
			AppendLog(fmt.Sprintf("[鼠标追踪] 已选中: 0x%X %s（%s）",
				sel.HWND, displayTitle(sel), sel.ProcessName))
		}
	}

	mouseBtnWasDown = lBtnDown
	mouseRBtnWasDown = rBtnDown

	// 绘制高亮边框（通过覆盖层窗口，平滑无闪烁）
	buildHighlights()
}

// buildHighlights 把当前预览/选中/锁定的窗口矩形发给覆盖层绘制。
func buildHighlights() {
	var rects []Cleaner.RECT
	var colors []uint32

	// 锁定窗口：红色
	if state.State.MouseTrackLockedHWND != 0 {
		if rc, ok := Cleaner.GetWindowScreenRect(state.State.MouseTrackLockedHWND); ok {
			rects = append(rects, rc)
			colors = append(colors, 0x0000FF) // RGB 红
		}
	}
	// 选中窗口：橙色
	if state.State.MouseTrackSelected != nil {
		if rc, ok := Cleaner.GetWindowScreenRect(state.State.MouseTrackSelected.HWND); ok {
			rects = append(rects, rc)
			colors = append(colors, 0x00A5FF) // RGB 橙
		}
	}
	// 预览窗口：绿色（若已选中则不重复画预览）
	if state.State.MouseTrackPreview != nil &&
		(state.State.MouseTrackSelected == nil || state.State.MouseTrackPreview.HWND != state.State.MouseTrackSelected.HWND) {
		if rc, ok := Cleaner.GetWindowScreenRect(state.State.MouseTrackPreview.HWND); ok {
			rects = append(rects, rc)
			colors = append(colors, 0x00FF00) // RGB 绿
		}
	}

	Cleaner.SetOverlayHighlights(rects, colors)
	Cleaner.ShowOverlayWindow()
}

// displayTitle 显示窗口标题（空则显示"无标题"）。
func displayTitle(info *Cleaner.MouseTrackInfo) string {
	if info == nil {
		return "?"
	}
	if info.Title == "" {
		return "(无标题)"
	}
	return info.Title
}

// OpenTrackedExeDir 打开锁定窗口所属程序所在的目录。
func OpenTrackedExeDir() error {
	info := state.State.MouseTrackLocked
	if info == nil {
		return fmt.Errorf("尚未锁定任何窗口")
	}
	if info.ExePath == "" {
		return fmt.Errorf("无法获取程序路径（PID=%d）", info.PID)
	}
	dir := Cleaner.ExeDir(info.ExePath)
	if dir == "" {
		return fmt.Errorf("程序目录不存在: %s", info.ExePath)
	}
	if err := OpenInExplorer(dir); err != nil {
		return err
	}
	AppendLog(fmt.Sprintf("[鼠标追踪] 打开目录: %s", dir))
	return nil
}

// ReleaseMouseTrackLock 清除当前锁定的窗口。
func ReleaseMouseTrackLock() {
	state.State.MouseTrackLocked = nil
	state.State.MouseTrackLockedHWND = 0
	AppendLog("[鼠标追踪] 已取消锁定")
}

// ReleaseMouseTrackSelected 清除当前选中的窗口（回到实时跟随预览）。
func ReleaseMouseTrackSelected() {
	state.State.MouseTrackSelected = nil
	AppendLog("[鼠标追踪] 已取消选中，恢复实时预览")
}
