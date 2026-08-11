// Package UI 应用界面组件。
package UI

import (
	"fmt"
	"image/color"
	"strconv"

	g "github.com/AllenDang/giu"

	"Dusting/Window/Cleaner"
	"Dusting/actions"
	"Dusting/state"
)

// sidebarBottomHeight 是侧边栏底部"悬浮固定按钮区"的高度。
// 这部分不参与滚动，无论上面日志多长都被固定在最下面。
const sidebarBottomHeight float32 = 120

// varSidebarSplit 持有 SplitLayout 的分割位置（距底部像素）。
// 因为我们用的是 SplitRefRight，这个值是"从底部算起"，越大表示上方内容越多。
var varSidebarSplit float32 = sidebarBottomHeight

// Sidebar 返回左栏的 widget 树。
// 结构 = SplitLayout(上：可滚动内容 / 下：固定动态按钮)。
// 上半部分放在 g.Child 里，超过可用空间会自然出现滚动条；
// 下半部分"动态按钮区"始终停在最下面，不被日志/列表挤压。
func Sidebar() g.Widget {
	// 上半部分：可滚动的常规内容
	top := g.Child().Layout(
		// ---- 顶部：程序名 ----
		Text(ColorAccent, "逐尘"),
		g.Spacing(),

		// ---- 段落 1：分类导航 ----
		SectionHeader("分类导航"),
		g.Spacing(),
		buildFunctionNav(),
		g.Spacing(),
		g.Separator(),
		g.Spacing(),

		// ---- 段落 2：状态 ----
		SectionHeader("状态"),
		g.Spacing(),
		statusView(),
		g.Spacing(),
		g.Separator(),
		g.Spacing(),

		// ---- 段落 3：快速操作（行内选择器） ----
		SectionHeader("快速操作"),
		g.Spacing(),
		selectAllRow(),
		g.Spacing(),
		g.Separator(),
		g.Spacing(),

		// ---- 段落 4：日志 ----
		SectionHeader("日志"),
		g.Spacing(),
		logsView(),
	)

	// 组合：上 = g.Child(滚动), 下 = 固定动态按钮
	return g.SplitLayout(g.DirectionHorizontal, &varSidebarSplit,
		top,
		g.Column(
			// 顶部用 Separator 分隔视觉区块
			g.Separator(),
			g.Spacing(),
			dynamicActionArea(),
		),
	).
		// 取消边框 + 禁拖动：让底部看起来像"贴在侧边栏底部的固定条"
		Border(false).
		SplitRefType(g.SplitRefRight)
}

// buildFunctionNav 把 6 个功能按钮渲染为竖直列表。
func buildFunctionNav() g.Widget {
	items := make([]g.Widget, 0, len(state.TabNames))
	for i, name := range state.TabNames {
		i := i
		active := int(state.State.CurrentTab) == i
		items = append(items, FunctionNavButton(name, active, func() {
			state.State.CurrentTab = state.TabID(i)
		}))
	}
	return g.Column(items...)
}

// statusView 渲染当前 tab 的摘要。
func statusView() g.Widget {
	tabName := state.TabNames[state.State.CurrentTab]
	return g.Custom(func() {
		// 第一行：当前
		Text(ColorText2, "当前").Build()
		g.SameLine()
		Text(ColorText, "  "+tabName).Build()
		// 第二行：统计
		items := currentTabItems()
		if items == nil {
			switch state.State.CurrentTab {
			case state.TabUninstall:
				Text(ColorText2, "项数 ").Build()
				g.SameLine()
				Text(ColorAccent, strconv.Itoa(len(state.State.UninstItems))).Build()
				g.SameLine()
				Text(ColorText2, " 已安装").Build()
			case state.TabWindow:
				Text(ColorText2, "项数 ").Build()
				g.SameLine()
				Text(ColorAccent, strconv.Itoa(len(state.State.WindowItems))).Build()
				g.SameLine()
				Text(ColorText2, " 个窗口").Build()
			case state.TabDupFile:
				Text(ColorText2, "重复组 ").Build()
				g.SameLine()
				Text(ColorAccent, strconv.Itoa(len(state.State.DupItems))).Build()
				g.SameLine()
				Text(ColorText2, " 组").Build()
			case state.TabTools:
				Text(ColorText2, "系统小工具").Build()
			default:
				Text(ColorTextMuted, "尚未扫描").Build()
			}
			return
		}
		sel := 0
		var total int64
		for _, it := range items {
			if it.Selected {
				sel++
				total += it.Size
			}
		}
		Text(ColorText2, "项数 ").Build()
		g.SameLine()
		Text(ColorAccent, strconv.Itoa(len(items))).Build()
		g.SameLine()
		Text(ColorText2, "  已选 ").Build()
		g.SameLine()
		Text(ColorAccent, strconv.Itoa(sel)).Build()
		// 第二行：释放
		Text(ColorText2, "释放 ").Build()
		g.SameLine()
		Text(ColorSuccess, FormatSize(total)).Build()
	})
}

