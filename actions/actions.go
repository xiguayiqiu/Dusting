// Package actions 包含由 UI 触发的全局动作（扫描、清理、日志）。
// 该包独立出来避免 UI 与 Window 包之间形成循环依赖。
package actions

import (
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"Dusting/Window/Cleaner"
	"Dusting/Window/Util"
	"Dusting/state"
)

// scanningTabs 记录当前正在扫描的 tab 集合。
// 每次 RunScans 给某 tab 启动 goroutine 前 Store，完成后 Delete 并检查
// 是否集合为空，为空则关全局 Scanning。
var scanningTabs sync.Map // map[TabID]struct{}

// dupScanCancel 重复文件扫描的取消标志（ScanDuplicateFiles 每步检查）。
var dupScanCancel atomic.Bool

// emptyScanCancel 空文件夹扫描的取消标志。
var emptyScanCancel atomic.Bool

// cleanCancel 当前清理任务的取消标志（Cleaner.CleanItems 每个大项前检查）。
var cleanCancel atomic.Bool

// init 把 Cleaner 后台任务（如深度卸载）的日志注入到 UI 日志区。
func init() {
	Cleaner.LogHook = func(line string) { AppendLog(line) }
}

// CancelDupScan 请求取消正在进行的重复文件扫描。
func CancelDupScan() {
	dupScanCancel.Store(true)
	state.State.ScanLabelByTab[state.TabDupFile] = "正在取消…"
	AppLog(state.LogWarn, "正在取消重复文件扫描…")
}

// CancelEmptyScan 请求取消正在进行的空文件夹扫描。
func CancelEmptyScan() {
	emptyScanCancel.Store(true)
	state.State.ScanLabelByTab[state.TabEmptyDir] = "正在取消…"
	AppLog(state.LogWarn, "正在取消空文件夹扫描…")
}

// CancelCurrentClean 请求取消正在进行的清理（处理完当前项后停止）。
func CancelCurrentClean() {
	cleanCancel.Store(true)
	AppLog(state.LogWarn, "正在取消清理…（处理完当前项后停止）")
}

// IsScanning 询问某 tab 当前是否在扫描。
// UI 用这个判断本 tab 的进度条要不要显示。
func IsScanning(tab state.TabID) (interface{}, bool) {
	return scanningTabs.Load(tab)
}

// RangeScanning 遍历当前所有在扫描的 tab，fn 返回 false 中止。
// UI 用这个聚合计算"X/N 完成了"。
func RangeScanning(fn func(tab state.TabID) bool) {
	scanningTabs.Range(func(k, _ interface{}) bool {
		if t, ok := k.(state.TabID); ok {
			return fn(t)
		}
		return true
	})
}

// clearTabItems 清空指定 tab 的扫描结果
func clearTabItems(tab state.TabID) {
	switch tab {
	case state.TabSystem:
		state.State.SystemItems = nil
	case state.TabAppData:
		state.State.AppDataItems = nil
	case state.TabUser:
		state.State.UserItems = nil
	case state.TabResidual:
		state.State.ResidualItems = nil
	case state.TabUninstall:
		state.State.UninstItems = nil
	case state.TabWindow:
		state.State.WindowItems = nil
	case state.TabDupFile:
		state.State.DupItems = nil
		state.State.DupCleanItems = nil
	case state.TabEmptyDir:
		state.State.EmptyDirItems = nil
	case state.TabNonC:
		state.State.NonCItems = nil
	}
}

// RunScan 根据 tab 异步执行扫描，并把结果写入 state.State。
// 扫描跑在 goroutine 中，通过 ProgressTicker 节流上报进度到 state.State，
// UI 主线程每帧从 state 读最新值并刷新进度条。
//
// 调用方点击"扫描"按钮后会立即看到进度条动起来；同一 tab 重复点击会被忽略。
// 每次调用都会重新扫描，不会使用旧的缓存结果。
func RunScan(tab state.TabID) {
	if state.State.Scanning {
		AppendLog("正在扫描中，请稍候…")
		return
	}
	// 开始扫描前先清空旧结果，让用户明确看到正在重新扫描
	clearTabItems(tab)
	RunScans([]state.TabID{tab})
}

