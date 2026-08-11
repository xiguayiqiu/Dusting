// Package UI 主题与样式工具。
package UI

import (
	"image/color"

	g "github.com/AllenDang/giu"

	"Dusting/Window/Util"
)

// 调色板：深色 + 青绿主色（与 logo 一致）。
var (
	ColorBg        = color.RGBA{15, 17, 21, 255}    // 主背景
	ColorPanel     = color.RGBA{24, 27, 33, 255}    // 侧栏
	ColorCard      = color.RGBA{33, 38, 45, 255}    // 卡片（备用）
	ColorCardHover = color.RGBA{42, 49, 58, 255}    // 卡片 hover
	ColorBorder    = color.RGBA{58, 64, 74, 255}    // 边框
	ColorText      = color.RGBA{235, 238, 245, 255} // 主文本
	ColorText2     = color.RGBA{139, 148, 158, 255} // 次文本
	ColorTextMuted = color.RGBA{88, 96, 105, 255}   // 弱化文本
	ColorAccent    = color.RGBA{63, 191, 192, 255}  // 主色（青绿）
	ColorAccentH   = color.RGBA{90, 210, 210, 255}  // 主色 hover
	ColorAccentA   = color.RGBA{45, 150, 150, 255}  // 主色 active
	ColorSuccess   = color.RGBA{63, 185, 80, 255}   // 成功
	ColorWarning   = color.RGBA{210, 153, 34, 255}  // 警告
	ColorDanger    = color.RGBA{248, 81, 73, 255}   // 危险
)

// ApplyTheme 应用整套深色主题到主窗口。
func ApplyTheme(wnd *g.MasterWindow) {
	s := g.Style()

	// 颜色
	s.SetColor(g.StyleColorWindowBg, ColorBg)
	s.SetColor(g.StyleColorChildBg, ColorPanel)
	s.SetColor(g.StyleColorPopupBg, ColorPanel)
	s.SetColor(g.StyleColorBorder, ColorBorder)
	s.SetColor(g.StyleColorBorderShadow, ColorBg)
	s.SetColor(g.StyleColorText, ColorText)
	s.SetColor(g.StyleColorTextDisabled, ColorText2)
	s.SetColor(g.StyleColorFrameBg, ColorCard)
	s.SetColor(g.StyleColorFrameBgHovered, ColorCardHover)
	s.SetColor(g.StyleColorFrameBgActive, ColorAccent)
	s.SetColor(g.StyleColorTitleBg, ColorPanel)
	s.SetColor(g.StyleColorTitleBgActive, ColorPanel)
	s.SetColor(g.StyleColorMenuBarBg, ColorPanel)
	s.SetColor(g.StyleColorScrollbarBg, ColorBg)
	s.SetColor(g.StyleColorScrollbarGrab, ColorBorder)
	s.SetColor(g.StyleColorScrollbarGrabHovered, ColorText2)
	s.SetColor(g.StyleColorScrollbarGrabActive, ColorAccent)
	s.SetColor(g.StyleColorCheckMark, ColorAccent)
	s.SetColor(g.StyleColorButton, ColorCard)
	s.SetColor(g.StyleColorButtonHovered, ColorAccentH)
	s.SetColor(g.StyleColorButtonActive, ColorAccentA)
	s.SetColor(g.StyleColorHeader, ColorCard)
	s.SetColor(g.StyleColorHeaderHovered, ColorAccentH)
	s.SetColor(g.StyleColorHeaderActive, ColorAccentA)
	s.SetColor(g.StyleColorSeparator, ColorBorder)
	s.SetColor(g.StyleColorSeparatorHovered, ColorAccent)
	s.SetColor(g.StyleColorSeparatorActive, ColorAccent)
	s.SetColor(g.StyleColorTab, ColorPanel)
	s.SetColor(g.StyleColorTabHovered, ColorCardHover)
	s.SetColor(g.StyleColorTabActive, ColorAccent)
	// 表格样式：去掉线状边框后，靠行底色 + header 底色来分块
	s.SetColor(g.StyleColorTableHeaderBg, ColorPanel)      // 表头底色（比页面略深）
	s.SetColor(g.StyleColorTableBorderStrong, ColorBorder) // 外框（如果开启 BordersOuterH）
	s.SetColor(g.StyleColorTableBorderLight, ColorBorder)
	s.SetColor(g.StyleColorTableRowBg, ColorCard)     // 奇数行底色
	s.SetColor(g.StyleColorTableRowBgAlt, ColorPanel) // 偶数行底色（与表头同色，营造节奏感）
	// 进度条颜色：和主色一致（青绿）
	s.SetColor(g.StyleColorPlotHistogram, ColorAccent)
	// 行 hover：青绿半透明感（这里用稍亮的卡片色 + 主色描边）
	s.SetColor(g.StyleColorHeader, ColorCard)
	s.SetColor(g.StyleColorHeaderHovered, ColorAccentA) // 悬停行：主色 active（深一档）
	s.SetColor(g.StyleColorHeaderActive, ColorAccent)   // 选中/激活行：主色
	s.SetColor(g.StyleColorTextSelectedBg, ColorAccentA)
	s.SetColor(g.StyleColorDragDropTarget, ColorAccent)
	s.SetColor(g.StyleColorModalWindowDimBg, ColorBg)

	// 尺寸/圆角/间距
	s.SetStyle(g.StyleVarFramePadding, 8, 4)
	s.SetStyle(g.StyleVarFrameRounding, 4, 4)
	s.SetStyle(g.StyleVarChildRounding, 0, 0) // 子区域不要圆角
	s.SetStyle(g.StyleVarPopupRounding, 4, 4)
	s.SetStyle(g.StyleVarWindowPadding, 16, 16)
	s.SetStyle(g.StyleVarItemSpacing, 8, 6)
	s.SetStyle(g.StyleVarItemInnerSpacing, 6, 4)
	// 注：StyleVarCellPadding 在 giu v0.15.0 的 IsVec2 查找表里缺失，
	// 会被当 float 处理引发 imgui 断言，所以这里不设（保留 imgui 默认 8,2）。
	s.SetStyle(g.StyleVarScrollbarSize, 10, 10)
	s.SetStyle(g.StyleVarWindowBorderSize, 0, 0) // 不要窗口边框
	s.SetStyle(g.StyleVarChildBorderSize, 0, 0)  // 不要子边框
	s.SetStyle(g.StyleVarFrameBorderSize, 1, 1)
	s.SetStyle(g.StyleVarTabBarBorderSize, 0, 0)

	wnd.SetStyle(s)
}

