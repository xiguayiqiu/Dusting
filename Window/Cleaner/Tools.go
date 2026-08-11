package Cleaner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// powerControlKey 系统电源配置注册表键。
const powerControlKey = `SYSTEM\CurrentControlSet\Control\Power`

// IsHibernateEnabled 检查 Windows 休眠文件(hiberfil.sys)是否启用。
// 依据：HKLM\...\Control\Power\HibernateEnabled = 1 表示开启。
func IsHibernateEnabled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, powerControlKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("HibernateEnabled")
	if err != nil {
		return false
	}
	return v == 1
}

// SetHibernateEnabled 开启/关闭 Windows 休眠文件(hiberfil.sys)。
// 本质是执行 powercfg /hibernate on|off，需要管理员权限：
//   - on：重新创建 hiberfil.sys，恢复"休眠/快速启动"能力
//   - off：禁用休眠并删除 hiberfil.sys，释放磁盘空间
//
// 执行失败时返回包含系统输出的错误。
func SetHibernateEnabled(on bool) error {
	mode := "off"
	if on {
		mode = "on"
	}
	cmd := exec.Command("powercfg", "/hibernate", mode)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%v: %s", err, msg)
		}
		return err
	}
	return nil
}

// ultimatePerformanceGUID 是 Windows"卓越性能"电源计划的固定 GUID。
const ultimatePerformanceGUID = "e9a42b02-d5df-448d-aa00-03f14749eb61"

// IsUltimatePerformanceActive 检查当前是否正在使用"卓越性能"电源计划。
// 依据：powercfg /getactivescheme 输出的活动方案 GUID 匹配卓越性能 GUID。
func IsUltimatePerformanceActive() bool {
	out, err := exec.Command("powercfg", "/getactivescheme").Output()
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(out)), ultimatePerformanceGUID)
}

// EnableUltimatePerformance 开启"卓越性能"电源计划并设为当前活动方案。
// 需要管理员权限。卓越性能计划默认隐藏，需先 duplicatescheme 创建，
// 已存在时该步会报错（忽略）；随后 setactive 激活。
func EnableUltimatePerformance() error {
	// 1. 复制/创建卓越性能计划（已存在时忽略错误）
	_, _ = exec.Command("powercfg", "/duplicatescheme", ultimatePerformanceGUID).CombinedOutput()
	// 2. 设为当前活动方案
	cmd := exec.Command("powercfg", "/setactive", ultimatePerformanceGUID)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%v: %s", err, msg)
		}
		return err
	}
	return nil
}

// RunSystemCommand 执行一条一次性系统命令（隐藏小工具用），
// 返回错误（含系统输出，便于日志定位）。
func RunSystemCommand(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return fmt.Errorf("%v: %s", err, msg)
		}
		return err
	}
	return nil
}

// --- Windows 隐藏功能（注册表开关 / 系统小工具） -----------------------------

// explorerAdvancedKey 资源管理器高级选项注册表路径。
const explorerAdvancedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\Advanced`

// GetExplorerAdvanced 读取资源管理器高级选项 DWORD 值，返回 (值, 是否存在)。
func GetExplorerAdvanced(name string) (uint32, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, explorerAdvancedKey, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return uint32(v), true
}

// SetExplorerAdvanced 写入资源管理器高级选项 DWORD 值。
// 用于：任务栏时钟显示秒、显示文件扩展名、显示隐藏文件等。
func SetExplorerAdvanced(name string, val uint32) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, explorerAdvancedKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, val)
}

// GetHKCUDword 读取 HKCU 下任意路径的 DWORD 值，返回 (值, 是否存在)。
func GetHKCUDword(path, name string) (uint32, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		return 0, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0, false
	}
	return uint32(v), true
}

// SetHKCUDword 写入 HKCU 下任意路径的 DWORD 值（自动创建键）。
func SetHKCUDword(path, name string, val uint32) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue(name, val)
}

// DesktopSettingsKey 桌面/菜单相关设置注册表路径。
const DesktopSettingsKey = `Control Panel\Desktop`

// classicMenuKey 是 Win11 恢复"经典右键菜单"所需的 CLSID 键。
const classicMenuKey = `Software\Classes\CLSID\{86ca1aa0-34aa-4e8b-a509-50c905bae2a2}\InprocServer32`

// IsWin11ClassicContextMenu 检查 Win11 经典右键菜单是否启用（键存在即启用）。
func IsWin11ClassicContextMenu() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, classicMenuKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	k.Close()
	return true
}

// SetWin11ClassicContextMenu 开启/关闭 Win11 经典右键菜单。
// 开启：创建 CLSID 键并写空默认值；关闭：删除该键。
// 两者都需重启资源管理器才能生效。
func SetWin11ClassicContextMenu(on bool) error {
	if on {
		k, _, err := registry.CreateKey(registry.CURRENT_USER, classicMenuKey, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue("", "")
	}
	return registry.DeleteKey(registry.CURRENT_USER, classicMenuKey)
}

// aeroLiteKey 是 Windows 10 隐藏的"Aero Lite"精简主题注册表路径。
const aeroLiteKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Aero Lite`

// IsAeroLiteThemeEnabled 检查隐藏的 Aero Lite 主题是否已启用（Path 值存在）。
func IsAeroLiteThemeEnabled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, aeroLiteKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Path")
	return err == nil && v != ""
}