// ReScanCurrentTab 重新扫描当前激活的 tab（用于内容区域的"重新扫描"按钮）
func ReScanCurrentTab() {
	RunScan(state.State.CurrentTab)
}

// RunScans 异步启动每个 tab 自己的扫描 goroutine（**并行**，不是顺序）。
// 关键点：每个 tab 独立的进度条（互不串味），但全局 Scanning 仍是
// 聚合的（任何一个 tab 还在跑就算 true）。
// 这样用户在系统垃圾 tab 里只看到系统垃圾的路径进度；
// 切到 AppData tab 才看到 AppData 的路径进度。
func RunScans(tabs []state.TabID) {
	if len(tabs) == 0 {
		return
	}

	// 先清空所有要扫描的 tab 的旧结果，让用户明确看到正在重新扫描
	for _, tab := range tabs {
		clearTabItems(tab)
	}

	for _, tab := range tabs {
		// 如果该 tab 已经在跑就跳过这一项，其他 tab 继续
		if _, busy := scanningTabs.Load(tab); busy {
			continue
		}
		tabStart := time.Now()
		tabPF := makeTabPF(tab)

		// 该 tab 自己的进度先清 0
		state.State.ScanProgressByTab[tab] = 0
		state.State.ScanLabelByTab[tab] = fmt.Sprintf("开始扫描 %s…", tabName(tab))
		state.State.ScannedAt[tab] = time.Time{} // 扫描中：视为未生效

		scanningTabs.Store(tab, struct{}{})
		state.State.Scanning = true
		go func(tab state.TabID, pf Cleaner.ProgressFunc) {
			// panic 兜底：扫描器内部任何异常都只记录日志并释放扫描标记，
			// 避免直接崩溃闪退（"扫描时闪退"的最常见来源是扫描器 panic）。
			defer func() {
				if r := recover(); r != nil {
					AppLog(state.LogError, "[%s] 扫描发生异常: %v", tabName(tab), r)
					AppLog(state.LogError, "调用栈: %s", string(debug.Stack()))
					state.State.ScanLabelByTab[tab] = fmt.Sprintf("%s 扫描异常", tabName(tab))
					state.State.ScanProgressByTab[tab] = 1
					state.State.ScannedAt[tab] = time.Time{}
					scanningTabs.Delete(tab)
					empty := true
					scanningTabs.Range(func(_, _ interface{}) bool {
						empty = false
						return false
					})
					if empty {
						state.State.Scanning = false
					}
				}
			}()
			runSingleScan(tab, pf)
			// 扫描被用户取消：不写入结果、不标记扫描有效
			canceled := false
			switch tab {
			case state.TabDupFile:
				canceled = dupScanCancel.Load()
				if canceled {
					state.State.DupItems = nil
				}
			case state.TabEmptyDir:
				canceled = emptyScanCancel.Load()
				if canceled {
					state.State.EmptyDirItems = nil
				}
			}
			if canceled {
				AppendLog(fmt.Sprintf("%s扫描已取消 (%d ms)",
					tabName(tab), time.Since(tabStart).Milliseconds()))
				state.State.ScanLabelByTab[tab] = fmt.Sprintf("%s 扫描已取消", tabName(tab))
				state.State.ScanProgressByTab[tab] = 1
			} else {
				AppendLog(fmt.Sprintf("%s 扫描完成 (%d ms)",
					tabName(tab), time.Since(tabStart).Milliseconds()))
				state.State.ScanLabelByTab[tab] = fmt.Sprintf("%s 扫描完成", tabName(tab))
				state.State.ScanProgressByTab[tab] = 1
				state.State.ScannedAt[tab] = time.Now()
			}
			scanningTabs.Delete(tab)
			// 如果没有别的 tab 在跑就关全局 Scanning
			empty := true
			scanningTabs.Range(func(_, _ interface{}) bool {
				empty = false
				return false
			})
			if empty {
				state.State.Scanning = false
			}
			// 收尾强制刷一次 UI，让用户立刻看到该 tab 完成
			_ = tabStart
		}(tab, tabPF)
	}
}

