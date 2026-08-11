package Cleaner

import (
	"context"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows/registry"

	"Dusting/Window/Util"
)

var uninstallRoots = []registry.Key{
	registry.LOCAL_MACHINE, registry.CURRENT_USER,
}

const uninstallPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
const uninstallPathWOW = `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`

// ScanInstalled 读取注册表，列出所有已安装程序。
// 同时枚举 64 位 WOW 节点。
// pf 是可选的进度回调，传入 nil 表示不关心进度。
func ScanInstalled(pf ProgressFunc) ([]UninstEntry, error) {
	results := make([]UninstEntry, 0, 128)
	seen := make(map[string]struct{})

	if pf != nil {
		pf(0, "读取注册表…")
	}
	for i, root := range uninstallRoots {
		if err := readUninstall(root, uninstallPath, &results, seen, pf, i, len(uninstallRoots)); err != nil {
			// 忽略部分路径不存在
			_ = err
		}
		if err := readUninstall(root, uninstallPathWOW, &results, seen, pf, i, len(uninstallRoots)); err != nil {
			_ = err
		}
	}
	// 微软商店 (Appx/UWP) 应用不在传统 Uninstall 键下，单独枚举并合并
	if appx, err := scanAppxPackages(pf); err == nil && len(appx) > 0 {
		results = append(results, appx...)
	}
	if pf != nil {
		pf(1, "已安装程序扫描完成")
	}
	return results, nil
}

// --- 微软商店 (Appx/UWP) 应用枚举 ------------------------------------------

// appxAllUserStorePath 记录已安装 Appx 包（子键名 = PackageFullName）。
const appxAllUserStorePath = `SOFTWARE\Microsoft\Windows\CurrentVersion\Appx\AppxAllUserStore\Applications`

