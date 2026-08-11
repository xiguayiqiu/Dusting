// Package UI 内容面板。
package UI

import (
	"fmt"
	"image/color"
	"os"
	"path/filepath"
	"strings"

	g "github.com/AllenDang/giu"

	"Dusting/Window/Cleaner"
	"Dusting/Window/Util"
	"Dusting/actions"
	"Dusting/state"
)

// ContentView 根据 state.State.CurrentTab 渲染对应的内容面板。
// 整体是一个 g.Column（不套任何 Card/g.Child），
// 配合 SplitLayout 右侧子区域——整窗 = 2 层（左 + 右）。
func ContentView() g.Widget {
	switch state.State.CurrentTab {
	case state.TabSystem:
		return scanTabView("系统垃圾", state.TabSystem,
			"系统垃圾",
			"⚠ 将永久删除所选项，建议先关闭其他程序")
	case state.TabAppData:
		return scanTabView("AppData专项", state.TabAppData,
			"AppData专项",
			"僵尸目录默认不勾选；缓存项仅在白名单内自动勾选，建议先滚动浏览")
	case state.TabUser:
		return scanTabView("用户文件夹", state.TabUser,
			"用户文件夹",
			"Downloads 默认不勾选，请确认无重要文件")
	case state.TabResidual:
		return scanTabView("程序残留", state.TabResidual,
			"程序残留",
			"残留目录可能为已卸载程序的配置，请谨慎选择")
	case state.TabUninstall:
		return uninstallView()
	case state.TabWindow:
		return windowView()
	case state.TabDupFile:
		return dupFileView()
	case state.TabEmptyDir:
		return emptyDirView()
	case state.TabNonC:
		return nonCView()
	case state.TabTools:
		return toolsView()
	}
	return g.Column(Text(ColorTextMuted, "未知页面"))
}

