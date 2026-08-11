package Cleaner

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows/registry"

	"Dusting/Window/Util"
)

// LogHook 供外部（actions 包）注入日志回调，
// 把 Cleaner 后台深度卸载的进度写进 UI 日志区。
var LogHook func(string)

var (
	modAdvapi32        = syscall.NewLazyDLL("advapi32.dll")
	procRegDeleteTreeW = modAdvapi32.NewProc("RegDeleteTreeW")
)

// deleteRegistryTree 删除注册表键及其所有子键/值。
// 返回 true 表示删除成功（含键原本不存在的情况）。
// 相比 registry.DeleteKey，RegDeleteTreeW 能整树删除含子键的键。
func deleteRegistryTree(root registry.Key, path string) bool {
	path = strings.Trim(path, `\`)
	if path == "" {
		return false
	}
	pathPtr, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	r, _, _ := procRegDeleteTreeW.Call(
		uintptr(root),
		uintptr(unsafe.Pointer(pathPtr)),
	)
	return r == 0 // ERROR_SUCCESS
}

// collectLeftoverFolders 收集卸载后需要清理的残留文件夹：
// 安装目录 + AppData / LocalAppData / ProgramData 下与程序名相关的目录。
// 返回前已过滤掉不存在或位于系统关键位置的路径。
func collectLeftoverFolders(entry UninstEntry) []string {
	targets := make([]string, 0, 6)

	// 1. 安装目录
	if loc := normalizeIconPath(entry.InstallLocation); loc != "" && Util.PathExists(loc) {
		if safeToDeleteDir(loc) {
			targets = append(targets, loc)
		}
	}

	// 2. AppData / ProgramData 下的程序残留
	name := safeDirName(entry.Name)
	if name != "" {
		for _, env := range []string{"APPDATA", "LOCALAPPDATA", "PROGRAMDATA"} {
			base := os.Getenv(env)
			if base == "" {
				continue
			}
			// 直接以程序名命名
			p := filepath.Join(base, name)
			if Util.PathExists(p) && safeToDeleteDir(p) {
				targets = append(targets, p)
			}
			// 发布者\程序名 结构（如 AppData\Roaming\Tencent\QQ）
			if pub := safeDirName(entry.Publisher); pub != "" {
				p2 := filepath.Join(base, pub, name)
				if Util.PathExists(p2) && safeToDeleteDir(p2) {
					targets = append(targets, p2)
				}
			}
		}
	}

	// 去重（保持顺序）
	seen := make(map[string]bool)
	out := make([]string, 0, len(targets))
	for _, t := range targets {
		c := filepath.Clean(t)
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// safeDirName 清理目录名：去掉非法文件名字符，防止路径注入。
func safeDirName(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range s {
		switch r {
		case '\\', '/', ':', '*', '?', '"', '<', '>', '|', '\n', '\r':
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), " .-")
	if out == "" || out == "default" || out == "Microsoft" {
		return ""
	}
	return out
}

// safeToDeleteDir 防止误删系统关键目录：
// 拒绝删除盘符根、C:\Windows 及其下、C:\Users 及其下、回收站、恢复分区等。
// 允许 C:\Program Files\<子目录>、C:\ProgramData\<子目录>（卸载残留本来就常在这）。
func safeToDeleteDir(p string) bool {
	clean := filepath.Clean(strings.TrimSpace(p))
	low := strings.ToLower(clean)
	// 盘符根（C: / C:\）
	if len(clean) <= 3 && (len(clean) == 2 && clean[1] == ':' || len(clean) == 3 && clean[1] == ':' && (clean[2] == '\\' || clean[2] == '/')) {
		return false
	}
	blockedExact := []string{
		`c:\windows`, `c:\winnt`, `c:\program files`, `c:\program files (x86)`,
		`c:\programdata`, `c:\users`, `c:\$recycle.bin`, `c:\recovery`,
		`c:\system volume information`, `c:\perflogs`,
	}
	for _, s := range blockedExact {
		if low == s {
			return false
		}
	}
	blockedPrefix := []string{
		`c:\windows`, `c:\winnt`, `c:\users`, `c:\$recycle.bin`,
		`c:\recovery`, `c:\system volume information`, `c:\perflogs`,
	}
	for _, s := range blockedPrefix {
		if strings.HasPrefix(low, s+`\`) {
			return false
		}
	}
	return true
}

// removeDirWhole 删除整个目录（含自身）：先智能清空内容，再删根目录。
func removeDirWhole(path string) bool {
	// 先递归删除内容（跳过被占用文件）
	Util.SmartCleanPath(path, true, nil)
	_ = os.Chmod(path, 0777)
	if err := os.Remove(path); err != nil {
		return false
	}
	return true
}

// deleteLeftoverRegistry 清理卸载后残留的注册表项。
// 删除：卸载注册表项自身 + HKCU/HKLM 下 Software\<程序名> 相关键。
// 返回成功删除的键数量。
func deleteLeftoverRegistry(entry UninstEntry) int {
	removed := 0

	// 1. 卸载注册表项自身（卸载器通常已删，这里兜底）
	if entry.RegistrySubKey != "" {
		hive := registry.LOCAL_MACHINE
		if strings.EqualFold(entry.RegistryHive, "HKCU") {
			hive = registry.CURRENT_USER
		}
		if deleteRegistryTree(hive, entry.RegistrySubKey) {
			removed++
		}
	}

	// 2. Software 下按程序名/发布者命名的残留键
	names := make([]string, 0, 3)
	if n := safeDirName(entry.Name); n != "" {
		names = append(names, n)
	}
	if p := safeDirName(entry.Publisher); p != "" {
		names = append(names, p)
	}
	// 发布者\程序名 组合
	if n := safeDirName(entry.Name); n != "" && len(names) >= 2 {
		names = append(names, names[1]+`\`+n)
	}
	hives := []struct {
		root registry.Key
		pre  string
	}{
		{registry.CURRENT_USER, `Software\`},
		{registry.LOCAL_MACHINE, `Software\`},
		{registry.LOCAL_MACHINE, `Software\WOW6432Node\`},
	}
	for _, n := range names {
		for _, h := range hives {
			sub := strings.TrimPrefix(h.pre+n, `\`)
			if deleteRegistryTree(h.root, sub) {
				removed++
			}
		}
	}
	return removed
}
