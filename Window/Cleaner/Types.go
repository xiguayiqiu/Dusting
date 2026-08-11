// Package Cleaner 包含各类清理/扫描逻辑。
package Cleaner

// ProgressFunc 是 scanner 在执行过程中上报进度的回调。
// pct 范围 [0, 1]；msg 是当前步骤的人类可读描述。
// 允许传 nil 表示不关心进度。
type ProgressFunc func(pct float32, msg string)

// ScanItem 表示一个可被勾选、清理的目录或文件。
// Selected 字段直接绑定到 giu 的 Checkbox，UI 修改后立即生效。
type ScanItem struct {
	ID       string // 唯一标识（同一次扫描内）
	Category string // 一级分类（显示用）
	Name     string // 显示名称
	Path     string // 实际文件/目录路径
	Size     int64  // 字节
	Selected bool   // 是否勾选（默认 true，扫描时已勾选；用户可在 UI 取消）
	IsDir    bool
	Note     string // 风险/说明（可选）
}

// UninstEntry 表示注册表中的一项已安装程序。
type UninstEntry struct {
	Name              string
	Publisher         string
	Version           string
	InstallLocation   string
	UninstallString   string
	QuietUninstallStr string // 注册表 QuietUninstallString（静默卸载命令）
	UninstallType     string // 卸载方式：exe / msi / appx / none
	EstimatedSizeKB   int64
	InstallDate       string
	RegistryKey       string // 便于定位/调试
	DisplayIcon       string // 来自注册表 DisplayIcon（可能是 .exe 或 .ico）
	IconSource        string // 解析后用于提取图标的真实路径（扫描时预计算）
	RegistryHive      string // "HKLM" / "HKCU"
	RegistrySubKey    string // 如 SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\{GUID}
	Category          string // 分类：用户安装应用 / 系统组件 / 微软商店 / 无卸载程序
}

// DupGroup 表示一组内容完全相同的文件。
// 组内保留 KeepPath（第一个文件），其余 DupPaths 均为可删除的重复副本。
type DupGroup struct {
	ID         string   // 组唯一标识（组哈希）
	Name       string   // 显示名（文件名）
	Size       int64    // 单个文件大小
	FileCount  int      // 组内文件总数
	KeepPath   string   // 保留的文件路径
	DupPaths   []string // 可删除的重复副本路径
	WasteBytes int64    // 删除全部副本可释放的空间
	Selected   bool     // 是否勾选（删除该组副本、保留一份）
}

// WindowEntry 表示一个枚举到的顶层窗口。
type WindowEntry struct {
	HWND    uintptr
	PID     uint32
	TID     uint32
	Title   string
	Class   string
	Visible bool
}

// MouseTrackInfo 表示鼠标追踪到的窗口信息。
type MouseTrackInfo struct {
	HWND        uintptr // 窗口句柄
	PID         uint32  // 所属进程 PID
	Title       string  // 窗口标题
	Class       string  // 窗口类名
	ProcessName string  // 进程名（如 chrome.exe）
	ExePath     string  // 进程完整路径（可打开目录）
}