// toolsView 渲染"其他功能"页：网格布局，每个格子一个功能按钮。
// 鼠标悬停按钮显示使用提示；点击执行对应系统功能。
func toolsView() g.Widget {
	// 首次进入时读取工具状态（注册表读取一次并缓存，避免每帧 IO）
	if !state.State.ToolsInited {
		state.State.ToolsInited = true
		state.State.HibernateEnabled = Cleaner.IsHibernateEnabled()
		state.State.UltimateActive = Cleaner.IsUltimatePerformanceActive()
		if v, ok := Cleaner.GetExplorerAdvanced("ShowSecondsInSystemClock"); ok {
			state.State.ShowSecondsOnClock = v == 1
		}
		if v, ok := Cleaner.GetExplorerAdvanced("HideFileExt"); ok {
			state.State.ShowFileExt = v == 0 // HideFileExt=1 表示隐藏扩展名
		}
		if v, ok := Cleaner.GetExplorerAdvanced("Hidden"); ok {
			state.State.ShowHiddenFiles = v == 1 // Hidden=1 表示显示隐藏文件
		}
		state.State.FastStartupOn = Cleaner.IsFastStartupEnabled()
		state.State.GodModeCreated = Cleaner.HasGodModeFolder()
		if v, ok := Cleaner.GetHKCUDword(Cleaner.DesktopSettingsKey, "AutoEndTasks"); ok {
			state.State.AutoEndTasks = v == 1
		}
		if v, ok := Cleaner.GetHKCUDword(Cleaner.DesktopSettingsKey, "MenuShowDelay"); ok {
			state.State.MenuDelayFast = v == 0
		}
		state.State.ClassicMenu = Cleaner.IsWin11ClassicContextMenu()
		state.State.AeroLiteThemeOn = Cleaner.IsAeroLiteThemeEnabled()
		state.State.LatencySensitiveOn = Cleaner.IsLatencySensitiveEnabled()
		state.State.ShortcutArrowHidden = Cleaner.IsShortcutArrowHidden()
		state.State.RTCUTC = Cleaner.IsRTCUTCEnabled()
	}

	// 功能 1：休眠文件开关（hiberfil.sys）
	hibernateLabel := "休眠文件：已关闭"
	if state.State.HibernateEnabled {
		hibernateLabel = "休眠文件：已开启"
	}
	hibernateBtn := toolButton(hibernateLabel, "仅适合从不需要休眠的笔记本用户",
		state.State.HibernateEnabled, func() {
			next := !state.State.HibernateEnabled
			if err := Cleaner.SetHibernateEnabled(next); err != nil {
				actions.AppendLog("休眠文件设置失败: " + err.Error())
				return
			}
			state.State.HibernateEnabled = next
			if next {
				actions.AppendLog("已开启休眠文件 (hiberfil.sys)")
			} else {
				actions.AppendLog("已关闭休眠文件，释放磁盘空间 (hiberfil.sys 已删除)")
			}
		})

	// 功能 2：开启卓越性能电源计划
	ultimateLabel := "卓越性能：未启用"
	if state.State.UltimateActive {
		ultimateLabel = "卓越性能：已启用"
	}
	ultimateBtn := toolButton(ultimateLabel, "启用 Windows 隐藏的卓越性能电源计划，\n适合高性能台式机/工作站，耗电会略微增加",
		state.State.UltimateActive, func() {
			if state.State.UltimateActive {
				actions.AppendLog("当前已是「卓越性能」电源计划")
				return
			}
			if err := Cleaner.EnableUltimatePerformance(); err != nil {
				actions.AppendLog("开启卓越性能失败: " + err.Error())
				return
			}
			state.State.UltimateActive = true
			actions.AppendLog("已启用并切换为「卓越性能」电源计划")
		})

	// 功能 3：刷新 DNS 缓存
	dnsBtn := toolButton("刷新 DNS 缓存", "ipconfig /flushdns\n域名解析失败、网页打不开时使用",
		false, func() {
			runTool("刷新 DNS 缓存", func() error {
				return Cleaner.RunSystemCommand("ipconfig", "/flushdns")
			})
		})
	// 功能 4：刷新图标缓存
	iconBtn := toolButton("刷新图标缓存", "图标显示异常（黑块/空白）时\n重建系统图标缓存",
		false, func() {
			runTool("刷新图标缓存", func() error {
				return Cleaner.RunSystemCommand("ie4uinit.exe", "-show")
			})
		})
	// 功能 5：重置商店缓存
	storeBtn := toolButton("重置商店缓存", "Microsoft Store 无法下载/打不开时\n重置其缓存（会短暂打开商店窗口）",
		false, func() {
			runTool("重置商店缓存", func() error {
				return Cleaner.RunSystemCommand("wsreset.exe")
			})
		})
	// 功能 6：创建还原点（打开 Windows 自带的系统属性面板）
	restoreBtn := toolButton("创建还原点", "打开 Windows 系统属性面板\n在\"系统保护\"标签中可创建/管理还原点",
		false, func() {
			runTool("创建还原点", func() error {
				return Cleaner.RunSystemCommand("cmd", "/c", "start", "", "sysdm.cpl")
			})
		})

	// 功能 7~12：打开 Windows 自带的管理/工具窗口
	// 统一用 cmd /c start 通过 ShellExecute 打开，兼容 exe / msc / URI。
	openTools := []struct{ label, tip, target string }{
		{"磁盘清理", "打开 Windows 自带磁盘清理工具\n清理系统盘垃圾文件", "cleanmgr.exe"},
		{"系统信息", "查看硬件与系统组件详细信息", "msinfo32.exe"},
		{"设备管理器", "查看/更新硬件驱动", "devmgmt.msc"},
		{"磁盘管理", "磁盘分区与卷管理", "diskmgmt.msc"},
		{"启动项管理", "管理开机启动项与服务 (msconfig)", "msconfig.exe"},
		{"屏幕键盘", "系统自带屏幕键盘\n适合触屏或键盘故障时使用", "osk.exe"},
		{"事件查看器", "查看系统/应用事件日志", "eventvwr.msc"},
		{"服务管理", "管理 Windows 服务", "services.msc"},
		{"任务计划程序", "管理计划任务", "taskschd.msc"},
		{"注册表编辑器", "编辑注册表（请谨慎操作）", "regedit.exe"},
		{"字符映射表", "插入特殊符号/生僻字", "charmap.exe"},
		{"ClearType 调谐器", "优化屏幕字体显示清晰度", "cttune.exe"},
		{"经典控制面板", "打开传统控制面板", "control.exe"},
		// --- Win7~Win11 自带隐藏功能 ---
		{"远程桌面连接", "远程连接其他电脑", "mstsc.exe"},
		{"资源监视器", "实时查看 CPU/内存/磁盘/网络占用", "resmon.exe"},
		{"性能监视器", "系统性能与计数器分析", "perfmon.msc"},
		{"步骤记录器", "记录操作步骤生成图文报告\n（Win7 起自带）", "psr.exe"},
		{"数学输入面板", "手写数学公式识别输入\n（Win7/Win8 自带，Win10 起移除）", "mip.exe"},
		{"放大镜", "屏幕放大镜（无障碍工具）\nWin7 起系统自带", "magnify.exe"},
		{"存储感知", "自动清理磁盘空间的设置页\n（Win10 起）", "ms-settings:storagesense"},
		{"Windows 功能", "启用/关闭 Windows 功能\n（沙盒/Hyper-V/WSL 等）", "optionalfeatures.exe"},
		{"电源选项", "电源计划设置（控制面板隐藏入口）", "powercfg.cpl"},
		{"组策略", "组策略编辑器\n（仅专业版/企业版）", "gpedit.msc"},
		{"内存诊断", "Windows 内存诊断\n（执行后需重启）", "mdsched.exe"},
		{"疑难解答", "Windows 疑难解答设置\n（Win10 起）", "ms-settings:troubleshoot"},
		// --- 更多 Win10/11 隐藏设置页 ---
		{"剪贴板历史", "剪贴板历史记录设置\n（Win+V 使用，Win10 起）", "ms-settings:clipboard"},
		{"专注助手", "免打扰设置（游戏/演示/专注时\n自动屏蔽通知）", "ms-settings:focus"},
		{"附近共享", "与附近电脑无线共享文件\n（Win10 起）", "ms-settings:nearshare"},
		{"登录选项", "Windows Hello / PIN / 动态锁等", "ms-settings:signinoptions"},
		{"可靠度监视器", "系统稳定性历史图表\n（崩溃/蓝屏/驱动故障）", "perfmon /rel"},
		{"备份设置", "文件历史记录 / 备份设置", "ms-settings:backup"},
		{"重置此电脑", "重装/重置系统（保留或清除文件）", "ms-settings:recovery"},
		{"Windows 更新", "Windows 更新设置页", "ms-settings:windowsupdate"},
		// --- CLSID 特殊文件夹（Shell 隐藏入口）---
		{"上帝模式入口", "直接打开上帝模式窗口\n聚合全部控制面板项", "shell:::{ED7BA470-8E54-465E-825C-99712043E01C}"},
		{"打印机与扫描仪", "打印机/扫描仪管理（CLSID 入口）", "shell:::{2227a280-3aea-1069-a2de-08002b30309d}"},
	}
	openBtns := make([]g.Widget, 0, len(openTools))
	for _, t := range openTools {
		t := t
		openBtns = append(openBtns, toolButton(t.label, t.tip, false, func() {
			runTool(t.label, func() error {
				return Cleaner.RunSystemCommand("cmd", "/c", "start", "", t.target)
			})
		}))
	}

	// 功能 13~18：Windows 自带隐藏功能
	// 13~15：资源管理器高级选项开关（HKCU，写注册表即生效，部分需重启资源管理器）
	explorerToggles := []struct {
		label, tip, reg string
		onVal, offVal   uint32
		statePtr        *bool
	}{
		{"任务栏显示秒", "任务栏时钟显示秒数\n需重启资源管理器生效",
			"ShowSecondsInSystemClock", 1, 0, &state.State.ShowSecondsOnClock},
		{"显示文件扩展名", "资源管理器中显示文件扩展名",
			"HideFileExt", 0, 1, &state.State.ShowFileExt},
		{"显示隐藏文件", "资源管理器中显示隐藏文件",
			"Hidden", 1, 2, &state.State.ShowHiddenFiles},
	}
	toggleBtns := make([]g.Widget, 0, len(explorerToggles))
	for _, t := range explorerToggles {
		t := t
		toggleBtns = append(toggleBtns, toolButton(t.label, t.tip, *t.statePtr, func() {
			next := !*t.statePtr
			val := t.offVal
			if next {
				val = t.onVal
			}
			if err := Cleaner.SetExplorerAdvanced(t.reg, val); err != nil {
				actions.AppendLog(t.label + " 设置失败: " + err.Error())
				return
			}
			*t.statePtr = next
			if next {
				actions.AppendLog(t.label + " 已开启")
			} else {
				actions.AppendLog(t.label + " 已关闭")
			}
		}))
	}
	// 16：快速启动（HKLM，需管理员）
	fastBtn := toolButton("快速启动", "启用快速启动（冷开机更快）\n需管理员权限，修改后重启生效",
		state.State.FastStartupOn, func() {
			next := !state.State.FastStartupOn
			if err := Cleaner.SetFastStartup(next); err != nil {
				actions.AppendLog("快速启动设置失败: " + err.Error())
				return
			}
			state.State.FastStartupOn = next
			if next {
				actions.AppendLog("快速启动 已开启")
			} else {
				actions.AppendLog("快速启动 已关闭")
			}
		})
	// 17：上帝模式（桌面创建聚合全部控制面板项的文件夹）
	godBtn := toolButton("上帝模式", "在桌面创建上帝模式文件夹\n聚合显示全部控制面板/设置项",
		state.State.GodModeCreated, func() {
			if state.State.GodModeCreated {
				actions.AppendLog("桌面上帝模式文件夹已存在")
				return
			}
			runTool("上帝模式", func() error {
				p, err := Cleaner.CreateGodModeFolder()
				if err != nil {
					return err
				}
				state.State.GodModeCreated = true
				return actions.OpenInExplorer(filepath.Dir(p))
			})
		})
	// 18：电池健康报告（生成 HTML 并打开，仅笔记本适用）
	batteryBtn := toolButton("电池健康报告", "生成电池健康报告 HTML 并打开\n仅适用于笔记本",
		false, func() {
			runTool("电池健康报告", func() error {
				p, err := Cleaner.GenerateBatteryReport()
				if err != nil {
					return err
				}
				return actions.OpenInExplorer(p)
			})
		})

	// 功能 19~28：更多 Windows 自带隐藏功能
	// 19：自动结束无响应的程序（HKCU Control Panel\Desktop）
	autoEndBtn := toolButton("自动结束无响应", "程序无响应时自动结束而不询问\n（AutoEndTasks）",
		state.State.AutoEndTasks, func() {
			next := !state.State.AutoEndTasks
			v := uint32(0)
			if next {
				v = 1
			}
			if err := Cleaner.SetHKCUDword(Cleaner.DesktopSettingsKey, "AutoEndTasks", v); err != nil {
				actions.AppendLog("自动结束无响应 设置失败: " + err.Error())
				return
			}
			state.State.AutoEndTasks = next
			if next {
				actions.AppendLog("自动结束无响应的程序 已开启")
			} else {
				actions.AppendLog("自动结束无响应的程序 已关闭")
			}
		})
	// 20：菜单显示延迟优化（0ms，响应更快）
	menuDelayBtn := toolButton("菜单显示加速", "菜单弹出延迟设为 0ms（响应更快）\n关闭时恢复默认 400ms",
		state.State.MenuDelayFast, func() {
			next := !state.State.MenuDelayFast
			v := uint32(400)
			if next {
				v = 0
			}
			if err := Cleaner.SetHKCUDword(Cleaner.DesktopSettingsKey, "MenuShowDelay", v); err != nil {
				actions.AppendLog("菜单显示加速 设置失败: " + err.Error())
				return
			}
			state.State.MenuDelayFast = next
			if next {
				actions.AppendLog("菜单显示延迟已设为 0ms")
			} else {
				actions.AppendLog("菜单显示延迟已恢复默认 (400ms)")
			}
		})
	// 21：Win11 经典右键菜单（需重启资源管理器）
	classicMenuBtn := toolButton("经典右键菜单", "Win11 恢复经典右键菜单\n需重启资源管理器生效",
		state.State.ClassicMenu, func() {
			next := !state.State.ClassicMenu
			if err := Cleaner.SetWin11ClassicContextMenu(next); err != nil {
				actions.AppendLog("经典右键菜单 设置失败: " + err.Error())
				return
			}
			state.State.ClassicMenu = next
			if next {
				actions.AppendLog("经典右键菜单 已开启（重启资源管理器后生效）")
			} else {
				actions.AppendLog("经典右键菜单 已关闭（重启资源管理器后生效）")
			}
		})
	// 22：Aero Lite 精简主题（Win10 隐藏主题）
	aeroBtn := toolButton("Aero Lite 主题", "启用 Win10 隐藏的精简主题\n（需管理员，到\"个性化→主题\"应用）",
		state.State.AeroLiteThemeOn, func() {
			next := !state.State.AeroLiteThemeOn
			if err := Cleaner.SetAeroLiteTheme(next); err != nil {
				actions.AppendLog("Aero Lite 主题 设置失败: " + err.Error())
				return
			}
			state.State.AeroLiteThemeOn = next
			if next {
				actions.AppendLog("Aero Lite 主题 已启用（到\"个性化→主题\"中应用）")
			} else {
				actions.AppendLog("Aero Lite 主题 已关闭")
			}
		})
	// 23：延迟检测优化（LatencySensitive，需管理员，重启后生效）
	latencyBtn := toolButton("延迟检测优化", "启用 LatencySensitive 系统优化\n提升稳定性（需管理员，重启后生效）",
		state.State.LatencySensitiveOn, func() {
			next := !state.State.LatencySensitiveOn
			if err := Cleaner.SetLatencySensitive(next); err != nil {
				actions.AppendLog("延迟检测优化 设置失败: " + err.Error())
				return
			}
			state.State.LatencySensitiveOn = next
			if next {
				actions.AppendLog("延迟检测优化 已开启（重启后生效）")
			} else {
				actions.AppendLog("延迟检测优化 已关闭（重启后生效）")
			}
		})
	// 24：隐藏/恢复快捷方式右下角的小箭头（Shell Icons 覆盖图标，需管理员）
	arrowBtn := toolButton("隐藏快捷方式箭头", "隐藏所有快捷方式右下角的小箭头\n（需管理员，生效需重启资源管理器；再次点击恢复）\n重启资源管理器后完全生效，如果任务栏消失了最好的方法是重启电脑",
		state.State.ShortcutArrowHidden, func() {
			next := !state.State.ShortcutArrowHidden
			if err := Cleaner.SetShortcutArrowHidden(next); err != nil {
				actions.AppendLog("隐藏快捷方式箭头 设置失败: " + err.Error())
				return
			}
			state.State.ShortcutArrowHidden = next
			// 刷新图标缓存，加快生效
			go func() { _ = Cleaner.RunSystemCommand("ie4uinit.exe", "-show") }()
			if next {
				actions.AppendLog("已隐藏快捷方式箭头（重启资源管理器后完全生效）")
			} else {
				actions.AppendLog("已恢复快捷方式箭头（重启资源管理器后完全生效）")
			}
		})
	// 25：修复 Linux/Windows 双系统时间错乱（硬件时钟按 UTC 解释）
	rtcBtn := toolButton("双系统时间修复", "修复 Linux/Windows 双系统切换后的时间错乱\n（Windows 将硬件时钟按 UTC 解释，与 Linux 一致；\n需管理员，重启 Windows 生效；再次点击恢复默认）",
		state.State.RTCUTC, func() {
			next := !state.State.RTCUTC
			if err := Cleaner.SetRTCUTC(next); err != nil {
				actions.AppendLog("双系统时间修复 设置失败: " + err.Error())
				return
			}
			state.State.RTCUTC = next
			if next {
				actions.AppendLog("已启用硬件时钟 UTC（重启 Windows 后生效，时间不再错乱）")
			} else {
				actions.AppendLog("已恢复硬件时钟为本地时间（重启 Windows 后生效）")
			}
		})

	// 分类布局：每个分类一个标题 + 4 列网格，避免按钮过多眼花
	return g.Column(
		Text(ColorAccent, "其他功能"),
		g.Spacing(),
		Text(ColorText2, "点击下方功能按钮执行，鼠标悬停可查看说明"),
		g.Spacing(),
		g.Separator(),
		g.Spacing(),

		SectionHeader("电源与性能"),
		toolsGrid(hibernateBtn, ultimateBtn, fastBtn, latencyBtn, aeroBtn, batteryBtn),
		g.Spacing(),

		SectionHeader("资源管理器"),
		toolsGrid(toggleBtns[0], toggleBtns[1], toggleBtns[2], classicMenuBtn, menuDelayBtn, iconBtn, openBtns[12], arrowBtn),
		g.Spacing(),

		SectionHeader("网络与连接"),
		toolsGrid(dnsBtn, openBtns[13], openBtns[27], openBtns[34]),
		g.Spacing(),

		SectionHeader("清理与存储"),
		toolsGrid(openBtns[0], openBtns[19], storeBtn, restoreBtn, autoEndBtn, openBtns[31], openBtns[30]),
		g.Spacing(),

		SectionHeader("系统管理"),
		toolsGrid(openBtns[1], openBtns[2], openBtns[3], openBtns[4], openBtns[6], openBtns[7], openBtns[8],
			openBtns[9], openBtns[15], openBtns[14], openBtns[29], openBtns[20], openBtns[22]),
		g.Spacing(),

		SectionHeader("系统设置"),
		toolsGrid(openBtns[21], openBtns[28], openBtns[26], openBtns[25], openBtns[32], openBtns[24],
			openBtns[33], godBtn, openBtns[23], rtcBtn),
		g.Spacing(),

		SectionHeader("辅助与工具"),
		toolsGrid(openBtns[5], openBtns[18], openBtns[10], openBtns[17], openBtns[11], openBtns[16]),
		g.Spacing(),

		Text(ColorTextMuted, "提示：系统级功能需要管理员权限"),
	)
}