// makeTabPF 包装 ProgressFunc：把回调里的 (pct, msg) 写到该 tab 自己的
// 进度字段里（state.State.ScanProgressByTab / ScanLabelByTab），
// 并通过 throttled ticker 触发 UI 刷新。
func makeTabPF(tab state.TabID) Cleaner.ProgressFunc {
	// 节流 80ms：既流畅又不会把主线程刷爆
	tk := NewProgressTicker(80 * time.Millisecond)
	pf := tk.Fn()
	return func(pct float32, msg string) {
		if pct < 0 {
			pct = 0
		}
		if pct > 1 {
			pct = 1
		}
		// 写到自己 tab 的字段里（互不串味的关键）
		state.State.ScanProgressByTab[tab] = pct
		state.State.ScanLabelByTab[tab] = msg
		pf(pct, msg) // 触发 g.Update()
	}
}

// runSingleScan 执行单个 tab 的实际扫描，结果写回 state.State。
// 把 switch 抽出来方便 RunScan 和 RunScans 共用。
func runSingleScan(tab state.TabID, pf Cleaner.ProgressFunc) {
	now := time.Now()
	switch tab {
	case state.TabSystem:
		items := Cleaner.ScanSystemJunk(pf)
		state.State.SystemItems = items
		AppLog(state.LogSuccess, "系统垃圾 扫描完成 %d 项 (%d ms)", len(items), time.Since(now).Milliseconds())
	case state.TabAppData:
		items := Cleaner.ScanAppData(pf)
		state.State.AppDataItems = items
		AppLog(state.LogSuccess, "AppData 扫描完成 %d 项 (%d ms)", len(items), time.Since(now).Milliseconds())
	case state.TabUser:
		items := Cleaner.ScanUserFolder(pf)
		state.State.UserItems = items
		AppLog(state.LogSuccess, "用户文件夹 扫描完成 %d 项 (%d ms)", len(items), time.Since(now).Milliseconds())
	case state.TabResidual:
		items := Cleaner.ScanResiduals(pf)
		state.State.ResidualItems = items
		AppLog(state.LogSuccess, "程序残留 扫描完成 %d 项 (%d ms)", len(items), time.Since(now).Milliseconds())
	case state.TabUninstall:
		items, err := Cleaner.ScanInstalled(pf)
		if err != nil {
			AppLog(state.LogError, "扫描已安装程序失败: %s", err.Error())
		} else {
			state.State.UninstItems = items
			AppLog(state.LogSuccess, "已安装程序 共 %d 项 (%d ms)", len(items), time.Since(now).Milliseconds())
		}
	case state.TabWindow:
		items := Cleaner.EnumerateWindows(pf)
		state.State.WindowItems = items
		AppLog(state.LogSuccess, "窗口句柄 共 %d 个 (%d ms)", len(items), time.Since(now).Milliseconds())
	case state.TabDupFile:
		// 每次扫描前重置取消标志
		dupScanCancel.Store(false)
		// 扫描用户选择的扫描点（文件夹/盘符）；未选择时默认全盘
		roots := state.State.DupScanRoots
		if len(roots) == 0 {
			roots = Cleaner.DefaultDupRoots()
		}
		items := Cleaner.ScanDuplicateFiles(roots, pf, &dupScanCancel)
		if dupScanCancel.Load() {
			return // 已取消：不写入结果（收尾逻辑里统一处理）
		}
		state.State.DupItems = items
		AppLog(state.LogSuccess, "重复文件 共 %d 组 (%d ms)", len(items), time.Since(now).Milliseconds())
	case state.TabEmptyDir:
		// 每次扫描前重置取消标志
		emptyScanCancel.Store(false)
		roots := state.State.EmptyScanRoots
		if len(roots) == 0 {
			roots = Cleaner.DefaultDupRoots()
		}
		items := Cleaner.ScanEmptyDirs(roots, pf, &emptyScanCancel)
		if emptyScanCancel.Load() {
			return // 已取消：不写入结果
		}
		state.State.EmptyDirItems = items
		AppLog(state.LogSuccess, "空文件夹 共 %d 个 (%d ms)", len(items), time.Since(now).Milliseconds())
	case state.TabNonC:
		roots := state.State.NonCScanRoots
		items := Cleaner.ScanNonC(roots, pf)
		state.State.NonCItems = items
		AppLog(state.LogSuccess, "非C盘清理 共 %d 项 (%d ms)", len(items), time.Since(now).Milliseconds())
	}
}