// logsView 渲染日志（固定高度、内部滚动、只显示最近 60 条）。
// 固定高度避免日志把侧边栏"分类导航"等上方内容越撑越长；
// 只渲染末尾部分则避免每帧重建 200 个 Text，扫描时界面保持流畅。
func logsView() g.Widget {
	return g.Child().
		Size(-1, 200).
		Border(true).
		Layout(
			g.Custom(func() {
				if len(state.State.Logs) == 0 {
					Text(ColorTextMuted, "(暂无日志)").Build()
					return
				}
				// 只显示最近 60 条
				start := 0
				if n := len(state.State.Logs); n > 60 {
					start = n - 60
				}
				for _, line := range state.State.Logs[start:] {
					c, ok := state.LogLevelColors[line.Level]
					if !ok {
						c = ColorText2
					}
					Text(c, line.Text).Build()
				}
			}),
		)
}

// currentTabItems 返回当前 tab 对应的 ScanItem 列表（若非 ScanItem 型 tab 则返回 nil）。
func currentTabItems() []Cleaner.ScanItem {
	switch state.State.CurrentTab {
	case state.TabSystem:
		return state.State.SystemItems
	case state.TabAppData:
		return state.State.AppDataItems
	case state.TabUser:
		return state.State.UserItems
	case state.TabResidual:
		return state.State.ResidualItems
	case state.TabEmptyDir:
		return state.State.EmptyDirItems
	case state.TabNonC:
		return state.State.NonCItems
	}
	return nil
}

// selectAllRow 根据当前 tab 的扫描状态决定显示什么。
// 已扫描 → "勾选全部 / 取消全选" 两个按钮；未扫描 → 引导文字。
func selectAllRow() g.Widget {
	scanned := !state.State.ScannedAt[state.State.CurrentTab].IsZero()
	if scanned {
		return g.Row(
			g.Button("勾选全部").Size(-1, 30).OnClick(onSelectAll),
			g.Spacing(),
			g.Button("取消全选").Size(-1, 30).OnClick(onUnselectAll),
		)
	}
	return Text(ColorTextMuted, "  请先扫描当前页")
}

// anyTabScanned 是否有任一"可清理"tab 已扫描且结果仍有效。
// 决定动态按钮区显示"扫描垃圾/扫描文件"还是"清理垃圾"。
func anyTabScanned() bool {
	for _, t := range []state.TabID{state.TabSystem, state.TabAppData, state.TabUser, state.TabResidual} {
		if !state.State.ScannedAt[t].IsZero() {
			return true
		}
	}
	return false
}