// tableFlagsHideHeaders 对应 imgui ImGuiTableFlags_HideHeaders，
// 隐藏空表头，避免多个分类表格出现重复表头。
const tableFlagsHideHeaders g.TableFlags = 0x400

// toolsGrid 把一组工具按钮排成 4 列网格（不足 4 个补空 cell），
// 按钮在单元格内自适应拉伸均分列宽，无留白。
func toolsGrid(btns ...g.Widget) g.Widget {
	rows := make([]*g.TableRowWidget, 0, (len(btns)+3)/4)
	for i := 0; i < len(btns); i += 4 {
		row := make([]g.Widget, 0, 4)
		for j := 0; j < 4; j++ {
			if i+j < len(btns) {
				row = append(row, btns[i+j])
			} else {
				row = append(row, g.Custom(func() {}))
			}
		}
		rows = append(rows, g.TableRow(row...))
	}
	return g.Table().
		Flags(g.TableFlagsSizingStretchProp|g.TableFlagsRowBg|g.TableFlagsNoBordersInBody|tableFlagsHideHeaders).
		Columns(
			g.TableColumn("").InnerWidthOrWeight(1),
			g.TableColumn("").InnerWidthOrWeight(1),
			g.TableColumn("").InnerWidthOrWeight(1),
			g.TableColumn("").InnerWidthOrWeight(1),
		).
		Rows(rows...)
}

// runTool 在后台 goroutine 执行一次性系统小工具，结果写入日志区，
// 避免 wsreset / 还原点等耗时的命令阻塞界面。
func runTool(name string, fn func() error) {
	actions.AppendLog("开始执行: " + name)
	go func() {
		if err := fn(); err != nil {
			actions.AppendLog(name + " 执行失败: " + err.Error())
		} else {
			actions.AppendLog(name + " 执行完成")
		}
	}()
}

// toolButton 生成网格中的一个功能按钮：自适应拉伸宽度 + 悬停提示 + 点击回调。
// 宽度用 -1 让同行按钮均分整行宽度（4 列布局无留白、随窗口自适应）。
// active 控制视觉状态：开启/启用 = 绿色强调，关闭/停用 = 卡片底色。
func toolButton(label, tip string, active bool, onClick func()) g.Widget {
	var btn g.Widget = g.Button(label).Size(-1, 72).OnClick(onClick)
	if active {
		btn = g.Style().
			SetColor(g.StyleColorButton, ColorSuccess).
			SetColor(g.StyleColorButtonHovered, color.RGBA{90, 210, 130, 255}).
			SetColor(g.StyleColorButtonActive, color.RGBA{60, 180, 100, 255}).
			SetColor(g.StyleColorText, ColorBg).
			To(btn)
	} else {
		btn = g.Style().
			SetColor(g.StyleColorButton, ColorCard).
			SetColor(g.StyleColorButtonHovered, ColorBorder).
			SetColor(g.StyleColorButtonActive, ColorText2).
			SetColor(g.StyleColorText, ColorText).
			To(btn)
	}
	// Tooltip 包在 g.Custom 中渲染，避免被布局当作 noop
	return g.Custom(func() {
		btn.Build()
		g.Tooltip(tip).Build()
	})
}

// getTabItems 根据 tab ID 返回对应的 ScanItem 切片（直接引用 state 中的数据）
func getTabItems(tab state.TabID) []Cleaner.ScanItem {
	switch tab {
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

// setTabItems 更新指定 tab 的 items 切片
func setTabItems(tab state.TabID, items []Cleaner.ScanItem) {
	switch tab {
	case state.TabSystem:
		state.State.SystemItems = items
	case state.TabAppData:
		state.State.AppDataItems = items
	case state.TabUser:
		state.State.UserItems = items
	case state.TabResidual:
		state.State.ResidualItems = items
	case state.TabEmptyDir:
		state.State.EmptyDirItems = items
	case state.TabNonC:
		state.State.NonCItems = items
	}
}

// --- 共用片段 ---------------------------------------------------------------

// tooltippedCell 把一个 widget 包装在 g.Custom 里，并在其后追加一个 Tooltip。
// 注意：TableRow 把 TooltipWidget / ContextMenu / PopupModal 视为 noop（不调用
// imgui.TableNextColumn），导致 cell 内容渲染在"上一列"里、整张表错位。
// 解法：把 label + tooltip 整个塞进 g.Custom，对 TableRow 来说就只是一个普通 cell。
func tooltippedCell(w g.Widget, tip string) g.Widget {
	if tip == "" {
		return w
	}
	return g.Custom(func() {
		w.Build()
		g.Tooltip(tip).Build()
	})
}

// itemNameCell 渲染表格中的"名称"单元格：带颜色 + 鼠标悬停显示 Note 提示。
func itemNameCell(name string, nameColor color.RGBA, note string) g.Widget {
	return tooltippedCell(Text(nameColor, name), note)
}

// pathCell 渲染"路径"单元格：颜色弱化，悬停显示完整路径。
// 只在路径真的过长（>150 字符）时才截断，避免短路径被莫名截掉。
func pathCell(path string) g.Widget {
	short := path
	if len(short) > 150 {
		short = short[:70] + "…" + short[len(short)-70:]
	}
	return tooltippedCell(Text(ColorTextMuted, short), path)
}

// itemActionCell 渲染"操作"单元格：打开目录 + 复制路径 两个小按钮。
// 文件项打开所在文件夹；目录项直接打开目录。
func itemActionCell(path string) g.Widget {
	openPath := path
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		openPath = filepath.Dir(path)
	}
	return g.Row(
		g.Button("打开").Size(-1, 24).OnClick(func() {
			if err := actions.OpenInExplorer(openPath); err != nil {
				actions.AppendLog("打开失败: " + err.Error())
			}
		}),
		g.Spacing(),
		g.Button("复制").Size(-1, 24).OnClick(func() {
			if err := actions.CopyToClipboard(path); err != nil {
				actions.AppendLog("复制失败: " + err.Error())
			} else {
				actions.AppendLog("已复制路径: " + path)
			}
		}),
	)
}

func scanStatusLabel(tab state.TabID) g.Widget {
	return g.Custom(func() {
		if state.State.Scanning {
			Text(ColorWarning, "● 扫描中…").Build()
		} else if msg := state.State.ScanLabelByTab[tab]; msg != "" {
			Text(ColorText2, msg).Build()
		} else {
			Text(ColorTextMuted, "就绪").Build()
		}
	})
}

// scanProgressBar 渲染扫描进度条（仅在该 tab 正在扫描时显示）。
// 关键：每个 tab 读自己的 ScanProgressByTab[tab] / ScanLabelByTab[tab]，
// 切到系统垃圾 tab 就只看到系统垃圾的路径，绝不会显示 AppData 的路径。
// tab 由调用方通过 tabID 传入（scanTabView 当前 tab）。
func scanProgressBar(tabID state.TabID) g.Widget {
	return g.Custom(func() {
		// 如果本 tab 不在扫描，就不显示（即使其他 tab 在扫也不显示）
		_, scanning := scanningTabsNow(tabID)
		if !scanning {
			return
		}
		pct := state.State.ScanProgressByTab[tabID]
		if pct < 0 {
			pct = 0
		}
		if pct > 1 {
			pct = 1
		}
		// overlay 文本：百分比 + 当前步骤
		msg := state.State.ScanLabelByTab[tabID]
		if msg == "" {
			msg = "扫描中…"
		}
		overlay := fmt.Sprintf("%.0f%%  %s", pct*100, msg)
		// 用 -1 让宽度由父布局自动填充（g.Auto = -1）
		g.ProgressBar(pct).Size(-1, 16).Overlay(overlay).Build()
	})
}

// scanningTabsNow 简单包装：通过读 state.State.ScanProgressByTab[tab] > 0
// 或 state.State.ScanLabelByTab[tab] 非空 判断该 tab 是否正在扫描。
// 注意：如果 tab 没在 ScannedAt 集合里但 progress 也不为 0，说明还在跑。
func scanningTabsNow(tab state.TabID) (interface{}, bool) {
	// 用 sync.Map 里的存在性更准（RunScans 启动/完成时 Store/Delete）
	return actions.IsScanning(tab)
}

func scanResultSummary(tab state.TabID) g.Widget {
	items := getTabItems(tab)
	sel := 0
	total := int64(0)
	for _, it := range items {
		if it.Selected {
			sel++
			total += it.Size
		}
	}
	return g.Custom(func() {
		Text(ColorText2, "项数 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", len(items))).Build()
		g.SameLine()
		Text(ColorText2, "  已选 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", sel)).Build()
		g.SameLine()
		Text(ColorText2, "  预计释放 ").Build()
		g.SameLine()
		Text(ColorSuccess, Util.FormatSize(total)).Build()
	})
}