// SetAeroLiteTheme 开启/关闭隐藏的 Aero Lite 精简主题（需要管理员）。
// 开启后需到"个性化 → 主题"中手动应用。
func SetAeroLiteTheme(on bool) error {
	if on {
		k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, aeroLiteKey, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue("Path", `%windir%\Resources\Themes\Aero\AeroLite.theme`)
	}
	return registry.DeleteKey(registry.LOCAL_MACHINE, aeroLiteKey)
}

// memoryMgmtKey 内存管理注册表路径。
const memoryMgmtKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Memory Management`

// IsLatencySensitiveEnabled 检查"延迟检测"优化（LatencySensitive=1）是否启用。
func IsLatencySensitiveEnabled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, memoryMgmtKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("LatencySensitive")
	if err != nil {
		return false
	}
	return v == 1
}

// SetLatencySensitive 开启/关闭"延迟检测"系统优化（需要管理员，重启后生效）。
func SetLatencySensitive(on bool) error {
	v := uint32(0)
	if on {
		v = 1
	}
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, memoryMgmtKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue("LatencySensitive", v)
}

// shellIconsKey 覆盖 Shell 图标（快捷方式箭头等覆盖图标）的注册表路径。
// 值 29 = 快捷方式箭头覆盖图标，设为空白图标即可隐藏右下角小箭头。
const shellIconsKey = `SOFTWARE\Microsoft\Windows\CurrentVersion\Explorer\Shell Icons`

// IsShortcutArrowHidden 检查快捷方式右下角箭头是否已被隐藏（值 29 存在）。
func IsShortcutArrowHidden() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, shellIconsKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue("29")
	return err == nil && v != ""
}

// SetShortcutArrowHidden 隐藏/恢复所有快捷方式右下角的小箭头。
// 需要管理员权限；生效需刷新图标缓存并重启资源管理器。
// hidden=true 用 imageres.dll,197（空白图标）覆盖箭头，false 删除覆盖恢复默认。
func SetShortcutArrowHidden(hidden bool) error {
	if hidden {
		k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, shellIconsKey, registry.SET_VALUE)
		if err != nil {
			return err
		}
		defer k.Close()
		return k.SetStringValue("29", `%systemroot%\system32\imageres.dll,197`)
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, shellIconsKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.DeleteValue("29")
}

// timeZoneInfoKey 时区信息注册表路径（RealTimeIsUniversal 控制硬件时钟解释方式）。
const timeZoneInfoKey = `SYSTEM\CurrentControlSet\Control\TimeZoneInformation`

// IsRTCUTCEnabled 检查 Windows 是否已把硬件时钟(RTC)按 UTC 解释。
// RealTimeIsUniversal=1 表示 UTC，与 Linux 一致，可修复双系统时间错乱。
func IsRTCUTCEnabled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, timeZoneInfoKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("RealTimeIsUniversal")
	if err != nil {
		return false
	}
	return v == 1
}

// SetRTCUTC 设置 Windows 是否把硬件时钟按 UTC 解释（修复 Linux/Windows 双系统时间错乱）。
// enabled=true → RealTimeIsUniversal=1（推荐，与 Linux 默认行为一致）；
// false → 恢复默认（本地时间）。需要管理员权限，重启 Windows 后生效。
func SetRTCUTC(enabled bool) error {
	v := uint32(0)
	if enabled {
		v = 1
	}
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, timeZoneInfoKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue("RealTimeIsUniversal", v)
}

// fastStartupKey 快速启动(HiberbootEnabled)注册表路径（HKLM，需管理员）。
const fastStartupKey = `SYSTEM\CurrentControlSet\Control\Session Manager\Power`

// IsFastStartupEnabled 检查"快速启动"是否开启。
func IsFastStartupEnabled() bool {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, fastStartupKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("HiberbootEnabled")
	if err != nil {
		return false
	}
	return v == 1
}

// SetFastStartup 开启/关闭"快速启动"（需要管理员权限）。
func SetFastStartup(on bool) error {
	v := uint32(0)
	if on {
		v = 1
	}
	k, _, err := registry.CreateKey(registry.LOCAL_MACHINE, fastStartupKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	return k.SetDWordValue("HiberbootEnabled", v)
}

// godModeFolderName 上帝模式文件夹（含 CLSID 的后缀，资源管理器会把它
// 渲染成全部控制面板项的聚合视图）。
const godModeFolderName = "GodMode.{ED7BA470-8E54-465E-825C-99712043E01C}"

// desktopGodModePath 返回桌面上帝模式文件夹路径。
func desktopGodModePath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, "Desktop", godModeFolderName)
}

// HasGodModeFolder 检查桌面是否已存在上帝模式文件夹。
func HasGodModeFolder() bool {
	p := desktopGodModePath()
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// CreateGodModeFolder 在桌面创建"上帝模式"文件夹并返回路径。
func CreateGodModeFolder() (string, error) {
	p := desktopGodModePath()
	if p == "" {
		return "", fmt.Errorf("无法定位桌面目录")
	}
	if err := os.MkdirAll(p, 0755); err != nil {
		return "", err
	}
	return p, nil
}

// GenerateBatteryReport 生成 Windows 电池健康报告 HTML（输出到用户目录），
// 返回报告路径；台式机没有电池时 powercfg 会报错。
func GenerateBatteryReport() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	out := filepath.Join(home, "battery-report.html")
	cmd := exec.Command("powercfg", "/batteryreport", "/output", out)
	data, err := cmd.CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(data)); msg != "" {
			return "", fmt.Errorf("%v: %s", err, msg)
		}
		return "", err
	}
	return out, nil
}