// dynamicActionArea 渲染侧边栏底部的"动态按钮区"。
// 状态机：
//   - 清理中 → 显示"清理中…"禁用按钮 + 清理进度条
//   - 未扫描 → 显示两个并排按钮"扫描垃圾" / "扫描文件"
//   - 已扫描 → 切换为单个大按钮"清理垃圾"（整行占满，不可被日志挤压）
//   - 扫描中 → 按钮变成"扫描中…"且禁用
func dynamicActionArea() g.Widget {
	// 重复文件 / 空文件夹 tab 走独立的按钮逻辑（扫描/清理各自专用）
	if state.State.CurrentTab == state.TabDupFile {
		return dupActionArea()
	}
	if state.State.CurrentTab == state.TabEmptyDir {
		return emptyDirActionArea()
	}
	if state.State.CurrentTab == state.TabNonC {
		return nonCActionArea()
	}
	// 其他功能 tab：无扫描/清理操作，显示引导文字
	if state.State.CurrentTab == state.TabTools {
		return Text(ColorTextMuted, "  右侧网格为系统小工具，\n  点击按钮执行对应功能")
	}

	scanning := state.State.Scanning
	cleaning := state.State.Cleaning
	scanned := anyTabScanned()

	// 状态 C：清理中 → 显示清理进度条
	if cleaning {
		return g.Column(
			g.Style().
				SetColor(g.StyleColorButton, ColorPanel).
				SetColor(g.StyleColorButtonHovered, ColorPanel).
				SetColor(g.StyleColorButtonActive, ColorPanel).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("清理中…").Size(-1, 40)),
			g.Spacing(),
			g.Custom(func() {
				pct := state.State.CleanProgress
				if pct < 0 {
					pct = 0
				}
				if pct > 1 {
					pct = 1
				}
				overlay := fmt.Sprintf("%d/%d  %s",
					state.State.CleanProcessed, state.State.CleanTotal, state.State.CleanLabel)
				g.ProgressBar(pct).Size(-1, 14).Overlay(overlay).Build()
			}),
		)
	}

	// 状态 B：已扫描或扫描中 → 显示"清理垃圾"按钮
	if scanned || scanning {
		var btn g.Widget
		if scanning {
			// 扫描中：禁用样式（灰背景 + 灰文字）
			btn = g.Style().
				SetColor(g.StyleColorButton, ColorCard).
				SetColor(g.StyleColorButtonHovered, ColorCard).
				SetColor(g.StyleColorButtonActive, ColorCard).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("清理垃圾  ●  扫描中…").Size(-1, 40))
		} else {
			btn = g.Style().
				SetColor(g.StyleColorButton, ColorAccent).
				SetColor(g.StyleColorButtonHovered, ColorAccentH).
				SetColor(g.StyleColorButtonActive, ColorAccentA).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("清理垃圾").Size(-1, 40).OnClick(onCleanAll))
		}
		// 扫描中：在按钮下面再贴一条小进度条
		// 关键：进度 = 已完成 tab 数 / 触发总 tab 数（聚合视图）
		// 不显示具体路径（避免在侧边栏出现"扫描: Chrome GPUCache"这种泄漏到别处的串味）
		if scanning {
			return g.Column(
				btn,
				g.Spacing(),
				g.Custom(func() {
					done, total, currentLabel := sidebarScanProgress()
					var pct float32
					if total > 0 {
						pct = float32(done) / float32(total)
					}
					if pct < 0 {
						pct = 0
					}
					if pct > 1 {
						pct = 1
					}
					overlay := fmt.Sprintf("%d/%d  %s", done, total, currentLabel)
					if total == 0 {
						overlay = "准备中…"
					}
					g.ProgressBar(pct).Size(-1, 12).Overlay(overlay).Build()
				}),
			)
		}
		return g.Column(btn)
	}

	// 状态 A：未扫描 → 两个并排按钮
	return g.Row(
		// 扫描垃圾：扫系统/AppData/残留 三类
		g.Style().
			SetColor(g.StyleColorButton, ColorAccent).
			SetColor(g.StyleColorButtonHovered, ColorAccentH).
			SetColor(g.StyleColorButtonActive, ColorAccentA).
			SetColor(g.StyleColorText, ColorBg).
			To(g.Button("扫描垃圾").Size(-1, 40).OnClick(onScanGarbage)),
		g.Spacing(),
		// 扫描文件：扫用户文件夹（含 Downloads 等）
		g.Style().
			SetColor(g.StyleColorButton, ColorPanel).
			SetColor(g.StyleColorButtonHovered, ColorBorder).
			SetColor(g.StyleColorButtonActive, ColorText2).
			SetColor(g.StyleColorText, ColorText).
			To(g.Button("扫描文件").Size(-1, 40).OnClick(onScanFiles)),
	)
}