// RunNonCScan 非C盘专用扫描：在触发时捕获盘符，传递给 goroutine。
func RunNonCScan(roots []string) {
	clearTabItems(state.TabNonC)

	tab := state.TabNonC
	if _, busy := scanningTabs.Load(tab); busy {
		AppendLog("非C盘扫描已在运行中，请稍候…")
		return
	}
	tabPF := makeTabPF(tab)
	state.State.ScanProgressByTab[tab] = 0
	state.State.ScanLabelByTab[tab] = "开始扫描非C盘…"
	state.State.ScannedAt[tab] = time.Time{}
	scanningTabs.Store(tab, struct{}{})
	state.State.Scanning = true

	go func(capturedRoots []string) {
		defer func() {
			if r := recover(); r != nil {
				AppendLog(fmt.Sprintf("[非C盘] 扫描异常: %v", r))
				state.State.ScanLabelByTab[tab] = "非C盘 扫描异常"
				state.State.ScanProgressByTab[tab] = 1
				scanningTabs.Delete(tab)
				empty := true
				scanningTabs.Range(func(_, _ interface{}) bool { empty = false; return false })
				if empty {
					state.State.Scanning = false
				}
			}
		}()
		now := time.Now()
		items := Cleaner.ScanNonC(capturedRoots, tabPF)
		state.State.NonCItems = items
		state.State.ScanLabelByTab[tab] = "非C盘 扫描完成"
		state.State.ScanProgressByTab[tab] = 1
		state.State.ScannedAt[tab] = time.Now()
		AppendLog(fmt.Sprintf("非C盘清理 共 %d 项 (%d ms)", len(items), time.Since(now).Milliseconds()))
		scanningTabs.Delete(tab)
		empty := true
		scanningTabs.Range(func(_, _ interface{}) bool { empty = false; return false })
		if empty {
			state.State.Scanning = false
		}
	}(roots)
}

// tabName 给 UI 显示用的 tab 中文名。
func tabName(tab state.TabID) string {
	switch tab {
	case state.TabSystem:
		return "系统垃圾"
	case state.TabAppData:
		return "AppData"
	case state.TabUser:
		return "用户文件夹"
	case state.TabResidual:
		return "程序残留"
	case state.TabUninstall:
		return "已安装程序"
	case state.TabWindow:
		return "窗口句柄"
	case state.TabDupFile:
		return "重复文件"
	case state.TabEmptyDir:
		return "空文件夹"
	case state.TabNonC:
		return "非C盘清理"
	}
	return "?"
}