// nonCleanableCategories 不可清理的目录分类（仅信息展示，不允许勾选删除）。
var nonCleanableCategories = map[string]bool{
	"受保护目录": true,
	"已安装程序": true,
	"便携版应用": true,
	"运行中应用": true,
}

// zombieCategories 可勾选的僵尸/残留类目录（"全选僵尸"按钮的作用范围）。
var zombieCategories = map[string]bool{
	"僵尸目录·确认": true,
	"僵尸目录":    true,
	"可能残留":    true,
}

// isZombieCat 判断分类是否属于确认的僵尸目录（"全选僵尸"按钮的作用范围）。
// 注意：不含"可能残留"——那是 <30 天仍有活动的目录，程序可能仍在使用。
func isZombieCat(cat string) bool {
	return cat == "僵尸目录·确认" || cat == "僵尸目录"
}

// itemsTable 渲染指定 tab 的扫描结果表格。
// 关键：直接从 state 获取 items，确保 Checkbox 绑定到原始数据。
// 对于不可清理的分类，不显示复选框（用"—"占位）。
func itemsTable(tab state.TabID) g.Widget {
	items := getTabItems(tab)
	if len(items) == 0 {
		return Text(ColorTextMuted, "(列表为空，请先点击「扫描」)")
	}
	rows := make([]*g.TableRowWidget, 0, len(items))
	for i := range items {
		i := i // 关键：创建循环变量的本地副本，避免闭包问题
		nameColor := color.RGBA{235, 238, 245, 255}
		switch items[i].Category {
		case "回收站":
			nameColor = ColorDanger
		case "更新残留":
			nameColor = ColorWarning
		case "僵尸目录·确认":
			nameColor = ColorDanger
		case "僵尸目录":
			nameColor = color.RGBA{185, 165, 110, 255}
		case "可能残留":
			nameColor = color.RGBA{200, 155, 90, 255}
		case "便携版应用", "运行中应用":
			nameColor = color.RGBA{140, 160, 185, 255}
		case "已安装程序":
			nameColor = color.RGBA{120, 130, 145, 255}
		case "受保护目录":
			nameColor = color.RGBA{100, 105, 115, 255}
		case "动态发现", "残留":
			nameColor = ColorText2
		case "动态发现·谨慎":
			nameColor = ColorWarning
		}
		itemPtr := &items[i]

		// 不可清理的项：不显示复选框，用 "—" 占位
		var checkWidget g.Widget
		if nonCleanableCategories[items[i].Category] {
			checkWidget = Text(ColorTextMuted, "—")
		} else {
			checkWidget = g.Checkbox("", &itemPtr.Selected)
		}

		rows = append(rows, g.TableRow(
			checkWidget,
			itemNameCell(itemPtr.Name, nameColor, itemPtr.Note),
			Text(ColorText2, itemPtr.Category),
			Text(ColorBySize(itemPtr.Size), FormatSize(itemPtr.Size)),
			pathCell(itemPtr.Path),
			itemActionCell(itemPtr.Path),
		))
	}
	return g.Table().
		Flags(modernTableFlags).
		Columns(
			g.TableColumn("✓").InnerWidthOrWeight(0.5),
			g.TableColumn("名称").InnerWidthOrWeight(5),
			g.TableColumn("分类").InnerWidthOrWeight(2),
			g.TableColumn("大小").InnerWidthOrWeight(1.8),
			// 路径列权重最大（6），自适应时优先吃剩余空间
			g.TableColumn("路径").InnerWidthOrWeight(6),
			g.TableColumn("操作").InnerWidthOrWeight(2.5),
		).
		Rows(rows...)
}

// --- 4 个"扫描型"tab：标题 + 扫描按钮 + 统计 + 表格 + 清理按钮 ----------------

func scanTabView(title string, tab state.TabID, logTag, warning string) g.Widget {
	// 每次渲染时直接从 state 获取最新 items（关键！避免切片副本问题）
	items := getTabItems(tab)

	// 是否已扫描且结果仍有效（用于控制"开始清理"按钮的显示）
	scanned := !state.State.ScannedAt[tab].IsZero()
	scanning := state.State.Scanning

	// 底部行：未扫描/已清理时给引导；扫描完成后才显示"开始清理"
	var bottomRow g.Widget
	if state.State.Cleaning {
		// 清理中：禁用清理按钮，显示当前清理进度
		bottomRow = g.Row(
			g.Style().
				SetColor(g.StyleColorButton, ColorCard).
				SetColor(g.StyleColorButtonHovered, ColorCard).
				SetColor(g.StyleColorButtonActive, ColorCard).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("清理中…").Size(-1, 34)),
			g.Spacing(),
			Text(ColorTextMuted, state.State.CleanLabel),
		)
	} else if scanning {
		// 扫描中：禁用清理按钮
		bottomRow = g.Row(
			g.Style().
				SetColor(g.StyleColorButton, ColorCard).
				SetColor(g.StyleColorButtonHovered, ColorCard).
				SetColor(g.StyleColorButtonActive, ColorCard).
				SetColor(g.StyleColorText, ColorTextMuted).
				To(g.Button("开始清理").Size(-1, 34)),
			g.Spacing(),
			Text(ColorTextMuted, "扫描中，请稍候…"),
		)
	} else if !scanned {
		// 引导用户：流程 = 侧边栏扫描 → 勾选 → 开始清理
		bottomRow = g.Row(
			Text(ColorTextMuted, "→ 请先在左侧点击「扫描垃圾」或「扫描文件」"),
		)
	} else if len(items) == 0 {
		bottomRow = g.Row(
			Text(ColorTextMuted, "本次扫描未发现可清理项。"),
		)
	} else {
		bottomRow = g.Row(
			PrimaryButton("开始清理", func() {
				// 点击时再从 state 取一次最新数据
				currentItems := getTabItems(tab)
				actions.RequestClean(tab, currentItems, logTag)
			}),
			g.Spacing(),
			Text(ColorTextMuted, warning),
		)
	}

	// 顶部动作行：全选/反选（扫描完成后才显示）
	var selectRow g.Widget
	if scanned && len(items) > 0 {
		selectRow = g.Row(
			g.Button("全选").Size(70, 26).OnClick(func() {
				currentItems := getTabItems(tab)
				for i := range currentItems {
					if !nonCleanableCategories[currentItems[i].Category] {
						currentItems[i].Selected = true
					}
				}
			}),
			g.Spacing(),
			g.Button("全选僵尸").Size(90, 26).OnClick(func() {
				currentItems := getTabItems(tab)
				for i := range currentItems {
					if !nonCleanableCategories[currentItems[i].Category] {
						currentItems[i].Selected = isZombieCat(currentItems[i].Category)
					}
				}
			}),
			g.Spacing(),
			g.Button("全选空文件夹").Size(110, 26).OnClick(func() {
				currentItems := getTabItems(tab)
				for i := range currentItems {
					if !nonCleanableCategories[currentItems[i].Category] && currentItems[i].IsDir && currentItems[i].Size == 0 {
						currentItems[i].Selected = true
					} else if !nonCleanableCategories[currentItems[i].Category] && !isZombieCat(currentItems[i].Category) {
						currentItems[i].Selected = false
					}
				}
			}),
			g.Spacing(),
			g.Button("反选").Size(70, 26).OnClick(func() {
				currentItems := getTabItems(tab)
				for i := range currentItems {
					if !nonCleanableCategories[currentItems[i].Category] {
						currentItems[i].Selected = !currentItems[i].Selected
					}
				}
			}),
			g.Spacing(),
			g.Button("全不选").Size(80, 26).OnClick(func() {
				currentItems := getTabItems(tab)
				for i := range currentItems {
					if !nonCleanableCategories[currentItems[i].Category] {
						currentItems[i].Selected = false
					}
				}
			}),
		)
	} else {
		selectRow = g.Custom(func() {})
	}

	return g.Column(
		// 顶行：标题 + 重新扫描按钮 + 状态
		g.Row(
			Text(ColorAccent, title),
			g.Spacing(),
			// 重新扫描按钮：始终显示，扫描中禁用
			func() g.Widget {
				if scanning {
					return g.Style().
						SetColor(g.StyleColorButton, ColorCard).
						SetColor(g.StyleColorButtonHovered, ColorCard).
						SetColor(g.StyleColorButtonActive, ColorCard).
						SetColor(g.StyleColorText, ColorTextMuted).
						To(g.Button("↻ 重新扫描").Size(110, 28))
				}
				return g.Button("↻ 重新扫描").Size(110, 28).OnClick(func() {
					actions.ReScanCurrentTab()
				})
			}(),
			g.Spacing(),
			scanStatusLabel(tab),
		),
		g.Spacing(),
		// 进度条：仅本 tab 扫描中显示（互不串味）
		scanProgressBar(tab),
		// 统计
		scanResultSummary(tab),
		g.Spacing(),
		// 全选/反选
		selectRow,
		g.Spacing(),
		// 表格
		itemsTable(tab),
		g.Spacing(),
		// 底部：清理按钮 / 引导文案
		bottomRow,
	)
}

// ConfirmModal 渲染删除确认弹窗。需要在主 loop 里调用。
// 当 ConfirmItems 为 nil 时，弹窗是"提示"模式（不能"确认删除"，只能"知道了"）。
func ConfirmModal() g.Widget {
	return g.Custom(func() {
		if !state.State.ConfirmOpen {
			return
		}

		title := "确认清理 - " + state.State.ConfirmLabel
		isEmpty := state.State.ConfirmItems == nil

		// OpenPopup 必须在每一帧都调用以保持弹窗打开
		g.OpenPopup(title)

		g.PopupModal(title).
			Flags(g.WindowFlagsAlwaysAutoResize).
			Layout(
				Text(ColorText, state.State.ConfirmSummary),
				g.Spacing(),

				// 使用 g.Child 创建可滚动区域：通过 Size 设置固定高度，内容超出自动滚动
				g.Child().
					Size(500, 280). // 宽 500px，高 280px
					Border(false).
					Layout(
						g.Custom(func() {
							if isEmpty {
								return
							}
							items := state.State.ConfirmItems
							for i := range items {
								if !items[i].Selected {
									continue
								}
								Text(ColorText2, "  - "+items[i].Name+"  "+Util.FormatSize(items[i].Size)).Build()
							}
						}),
					),
				g.Spacing(),

				// 按钮区域：确认删除 + 取消，并排
				g.Custom(func() {
					if isEmpty {
						// 提示模式：单个"知道了"按钮
						g.Style().
							SetColor(g.StyleColorButton, ColorAccent).
							SetColor(g.StyleColorButtonHovered, ColorAccentH).
							SetColor(g.StyleColorButtonActive, ColorAccentA).
							SetColor(g.StyleColorText, ColorBg).
							To(g.Button("知道了").Size(120, 34).OnClick(func() {
								actions.CancelConfirmedClean()
							})).Build()
					} else {
						// 确认模式：确认删除 + 取消，并排
						g.Style().
							SetColor(g.StyleColorButton, ColorDanger).
							SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
							SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
							SetColor(g.StyleColorText, ColorBg).
							To(g.Button("确认删除").Size(120, 34).OnClick(func() {
								actions.AppendLog("[ConfirmModal] 点击确认删除，开始执行清理")
								actions.RunConfirmedClean()
							})).Build()
						g.SameLine()
						g.Button("取消").Size(120, 34).OnClick(func() {
							actions.CancelConfirmedClean()
						}).Build()
					}
				}),
			).Build()
	})
}