// sidebarScanProgress 计算侧边栏进度：所有 tab 里有多少个完成/总共多少。
// currentLabel 是当前"正在跑"的那一个 tab 的标签（如果有）。
func sidebarScanProgress() (done, total int, currentLabel string) {
	inFlight := map[state.TabID]bool{}
	actions.RangeScanning(func(tab state.TabID) bool {
		inFlight[tab] = true
		return true
	})
	total = len(inFlight)
	for tab := range inFlight {
		if state.State.ScanProgressByTab[tab] >= 1 {
			done++
		} else if currentLabel == "" {
			currentLabel = state.State.ScanLabelByTab[tab]
		}
	}
	if total == 0 {
		return 0, 0, ""
	}
	if currentLabel == "" {
		currentLabel = "扫描中…"
	}
	return
}

// onScanGarbage 扫描"垃圾"类：系统垃圾 + AppData + 程序残留。
// 用 RunScans 顺序执行，整体一个进度条，3 段进度拼成 100%。
func onScanGarbage() {
	actions.AppLog(state.LogHighlight, "=== 扫描垃圾（系统+AppData+残留）===")
	actions.RunScans([]state.TabID{state.TabSystem, state.TabAppData, state.TabResidual})
}

// dupActionArea 重复文件 tab 的底部按钮区：
//   - 清理中 → 显示清理进度
//   - 扫描中 → 显示扫描进度
//   - 已扫描且有结果 → "清理重复文件"
//   - 其余 → "扫描重复文件"
func dupActionArea() g.Widget {
	scanned := !state.State.ScannedAt[state.TabDupFile].IsZero()

	if state.State.Cleaning {
		return g.Column(
			g.Style().
				SetColor(g.StyleColorButton, ColorPanel).
				SetColor(g.StyleColorButtonHovered, ColorPanel).
				SetColor(g.StyleColorButtonActive, ColorPanel).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("清理中…").Size(-1, 40)),
			g.Spacing(),
			g.Custom(func() {
				pct := state.State.CleanProgress
				if pct < 0 {
					pct = 0
				}
				if pct > 1 {
					pct = 1
				}
				overlay := fmt.Sprintf("%d/%d  %s",
					state.State.CleanProcessed, state.State.CleanTotal, state.State.CleanLabel)
				g.ProgressBar(pct).Size(-1, 14).Overlay(overlay).Build()
			}),
			g.Spacing(),
			g.Style().
				SetColor(g.StyleColorButton, ColorDanger).
				SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
				SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("取消清理").Size(-1, 28).OnClick(func() {
					actions.CancelCurrentClean()
				})),
		)
	}

	_, dupScanning := actions.IsScanning(state.TabDupFile)
	if dupScanning {
		return g.Column(
			g.Style().
				SetColor(g.StyleColorButton, ColorCard).
				SetColor(g.StyleColorButtonHovered, ColorCard).
				SetColor(g.StyleColorButtonActive, ColorCard).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("扫描重复文件…").Size(-1, 40)),
			g.Spacing(),
			g.Custom(func() {
				pct := state.State.ScanProgressByTab[state.TabDupFile]
				if pct < 0 {
					pct = 0
				}
				if pct > 1 {
					pct = 1
				}
				overlay := fmt.Sprintf("%.0f%%  %s", pct*100, state.State.ScanLabelByTab[state.TabDupFile])
				g.ProgressBar(pct).Size(-1, 12).Overlay(overlay).Build()
			}),
			g.Spacing(),
			g.Style().
				SetColor(g.StyleColorButton, ColorDanger).
				SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
				SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("取消扫描").Size(-1, 28).OnClick(func() {
					actions.CancelDupScan()
				})),
		)
	}

	if scanned && len(state.State.DupItems) > 0 {
		return g.Style().
			SetColor(g.StyleColorButton, ColorAccent).
			SetColor(g.StyleColorButtonHovered, ColorAccentH).
			SetColor(g.StyleColorButtonActive, ColorAccentA).
			SetColor(g.StyleColorText, ColorBg).
			To(g.Button("清理重复文件").Size(-1, 40).OnClick(onCleanAll))
	}

	// 未扫描 / 扫描后无结果：都显示"扫描重复文件"
	return g.Style().
		SetColor(g.StyleColorButton, ColorAccent).
		SetColor(g.StyleColorButtonHovered, ColorAccentH).
		SetColor(g.StyleColorButtonActive, ColorAccentA).
		SetColor(g.StyleColorText, ColorBg).
		To(g.Button("扫描重复文件").Size(-1, 40).OnClick(onScanDupFiles))
}

