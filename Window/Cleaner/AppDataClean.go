package Cleaner

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows/registry"

	"Dusting/Window/Util"
)

// ─── 固定清理目标 ───────────────────────────────────────────────────────────

var appdataFixed = []struct {
	Category string
	Name     string
	EnvKey   string
	SubPath  string
	Note     string
}{
	{"用户缓存", "本地 Temp", "LOCALAPPDATA", "Temp", "用户级临时文件，程序会自动重建"},
	{"用户缓存", "Roaming Temp", "APPDATA", "", "AppData\\Roaming\\Temp（如存在）"},
	{"浏览器", "Chrome 缓存", "LOCALAPPDATA", `Google\Chrome\User Data\Default\Cache`, "浏览器缓存，关闭 Chrome 后清理更完整"},
	{"浏览器", "Chrome GPUCache", "LOCALAPPDATA", `Google\Chrome\User Data\Default\GPUCache`, "GPU 着色器缓存，可安全删除"},
	{"浏览器", "Edge 缓存", "LOCALAPPDATA", `Microsoft\Edge\User Data\Default\Cache`, "浏览器缓存，关闭 Edge 后清理更完整"},
	{"浏览器", "Edge GPUCache", "LOCALAPPDATA", `Microsoft\Edge\User Data\Default\GPUCache`, "GPU 着色器缓存，可安全删除"},
	{"浏览器", "Firefox 缓存", "LOCALAPPDATA", `Mozilla\Firefox\Profiles`, "仅清理各配置文件内的 cache 子目录，书签/密码等数据不受影响"},
	{"系统组件", "Windows 缩略图", "LOCALAPPDATA", `Microsoft\Windows\Explorer`, "缩略图缓存数据库，系统自动重建"},
	{"系统组件", "IE/Edge 旧缓存", "LOCALAPPDATA", `Microsoft\Windows\INetCache`, "旧版浏览器临时文件"},
	{"系统组件", "诊断数据", "LOCALAPPDATA", `Microsoft\Windows\WER`, "Windows 错误报告，不影响系统"},
	{"系统组件", "CrashDumps", "LOCALAPPDATA", `CrashDumps`, "程序崩溃转储，无影响"},
}

// ─── Firefox 白名单 ───────────────────────────────────────────────────────────

var firefoxCacheSubDirs = []string{
	"cache2", "startupCache", "OfflineCache",
	"thumbnails", "shader-cache", "Cache",
}

// ─── 安全缓存白名单（程序会自动重建）──────────────────────────────────────────

var safeCacheNames = map[string]bool{
	"cache":             true,
	"gpucache":          true,
	"code cache":        true,
	"cache2":            true,
	"startupcache":      true,
	"shader-cache":      true,
	"shadercache":       true,
	"grshadercache":     true,
	"graphitedawncache": true,
	"dawncache":         true,
	"dawnwebgpucache":   true,
	"offlinecache":      true,
	"cacheddata":        true,
	"crashpad":          true,
	"crashreports":      true,
	"crashdumps":        true,
	"crash reports":     true,
	"blob_storage":      true,
	"cachestorage":      true,
	"thumbnails":        true,
	"logs":              true,
	"log":               true,
	"dumps":             true,
}

// ─── 文件扩展名判断用 ──────────────────────────────────────────────────────

// exeExtensions 可执行/二进制扩展名 — 发现则说明目录可能属于便携版或仍安装的程序。
var exeExtensions = map[string]bool{
	".exe": true, ".dll": true, ".sys": true, ".msi": true,
	".so": true, ".dylib": true, ".bin": true, ".scr": true, ".ocx": true,
	".pyd": true, ".node": true, ".wasm": true,
}

// uninstallMarkers 前缀/模式 — 明确标识该目录是某程序的卸载残留。
var uninstallMarkers = []string{
	"unins000", "uninstall", "uninst", "uninstal",
}

// cacheTrashExts 纯缓存/日志/临时文件扩展名。
var cacheTrashExts = map[string]bool{
	".log": true, ".tmp": true, ".temp": true, ".cache": true,
	".etl": true, ".dmp": true, ".hdmp": true, ".mdmp": true,
	".trc": true, ".trace": true,
}

