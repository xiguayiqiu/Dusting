// Package Window 是逐尘 (Dusting) 应用 GUI 入口。
package Window

import (
	"image"
	"math"

	g "github.com/AllenDang/giu"

	"Dusting/Window/UI"
	"Dusting/actions"
)

const (
	Version  = "26.8.12"
	winTitle = "逐尘 (Dusting) - Windows 垃圾清理 [ 作者: 弈秋啊 ] " + Version
	winW     = 1400 // 初始窗口宽度
	winH     = 900  // 初始窗口高度
	// 最小/最大尺寸：min 防止把内容压坏，max 给个宽松上限（实际受屏幕尺寸约束）
	winMinW = 900
	winMinH = 600
	winMaxW = 4096
	winMaxH = 4096
	// 侧栏占窗口宽度的 22%（用户手动拖动后保持用户选择）
	sidebarRatio = 0.22
)

var (
	sashPos     float32 = 260
	lastSashPos float32 = -1
	userSash    bool    // 用户是否手动调整过分割条
	appIcon     image.Image
	wnd         *g.MasterWindow // 包级，loop 中需要读 GetSize
)

// WinGUI 启动主窗口的事件循环，由 main.go 调用。
func WinGUI() {
	if rgba, err := g.LoadImage("image/app.png"); err == nil {
		appIcon = rgba
	}
	wnd = g.NewMasterWindow(winTitle, winW, winH, 0)
	if appIcon != nil {
		wnd.SetIcon(appIcon)
	}
	// 限制最小/最大尺寸，防止用户拖到无法使用的大小
	wnd.SetSizeLimits(winMinW, winMinH, winMaxW, winMaxH)
	// 关闭窗口时恢复系统光标（防止鼠标追踪的自定义光标残留）
	wnd.SetCloseCallback(func() bool {
		actions.ShutdownRestore()
		return true
	})
	UI.ApplyTheme(wnd)
	wnd.Run(loop)
}

// computeSashPos 根据当前窗口宽度计算侧栏分割位置。
// - 用户没动过分割条 → 按 sidebarRatio 计算
// - 用户拖动过 → 保留用户选择
func computeSashPos() {
	if w, _ := wnd.GetSize(); w > 0 && !userSash {
		sashPos = float32(w) * sidebarRatio
	}
	// 检测用户是否在拖动分割条（值相对上一帧变化 > 1px）
	if lastSashPos > 0 && math.Abs(float64(sashPos-lastSashPos)) > 1.0 {
		userSash = true
	}
	lastSashPos = sashPos
}

// loop 是 giu 每帧渲染函数。
// 结构只有 2 层：左栏 + 右栏（SplitLayout 的两个子区域）。
// 不再使用任何额外 g.Child / Card 嵌套，视觉分区靠主色标题 + Separator。
// 全局弹窗（确认清理等）也挂在这里。
func loop() {
	computeSashPos()
	// 鼠标追踪每帧更新：预览/锁定/高亮
	actions.UpdateMouseTracking()
	g.SingleWindow().Layout(
		g.SplitLayout(g.DirectionVertical, &sashPos,
			// 左：Sidebar - 背景色用 ColorPanel
			g.Style().SetColor(g.StyleColorChildBg, UI.ColorPanel).To(UI.Sidebar()),
			// 右：ContentView - 背景色用 ColorBg
			g.Style().SetColor(g.StyleColorChildBg, UI.ColorBg).To(UI.ContentView()),
		),
		UI.ConfirmModal(),
	)
}