// onScanDupFiles 全盘扫描重复文件（跳过系统/程序/缓存目录）。
func onScanDupFiles() {
	actions.AppLog(state.LogHighlight, "=== 扫描重复文件 ===")
	actions.RunScans([]state.TabID{state.TabDupFile})
}

// emptyDirActionArea 空文件夹 tab 的底部按钮区：
//   - 清理中 → 清理进度 + 取消清理
//   - 扫描中 → 扫描进度 + 取消扫描
//   - 已扫描且有结果 → "清理空文件夹"
//   - 其余 → "扫描空文件夹"
func emptyDirActionArea() g.Widget {
	scanned := !state.State.ScannedAt[state.TabEmptyDir].IsZero()

	if state.State.Cleaning {
		return g.Column(
			g.Style().
				SetColor(g.StyleColorButton, ColorPanel).
				SetColor(g.StyleColorButtonHovered, ColorPanel).
				SetColor(g.StyleColorButtonActive, ColorPanel).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("清理中…").Size(-1, 40)),
			g.Spacing(),
			g.Custom(func() {
				pct := state.State.CleanProgress
				if pct < 0 {
					pct = 0
				}
				if pct > 1 {
					pct = 1
				}
				overlay := fmt.Sprintf("%d/%d  %s",
					state.State.CleanProcessed, state.State.CleanTotal, state.State.CleanLabel)
				g.ProgressBar(pct).Size(-1, 14).Overlay(overlay).Build()
			}),
			g.Spacing(),
			g.Style().
				SetColor(g.StyleColorButton, ColorDanger).
				SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
				SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("取消清理").Size(-1, 28).OnClick(func() {
					actions.CancelCurrentClean()
				})),
		)
	}

	_, emptyScanning := actions.IsScanning(state.TabEmptyDir)
	if emptyScanning {
		return g.Column(
			g.Style().
				SetColor(g.StyleColorButton, ColorCard).
				SetColor(g.StyleColorButtonHovered, ColorCard).
				SetColor(g.StyleColorButtonActive, ColorCard).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("扫描空文件夹…").Size(-1, 40)),
			g.Spacing(),
			g.Custom(func() {
				pct := state.State.ScanProgressByTab[state.TabEmptyDir]
				if pct < 0 {
					pct = 0
				}
				if pct > 1 {
					pct = 1
				}
				overlay := fmt.Sprintf("%.0f%%  %s", pct*100, state.State.ScanLabelByTab[state.TabEmptyDir])
				g.ProgressBar(pct).Size(-1, 12).Overlay(overlay).Build()
			}),
			g.Spacing(),
			g.Style().
				SetColor(g.StyleColorButton, ColorDanger).
				SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
				SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("取消扫描").Size(-1, 28).OnClick(func() {
					actions.CancelEmptyScan()
				})),
		)
	}

	if scanned && len(state.State.EmptyDirItems) > 0 {
		return g.Style().
			SetColor(g.StyleColorButton, ColorAccent).
			SetColor(g.StyleColorButtonHovered, ColorAccentH).
			SetColor(g.StyleColorButtonActive, ColorAccentA).
			SetColor(g.StyleColorText, ColorBg).
			To(g.Button("清理空文件夹").Size(-1, 40).OnClick(onCleanAll))
	}

	// 未扫描 / 扫描后无结果：都显示"扫描空文件夹"
	return g.Style().
		SetColor(g.StyleColorButton, ColorAccent).
		SetColor(g.StyleColorButtonHovered, ColorAccentH).
		SetColor(g.StyleColorButtonActive, ColorAccentA).
		SetColor(g.StyleColorText, ColorBg).
		To(g.Button("扫描空文件夹").Size(-1, 40).OnClick(onScanEmptyDirs))
}