// --- 卸载 / 句柄 tab（无 ScanItem 结构） -----------------------------------

// exeFromUninstall 试图从 UninstallString 或 InstallLocation 抠出 .exe 路径。
// 例：`"C:\Program Files\Foo\unins000.exe" /S` → `"C:\Program Files\Foo\unins000.exe"`
func exeFromUninstall(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	// 去掉可能的引号
	if strings.HasPrefix(s, `"`) {
		end := strings.Index(s[1:], `"`)
		if end > 0 {
			return s[1 : end+1]
		}
	}
	// 取第一个空格前的部分
	if idx := strings.IndexAny(s, " \t"); idx > 0 {
		return s[:idx]
	}
	// 兜底：直接返回
	return s
}

// uninstNameColor 根据"发布者"判断名称颜色：已知大厂→主色，空/可疑→警告色
func uninstNameColor(publisher string) color.RGBA {
	p := strings.ToLower(publisher)
	if p == "" {
		return ColorWarning // 未知发布者标黄
	}
	// 已知可信发布者（不全列，按需扩展）
	known := []string{
		"microsoft", "google", "adobe", "apple", "intel", "nvidia", "amd",
		"oracle", "ibm", "mozilla", "github", "jetbrains", "tencent", "alibaba",
		"baidu", "bytedance", "kaspersky", "eset", "avast", "avg",
		"realtek", "qualcomm", "logitech", "razer", "corsair", "asus",
		"msi", "lenovo", "dell", "hp", "samsung", "huawei", "xiaomi",
	}
	for _, k := range known {
		if strings.Contains(p, k) {
			return ColorText // 主文本色
		}
	}
	return ColorText2 // 普通次文本
}

// uninstCategories 程序卸载页的分类下拉选项（与 state.UninstCatIndex 对应）。
var uninstCategories = []string{"全部", "用户安装应用", "系统组件", "微软商店", "无卸载程序"}

// uninstTypeLabel 卸载方式中文标签。
var uninstTypeLabel = map[string]string{
	"exe/unins": "自带卸载",
	"msi":       "MSI 安装",
	"exe":       "EXE 安装",
	"appx":      "商店应用",
	"":          "—",
}

// uninstTypeColor 卸载方式对应颜色。
func uninstTypeColor(t string) color.RGBA {
	switch t {
	case "exe/unins":
		return ColorSuccess // 绿色：自带卸载程序
	case "msi":
		return ColorAccent // 青色：MSI
	case "appx":
		return ColorText2 // 灰色：商店
	default:
		return ColorTextMuted
	}
}

// filterUninst 根据 state.UninstFilter 过滤程序列表（不区分大小写、子串匹配）。
// 同时按 state.UninstCatIndex 分类过滤。
func filterUninst(rows []Cleaner.UninstEntry) []Cleaner.UninstEntry {
	cat := int(state.State.UninstCatIndex)
	q := strings.ToLower(state.State.UninstFilter)
	out := make([]Cleaner.UninstEntry, 0, len(rows))
	for _, r := range rows {
		if cat >= 1 && cat < len(uninstCategories) {
			if r.Category != uninstCategories[cat] {
				continue
			}
		}
		if q != "" &&
			!strings.Contains(strings.ToLower(r.Name), q) &&
			!strings.Contains(strings.ToLower(r.Publisher), q) {
			continue
		}
		out = append(out, r)
	}
	return out
}

func uninstallView() g.Widget {
	all := state.State.UninstItems
	rows := filterUninst(all)

	// 顶部：标题 + 重新扫描按钮 + Geek 推荐 + 分类下拉 + 过滤 + 状态
	header := g.Row(
		Text(ColorAccent, "程序卸载"),
		g.Spacing(),
		// Geek Uninstaller 推荐按钮（悬停提示）
		g.Custom(func() {
			g.Button("Geek").Size(55, 28).OnClick(func() {
				if err := actions.OpenURL("https://geekuninstaller.com/download"); err != nil {
					actions.AppendLog("打开 Geek 链接失败: " + err.Error())
				}
			}).Build()
			g.Tooltip("这是一个免费好用的程序卸载工具，卸载更加干净！\n免费版本已经足够使用！").Build()
		}),
		g.Spacing(),
		// 重新扫描按钮
		func() g.Widget {
			if state.State.Scanning {
				return g.Style().
					SetColor(g.StyleColorButton, ColorCard).
					SetColor(g.StyleColorButtonHovered, ColorCard).
					SetColor(g.StyleColorButtonActive, ColorCard).
					SetColor(g.StyleColorText, ColorTextMuted).
					To(g.Button("↻ 刷新").Size(100, 28))
			}
			return g.Button("↻ 刷新").Size(100, 28).OnClick(func() {
				actions.RunScan(state.TabUninstall)
			})
		}(),
		g.Spacing(),
		// 扫描分类下拉：全部 / 用户安装应用 / 系统组件 / 微软商店
		func() g.Widget {
			if state.State.UninstCatIndex < 0 || int(state.State.UninstCatIndex) >= len(uninstCategories) {
				state.State.UninstCatIndex = 0
			}
			return g.Combo("##uninstCat",
				uninstCategories[state.State.UninstCatIndex],
				uninstCategories, &state.State.UninstCatIndex)
		}(),
		g.Spacing(),
		Text(ColorText2, "过滤 "),
		g.InputText(&state.State.UninstFilter).
			Hint("名称/发布者").Size(200).OnChange(func() {}),
		g.Spacing(),
		scanStatusLabel(state.TabUninstall),
	)
	summary := g.Custom(func() {
		Text(ColorText2, "显示 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", len(rows))).Build()
		g.SameLine()
		Text(ColorText2, " / ").Build()
		g.SameLine()
		Text(ColorText2, fmt.Sprintf("%d", len(all))).Build()
		g.SameLine()
		Text(ColorTextMuted, " 项").Build()
	})

	if len(all) == 0 {
		return g.Column(
			header,
			g.Spacing(),
			Text(ColorTextMuted, "(列表为空)"),
		)
	}
	if len(rows) == 0 {
		return g.Column(
			header,
			g.Spacing(),
			summary,
			g.Spacing(),
			Text(ColorTextMuted, "(没有匹配的程序)"),
		)
	}

	tableRows := make([]*g.TableRowWidget, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		size := ""
		if r.EstimatedSizeKB > 0 {
			size = Util.FormatSize(r.EstimatedSizeKB * 1024)
		}
		rr := r
		loc := r.InstallLocation
		if len(loc) > 60 {
			loc = loc[:27] + "…" + loc[len(loc)-30:]
		}
		date := r.InstallDate
		if date == "" {
			date = "-"
		}
		tableRows = append(tableRows, g.TableRow(
			// 名称列（颜色按是否"非可信发布者"区分）
			g.Row(
				Text(uninstNameColor(rr.Publisher), rr.Name),
			),
			Text(ColorText2, rr.Publisher),
			Text(ColorTextMuted, rr.Version),
			// 卸载方式：绿色=自带卸载 / 青色=MSI / 灰色=其他
			tooltippedCell(
				Text(uninstTypeColor(rr.UninstallType), uninstTypeLabel[rr.UninstallType]),
				"卸载方式："+uninstTypeLabel[rr.UninstallType],
			),
			Text(ColorBySize(rr.EstimatedSizeKB*1024), size),
			Text(ColorTextMuted, date),
			tooltippedCell(Text(ColorTextMuted, loc), rr.InstallLocation),
			// 操作列：3 个按钮固定宽度，避免 -1 扩展导致按钮被挤压看不见
			g.Row(
				DangerButton("卸载", func() {
					if err := Cleaner.RunUninstall(*rr); err != nil {
						actions.AppendLog("卸载失败: " + err.Error())
					} else {
						actions.AppendLog("已启动卸载: " + rr.Name)
					}
				}, 50),
				g.Spacing(),
				g.Button("目录").Size(55, 24).OnClick(func() {
					dir := Cleaner.ResolveInstallDir(*rr)
					if dir == "" {
						actions.AppendLog("无安装位置: " + rr.Name)
						return
					}
					if err := actions.OpenInExplorer(dir); err != nil {
						actions.AppendLog("打开目录失败: " + err.Error())
					}
				}),
				g.Spacing(),
				g.Button("复制").Size(55, 24).OnClick(func() {
					if rr.UninstallString == "" {
						actions.AppendLog("无卸载命令: " + rr.Name)
						return
					}
					if err := actions.CopyToClipboard(rr.UninstallString); err != nil {
						actions.AppendLog("复制失败: " + err.Error())
					} else {
						actions.AppendLog("已复制卸载命令: " + rr.Name)
					}
				}),
			),
		))
	}
	return g.Column(
		header,
		g.Spacing(),
		scanProgressBar(state.TabUninstall),
		summary,
		g.Spacing(),
		g.Table().
			Flags(modernTableFlags).
			Columns(
				g.TableColumn("名称").InnerWidthOrWeight(5),
				g.TableColumn("发布者").InnerWidthOrWeight(2.5),
				g.TableColumn("版本").InnerWidthOrWeight(1.2),
				g.TableColumn("方式").InnerWidthOrWeight(1),
				g.TableColumn("大小").InnerWidthOrWeight(1.5),
				g.TableColumn("安装日期").InnerWidthOrWeight(1.2),
				// 安装位置权重最大
				g.TableColumn("安装位置").InnerWidthOrWeight(5),
				// 操作列：卸载/目录/复制 三个固定宽度按钮，权重给足避免挤压
				g.TableColumn("操作").InnerWidthOrWeight(4.5),
			).
			Rows(tableRows...),
	)
}

