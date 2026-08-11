// Package state 保存应用全局共享状态，避免 Window/UI 之间的循环引用。
package state

import (
	"image/color"
	"time"

	"Dusting/Window/Cleaner"
)

// LogLevel 日志级别，决定文字颜色。
type LogLevel int

const (
	LogInfo      LogLevel = iota // 普通信息
	LogSuccess                   // 成功
	LogWarn                      // 警告
	LogError                     // 错误
	LogHighlight                 // 高亮（关键步骤）
)

// LogLevelColors 日志级别对应颜色。
var LogLevelColors = map[LogLevel]color.RGBA{
	LogInfo:      {139, 148, 158, 255},
	LogSuccess:   {63, 185, 80, 255},
	LogWarn:      {210, 153, 34, 255},
	LogError:     {248, 81, 73, 255},
	LogHighlight: {63, 191, 192, 255},
}

// LogLine 单条日志。
type LogLine struct {
	Text  string
	Level LogLevel
}

// TabID 标识右上角导航的当前选项。
type TabID int

const (
	TabSystem    TabID = iota // 系统垃圾
	TabAppData                // AppData 专项
	TabUser                   // 用户文件夹
	TabResidual               // 程序残留
	TabUninstall              // 程序卸载
	TabWindow                 // 窗口句柄
	TabDupFile                // 重复文件清理
	TabEmptyDir               // 空文件夹清理
	TabNonC                   // 非C盘清理
	TabTools                  // 其他功能（系统小工具）
)

// TabNames 是右上角导航的标签文字（与 TabID 顺序对应）。
var TabNames = []string{"系统垃圾", "AppData", "用户文件夹", "程序残留", "程序卸载", "窗口句柄", "重复文件", "空文件夹", "非C盘清理", "其他功能"}

// TabCount 是 tab 数量（扫描进度等 per-tab 状态用定长数组，
// 避免扫描 goroutine 与 UI 主线程并发访问 map 触发 concurrent map 致命错误）。
const TabCount = 10

// AppState 是应用全局共享状态，由 giu 主循环读写。
type AppState struct {
	CurrentTab TabID

	// 扫描状态：全局聚合 + per-tab 独立
	Scanning bool // 至少有一个 tab 正在扫描
	// 注：旧版 ScanLabel / ScanProgress 是全局共享，
	// 会让"系统垃圾 tab 里看到 AppData 的扫描路径"这种串味现象。
	// 现在每个 tab 各自有独立的 ScanLabelByTab / ScanProgressByTab，
	// 切到哪个 tab 就只显示那个 tab 的进度。

	// 清理状态
	Cleaning       bool    // 是否正在清理
	CleanProgress  float32 // 清理进度 (0~1)
	CleanLabel     string  // 当前清理的项名称
	CleanTotal     int     // 总待清理项数
	CleanProcessed int     // 已处理项数

	// 扫描结果
	SystemItems   []Cleaner.ScanItem
	AppDataItems  []Cleaner.ScanItem
	UserItems     []Cleaner.ScanItem
	ResidualItems []Cleaner.ScanItem
	UninstItems   []Cleaner.UninstEntry
	WindowItems   []Cleaner.WindowEntry
	DupItems      []Cleaner.DupGroup // 重复文件分组
	DupCleanItems []Cleaner.ScanItem // 重复文件清理时展平的待删文件
	EmptyDirItems []Cleaner.ScanItem // 空文件夹清理：扫描到的空文件夹
	NonCItems     []Cleaner.ScanItem // 非C盘清理：空文件夹/垃圾/缓存

	// 通用日志
	Logs []LogLine

	// 通用 UI 状态
	ConfirmOpen    bool               // 删除确认弹窗是否打开
	ConfirmTab     TabID              // 待清理的 tab
	ConfirmItems   []Cleaner.ScanItem // 待清理的项
	ConfirmLabel   string             // 弹窗标题（中文标签）
	ConfirmSummary string             // 弹窗正文

	// 各 tab 的过滤关键字
	UninstFilter string // 程序卸载：按名称/发布者过滤
	WindowFilter string // 窗口句柄：按标题/类名/PID 过滤
	// 程序卸载的分类下拉选中索引（0=全部 1=用户安装应用 2=系统组件 3=微软商店）
	UninstCatIndex int32

	// 重复文件扫描点（用户选择的文件夹/盘符列表；为空则默认全盘扫描）
	DupScanRoots  []string
	DupDriveIndex int32 // 盘符下拉当前选中索引

	// 空文件夹扫描点（用户选择的文件夹/盘符列表；为空则默认全盘扫描）
	EmptyScanRoots  []string
	EmptyDriveIndex int32 // 盘符下拉当前选中索引

	// 非C盘清理扫描点（用户选择要扫描的非C盘盘符；为空则自动全选）
	NonCScanRoots  []string
	NonCDriveIndex int32 // 盘符下拉当前选中索引

	// 鼠标追踪（句柄追踪 tab 内的"鼠标追踪"功能）
	MouseTracking        bool                    // 是否处于追踪模式
	MouseTrackPreview    *Cleaner.MouseTrackInfo // 鼠标悬停时实时预览的窗口信息（实时刷新）
	MouseTrackSelected   *Cleaner.MouseTrackInfo // 左键选中的窗口信息（锁定后停止实时刷新）
	MouseTrackLocked     *Cleaner.MouseTrackInfo // 右键锁定的窗口信息（最终确认）
	MouseTrackLockedHWND uintptr                 // 锁定窗口的句柄（用于高亮绘制）

	// 其他功能 tab 的按钮状态（首次进入时读取一次并缓存，避免每帧查注册表）
	ToolsInited         bool // 工具状态是否已初始化
	HibernateEnabled    bool // Windows 休眠文件(hiberfil.sys)开关状态
	UltimateActive      bool // 当前是否使用"卓越性能"电源计划
	ShowSecondsOnClock  bool // 任务栏时钟显示秒
	ShowFileExt         bool // 资源管理器显示文件扩展名
	ShowHiddenFiles     bool // 资源管理器显示隐藏文件
	FastStartupOn       bool // 快速启动开关
	GodModeCreated      bool // 桌面上帝模式文件夹是否已创建
	AutoEndTasks        bool // 自动结束无响应的程序
	MenuDelayFast       bool // 菜单显示延迟优化（0ms）
	ClassicMenu         bool // Win11 经典右键菜单
	AeroLiteThemeOn     bool // 隐藏的 Aero Lite 精简主题
	LatencySensitiveOn  bool // 延迟检测优化（LatencySensitive）
	ShortcutArrowHidden bool // 快捷方式右下角小箭头是否已隐藏
	RTCUTC              bool // 硬件时钟按 UTC 解释（双系统时间修复）

	// 扫描时间戳：每个 tab 是否已扫描且结果仍有效。
	// 零值 = 未扫描或清理后已失效（需重新扫描）；非零 = 扫描已生效。
	// 用定长数组而非 map：扫描 goroutine 与 UI 主线程会并发读写这些状态，
	// map 并发读写会触发 fatal "concurrent map read and map write" 导致闪退。
	ScannedAt [TabCount]time.Time

	// Per-tab 扫描进度（0~1）和当前步骤文字，互不干扰。
	// 切到哪个 tab 就渲染哪个 tab 的进度条，不会看到别的 tab 的路径。
	ScanProgressByTab [TabCount]float32
	ScanLabelByTab    [TabCount]string
}

// State 是全局唯一状态。
var State = &AppState{
	CurrentTab: TabSystem,
}