// nonCActionArea 非C盘清理 tab 的底部按钮区。
func nonCActionArea() g.Widget {
	scanned := !state.State.ScannedAt[state.TabNonC].IsZero()

	if state.State.Cleaning {
		return g.Column(
			g.Style().
				SetColor(g.StyleColorButton, ColorPanel).
				SetColor(g.StyleColorButtonHovered, ColorPanel).
				SetColor(g.StyleColorButtonActive, ColorPanel).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("清理中…").Size(-1, 40)),
			g.Spacing(),
			g.Custom(func() {
				pct := state.State.CleanProgress
				if pct < 0 {
					pct = 0
				}
				if pct > 1 {
					pct = 1
				}
				overlay := fmt.Sprintf("%d/%d  %s",
					state.State.CleanProcessed, state.State.CleanTotal, state.State.CleanLabel)
				g.ProgressBar(pct).Size(-1, 14).Overlay(overlay).Build()
			}),
			g.Spacing(),
			g.Style().
				SetColor(g.StyleColorButton, ColorDanger).
				SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
				SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("取消清理").Size(-1, 28).OnClick(func() {
					actions.CancelCurrentClean()
				})),
		)
	}

	_, noncScanning := actions.IsScanning(state.TabNonC)
	if noncScanning {
		return g.Column(
			g.Style().
				SetColor(g.StyleColorButton, ColorCard).
				SetColor(g.StyleColorButtonHovered, ColorCard).
				SetColor(g.StyleColorButtonActive, ColorCard).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("扫描非C盘…").Size(-1, 40)),
			g.Spacing(),
			g.Custom(func() {
				pct := state.State.ScanProgressByTab[state.TabNonC]
				if pct < 0 {
					pct = 0
				}
				if pct > 1 {
					pct = 1
				}
				overlay := fmt.Sprintf("%.0f%%  %s", pct*100, state.State.ScanLabelByTab[state.TabNonC])
				g.ProgressBar(pct).Size(-1, 12).Overlay(overlay).Build()
			}),
		)
	}

	if scanned && len(state.State.NonCItems) > 0 {
		return g.Style().
			SetColor(g.StyleColorButton, ColorAccent).
			SetColor(g.StyleColorButtonHovered, ColorAccentH).
			SetColor(g.StyleColorButtonActive, ColorAccentA).
			SetColor(g.StyleColorText, ColorBg).
			To(g.Button("清理非C盘垃圾").Size(-1, 40).OnClick(onCleanAll))
	}

	return g.Style().
		SetColor(g.StyleColorButton, ColorAccent).
		SetColor(g.StyleColorButtonHovered, ColorAccentH).
		SetColor(g.StyleColorButtonActive, ColorAccentA).
		SetColor(g.StyleColorText, ColorBg).
		To(g.Button("扫描非C盘").Size(-1, 40).OnClick(onScanNonC))
}

func onScanNonC() {
	roots := state.State.NonCScanRoots
	actions.AppendLog(fmt.Sprintf("=== 扫描非C盘 roots=%v ===", roots))
	actions.RunNonCScan(roots)
}

// onScanEmptyDirs 全盘扫描空文件夹（跳过系统/程序/缓存目录）。
func onScanEmptyDirs() {
	actions.AppendLog("=== 扫描空文件夹（全盘，跳过系统/程序/缓存目录）===")
	actions.RunScans([]state.TabID{state.TabEmptyDir})
}

// onScanFiles 扫描"文件"类：用户文件夹（Downloads / Recent / 缩略图等）。
func onScanFiles() {
	actions.AppendLog("=== 扫描文件（用户文件夹）===")
	actions.RunScans([]state.TabID{state.TabUser})
}