func windowView() g.Widget {
	all := state.State.WindowItems
	rows := filterWindows(all)

	header := g.Row(
		Text(ColorAccent, "窗口句柄"),
		g.Spacing(),
		// 鼠标追踪按钮：切换追踪模式（自定义光标 + 点击选中窗口）
		func() g.Widget {
			if state.State.MouseTracking {
				// 追踪中：红色高亮按钮，点击停止
				return g.Style().
					SetColor(g.StyleColorButton, ColorDanger).
					SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
					SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
					SetColor(g.StyleColorText, ColorBg).
					To(g.Button("● 鼠标追踪中…").Size(130, 28).OnClick(func() {
						actions.StopMouseTracking()
					}))
			}
			return g.Style().
				SetColor(g.StyleColorButton, ColorAccent).
				SetColor(g.StyleColorButtonHovered, ColorAccentH).
				SetColor(g.StyleColorButtonActive, ColorAccentA).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("鼠标追踪").Size(100, 28).OnClick(func() {
					actions.StartMouseTracking()
				}))
		}(),
		g.Spacing(),
		// 重新扫描按钮
		func() g.Widget {
			if state.State.Scanning {
				return g.Style().
					SetColor(g.StyleColorButton, ColorCard).
					SetColor(g.StyleColorButtonHovered, ColorCard).
					SetColor(g.StyleColorButtonActive, ColorCard).
					SetColor(g.StyleColorText, ColorTextMuted).
					To(g.Button("↻ 刷新").Size(100, 28))
			}
			return g.Button("↻ 刷新").Size(100, 28).OnClick(func() {
				actions.RunScan(state.TabWindow)
			})
		}(),
		g.Spacing(),
		Text(ColorText2, "过滤 "),
		g.InputText(&state.State.WindowFilter).
			Hint("标题/类名/PID").Size(200).OnChange(func() {}),
		g.Spacing(),
		Text(ColorTextMuted, "显示所有可见/有标题的顶层窗口"),
	)
	summary := g.Custom(func() {
		Text(ColorText2, "显示 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", len(rows))).Build()
		g.SameLine()
		Text(ColorText2, " / ").Build()
		g.SameLine()
		Text(ColorText2, fmt.Sprintf("%d", len(all))).Build()
		g.SameLine()
		Text(ColorTextMuted, " 个").Build()
	})

	// 鼠标追踪面板：追踪中或已选中时显示
	trackPanel := mouseTrackPanel()

	if len(all) == 0 {
		return g.Column(
			header,
			g.Spacing(),
			trackPanel,
			g.Spacing(),
			Text(ColorTextMuted, "(列表为空)"),
		)
	}
	if len(rows) == 0 {
		return g.Column(
			header,
			g.Spacing(),
			trackPanel,
			g.Spacing(),
			summary,
			g.Spacing(),
			Text(ColorTextMuted, "(没有匹配的窗口)"),
		)
	}

	tableRows := make([]*g.TableRowWidget, 0, len(rows))
	for i := range rows {
		w := &rows[i]
		ww := w
		visibleColor := ColorTextMuted
		visibleText := "否"
		if w.Visible {
			visibleColor = ColorSuccess
			visibleText = "是"
		}
		title := w.Title
		if title == "" {
			title = "(无标题)"
		}
		tableRows = append(tableRows, g.TableRow(
			Text(ColorAccent, fmt.Sprintf("0x%X", w.HWND)),
			Text(ColorText2, fmt.Sprintf("%d", w.PID)),
			Text(visibleColor, visibleText),
			Text(ColorText, title),
			Text(ColorTextMuted, w.Class),
			// 操作列：置顶 / 复制句柄 / 关闭窗口（均分宽度）
			g.Row(
				g.Button("置顶").Size(-1, 24).OnClick(func() {
					if Cleaner.ForegroundWindow(ww.HWND) {
						actions.AppendLog(fmt.Sprintf("已置顶 0x%X %s", ww.HWND, ww.Title))
					}
				}),
				g.Spacing(),
				g.Button("复制").Size(-1, 24).OnClick(func() {
					s := fmt.Sprintf("0x%X", ww.HWND)
					if err := actions.CopyToClipboard(s); err != nil {
						actions.AppendLog("复制失败: " + err.Error())
					} else {
						actions.AppendLog("已复制句柄: " + s)
					}
				}),
				g.Spacing(),
				g.Button("关闭").Size(-1, 24).OnClick(func() {
					if Cleaner.CloseWindow(ww.HWND) {
						actions.AppendLog(fmt.Sprintf("已请求关闭窗口 0x%X %s", ww.HWND, ww.Title))
						// 刷新列表
						actions.RunScan(state.TabWindow)
					} else {
						actions.AppendLog("关闭失败（无响应）")
					}
				}),
			),
		))
	}
	return g.Column(
		header,
		g.Spacing(),
		trackPanel,
		g.Spacing(),
		scanProgressBar(state.TabWindow),
		summary,
		g.Spacing(),
		g.Table().
			Flags(modernTableFlags).
			Columns(
				g.TableColumn("句柄").InnerWidthOrWeight(2),
				g.TableColumn("PID").InnerWidthOrWeight(1),
				g.TableColumn("可见").InnerWidthOrWeight(1),
				// 标题权重最大
				g.TableColumn("标题").InnerWidthOrWeight(8),
				g.TableColumn("类名").InnerWidthOrWeight(5),
				g.TableColumn("操作").InnerWidthOrWeight(3.5),
			).
			Rows(tableRows...),
	)
}

// mouseTrackPanel 渲染鼠标追踪结果面板。
// 状态优先级：锁定（右键） > 选中（左键） > 预览（实时跟随）
//   - 未追踪且未锁定：不渲染（返回 nil）
//   - 锁定后：显示锁定窗口信息 + 打开目录按钮（鼠标已恢复正常使用）
//   - 追踪中：实时显示预览窗口信息，支持左键选中/右键锁定
func mouseTrackPanel() g.Widget {
	locked := state.State.MouseTrackLocked
	selected := state.State.MouseTrackSelected
	preview := state.State.MouseTrackPreview
	tracking := state.State.MouseTracking

	if !tracking && locked == nil {
		return nil
	}

	// 选择显示哪个信息（优先级：锁定 > 选中 > 预览）
	var info *Cleaner.MouseTrackInfo
	switch {
	case locked != nil:
		info = locked
	case selected != nil:
		info = selected
	case preview != nil:
		info = preview
	}

	var title, process, hwndStr, exePath string
	var pid uint32
	if info != nil {
		if info.Title != "" {
			title = info.Title
		} else {
			title = "(无标题)"
		}
		process = info.ProcessName
		hwndStr = fmt.Sprintf("0x%X", info.HWND)
		exePath = info.ExePath
		pid = info.PID
	} else {
		title = "—"
		process = "—"
		hwndStr = "—"
	}

	// 状态文字
	statusLabel := "追踪中 "
	statusColor := ColorAccent
	if locked != nil {
		statusLabel = "已锁定 "
		statusColor = ColorDanger
	} else if selected != nil {
		statusLabel = "已选中 "
		statusColor = ColorWarning
	}

	// 背景色：锁定偏红、选中偏橙、预览默认
	panelBg := ColorCard
	if locked != nil {
		panelBg = color.RGBA{60, 30, 35, 255}
	} else if selected != nil {
		panelBg = color.RGBA{55, 42, 28, 255}
	}

	return g.Style().SetColor(g.StyleColorChildBg, panelBg).To(
		g.Child().
			Border(true).
			Size(-1, 112).
			Layout(
				g.Custom(func() {
					// 第一行：状态 + 标题
					Text(statusColor, statusLabel).Build()
					g.SameLine()
					Text(ColorText, title).Build()

					// 第二行：进程 + PID + 句柄
					g.Spacing()
					Text(ColorText2, "程序 ").Build()
					g.SameLine()
					Text(ColorText, process).Build()
					g.SameLine()
					Text(ColorText2, "  PID ").Build()
					g.SameLine()
					Text(ColorText, fmt.Sprintf("%d", pid)).Build()
					g.SameLine()
					Text(ColorText2, "  句柄 ").Build()
					g.SameLine()
					Text(ColorText, hwndStr).Build()

					// 第三行：exe 路径
					if exePath != "" {
						g.Spacing()
						Text(ColorText2, "路径 ").Build()
						g.SameLine()
						pathText := exePath
						if len(pathText) > 70 {
							pathText = pathText[:30] + "…" + pathText[len(pathText)-37:]
						}
						Text(ColorTextMuted, pathText).Build()
					}
				}),
				g.Spacing(),
				// 按钮行
				g.Custom(func() {
					// 打开目录（仅锁定后可用，此时鼠标已恢复正常）
					if locked != nil {
						g.Style().
							SetColor(g.StyleColorButton, ColorAccent).
							SetColor(g.StyleColorButtonHovered, ColorAccentH).
							SetColor(g.StyleColorButtonActive, ColorAccentA).
							SetColor(g.StyleColorText, ColorBg).
							To(g.Button("打开目录").Size(-1, 30).OnClick(func() {
								if err := actions.OpenTrackedExeDir(); err != nil {
									actions.AppendLog("打开目录失败: " + err.Error())
								}
							})).Build()
						g.SameLine()
					}
					// 取消选中/锁定（追踪中才需要；锁定后清空）
					btnLabel := "取消锁定"
					onClear := func() { actions.ReleaseMouseTrackLock() }
					if selected != nil {
						btnLabel = "取消选中"
						onClear = func() { actions.ReleaseMouseTrackSelected() }
					}
					g.Button(btnLabel).Size(-1, 30).OnClick(onClear).Build()
					g.SameLine()
					// 复制句柄
					g.Button("复制句柄").Size(-1, 30).OnClick(func() {
						if hwndStr != "" && hwndStr != "—" {
							if err := actions.CopyToClipboard(hwndStr); err != nil {
								actions.AppendLog("复制失败: " + err.Error())
							} else {
								actions.AppendLog("已复制句柄: " + hwndStr)
							}
						}
					}).Build()
				}),
			),
	)
}