// 现代表格 flags：去掉线状边框，只保留上下两条横线 + 交替行底色。
// 视觉靠 header 底色 + 交替行底色 + 顶/底细线，营造"无网格"卡片感。
const modernTableFlags = g.TableFlagsBordersOuterH |
	g.TableFlagsNoBordersInBody |
	g.TableFlagsRowBg |
	g.TableFlagsResizable |
	g.TableFlagsScrollY |
	g.TableFlagsSizingStretchProp

// Text 创建一个带颜色的 Label。
func Text(c color.RGBA, s string) g.Widget {
	return g.Style().SetColor(g.StyleColorText, c).To(g.Label(s))
}

// SectionHeader 分区标题（主色文字）。视觉分区不依赖容器边框，靠主色 + 间距。
func SectionHeader(title string) g.Widget {
	return Text(ColorAccent, title)
}

// FunctionNavButton 侧栏竖向"功能导航"按钮。
func FunctionNavButton(label string, active bool, onClick func()) g.Widget {
	if active {
		return g.Style().
			SetColor(g.StyleColorButton, ColorAccent).
			SetColor(g.StyleColorButtonHovered, ColorAccentH).
			SetColor(g.StyleColorButtonActive, ColorAccentA).
			SetColor(g.StyleColorText, ColorBg).
			To(g.Button("●  "+label).Size(-1, 36).OnClick(onClick))
	}
	return g.Style().
		SetColor(g.StyleColorButton, ColorPanel).
		SetColor(g.StyleColorButtonHovered, ColorCardHover).
		SetColor(g.StyleColorButtonActive, ColorAccentA).
		SetColor(g.StyleColorText, ColorText).
		To(g.Button("    "+label).Size(-1, 36).OnClick(onClick))
}

// PrimaryButton 主色按钮。
func PrimaryButton(label string, onClick func()) g.Widget {
	return g.Style().
		SetColor(g.StyleColorButton, ColorAccent).
		SetColor(g.StyleColorButtonHovered, ColorAccentH).
		SetColor(g.StyleColorButtonActive, ColorAccentA).
		SetColor(g.StyleColorText, ColorBg).
		To(g.Button(label).Size(-1, 34).OnClick(onClick))
}

// DangerButton 危险按钮。
// 默认尺寸 -1, 24（拉伸宽度 + 24px 高）；传 width 时固定宽度，
// 用于卸载/删除等关键操作。
func DangerButton(label string, onClick func(), width ...float32) g.Widget {
	w := float32(-1)
	if len(width) > 0 && width[0] > 0 {
		w = width[0]
	}
	return g.Style().
		SetColor(g.StyleColorButton, ColorDanger).
		SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
		SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
		SetColor(g.StyleColorText, ColorBg).
		To(g.Button(label).Size(w, 24).OnClick(onClick))
}

// FormatSize 委托给 Util.FormatSize。
func FormatSize(b int64) string { return Util.FormatSize(b) }

// ColorBySize 根据字节大小返回合适的"大小"颜色。
func ColorBySize(b int64) color.RGBA {
	const (
		mb = 1024 * 1024
		gb = 1024 * mb
	)
	switch {
	case b >= gb:
		return ColorSuccess
	case b >= 100*mb:
		return ColorWarning
	case b >= mb:
		return ColorAccent
	default:
		return ColorText2
	}
}