// CleanItems 对 items 中 Selected==true 的项执行删除，并写日志。
// 清理完成后清除"涉及的所有 tab"的 ScannedAt（让"开始清理"按钮重新隐藏，提示用户重扫）。
// 注意：此处不自动 RunScan——按"扫描→勾选→清理"的标准流程，清理后必须由用户
// 主动点击"扫描"刷新结果。
//
// 该函数在 goroutine 中异步执行清理，并通过 state.Cleaning / CleanProgress /
// CleanLabel 上报进度，让 UI 显示进度条，避免界面看起来"卡死"。
func CleanItems(tab state.TabID, items []Cleaner.ScanItem, label string) {
	AppendLog(fmt.Sprintf("[CleanItems] 开始清理 [%s]，共收到 %d 项", label, len(items)))

	// 先统计并记录选中情况
	selCount := 0
	for _, it := range items {
		if it.Selected {
			selCount++
		}
	}
	AppendLog(fmt.Sprintf("[CleanItems] 选中 %d 项准备清理", selCount))

	if selCount == 0 {
		AppendLog("[CleanItems] 没有选中任何项，跳过清理")
		state.State.ScannedAt[tab] = time.Time{}
		return
	}

	// 设置清理状态（UI 显示进度条）
	state.State.Cleaning = true
	state.State.CleanProgress = 0
	state.State.CleanTotal = selCount
	state.State.CleanProcessed = 0
	state.State.CleanLabel = fmt.Sprintf("开始清理 %s…", label)
	// 每次清理前重置取消标志
	cleanCancel.Store(false)

	go func() {
		defer func() {
			state.State.Cleaning = false
			state.State.CleanProgress = 1
			state.State.CleanLabel = "清理完成"
		}()

		// 清理取消回调：当前只对"重复文件清理"开放取消入口
		var cancelFn func() bool
		if tab == state.TabDupFile {
			cancelFn = func() bool { return cleanCancel.Load() }
		}

		deleted, failed, freed, results := Cleaner.CleanItems(items, func(itemIdx, totalItems, fileProcessed, fileTotal int, currentPath string) {
			// 计算综合进度：大项占 70%，子文件占 30%
			base := float32(0)
			if totalItems > 0 {
				base = float32(itemIdx) / float32(totalItems)
			}
			sub := float32(0)
			if fileTotal > 0 {
				sub = float32(fileProcessed) / float32(fileTotal)
			}
			progress := base + sub*(1.0/float32(totalItems))

			// 节流：进度变化超过 0.5% 才更新，避免频繁写 state
			if progress-state.State.CleanProgress >= 0.005 || fileProcessed == fileTotal {
				state.State.CleanProgress = progress
				state.State.CleanProcessed = itemIdx + 1
				// 路径过长只显示末尾部分
				name := currentPath
				if len(name) > 60 {
					name = "…" + name[len(name)-60:]
				}
				state.State.CleanLabel = fmt.Sprintf("[%d/%d] %s", itemIdx+1, totalItems, name)
			}
		}, cancelFn)

		// 记录详细结果
		AppLog(state.LogHighlight, "[%s] 清理完成 删除=%d 失败=%d 释放=%s",
			label, deleted, failed, Util.FormatSize(freed))

		for _, r := range results {
			if r.Success {
				AppLog(state.LogSuccess, "  ✓ 已删除: %s", r.Path)
			} else if r.Skipped {
				AppLog(state.LogWarn, "  ⊘ 已跳过: %s (%v)", r.Path, r.Err)
			} else {
				AppLog(state.LogError, "  ✗ 删除失败: %s (错误: %v)", r.Path, r.Err)
			}
		}

		// 标记涉及的所有 tab 的扫描结果已失效。
		// 走 Category 字段反查该 item 属于哪个 tab（按 ID 集合），
		// 但 Category 在不同 tab 之间可能重复；最稳妥的是按 item 的 ID
		// 在每个 tab 的结果数组里查找匹配，凡有匹配的 tab 都置为失效。
		deletedIDs := make(map[string]struct{}, len(items))
		for _, it := range items {
			if it.Selected {
				deletedIDs[it.ID] = struct{}{}
			}
		}
		invalidateTabsWithIDs(deletedIDs)
		// 入参的 tab 兜底也清一次（即使上面没匹配上，确保主 tab 失效）
		state.State.ScannedAt[tab] = time.Time{}
	}()
}