// configExts 配置/数据扩展名 — 含用户数据的信号。
var configExts = map[string]bool{
	".json": true, ".xml": true, ".yaml": true, ".yml": true, ".toml": true,
	".ini": true, ".cfg": true, ".conf": true, ".properties": true,
	".sqlite": true, ".sqlite3": true, ".db": true, ".sqlitedb": true,
	".dat": true, ".ldb": true, ".leveldb": true,
}

// ─── 全局缓存 ──────────────────────────────────────────────────────────────

var (
	installedProgNames []string
	installedInited    bool
	runningProcNames   []string
	runningInited      bool
)

// ─── 已安装程序检测 ────────────────────────────────────────────────────────

var uninstRegistryPaths = []struct {
	root registry.Key
	path string
}{
	{registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Microsoft\Windows\CurrentVersion\Uninstall`},
	{registry.CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`},
}

func initInstalledSet() {
	if installedInited {
		return
	}
	installedInited = true
	seen := make(map[string]struct{})
	for _, rp := range uninstRegistryPaths {
		k, err := registry.OpenKey(rp.root, rp.path, registry.ENUMERATE_SUB_KEYS|registry.QUERY_VALUE)
		if err != nil {
			continue
		}
		names, err := k.ReadSubKeyNames(0)
		k.Close()
		if err != nil {
			continue
		}
		for _, sub := range names {
			sk, err := registry.OpenKey(rp.root, rp.path+`\`+sub, registry.QUERY_VALUE)
			if err != nil {
				continue
			}
			dn, _, err := sk.GetStringValue("DisplayName")
			sk.Close()
			if err != nil || strings.TrimSpace(dn) == "" {
				continue
			}
			n := normalizeName(dn)
			if n == "" {
				continue
			}
			if _, ok := seen[n]; ok {
				continue
			}
			seen[n] = struct{}{}
			installedProgNames = append(installedProgNames, n)
		}
	}
}

// ─── 运行进程检测 ──────────────────────────────────────────────────────────

var (
	modKernel32         = syscall.NewLazyDLL("kernel32.dll")
	procCreateSnapshot  = modKernel32.NewProc("CreateToolhelp32Snapshot")
	procProcess32FirstW = modKernel32.NewProc("Process32FirstW")
	procProcess32NextW  = modKernel32.NewProc("Process32NextW")
	procCloseHandle     = modKernel32.NewProc("CloseHandle")
)

const (
	th32csSnapProcess = 0x00000002
	maxPath           = 260
)

type processEntry32W struct {
	Size            uint32
	CntUsage        uint32
	ProcessID       uint32
	DefaultHeapID   uintptr
	ModuleID        uint32
	CntThreads      uint32
	ParentProcessID uint32
	PriClassBase    int32
	Flags           uint32
	ExeFile         [maxPath]uint16
}

func initRunningSet() {
	if runningInited {
		return
	}
	runningInited = true
	h, _, _ := procCreateSnapshot.Call(th32csSnapProcess, 0)
	if h == 0 || h == uintptr(^uintptr(0)) {
		return
	}
	defer procCloseHandle.Call(h)
	var pe processEntry32W
	pe.Size = uint32(unsafe.Sizeof(pe))
	r, _, _ := procProcess32FirstW.Call(h, uintptr(unsafe.Pointer(&pe)))
	if r == 0 {
		return
	}
	seen := make(map[string]struct{})
	for {
		name := strings.ToLower(syscall.UTF16ToString(pe.ExeFile[:]))
		name = strings.TrimSuffix(name, ".exe")
		if name != "" {
			if _, ok := seen[name]; !ok {
				seen[name] = struct{}{}
				runningProcNames = append(runningProcNames, name)
			}
		}
		r, _, _ = procProcess32NextW.Call(h, uintptr(unsafe.Pointer(&pe)))
		if r == 0 {
			break
		}
	}
}

// ─── 名称匹配 ───────────────────────────────────────────────────────────────

func normalizeName(s string) string {
	s = strings.ToLower(s)
	for _, sfx := range []string{" inc", " llc", " ltd", " corp", " co.", " gmbh", " s.a.", " s.l.", " srl", " ag", " plc", " llp"} {
		s = strings.TrimSuffix(s, sfx)
	}
	s = removeParens(s)
	b := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			b = append(b, c)
		}
	}
	return strings.TrimSpace(string(b))
}

func removeParens(s string) string {
	for {
		l := strings.IndexAny(s, "([（【")
		r := strings.LastIndexAny(s, ")]）】")
		if l >= 0 && r > l {
			s = s[:l] + s[r+1:]
		} else {
			break
		}
	}
	return s
}

func fuzzyMatchInstalled(dirName string) bool {
	initInstalledSet()
	n := strings.ToLower(dirName)
	n = removeParens(n)
	n = strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			return r
		}
		return -1
	}, n)
	if n == "" {
		return false
	}

	dirToProg := map[string]string{
		"google":        "google chrome",
		"mozilla":       "mozilla firefox",
		"chromium":      "chromium",
		"bravesoftware": "brave",
		"signal":        "signal",
		"discord":       "discord",
		"slack":         "slack",
		"spotify":       "spotify",
		"whatsapp":      "whatsapp",
		"telegram":      "telegram",
		"zoom":          "zoom",
		"notion":        "notion",
		"postman":       "postman",
		"figma":         "figma",
		"docker":        "docker",
		"obsidian":      "obsidian",
		"vscode":        "visual studio code",
		"code":          "visual studio code",
		"cursor":        "cursor",
		"jetbrains":     "jetbrains",
		"squirreltemp":  "discord",
	}
	if mapped, ok := dirToProg[n]; ok {
		for _, inst := range installedProgNames {
			if strings.Contains(inst, mapped) {
				return true
			}
		}
	}
	for _, inst := range installedProgNames {
		if n == inst {
			return true
		}
		if len(n) >= 3 && strings.Contains(inst, n) {
			return true
		}
		if len(inst) >= 3 && strings.Contains(n, inst) {
			return true
		}
	}
	return false
}

func isRunning(dirName string) bool {
	initRunningSet()
	n := strings.ToLower(dirName)
	for _, p := range runningProcNames {
		if p == n || strings.Contains(p, n) || strings.Contains(n, p) {
			return true
		}
	}
	dirToProc := map[string]string{"google": "chrome", "mozilla": "firefox"}
	if proc, ok := dirToProc[n]; ok {
		for _, p := range runningProcNames {
			if strings.Contains(p, proc) || strings.Contains(proc, p) {
				return true
			}
		}
	}
	return false
}

// ─── 孤儿目录分析（多信号采样）─────────────────────────────────────────────

// orphanScore 描述对一个疑似孤儿目录的分析结果。
type orphanScore struct {
	hasExe             bool // 是否发现可执行文件 (.exe/.dll/.sys/.msi/…)
	hasUninstallMarker bool // 是否发现明确卸载残留标志
	hasOnlyTrash       bool // 所有文件都是缓存/日志/临时类型
	totalFiles         int  // 扫描过的文件总数
	cacheFileCount     int  // 缓存/日志类文件数
	configFileCount    int  // 配置文件数
	newestAge          int  // 最新文件的距今修改天数（≤0 表示未知）
}

// dirAge 返回目录最后一次修改距今的天数。出错返回 -1。
func dirAge(path string) int {
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return int(time.Since(info.ModTime()).Hours() / 24)
}

// orphanLevel 根据 orphanScore 返回最终判定等级：
//
//	"sure"     → 僵尸目录·确认  （有卸载标记，无论年龄）
//	"zombie"   → 僵尸目录        （≥30天无活动 + 无可执行文件）
//	"recent"   → 可能残留        （<30天但无安装记录 + 无可执行文件）
//	"portable" → 可能为便携版    （含可执行文件，不列入清理项）
//	"skip"     → 跳过
func (s orphanScore) level() string {
	// 1) 有明确卸载标记 → 100% 确认
	if s.hasUninstallMarker {
		return "sure"
	}
	// 2) 无可执行文件 = 纯数据目录
	if !s.hasExe {
		if s.newestAge >= 30 {
			return "zombie" // 超过 30 天无活动
		}
		if s.newestAge > 0 {
			return "recent" // 30 天内仍有活动
		}
		// newestAge ≤ 0：无法获取时间（权限或被删除），按全是垃圾文件判断
		if s.totalFiles > 0 && s.cacheFileCount == s.totalFiles {
			return "zombie" // 全部是缓存类文件，安全当僵尸
		}
		return "recent" // 保守：归为近期残留
	}
	// 3) 含可执行文件 → 可能为便携版应用
	return "portable"
}

// note 返回对应的用户提示.
func (s orphanScore) note(level string) string {
	ageStr := ""
	if s.newestAge > 0 {
		ageStr = "，距今未修改约 " + itoa(s.newestAge) + " 天"
	}
	switch level {
	case "sure":
		return "已确认含卸载残留标记" + ageStr + "，可安全删除整个目录"
	case "zombie":
		extra := ""
		if s.totalFiles > 0 && s.cacheFileCount == s.totalFiles {
			extra = "，内容全部为缓存/日志"
		}
		return "超过 30 天无活动" + extra + ageStr + "，可安全删除整个目录"
	case "recent":
		return "近期仍有活动" + ageStr + "，程序可能仍在使用，请谨慎"
	case "portable":
		return "含可执行文件，可能为便携版应用，不作为清理项"
	}
	return ""
}

// formatAgeDays 把天数转为列表展示用的简短标签（始终显示实际天数）。
// 格式："今天" / "3天" / "120天" / "450天"
func formatAgeDays(days int) string {
	if days <= 0 {
		return ""
	}
	if days < 1 {
		return "今天"
	}
	return itoa(days) + "天"
}

// analyzeOrphanDir 对一个疑似孤儿目录做快速文件采样。
// 最多扫描 maxSample 个文件；一旦发现可执行文件 + 卸载标记则立即终止。
const maxSample = 500

func analyzeOrphanDir(dir string) orphanScore {
	s := orphanScore{newestAge: -1}

	// 第一遍：只看顶层目录名本身，快速判断有无 Uninstall 子目录
	topEntries, err := os.ReadDir(dir)
	if err != nil {
		return s
	}
	for _, e := range topEntries {
		enl := strings.ToLower(e.Name())
		for _, m := range uninstallMarkers {
			if strings.HasPrefix(enl, m) {
				s.hasUninstallMarker = true
				break
			}
		}
		if s.hasUninstallMarker {
			break
		}
	}

	// 第二遍：采样文件内容
	sampled := 0
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			// 子目录名也检查卸载标记（如 "Uninstall" 子目录）
			if !s.hasUninstallMarker {
				dnl := strings.ToLower(d.Name())
				for _, m := range uninstallMarkers {
					if strings.HasPrefix(dnl, m) || dnl == m {
						s.hasUninstallMarker = true
						break
					}
				}
			}
			return nil
		}

		sampled++
		s.totalFiles++

		// 更新最新文件时间
		info, err := d.Info()
		if err == nil {
			age := int(time.Since(info.ModTime()).Hours() / 24)
			if s.newestAge < 0 || age < s.newestAge {
				s.newestAge = age
			}
		}

		ext := strings.ToLower(filepath.Ext(d.Name()))

		// 可执行文件
		if exeExtensions[ext] {
			s.hasExe = true
			if s.hasUninstallMarker {
				return filepath.SkipAll // 二者都满足，不需要更多证据
			}
		}

		// 卸载标记文件
		if !s.hasUninstallMarker {
			base := strings.ToLower(d.Name())
			for _, m := range uninstallMarkers {
				if strings.HasPrefix(base, m) || strings.Contains(base, m) {
					s.hasUninstallMarker = true
					break
				}
			}
		}

		// 统计文件类型
		if cacheTrashExts[ext] {
			s.cacheFileCount++
		}
		if configExts[ext] {
			s.configFileCount++
		}

		// 采样上限
		if sampled >= maxSample {
			return filepath.SkipAll
		}
		return nil
	})

	// 纯垃圾判定：所有采样文件都是缓存/日志/临时类型
	if s.totalFiles > 0 && s.cacheFileCount == s.totalFiles-s.configFileCount {
		s.hasOnlyTrash = true
	}

	// 兜底：如果文件采样没拿到时间（目录内全是子目录/权限不足），用目录自身的修改时间
	if s.newestAge <= 0 {
		s.newestAge = dirAge(dir)
	}

	return s
}

// ─── 扫描入口 ───────────────────────────────────────────────────────────────

func ScanAppData(pf ProgressFunc) []ScanItem {
	installedInited = false
	runningInited = false
	installedProgNames = nil
	runningProcNames = nil

	items := make([]ScanItem, 0, 64)
	if pf != nil {
		pf(0, "开始扫描 AppData…")
	}

	// 阶段 1：固定项（~0% – 30%）
	fixedTotal := len(appdataFixed)
	for i, t := range appdataFixed {
		if pf != nil {
			pf(float32(i)/float32(fixedTotal+1)*0.3, "固定项: "+t.Name)
		}
		base := os.Getenv(t.EnvKey)
		if base == "" {
			continue
		}
		var path string
		if t.SubPath == "" {
			path = filepath.Join(base, "Temp")
			if !Util.PathExists(path) {
				continue
			}
		} else {
			path = filepath.Join(base, t.SubPath)
		}
		if !Util.PathExists(path) {
			continue
		}

		if t.Name == "Firefox 缓存" {
			items = append(items, scanFirefoxCaches(path, pf)...)
			continue
		}

		items = append(items, ScanItem{
			ID:       appdataID(i, t.Name),
			Category: t.Category,
			Name:     t.Name,
			Path:     path,
			Size:     Util.DirSize(path),
			Selected: true,
			IsDir:    true,
			Note:     t.Note,
		})
	}

	// 阶段 2：孤儿目录 + 安全缓存（~30% – 95%）
	items = append(items, scanAppDataDynamic(items, pf)...)

	items = dedupItems(items)
	if pf != nil {
		pf(1, "AppData 扫描完成")
	}
	return items
}

// ─── Firefox ────────────────────────────────────────────────────────────────

func scanFirefoxCaches(profilesDir string, pf ProgressFunc) []ScanItem {
	var out []ScanItem
	entries, err := os.ReadDir(profilesDir)
	if err != nil {
		return out
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		profile := filepath.Join(profilesDir, e.Name())
		for _, sub := range firefoxCacheSubDirs {
			p := filepath.Join(profile, sub)
			if !Util.PathExists(p) {
				continue
			}
			out = append(out, ScanItem{
				ID:       "appdata-firefox-" + sanitize(filepath.ToSlash(p)),
				Category: "浏览器",
				Name:     "Firefox 缓存 - " + e.Name() + "/" + sub,
				Path:     p,
				Size:     Util.DirSize(p),
				Selected: true,
				IsDir:    true,
				Note:     "Firefox 配置内的缓存子目录，书签/密码等数据不受影响",
			})
		}
	}
	return out
}

// ─── 动态发现：孤儿目录 + 缓存 ────────────────────────────────────────────────

// scanAppDataDynamic 扫描 LOCALAPPDATA 下每个顶层文件夹，全量展示不遗漏。
// 每个文件夹都会出现在结果中，按类型分到不同分类：
//
//	已安装程序   → 程序仍安装，仅列出内部安全缓存子目录
//	僵尸目录·确认 → 含卸载标记，可安全删除整个目录
//	僵尸目录     → ≥30天无活动 + 无可执行文件
//	可能残留     → <30天无安装记录
//	便携版应用   → 含可执行文件，不建议删除
//	受保护目录   → Packages/Programs（系统管理数据）
func scanAppDataDynamic(fixed []ScanItem, pf ProgressFunc) []ScanItem {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return nil
	}

	initInstalledSet()
	initRunningSet()

	// "受保护但展示"的目录：不跳过，而是标记为受保护
	protectedRoots := map[string]string{
		"packages": "UWP/Appx 应用内部数据，由系统管理，不建议清理",
		"programs": "用户级安装程序本体数据，删除可能导致程序异常",
	}
	// temp 已由固定项"本地 Temp"覆盖，且已在该固定项中清理，无需再出现
	skipTemp := true

	var out []ScanItem
	entries, err := os.ReadDir(base)
	if err != nil {
		return out
	}
	total := len(entries)
	idx := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		en := e.Name()
		enl := strings.ToLower(en)
		if skipTemp && enl == "temp" {
			continue
		}
		dir := filepath.Join(base, en)
		if hasFixedPath(fixed, dir) {
			continue
		}
		if pf != nil {
			pf(0.3+float32(idx)/float32(total)*0.65, "动态发现: "+en)
		}
		idx++

		// ── 受保护目录：展示但不建议清理 ──
		if note, isProtected := protectedRoots[enl]; isProtected {
			out = append(out, ScanItem{
				ID:       "appdata-protected-" + sanitize(filepath.ToSlash(dir)),
				Category: "受保护目录",
				Name:     en,
				Path:     dir,
				Size:     0,
				Selected: false,
				IsDir:    true,
				Note:     note,
			})
			continue
		}

		// ── A) 已安装程序：展示根目录 + 内部安全缓存 ──
		if fuzzyMatchInstalled(en) {
			running := isRunning(en)
			runningNote := ""
			if running {
				runningNote = "（程序正在运行）"
			}
			// 根目录：仅展示信息，不参与清理
			out = append(out, ScanItem{
				ID:       "appdata-installed-" + sanitize(filepath.ToSlash(dir)),
				Category: "已安装程序",
				Name:     en,
				Path:     dir,
				Size:     0,
				Selected: false,
				IsDir:    true,
				Note:     "程序仍安装，仅列出内部安全缓存子目录供清理" + runningNote,
			})
			// 内部安全缓存
			cacheItems := scanDirSafeCaches(dir, base, "动态发现", true, pf)
			for i := range cacheItems {
				if running {
					cacheItems[i].Note += "（程序正在运行）"
				}
			}
			out = append(out, cacheItems...)
			continue
		}

		// ── B) 不在安装列表中 → 文件采样分析 ──
		if pf != nil {
			pf(0.3+float32(idx)/float32(total)*0.65+0.005, "分析: "+en)
		}
		score := analyzeOrphanDir(dir)
		lv := score.level()
		running := isRunning(en)

		switch {
		case lv == "sure":
			ageLabel := formatAgeDays(score.newestAge)
			if ageLabel != "" {
				ageLabel = " · " + ageLabel
			}
			out = append(out, ScanItem{
				ID:       "appdata-orphan-sure-" + sanitize(filepath.ToSlash(dir)),
				Category: "僵尸目录·确认",
				Name:     en + ageLabel,
				Path:     dir,
				Size:     Util.DirSize(dir),
				Selected: false,
				IsDir:    true,
				Note:     score.note(lv),
			})

		case lv == "zombie":
			ageLabel := formatAgeDays(score.newestAge)
			if ageLabel != "" {
				ageLabel = " · " + ageLabel
			}
			out = append(out, ScanItem{
				ID:       "appdata-orphan-" + sanitize(filepath.ToSlash(dir)),
				Category: "僵尸目录",
				Name:     en + ageLabel,
				Path:     dir,
				Size:     Util.DirSize(dir),
				Selected: false,
				IsDir:    true,
				Note:     score.note(lv),
			})

		case lv == "recent":
			ageLabel := formatAgeDays(score.newestAge)
			if ageLabel != "" {
				ageLabel = " · " + ageLabel
			}
			out = append(out, ScanItem{
				ID:       "appdata-orphan-recent-" + sanitize(filepath.ToSlash(dir)),
				Category: "可能残留",
				Name:     en + ageLabel,
				Path:     dir,
				Size:     Util.DirSize(dir),
				Selected: false,
				IsDir:    true,
				Note:     score.note(lv),
			})

		case lv == "portable":
			// 含可执行文件 → 便携版应用：展示根目录（不清理）+ 内部安全缓存
			runningTag := ""
			if running {
				runningTag = "，当前正在运行"
			}
			out = append(out, ScanItem{
				ID:       "appdata-portable-" + sanitize(filepath.ToSlash(dir)),
				Category: "便携版应用",
				Name:     en,
				Path:     dir,
				Size:     0,
				Selected: false,
				IsDir:    true,
				Note:     "含可执行文件，可能为便携版/绿色软件" + runningTag + "，不建议删除",
			})
			cacheItems := scanDirSafeCaches(dir, base, "动态发现", false, pf)
			if running {
				for i := range cacheItems {
					cacheItems[i].Note += "（程序正在运行）"
				}
			}
			out = append(out, cacheItems...)

		default:
			// 兜底：其他未知目录也展示
			if running {
				out = append(out, ScanItem{
					ID:       "appdata-running-" + sanitize(filepath.ToSlash(dir)),
					Category: "运行中应用",
					Name:     en,
					Path:     dir,
					Size:     0,
					Selected: false,
					IsDir:    true,
					Note:     "对应进程正在运行，可能为绿色软件，不建议删除",
				})
				out = append(out, scanDirSafeCaches(dir, base, "动态发现", false, pf)...)
			}
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	return out
}

// ─── 子目录缓存扫描 ──────────────────────────────────────────────────────────

func scanDirSafeCaches(dir, base, category string, autoSelect bool, pf ProgressFunc) []ScanItem {
	var out []ScanItem
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		dl := strings.ToLower(d.Name())
		if hasFixedPath(out, p) {
			return filepath.SkipDir
		}
		if safeCacheNames[dl] {
			out = append(out, ScanItem{
				ID:       "appdata-loc-" + sanitize(filepath.ToSlash(p)),
				Category: category,
				Name:     shorten(p, base),
				Path:     p,
				Size:     Util.DirSize(p),
				Selected: autoSelect,
				IsDir:    true,
				Note:     "已识别为可安全清理的缓存，程序会自动重建",
			})
			return filepath.SkipDir
		}
		if strings.Contains(dl, "cache") || strings.Contains(dl, "crash") {
			out = append(out, ScanItem{
				ID:       "appdata-loc-risky-" + sanitize(filepath.ToSlash(p)),
				Category: "动态发现·谨慎",
				Name:     shorten(p, base),
				Path:     p,
				Size:     Util.DirSize(p),
				Selected: false,
				IsDir:    true,
				Note:     "目录名含 cache/crash 但未被识别为安全缓存，可能包含应用数据，默认不勾选",
			})
			return filepath.SkipDir
		}
		return nil
	})
	return out
}

// ─── 工具函数 ───────────────────────────────────────────────────────────────

func appdataID(i int, name string) string {
	return "appdata-fixed-" + itoa(i) + "-" + sanitize(name)
}

func itoa(i int) string {
	if i == 0 {
		return "0"
	}
	neg := false
	if i < 0 {
		neg = true
		i = -i
	}
	var b [20]byte
	pos := len(b)
	for i > 0 {
		pos--
		b[pos] = byte('0' + i%10)
		i /= 10
	}
	if neg {
		pos--
		b[pos] = '-'
	}
	return string(b[pos:])
}

func sanitize(s string) string {
	s = strings.ToLower(s)
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			out = append(out, r)
		} else {
			out = append(out, '-')
		}
	}
	return string(out)
}

func dedupItems(items []ScanItem) []ScanItem {
	seen := make(map[string]struct{}, len(items))
	out := make([]ScanItem, 0, len(items))
	for _, it := range items {
		key := strings.ToLower(filepath.Clean(it.Path))
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, it)
	}
	return out
}

func hasFixedPath(items []ScanItem, p string) bool {
	clean := filepath.Clean(p)
	for _, it := range items {
		if filepath.Clean(it.Path) == clean {
			return true
		}
	}
	return false
}

func shorten(p, base string) string {
	if base == "" {
		return p
	}
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return p
	}
	return rel
}