// scanAppxPackages 枚举微软商店安装的 Appx 应用。
// 传统 Uninstall 注册表键里没有商店应用；这里从 AppxAllUserStore 读取。
// 兼容两种键值格式：
//   - 新格式：子键含 Path 值，指向 <包目录>\AppxManifest.xml（Path 存在即视为已安装）
//   - 旧格式：子键含 PackageLocation + PackageUserInformation（需含 Installed 状态）
//
// 暂存(staged)但未部署/文件已被删除的包会因 manifest 不存在而自动跳过。
func scanAppxPackages(pf ProgressFunc) ([]UninstEntry, error) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, appxAllUserStorePath,
		registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return nil, err
	}
	defer k.Close()

	names, err := k.ReadSubKeyNames(0)
	if err != nil {
		return nil, err
	}
	total := len(names)
	out := make([]UninstEntry, 0, total)
	for i, fn := range names {
		if pf != nil {
			pf(0.95+float32(i)/float32(total)*0.05, "读取商店应用: "+fn)
		}
		sk, err := registry.OpenKey(registry.LOCAL_MACHINE,
			appxAllUserStorePath+`\`+fn, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		pathVal := readString(sk, "Path")
		loc := readString(sk, "PackageLocation")
		installed := pathVal != "" // 新格式：Path 指向的 manifest 存在即已安装
		if pathVal == "" {
			// 旧格式：按 PackageUserInformation（SID:Installed）判断
			installed = false
			if users, _, e := sk.GetStringsValue("PackageUserInformation"); e == nil {
				for _, u := range users {
					if idx := strings.LastIndex(u, ":"); idx >= 0 && strings.EqualFold(u[idx+1:], "Installed") {
						installed = true
						break
					}
				}
			}
		}
		sk.Close()

		manifestPath := pathVal
		if manifestPath == "" && loc != "" {
			manifestPath = filepath.Join(loc, "AppxManifest.xml")
		}
		if !installed || manifestPath == "" || !Util.PathExists(manifestPath) {
			continue
		}
		// bundle 包的 Path 指向 <包根>\AppxMetadata\AppxBundleManifest.xml，
		// 目录需要提升到包根，才能同时找到 AppxManifest.xml 与 AppxMetadata。
		pkgDir := filepath.Dir(manifestPath)
		if strings.HasSuffix(strings.ToLower(manifestPath), `\appxmetadata\appxbundlemanifest.xml`) {
			pkgDir = filepath.Dir(pkgDir)
		}
		name, ver, _ := parsePackageFullName(fn)
		if name == "" {
			continue
		}
		dispName, dispPub := readAppxManifest(pkgDir, name)
		out = append(out, UninstEntry{
			Name:            dispName,
			Publisher:       dispPub,
			Version:         ver,
			InstallLocation: pkgDir,
			RegistryKey:     "Appx: " + fn,
			Category:        "微软商店",
			// UWP 无传统卸载命令；用 PowerShell 的 Remove-AppxPackage 作为
			// 卸载入口，深度卸载流程（runUninstallerAndWait）可直接执行它。
			UninstallString: `powershell -NoProfile -NonInteractive -Command "Remove-AppxPackage -Package '` + fn + `'"`,
		})
	}
	return out, nil
}

// parsePackageFullName 解析 AppxAllUserStore 子键名。
// 常见格式：<Name>_<Version>_<Architecture>_<PublisherId>，
// 其中 Name 段规范上只含字母数字与点（不含下划线）；
// Architecture 段后可能带 "~"（如 ..._neutral_~_8wekyb3d8bbwe）
// 或空段（..._x64__8wekyb3d8bbwe），因此：
//
//	Name = 首段、Version = 第二段、PublisherId = 末段。
func parsePackageFullName(fn string) (name, version, publisherID string) {
	parts := strings.Split(fn, "_")
	if len(parts) < 4 {
		return "", "", ""
	}
	name = parts[0]
	version = parts[1]
	publisherID = parts[len(parts)-1]
	return
}

// readAppxManifest 读取包目录的清单文件，提取 DisplayName / PublisherDisplayName。
// 普通包读 AppxManifest.xml；bundle 包读 AppxMetadata\AppxBundleManifest.xml。
// 值为 "ms-resource:xxx" 资源引用（无法直接解析）时回退到包名美化结果。
func readAppxManifest(pkgDir, fallbackName string) (name, publisher string) {
	candidates := []string{
		filepath.Join(pkgDir, "AppxManifest.xml"),
		filepath.Join(pkgDir, "AppxMetadata", "AppxBundleManifest.xml"),
	}
	var data []byte
	for _, c := range candidates {
		if b, err := os.ReadFile(c); err == nil {
			data = b
			break
		}
	}
	if len(data) == 0 {
		return beautifyPackageName(fallbackName), ""
	}
	var m struct {
		Identity struct {
			Name string `xml:"Name"`
		} `xml:"Identity"`
		Properties struct {
			DisplayName          string `xml:"DisplayName"`
			PublisherDisplayName string `xml:"PublisherDisplayName"`
		} `xml:"Properties"`
	}
	if err := xml.Unmarshal(data, &m); err != nil {
		return beautifyPackageName(fallbackName), ""
	}
	name = strings.TrimSpace(m.Properties.DisplayName)
	if name == "" || strings.HasPrefix(strings.ToLower(name), "ms-resource:") {
		name = beautifyPackageName(fallbackName)
	}
	publisher = strings.TrimSpace(m.Properties.PublisherDisplayName)
	if strings.HasPrefix(strings.ToLower(publisher), "ms-resource:") {
		publisher = ""
	}
	return name, publisher
}

// beautifyPackageName 把完整包名美化成人可读名称：
// Microsoft.WindowsCalculator → WindowsCalculator。
func beautifyPackageName(pkgName string) string {
	seg := pkgName
	if i := strings.LastIndex(pkgName, "."); i >= 0 {
		seg = pkgName[i+1:]
	}
	seg = strings.TrimSpace(seg)
	if seg == "" || len(seg) < 2 {
		return pkgName
	}
	return seg
}

func readUninstall(root registry.Key, sub string, out *[]UninstEntry, seen map[string]struct{}, pf ProgressFunc, rootIdx, rootTotal int) error {
	k, err := registry.OpenKey(root, sub, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()

	names, err := k.ReadSubKeyNames(0)
	if err != nil {
		return err
	}
	total := len(names)
	if total == 0 {
		return nil
	}
	// 把 rootIdx 折算到 0~0.95 段，给两个根之间留点空间
	base := float32(rootIdx) / float32(rootTotal) * 0.95
	step := 0.95 / float32(rootTotal) / float32(total)
	for i, name := range names {
		if pf != nil {
			pf(base+float32(i)*step, "读取: "+name)
		}
		key := fmt.Sprintf(`%s\%s`, sub, name)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		sk, err := registry.OpenKey(root, key, registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		entry := UninstEntry{
			RegistryKey:     fmt.Sprintf(`%s\{%s}`, rootName(root), key),
			RegistryHive:    rootName(root),
			RegistrySubKey:  key,
			InstallLocation: readString(sk, "InstallLocation"),
			Publisher:       readString(sk, "Publisher"),
			Version:         readString(sk, "DisplayVersion"),
			UninstallString: readString(sk, "UninstallString"),
			InstallDate:     readString(sk, "InstallDate"),
			Name:            readString(sk, "DisplayName"),
			DisplayIcon:     readString(sk, "DisplayIcon"),
		}
		entry.EstimatedSizeKB, _ = readInt(sk, "EstimatedSize")
		if strings.TrimSpace(entry.Name) == "" {
			sk.Close()
			continue
		}
		// 判定分类：系统组件(SystemComponent/NoRemove=1) > 无卸载命令的商店应用 > 普通应用
		sysComp, _ := readInt(sk, "SystemComponent")
		noRemove, _ := readInt(sk, "NoRemove")
		switch {
		case sysComp == 1 || noRemove == 1:
			entry.Category = "系统组件"
		case strings.TrimSpace(entry.UninstallString) == "":
			entry.Category = "微软商店"
		default:
			entry.Category = "用户安装应用"
		}
		// 预计算图标源路径（扫描阶段一次性完成，UI 直接使用，避免每帧解析）
		entry.IconSource = resolveUninstallIcon(entry)
		// 有些是更新包（KBxxx），这里也展示，由用户自行决定
		*out = append(*out, entry)
		sk.Close()
	}
	return nil
}

func readString(k registry.Key, name string) string {
	s, _, err := k.GetStringValue(name)
	if err != nil {
		return ""
	}
	return s
}

func readInt(k registry.Key, name string) (int64, error) {
	v, _, err := k.GetIntegerValue(name)
	if err != nil {
		return 0, err
	}
	return int64(v), nil
}

func rootName(k registry.Key) string {
	switch k {
	case registry.LOCAL_MACHINE:
		return "HKLM"
	case registry.CURRENT_USER:
		return "HKCU"
	}
	return "?"
}

// RunUninstall 深度卸载：启动卸载程序并等待其结束后，
// 自动清理程序残留的文件夹（安装目录 / AppData / ProgramData）与相关注册表项。
// 整个流程在后台 goroutine 中执行，不阻塞 UI。
func RunUninstall(entry UninstEntry) error {
	cmd := entry.UninstallString
	if cmd == "" {
		return fmt.Errorf("无卸载命令")
	}
	go runDeepUninstall(entry)
	return nil
}

// runDeepUninstall 后台执行深度卸载的完整流程。
func runDeepUninstall(entry UninstEntry) {
	logf := func(format string, args ...interface{}) {
		if LogHook != nil {
			LogHook(fmt.Sprintf(format, args...))
		}
	}
	logf("开始深度卸载: %s", entry.Name)

	// 1. 运行官方卸载程序并等待退出
	if err := runUninstallerAndWait(entry.UninstallString); err != nil {
		logf("卸载程序启动/运行异常: %v（继续清理残留）", err)
	}

	// 2. 卸载器退出后通常还有子进程/延迟写盘，稍等片刻再清理
	logf("等待卸载程序收尾…")
	time.Sleep(3 * time.Second)

	// 3. 清理残留文件夹
	folders := collectLeftoverFolders(entry)
	removedFolders := 0
	for _, p := range folders {
		if removeDirWhole(p) {
			removedFolders++
			logf("  ✓ 已删除残留目录: %s", p)
		} else {
			logf("  ⊘ 残留目录删除失败（可能被占用）: %s", p)
		}
	}

	// 4. 清理残留注册表
	removedKeys := deleteLeftoverRegistry(entry)

	logf("深度卸载完成：删除 %d 个残留文件夹，清理 %d 个注册表项",
		removedFolders, removedKeys)
}

// runUninstallerAndWait 执行 UninstallString 并等待进程退出。
// 卸载程序可能需要 UAC 确认或用户交互，属正常等待。
// 若超过 10 分钟仍未退出（某些卸载器会驻留后台进程），强制结束并继续清理残留。
func runUninstallerAndWait(cmd string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	// 用 cmd /c 包裹：支持带引号的完整命令行
	c := exec.CommandContext(ctx, "cmd", "/c", cmd)
	err := c.Run()
	if ctx.Err() == context.DeadlineExceeded {
		return fmt.Errorf("等待卸载程序超时（10 分钟）")
	}
	return err
}

// --- 图标源路径解析 --------------------------------------------------------

// ResolveInstallDir 解析程序的安装位置（供 UI"打开目录"使用）：
//  1. 优先 InstallLocation（存在即返回）
//  2. InstallLocation 缺失/无效时，从 UninstallString 提取 exe 所在目录
// 全部无效返回 ""。
func ResolveInstallDir(entry UninstEntry) string {
	if loc := normalizeIconPath(entry.InstallLocation); loc != "" && Util.PathExists(loc) {
		if isFile(loc) {
			return filepath.Dir(loc)
		}
		return loc
	}
	if entry.UninstallString != "" {
		exe := normalizeIconPath(exeFromUninstallString(entry.UninstallString))
		if exe != "" && Util.PathExists(exe) {
			if isFile(exe) {
				return filepath.Dir(exe)
			}
			return exe
		}
	}
	return ""
}

// isFile 判断路径是文件（存在且非目录）。
func isFile(p string) bool {
	info, err := os.Stat(p)
	if err != nil {
		return false
	}
	return !info.IsDir()
}

// stripIconIndex 去掉 DisplayIcon 中的 ",N" 索引后缀（如 "C:\a\b.exe,0"）。
func stripIconIndex(source string) string {
	if idx := strings.LastIndex(source, ","); idx > 0 {
		tail := source[idx+1:]
		isIndex := true
		for _, r := range tail {
			if r < '0' || r > '9' {
				isIndex = false
				break
			}
		}
		if isIndex {
			return source[:idx]
		}
	}
	return source
}

// normalizeIconPath 规范化图标路径：去引号、展开环境变量、去掉 ",N" 后缀。
func normalizeIconPath(source string) string {
	s := strings.TrimSpace(source)
	s = strings.Trim(s, `"`)
	s = os.ExpandEnv(s)
	return stripIconIndex(s)
}

// exeFromUninstallString 从 UninstallString 中抠出 .exe 路径。
// 例：`"C:\Program Files\Foo\unins000.exe" /S` → `"C:\Program Files\Foo\unins000.exe"`
func exeFromUninstallString(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, `"`) {
		end := strings.Index(s[1:], `"`)
		if end > 0 {
			return s[1 : end+1]
		}
	}
	if idx := strings.IndexAny(s, " \t"); idx > 0 {
		return s[:idx]
	}
	return s
}