// invalidateTabsWithIDs 把"包含任意 deletedID"的 tab 标记为失效。
// 这样汇总多 tab 清理后，所有涉及的 tab 都会被重置。
func invalidateTabsWithIDs(deletedIDs map[string]struct{}) {
	if len(deletedIDs) == 0 {
		return
	}
	tabBuckets := []struct {
		tab   state.TabID
		items []Cleaner.ScanItem
	}{
		{state.TabSystem, state.State.SystemItems},
		{state.TabAppData, state.State.AppDataItems},
		{state.TabUser, state.State.UserItems},
		{state.TabResidual, state.State.ResidualItems},
		{state.TabEmptyDir, state.State.EmptyDirItems},
		{state.TabNonC, state.State.NonCItems},
	}
	for _, b := range tabBuckets {
		for _, it := range b.items {
			if _, ok := deletedIDs[it.ID]; ok {
				state.State.ScannedAt[b.tab] = time.Time{}
				break
			}
		}
	}
}

// RequestClean 准备一次清理操作（不立即执行），由 UI 弹出确认对话框。
// 用户点击确认后再调用 RunConfirmedClean。
func RequestClean(tab state.TabID, items []Cleaner.ScanItem, label string) {
	sel := 0
	var total int64
	for _, it := range items {
		if it.Selected {
			sel++
			total += it.Size
		}
	}
	if sel == 0 {
		AppendLog(fmt.Sprintf("[%s] 取消清理：未勾选任何项", label))
		// 即便没勾选也弹个空对话框，提示用户去勾选
		state.State.ConfirmTab = tab
		state.State.ConfirmItems = nil
		state.State.ConfirmLabel = label
		state.State.ConfirmSummary = "尚未勾选任何可清理项。\n请先在右侧列表里勾选要清理的项，或点击「全选」。"
		state.State.ConfirmOpen = true
		return
	}
	state.State.ConfirmTab = tab
	state.State.ConfirmItems = items
	state.State.ConfirmLabel = label
	state.State.ConfirmSummary = fmt.Sprintf("确认删除 %d 项，预计释放 %s？\n该操作不可撤销。",
		sel, Util.FormatSize(total))
	state.State.ConfirmOpen = true
}

// RequestCleanMulti 是 RequestClean 的多 tab 汇总版本：
// items 是 caller 已经聚合好的待清理项（来自多个 tab 的 Selected 项）。
// 用于侧边栏"清理垃圾"按钮一次清多 tab 的场景。
func RequestCleanMulti(tab state.TabID, items []Cleaner.ScanItem, label string) {
	if len(items) == 0 {
		AppendLog(fmt.Sprintf("[%s] 取消清理：未勾选任何项", label))
		state.State.ConfirmTab = tab
		state.State.ConfirmItems = nil
		state.State.ConfirmLabel = label
		state.State.ConfirmSummary = "尚未勾选任何可清理项。\n请先在右侧列表里勾选要清理的项，或点击「全选」。"
		state.State.ConfirmOpen = true
		return
	}
	var total int64
	for _, it := range items {
		total += it.Size
	}
	state.State.ConfirmTab = tab
	state.State.ConfirmItems = items
	state.State.ConfirmLabel = label
	state.State.ConfirmSummary = fmt.Sprintf("确认删除 %d 项，预计释放 %s？\n该操作不可撤销。",
		len(items), Util.FormatSize(total))
	state.State.ConfirmOpen = true
}

