package Cleaner

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"Dusting/Window/Util"
)

// NonCDrives 返回除 C: 外的所有固定磁盘盘符。
func NonCDrives() []string {
	all := FixedDrives()
	var out []string
	for _, d := range all {
		if !strings.EqualFold(d, `c:\`) {
			out = append(out, d)
		}
	}
	return out
}

// ─── 保护路径（非 C 盘扫描绝不触碰）───────────────────────────────────────────

// noncProtectedRoots 磁盘根目录下应跳过的系统/程序目录。
var noncProtectedRoots = map[string]bool{
	"$recycle.bin":              true,
	"system volume information": true,
	"$winreagent":               true,
	"recovery":                  true,
	"boot":                      true,
	"efi":                       true,
	"program files":             true,
	"program files (x86)":       true,
	"programdata":               true,
	"users":                     true,
	"windows":                   true,
	"perflogs":                  true,
	"$windows.~bt":              true,
	"$windows.~ws":              true,
	"config.msi":                true,
	"documents and settings":    true,
	"intel":                     true,
	"amd":                       true,
	"nvidia":                    true,
	"msocache":                  true,
}

// noncProtectedSubDirs 目录名（非根）匹配到时跳过，保护重要程序。
var noncProtectedSubDirs = map[string]bool{
	"bin":          true,
	"lib":          true,
	"node_modules": true,
	".git":         true,
	".svn":         true,
	".hg":          true,
	"__pycache__":  true,
	"vendor":       true,
	"packages":     true,
	"target":       true,
	".idea":        true,
	".bak":         true,
}

// ─── 垃圾文件判定 ──────────────────────────────────────────────────────────

// junkFileMinAgeDays 文件最后修改距今多少天才视为"可清理垃圾"。
const junkFileMinAgeDays = 7

// junkFileMinSize 最小文件大小（字节），太小的文件不值得列。
const junkFileMinSize = 1024 // 1 KB

// isJunkFile 判断文件是否属于垃圾（临时/日志/崩溃转储），且满足年龄+大小条件。
func isJunkFile(name string, ext string, modTime time.Time, size int64) bool {
	if size < junkFileMinSize {
		return false
	}
	// 年龄不足：近期修改的文件可能是正在使用
	age := int(time.Since(modTime).Hours() / 24)
	if age < junkFileMinAgeDays {
		return false
	}

	baseN := strings.ToLower(name)
	// 日志 / 临时 / 崩溃 / 备份 / 旧文件
	return cacheTrashExts[ext] ||
		strings.HasSuffix(baseN, ".old") ||
		strings.HasSuffix(baseN, ".bak") ||
		strings.HasPrefix(baseN, "~") ||
		strings.Contains(baseN, ".tmp.")
}

// isProtectedSubDir 检查路径中是否包含受保护的子目录名。
func isProtectedSubDir(path string) bool {
	parts := strings.Split(strings.ToLower(filepath.ToSlash(path)), "/")
	for _, p := range parts {
		if noncProtectedSubDirs[p] {
			return true
		}
	}
	return false
}

// ─── 主扫描 ───────────────────────────────────────────────────────────────

// ScanNonC 扫描用户选择的非C盘磁盘（roots 为空则自动全选所有非C盘）。
func ScanNonC(roots []string, pf ProgressFunc) []ScanItem {
	drives := roots
	if len(drives) == 0 {
		drives = NonCDrives()
		if LogHook != nil {
			LogHook("非C盘扫描: 未选择磁盘，自动全选 " + strings.Join(drives, ", "))
		}
	} else {
		if LogHook != nil {
			LogHook("非C盘扫描: 已选磁盘 " + strings.Join(drives, ", "))
		}
	}
	if len(drives) == 0 {
		if pf != nil {
			pf(1, "未检测到非C盘固定磁盘")
		}
		return nil
	}

	if pf != nil {
		pf(0, "开始扫描非C盘 ("+strings.Join(drives, ", ")+")")
	}

	// 初始化运行进程列表（用于保护正在使用的文件）
	initRunningSet()

	var out []ScanItem
	totalDrives := float32(len(drives))
	for di, drive := range drives {
		if pf != nil {
			pf(float32(di)/totalDrives, "正在扫描: "+drive)
		}

		entries, err := os.ReadDir(drive)
		if err != nil {
			continue
		}

		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			enl := strings.ToLower(e.Name())
			if noncProtectedRoots[enl] {
				continue
			}
			dir := filepath.Join(drive, e.Name())
			out = append(out, walkNonCDir(dir, drive)...)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
	if pf != nil {
		pf(1, "非C盘扫描完成")
	}
	return out
}

// walkNonCDir 递归遍历目录，收集可清理的空文件夹、安全缓存、垃圾文件。
func walkNonCDir(root, base string) []ScanItem {
	var out []ScanItem

	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}

		// 保护子目录：bin / lib / node_modules 等
		if d.IsDir() && isProtectedSubDir(p) {
			return filepath.SkipDir
		}

		if d.IsDir() {
			dl := strings.ToLower(d.Name())

			// 深度限制：磁盘前 5 层不列空文件夹，避免根附近误判
			depth := strings.Count(filepath.ToSlash(p[len(base):]), "/")

			// 空文件夹
			if depth >= 1 && isEmptyDir(p) {
				rel, _ := filepath.Rel(base, p)
				out = append(out, ScanItem{
					ID:       "nonc-empty-" + sanitize(filepath.ToSlash(p)),
					Category: "空文件夹",
					Name:     rel,
					Path:     p,
					Size:     0,
					Selected: false,
					IsDir:    true,
					Note:     "空文件夹，可安全删除",
				})
				return filepath.SkipDir
			}

			// 安全缓存目录
			if safeCacheNames[dl] {
				info, _ := d.Info()
				age := 0
				if info != nil {
					age = int(time.Since(info.ModTime()).Hours() / 24)
				}
				size := Util.DirSize(p)
				if size == 0 {
					return filepath.SkipDir
				}
				ageNote := ""
				if age > 0 {
					ageNote = "，未被修改 " + itoa(age) + " 天"
				}
				out = append(out, ScanItem{
					ID:       "nonc-cache-" + sanitize(filepath.ToSlash(p)),
					Category: "缓存目录",
					Name:     rel(p, base),
					Path:     p,
					Size:     size,
					Selected: false,
					IsDir:    true,
					Note:     "已知缓存目录" + ageNote + "，建议确认后清理",
				})
				return filepath.SkipDir
			}

			// 疑似缓存
			if strings.Contains(dl, "cache") || dl == "temp" || dl == "tmp" || dl == "logs" || dl == "log" {
				size := Util.DirSize(p)
				if size == 0 {
					return filepath.SkipDir
				}
				out = append(out, ScanItem{
					ID:       "nonc-risky-" + sanitize(filepath.ToSlash(p)),
					Category: "疑似缓存",
					Name:     rel(p, base),
					Path:     p,
					Size:     size,
					Selected: false,
					IsDir:    true,
					Note:     "目录名含 cache/temp/logs 但非白名单缓存，默认不勾选",
				})
				return filepath.SkipDir
			}

			return nil
		}

		// ── 文件：垃圾检测 ──
		info, err := d.Info()
		if err != nil {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		if !isJunkFile(d.Name(), ext, info.ModTime(), info.Size()) {
			return nil
		}

		rel, _ := filepath.Rel(base, p)
		out = append(out, ScanItem{
			ID:       "nonc-junk-" + sanitize(filepath.ToSlash(p)),
			Category: "垃圾文件",
			Name:     rel,
			Path:     p,
			Size:     info.Size(),
			Selected: false,
			IsDir:    false,
			Note:     "≥7天未修改的临时/日志文件，可安全删除",
		})

		return nil
	})

	return out
}

// ─── 工具 ────────────────────────────────────────────────────────────────

func isEmptyDir(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	names, err := f.Readdirnames(1)
	if err != nil {
		return false
	}
	return len(names) == 0
}

func rel(p, base string) string {
	r, err := filepath.Rel(base, p)
	if err != nil {
		return p
	}
	return r
}