// resolveUninstallIcon 从注册表条目解析出一个真实存在、可用于提取图标的路径。
// 依次尝试：DisplayIcon → UninstallString 的 exe → InstallLocation 下与程序同名的 exe。
// 全部失败返回 ""（UI 回退为字母占位）。
func resolveUninstallIcon(entry UninstEntry) string {
	candidates := make([]string, 0, 4)
	if entry.DisplayIcon != "" {
		candidates = append(candidates, entry.DisplayIcon)
	}
	if entry.UninstallString != "" {
		candidates = append(candidates, exeFromUninstallString(entry.UninstallString))
	}
	loc := normalizeIconPath(entry.InstallLocation)
	if strings.HasSuffix(strings.ToLower(loc), ".exe") {
		candidates = append(candidates, loc)
	}
	for _, c := range candidates {
		p := normalizeIconPath(c)
		if p == "" {
			continue
		}
		if Util.PathExists(p) {
			return p
		}
	}
	// 兜底：在安装目录里寻找与程序名匹配的 exe
	if loc != "" && Util.PathExists(loc) {
		if exe := findMatchingExe(loc, entry.Name); exe != "" {
			return exe
		}
	}
	return ""
}

// findMatchingExe 在安装目录里找一个与程序名最匹配的 exe。
// 找不到精确匹配时返回目录下第一个 exe（通常就是主程序）。
func findMatchingExe(dir, programName string) string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	target := strings.ToLower(strings.TrimSpace(programName))
	target = strings.TrimSuffix(target, ".exe")
	target = strings.TrimSpace(target)

	var exes []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.HasSuffix(strings.ToLower(e.Name()), ".exe") {
			exes = append(exes, filepath.Join(dir, e.Name()))
		}
	}
	if len(exes) == 0 {
		return ""
	}
	// 精确匹配
	for _, exe := range exes {
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(exe), ".exe"))
		if base == target {
			return exe
		}
	}
	// 模糊匹配：去掉常见版本/位数后缀后再比对
	clean := func(s string) string {
		for _, suf := range []string{" (x64)", " (x86)", " 64-bit", " 32-bit", " setup", " installer"} {
			s = strings.TrimSuffix(s, strings.ToLower(suf))
			s = strings.TrimSuffix(s, suf)
		}
		return strings.TrimSpace(s)
	}
	t2 := clean(target)
	for _, exe := range exes {
		base := strings.ToLower(strings.TrimSuffix(filepath.Base(exe), ".exe"))
		b2 := clean(base)
		if b2 != "" && (strings.Contains(b2, t2) || strings.Contains(t2, b2)) {
			return exe
		}
	}
	// 兜底：返回第一个 exe
	return exes[0]
}