// filterWindows 根据 state.WindowFilter 过滤窗口（按标题/类名/PID 子串匹配）。
func filterWindows(rows []Cleaner.WindowEntry) []Cleaner.WindowEntry {
	if state.State.WindowFilter == "" {
		return rows
	}
	q := strings.ToLower(state.State.WindowFilter)
	out := make([]Cleaner.WindowEntry, 0, len(rows))
	for _, r := range rows {
		if strings.Contains(strings.ToLower(r.Title), q) ||
			strings.Contains(strings.ToLower(r.Class), q) ||
			strings.Contains(fmt.Sprintf("%d", r.PID), q) {
			out = append(out, r)
		}
	}
	return out
}

// --- 重复文件清理 tab -------------------------------------------------------

// dupFilePathList 生成组的"文件清单"悬停提示：每组一行，第一行标"保留"。
func dupFilePathList(g Cleaner.DupGroup) string {
	var sb strings.Builder
	sb.WriteString("▶ 保留: ")
	sb.WriteString(g.KeepPath)
	for _, p := range g.DupPaths {
		sb.WriteString("\n✕ 删除: ")
		sb.WriteString(p)
	}
	return sb.String()
}

// scanRootSelector "扫描位置"选择行：可选择文件夹（系统对话框）或盘符作为扫描点，可清空恢复默认全盘。
// roots/driveIdx 指向对应 tab 的状态字段（重复文件 / 空文件夹各自独立）。
func scanRootSelector(roots *[]string, driveIdx *int32) g.Widget {
	drives := Cleaner.FixedDrives()
	if int(*driveIdx) >= len(drives) {
		*driveIdx = 0
	}
	addRoot := func(p string) {
		p = strings.TrimSpace(p)
		if p == "" {
			return
		}
		for _, r := range *roots {
			if strings.EqualFold(filepath.Clean(r), filepath.Clean(p)) {
				return
			}
		}
		*roots = append(*roots, p)
		actions.AppendLog("已添加扫描点: " + p)
	}
	row := g.Row(
		Text(ColorText2, "扫描位置 "),
		g.Spacing(),
		g.Button("选择文件夹").Size(-1, 26).OnClick(func() {
			if p := actions.ChooseScanFolder("选择要扫描的文件夹"); p != "" {
				addRoot(p)
			}
		}),
		g.Spacing(),
		// 盘符下拉
		func() g.Widget {
			if len(drives) == 0 {
				return g.Custom(func() {})
			}
			return g.Combo("##scanDrive", drives[*driveIdx], drives, driveIdx)
		}(),
		g.Spacing(),
		g.Button("添加盘符").Size(-1, 26).OnClick(func() {
			if len(drives) == 0 {
				return
			}
			idx := int(*driveIdx)
			if idx >= len(drives) {
				idx = 0
			}
			addRoot(drives[idx])
		}),
		g.Spacing(),
		g.Button("清空").Size(-1, 26).OnClick(func() {
			*roots = nil
			actions.AppendLog("已清空扫描点，恢复默认全盘扫描")
		}),
	)
	list := g.Custom(func() {
		if len(*roots) == 0 {
			Text(ColorTextMuted, "未选择扫描点 → 默认全盘扫描").Build()
			return
		}
		Text(ColorText2, "当前扫描点 ").Build()
		g.SameLine()
		for i, r := range *roots {
			if i > 0 {
				Text(ColorTextMuted, "  ·  ").Build()
				g.SameLine()
			}
			Text(ColorAccent, r).Build()
			g.SameLine()
		}
	})
	return g.Column(row, list)
}

// scanCancelRow 扫描中显示"取消扫描"按钮（仅指定 tab 正在扫描时显示）。
func scanCancelRow(tab state.TabID, onCancel func()) g.Widget {
	if _, isScan := actions.IsScanning(tab); !isScan {
		return g.Custom(func() {})
	}
	return g.Row(
		g.Style().
			SetColor(g.StyleColorButton, ColorDanger).
			SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
			SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
			SetColor(g.StyleColorText, ColorBg).
			To(g.Button("取消扫描").Size(100, 28).OnClick(onCancel)),
		g.Spacing(),
		Text(ColorTextMuted, "全盘/所选位置扫描较慢，可随时取消"),
	)
}

// dupFileView 渲染"重复文件清理"内容面板。
func dupFileView() g.Widget {
	groups := state.State.DupItems
	scanned := !state.State.ScannedAt[state.TabDupFile].IsZero()
	scanning := state.State.Scanning

	// 顶部：标题 + 重新扫描 + 状态
	header := g.Row(
		Text(ColorAccent, "重复文件清理"),
		g.Spacing(),
		func() g.Widget {
			if scanning {
				return g.Style().
					SetColor(g.StyleColorButton, ColorCard).
					SetColor(g.StyleColorButtonHovered, ColorCard).
					SetColor(g.StyleColorButtonActive, ColorCard).
					SetColor(g.StyleColorText, ColorTextMuted).
					To(g.Button("↻ 重新扫描").Size(110, 28))
			}
			return g.Button("↻ 重新扫描").Size(110, 28).OnClick(func() {
				actions.RunScan(state.TabDupFile)
			})
		}(),
		g.Spacing(),
		scanStatusLabel(state.TabDupFile),
	)

	// 统计：组数 / 已选组 / 可释放空间
	sel := 0
	var waste int64
	for i := range groups {
		if groups[i].Selected {
			sel++
			waste += groups[i].WasteBytes
		}
	}
	summary := g.Custom(func() {
		Text(ColorText2, "重复组 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", len(groups))).Build()
		g.SameLine()
		Text(ColorText2, "  已选 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", sel)).Build()
		g.SameLine()
		Text(ColorText2, "  可释放 ").Build()
		g.SameLine()
		Text(ColorSuccess, Util.FormatSize(waste)).Build()
	})

	// 扫描位置选择：选择文件夹/盘符作为扫描点
	scanSelector := scanRootSelector(&state.State.DupScanRoots, &state.State.DupDriveIndex)

	// 全选/全不选（仅扫描后且有结果）
	var selectRow g.Widget
	if scanned && len(groups) > 0 {
		selectRow = g.Row(
			g.Button("全选").Size(70, 26).OnClick(func() {
				for i := range state.State.DupItems {
					state.State.DupItems[i].Selected = true
				}
			}),
			g.Spacing(),
			g.Button("全不选").Size(80, 26).OnClick(func() {
				for i := range state.State.DupItems {
					state.State.DupItems[i].Selected = false
				}
			}),
		)
	} else {
		selectRow = g.Custom(func() {})
	}

	if len(groups) == 0 {
		return g.Column(
			header,
			g.Spacing(),
			scanSelector,
			g.Spacing(),
			scanProgressBar(state.TabDupFile),
			scanCancelRow(state.TabDupFile, actions.CancelDupScan),
			g.Spacing(),
			Text(ColorTextMuted, "(未发现重复文件，可先选择扫描位置再重新扫描)"),
		)
	}

	tableRows := make([]*g.TableRowWidget, 0, len(groups))
	for i := range groups {
		gp := &groups[i]
		// 悬停提示：该组全部文件清单
		tip := dupFilePathList(*gp)
		keep := gp.KeepPath
		if len(keep) > 80 {
			keep = keep[:35] + "…" + keep[len(keep)-40:]
		}
		tableRows = append(tableRows, g.TableRow(
			g.Checkbox("", &gp.Selected),
			tooltippedCell(Text(ColorText, gp.Name), tip),
			Text(ColorText2, fmt.Sprintf("×%d 份", gp.FileCount)),
			Text(ColorBySize(gp.Size), FormatSize(gp.Size)),
			Text(ColorSuccess, FormatSize(gp.WasteBytes)),
			tooltippedCell(Text(ColorTextMuted, keep), gp.KeepPath),
			g.Row(
				g.Button("打开").Size(-1, 24).OnClick(func() {
					if err := actions.OpenInExplorer(gp.KeepPath); err != nil {
						actions.AppendLog("打开失败: " + err.Error())
					}
				}),
			),
		))
	}

	// 底部：清理按钮（已扫描且有选中组才启用）
	var bottomRow g.Widget
	if state.State.Cleaning {
		// 清理中：提供"取消清理"按钮
		bottomRow = g.Row(
			g.Style().
				SetColor(g.StyleColorButton, ColorDanger).
				SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
				SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("取消清理").Size(100, 28).OnClick(func() {
					actions.CancelCurrentClean()
				})),
			g.Spacing(),
			Text(ColorTextMuted, state.State.CleanLabel),
		)
	} else if scanned && len(groups) > 0 {
		bottomRow = g.Row(
			PrimaryButton("清理重复文件", func() {
				actions.RequestCleanDup(state.State.DupItems, "重复文件清理")
			}),
			g.Spacing(),
			Text(ColorTextMuted, "每组只保留主要位置（桌面/文档优先）的一份，其余副本删除"),
		)
	} else {
		bottomRow = g.Row(
			Text(ColorTextMuted, "→ 请先点击「重新扫描」查找重复文件"),
		)
	}

	return g.Column(
		header,
		g.Spacing(),
		scanSelector,
		g.Spacing(),
		scanProgressBar(state.TabDupFile),
		scanCancelRow(state.TabDupFile, actions.CancelDupScan),
		g.Spacing(),
		summary,
		g.Spacing(),
		selectRow,
		g.Spacing(),
		g.Table().
			Flags(modernTableFlags).
			Columns(
				g.TableColumn("✓").InnerWidthOrWeight(0.5),
				g.TableColumn("文件").InnerWidthOrWeight(5),
				g.TableColumn("份数").InnerWidthOrWeight(1.5),
				g.TableColumn("大小").InnerWidthOrWeight(1.5),
				g.TableColumn("可释放").InnerWidthOrWeight(2),
				g.TableColumn("保留路径").InnerWidthOrWeight(6),
				g.TableColumn("操作").InnerWidthOrWeight(1.8),
			).
			Rows(tableRows...),
		g.Spacing(),
		bottomRow,
	)
}

// --- 非C盘清理 tab ----------------------------------------------------------