// onCleanAll 是侧边栏"清理垃圾"按钮的处理。
// 严格按用户策略实现：
//   - 扫描时所有可安全清理的项默认 Selected=true（已在各 scanner 里改）
//   - 表格里每个 Checkbox 都直接绑定 &items[i].Selected，用户打勾/取消即修改
//   - 本函数读取 Selected==true 的项，弹"确认删除"对话框
//   - 确认后才真正删除
//
// 之前 onCleanAll 做了"汇总多个 tab"的过度设计，反而把流程搞复杂；
// 简化后：只清当前 tab 的选中项（与表格内"开始清理"按钮行为一致）。
func onCleanAll() {
	actions.AppendLog(fmt.Sprintf("[清理垃圾] 按钮被点击, CurrentTab=%d", state.State.CurrentTab))

	// 按当前 tab 取对应 items 和标签
	var items []Cleaner.ScanItem
	var label string
	switch state.State.CurrentTab {
	case state.TabSystem:
		items = state.State.SystemItems
		label = "系统垃圾"
	case state.TabAppData:
		items = state.State.AppDataItems
		label = "AppData"
	case state.TabUser:
		items = state.State.UserItems
		label = "用户文件夹"
	case state.TabResidual:
		items = state.State.ResidualItems
		label = "程序残留"
	case state.TabEmptyDir:
		items = state.State.EmptyDirItems
		label = "空文件夹清理"
	case state.TabNonC:
		items = state.State.NonCItems
		label = "非C盘清理"
	case state.TabDupFile:
		// 重复文件：走组选择逻辑
		actions.AppendLog("[清理重复文件] 按钮被点击")
		if state.State.ScannedAt[state.TabDupFile].IsZero() {
			actions.AppendLog("请先扫描重复文件")
			return
		}
		actions.RequestCleanDup(state.State.DupItems, "重复文件清理")
		return
	default:
		actions.AppendLog("当前页面无需清理（请切换到扫描型 tab）")
		return
	}

	// 跳过未扫描的 tab
	if state.State.ScannedAt[state.State.CurrentTab].IsZero() {
		actions.AppendLog("请先扫描「" + label + "」后再清理")
		return
	}

	// 收集 Selected==true 的项
	sel := 0
	for i := range items {
		if items[i].Selected {
			sel++
		}
	}
	actions.AppendLog(fmt.Sprintf("[清理垃圾] tab=%s 选中=%d/%d", label, sel, len(items)))

	if sel == 0 {
		// 已扫描但没勾选任何项 → 弹个提示弹窗
		state.State.ConfirmTab = state.State.CurrentTab
		state.State.ConfirmItems = nil
		state.State.ConfirmLabel = label
		state.State.ConfirmSummary = "尚未勾选任何可清理项。\n请先在右侧列表里勾选要清理的项。\n\n提示：扫描完成后所有可安全清理的项已默认勾选。\n      若想清理某项，请保持其勾选状态。"
		state.State.ConfirmOpen = true
		return
	}

	// 弹"确认删除"对话框
	actions.RequestClean(state.State.CurrentTab, items, label)
}

// --- 旧的"扫描全部"保留为内部辅助（可能仍被其他地方引用） ----------------
func onScanAll() {
	actions.AppendLog("=== 扫描全部 ===")
	for _, t := range []state.TabID{state.TabSystem, state.TabAppData, state.TabUser, state.TabResidual} {
		state.State.CurrentTab = t
		actions.RunScan(t)
	}
	actions.AppendLog("=== 扫描完成 ===")
}

func onSelectAll() {
	setAllSelected(true)
}

func onUnselectAll() {
	setAllSelected(false)
}

func setAllSelected(val bool) {
	for i := range state.State.SystemItems {
		if !nonCleanableCategories[state.State.SystemItems[i].Category] {
			state.State.SystemItems[i].Selected = val
		}
	}
	for i := range state.State.AppDataItems {
		if !nonCleanableCategories[state.State.AppDataItems[i].Category] {
			state.State.AppDataItems[i].Selected = val
		}
	}
	for i := range state.State.UserItems {
		state.State.UserItems[i].Selected = val
	}
	for i := range state.State.ResidualItems {
		state.State.ResidualItems[i].Selected = val
	}
	for i := range state.State.DupItems {
		state.State.DupItems[i].Selected = val
	}
	for i := range state.State.EmptyDirItems {
		state.State.EmptyDirItems[i].Selected = val
	}
}