// RequestCleanDup 准备一次重复文件清理（不立即执行），由 UI 弹出确认对话框。
// 勾选的每组保留第一份，其余副本全部删除。
func RequestCleanDup(groups []Cleaner.DupGroup, label string) {
	var flat []Cleaner.ScanItem
	var waste int64
	sel := 0
	for i := range groups {
		g := &groups[i]
		if !g.Selected {
			continue
		}
		sel++
		waste += g.WasteBytes
		for _, p := range g.DupPaths {
			flat = append(flat, Cleaner.ScanItem{
				ID:       g.ID + "-" + p,
				Category: "重复文件",
				Name:     g.Name,
				Path:     p,
				Size:     g.Size,
				Selected: true,
				IsDir:    false,
				Note:     fmt.Sprintf("组内共 %d 份，保留 %s", g.FileCount, g.KeepPath),
			})
		}
	}
	if sel == 0 {
		AppendLog(fmt.Sprintf("[%s] 取消清理：未勾选任何重复组", label))
		state.State.ConfirmTab = state.TabDupFile
		state.State.ConfirmItems = nil
		state.State.ConfirmLabel = label
		state.State.ConfirmSummary = "尚未勾选任何重复文件组。\n请先在右侧列表里勾选要删除的重复组（每组保留一份）。"
		state.State.ConfirmOpen = true
		return
	}
	state.State.DupCleanItems = flat
	state.State.ConfirmTab = state.TabDupFile
	state.State.ConfirmItems = flat
	state.State.ConfirmLabel = label
	state.State.ConfirmSummary = fmt.Sprintf("确认删除 %d 个重复文件（共 %d 组），预计释放 %s？\n每组只保留主要位置（桌面/文档优先）的一份，其余副本全部删除。\n该操作不可撤销。",
		len(flat), sel, Util.FormatSize(waste))
	state.State.ConfirmOpen = true
}

// RunConfirmedClean 执行由 RequestClean 设置的清理，并重置确认状态。
func RunConfirmedClean() {
	AppendLog("[RunConfirmedClean] 被调用")

	// 清理中禁止重复触发
	if state.State.Cleaning {
		AppendLog("[RunConfirmedClean] 清理正在进行中，忽略重复请求")
		state.State.ConfirmOpen = false
		state.State.ConfirmItems = nil
		return
	}

	tab := state.State.ConfirmTab
	label := state.State.ConfirmLabel

	// 关键：直接从 state 获取当前 tab 的最新 items，而不是使用之前保存的
	// 这样可以确保我们读取到的是最新的选中状态
	var items []Cleaner.ScanItem
	switch tab {
	case state.TabSystem:
		items = state.State.SystemItems
	case state.TabAppData:
		items = state.State.AppDataItems
	case state.TabUser:
		items = state.State.UserItems
	case state.TabResidual:
		items = state.State.ResidualItems
	case state.TabDupFile:
		items = state.State.DupCleanItems
	case state.TabEmptyDir:
		items = state.State.EmptyDirItems
	case state.TabNonC:
		items = state.State.NonCItems
	default:
		AppendLog(fmt.Sprintf("[RunConfirmedClean] 未知 tab %d，取消清理", tab))
		state.State.ConfirmOpen = false
		state.State.ConfirmItems = nil
		return
	}

	AppendLog(fmt.Sprintf("[RunConfirmedClean] tab=%d, label=%s, len(items)=%d", tab, label, len(items)))

	// 打印每个 item 的 Selected 状态
	for i, it := range items {
		AppendLog(fmt.Sprintf("[RunConfirmedClean] items[%d]: Selected=%v, Path=%s", i, it.Selected, it.Path))
	}

	state.State.ConfirmOpen = false
	state.State.ConfirmItems = nil

	if len(items) == 0 {
		AppendLog("[RunConfirmedClean] items 为空，返回")
		return
	}

	CleanItems(tab, items, label)
}

// CancelConfirmedClean 取消确认弹窗。
func CancelConfirmedClean() {
	state.State.ConfirmOpen = false
	state.State.ConfirmItems = nil
}

// AppLog 写入一条彩色日志，超过 200 条时丢弃最早。
func AppLog(level state.LogLevel, format string, args ...interface{}) {
	ts := time.Now().Format("15:04:05")
	text := "[" + ts + "] " + fmt.Sprintf(format, args...)
	state.State.Logs = append(state.State.Logs, state.LogLine{Text: text, Level: level})
	if len(state.State.Logs) > 200 {
		state.State.Logs = state.State.Logs[len(state.State.Logs)-200:]
	}
}

// AppendLog 向后兼容的纯文本日志（默认 Info 级别）。
func AppendLog(line string) {
	AppLog(state.LogInfo, "%s", line)
}