func nonCView() g.Widget {
	items := state.State.NonCItems
	scanned := !state.State.ScannedAt[state.TabNonC].IsZero()
	scanning := state.State.Scanning
	drives := Cleaner.NonCDrives()

	header := g.Row(
		Text(ColorAccent, "非C盘清理"),
		g.Spacing(),
		func() g.Widget {
			if scanning {
				return g.Style().
					SetColor(g.StyleColorButton, ColorCard).
					SetColor(g.StyleColorButtonHovered, ColorCard).
					SetColor(g.StyleColorButtonActive, ColorCard).
					SetColor(g.StyleColorText, ColorTextMuted).
					To(g.Button("↻ 重新扫描").Size(110, 28))
			}
			return g.Button("↻ 重新扫描").Size(110, 28).OnClick(func() {
				actions.RunNonCScan(state.State.NonCScanRoots)
			})
		}(),
		g.Spacing(),
		func() g.Widget {
			return Text(ColorText2, fmt.Sprintf("目标磁盘: %d 个", len(drives)))
		}(),
		g.Spacing(),
		scanStatusLabel(state.TabNonC),
	)

	// 统计
	selTotal := 0
	var selSize int64
	emptyCount, cacheCount, junkCount, riskyCount := 0, 0, 0, 0
	for _, it := range items {
		c := it.Category
		switch {
		case c == "空文件夹":
			emptyCount++
		case c == "缓存目录":
			cacheCount++
		case c == "垃圾文件":
			junkCount++
		case c == "疑似缓存":
			riskyCount++
		}
		if it.Selected {
			selTotal++
			selSize += it.Size
		}
	}
	summary := g.Custom(func() {
		Text(ColorText2, "空文件夹 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", emptyCount)).Build()
		g.SameLine()
		Text(ColorText2, "  缓存 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", cacheCount)).Build()
		g.SameLine()
		Text(ColorText2, "  垃圾 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", junkCount)).Build()
		g.SameLine()
		Text(ColorText2, "  疑似 ").Build()
		g.SameLine()
		Text(ColorWarning, fmt.Sprintf("%d", riskyCount)).Build()
		g.SameLine()
		Text(ColorText2, "  已选 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", selTotal)).Build()
		g.SameLine()
		Text(ColorText2, "  预计释放 ").Build()
		g.SameLine()
		Text(ColorSuccess, Util.FormatSize(selSize)).Build()
	})

	// 全选/反选
	var selectRow g.Widget
	if scanned && len(items) > 0 {
		selectRow = g.Row(
			g.Button("全选").Size(70, 26).OnClick(func() {
				for i := range state.State.NonCItems {
					state.State.NonCItems[i].Selected = true
				}
			}),
			g.Spacing(),
			g.Button("全不选").Size(80, 26).OnClick(func() {
				for i := range state.State.NonCItems {
					state.State.NonCItems[i].Selected = false
				}
			}),
		)
	} else {
		selectRow = g.Custom(func() {})
	}

	// 底部清理按钮
	var bottomRow g.Widget
	if scanning {
		bottomRow = g.Row(
			Text(ColorTextMuted, "扫描中，请稍候…"),
		)
	} else if state.State.Cleaning {
		bottomRow = g.Row(
			Text(ColorTextMuted, "清理中…  "+state.State.CleanLabel),
		)
	} else if !scanned {
		bottomRow = g.Row(
			Text(ColorTextMuted, "→ 请先点击「重新扫描」查找非C盘垃圾"),
		)
	} else if len(items) == 0 {
		bottomRow = g.Row(
			Text(ColorTextMuted, "未发现可清理项。"+cmdTip(drives)),
		)
	} else {
		bottomRow = g.Row(
			PrimaryButton("开始清理", func() {
				actions.RequestClean(state.TabNonC, state.State.NonCItems, "非C盘清理")
			}),
			g.Spacing(),
			Text(ColorTextMuted, cmdTip(drives)),
		)
	}

	if len(drives) == 0 {
		return g.Column(
			header,
			g.Spacing(),
			Text(ColorTextMuted, "(未检测到非C盘固定磁盘)"),
		)
	}

	// 盘符选择器：下拉选什么就扫什么
	drivesList := Cleaner.NonCDrives()
	if len(drivesList) == 0 {
		drivesList = []string{"(无)"}
	}
	// 在最前面插入"全部非C盘"选项
	drivesWithAll := make([]string, 1, len(drivesList)+1)
	drivesWithAll[0] = "全部非C盘"
	drivesWithAll = append(drivesWithAll, drivesList...)

	driveIdx := &state.State.NonCDriveIndex
	if int(*driveIdx) >= len(drivesWithAll) {
		*driveIdx = 0
	}
	// 同步：把下拉选中的盘符写入 NonCScanRoots（供扫描读取），"全部"则清空
	updateTarget := func() {
		idx := int(*driveIdx)
		if idx <= 0 || idx >= len(drivesWithAll) {
			state.State.NonCScanRoots = nil // 全部
		} else {
			state.State.NonCScanRoots = []string{drivesWithAll[idx]}
		}
	}
	driveSelector := g.Column(
		g.Row(
			Text(ColorText2, "选择磁盘 "),
			g.Spacing(),
			func() g.Widget {
				return g.Combo("##noncDrive", drivesWithAll[*driveIdx], drivesWithAll, driveIdx).
					OnChange(updateTarget)
			}(),
			g.Spacing(),
			Text(ColorTextMuted, "→ 点击左侧「扫描非C盘」"),
		),
	)

	if !scanned {
		return g.Column(
			header,
			g.Spacing(),
			driveSelector,
			g.Spacing(),
			scanProgressBar(state.TabNonC),
			summary,
			g.Spacing(),
			bottomRow,
		)
	}
	if len(items) == 0 {
		return g.Column(
			header,
			g.Spacing(),
			driveSelector,
			g.Spacing(),
			scanProgressBar(state.TabNonC),
			summary,
			g.Spacing(),
			bottomRow,
		)
	}

	return g.Column(
		header,
		g.Spacing(),
		driveSelector,
		g.Spacing(),
		scanProgressBar(state.TabNonC),
		summary,
		g.Spacing(),
		selectRow,
		g.Spacing(),
		itemsTable(state.TabNonC),
		g.Spacing(),
		bottomRow,
	)
}

func cmdTip(drives []string) string {
	if len(drives) == 0 {
		return ""
	}
	return fmt.Sprintf("扫描范围：%s", strings.Join(drives, "、"))
}

// --- 空文件夹清理 tab -------------------------------------------------------

// emptyDirView 渲染"空文件夹清理"内容面板。
func emptyDirView() g.Widget {
	items := state.State.EmptyDirItems
	scanned := !state.State.ScannedAt[state.TabEmptyDir].IsZero()

	// 顶部：标题 + 重新扫描 + 状态
	header := g.Row(
		Text(ColorAccent, "空文件夹清理"),
		g.Spacing(),
		func() g.Widget {
			if state.State.Scanning {
				return g.Style().
					SetColor(g.StyleColorButton, ColorCard).
					SetColor(g.StyleColorButtonHovered, ColorCard).
					SetColor(g.StyleColorButtonActive, ColorCard).
					SetColor(g.StyleColorText, ColorTextMuted).
					To(g.Button("↻ 重新扫描").Size(110, 28))
			}
			return g.Button("↻ 重新扫描").Size(110, 28).OnClick(func() {
				actions.RunScan(state.TabEmptyDir)
			})
		}(),
		g.Spacing(),
		scanStatusLabel(state.TabEmptyDir),
	)

	// 统计：空文件夹数 / 已选数
	sel := 0
	for i := range items {
		if items[i].Selected {
			sel++
		}
	}
	summary := g.Custom(func() {
		Text(ColorText2, "空文件夹 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", len(items))).Build()
		g.SameLine()
		Text(ColorText2, "  已选 ").Build()
		g.SameLine()
		Text(ColorAccent, fmt.Sprintf("%d", sel)).Build()
	})

	// 扫描位置选择：选择文件夹/盘符作为扫描点
	scanSelector := scanRootSelector(&state.State.EmptyScanRoots, &state.State.EmptyDriveIndex)

	// 全选/全不选（仅扫描后且有结果）
	var selectRow g.Widget
	if scanned && len(items) > 0 {
		selectRow = g.Row(
			g.Button("全选").Size(70, 26).OnClick(func() {
				for i := range state.State.EmptyDirItems {
					state.State.EmptyDirItems[i].Selected = true
				}
			}),
			g.Spacing(),
			g.Button("全不选").Size(80, 26).OnClick(func() {
				for i := range state.State.EmptyDirItems {
					state.State.EmptyDirItems[i].Selected = false
				}
			}),
		)
	} else {
		selectRow = g.Custom(func() {})
	}

	// 底部：清理按钮 / 取消清理 / 引导
	var bottomRow g.Widget
	if state.State.Cleaning {
		bottomRow = g.Row(
			g.Style().
				SetColor(g.StyleColorButton, ColorDanger).
				SetColor(g.StyleColorButtonHovered, color.RGBA{255, 100, 95, 255}).
				SetColor(g.StyleColorButtonActive, color.RGBA{200, 60, 55, 255}).
				SetColor(g.StyleColorText, ColorBg).
				To(g.Button("取消清理").Size(100, 28).OnClick(func() {
					actions.CancelCurrentClean()
				})),
			g.Spacing(),
			Text(ColorTextMuted, state.State.CleanLabel),
		)
	} else if scanned && len(items) > 0 {
		bottomRow = g.Row(
			PrimaryButton("清理空文件夹", func() {
				actions.RequestClean(state.TabEmptyDir, state.State.EmptyDirItems, "空文件夹清理")
			}),
			g.Spacing(),
			Text(ColorTextMuted, "勾选后删除对应的空文件夹（非空文件夹不会被删除）"),
		)
	} else {
		bottomRow = g.Row(
			Text(ColorTextMuted, "→ 请先点击「重新扫描」查找空文件夹"),
		)
	}

	return g.Column(
		header,
		g.Spacing(),
		scanSelector,
		g.Spacing(),
		scanProgressBar(state.TabEmptyDir),
		scanCancelRow(state.TabEmptyDir, actions.CancelEmptyScan),
		g.Spacing(),
		summary,
		g.Spacing(),
		selectRow,
		g.Spacing(),
		itemsTable(state.TabEmptyDir),
		g.Spacing(),
		bottomRow,
	)
}
