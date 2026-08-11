package Cleaner

import (
	"os"
	"path/filepath"
	"sort"
	"strings"

	"Dusting/Window/Util"
)

// 固定的 AppData 清理目标。
var appdataFixed = []struct {
	Category string
	Name     string
	EnvKey   string // 优先从环境变量展开
	SubPath  string // 在环境变量下拼接的子路径
	Note     string
}{
	{"用户缓存", "本地 Temp", "LOCALAPPDATA", "Temp", "用户级临时文件"},
	{"用户缓存", "Roaming Temp", "APPDATA", "", "AppData\\Roaming\\Temp（如存在）"},
	{"浏览器", "Chrome 缓存", "LOCALAPPDATA", `Google\Chrome\User Data\Default\Cache`, ""},
	{"浏览器", "Chrome GPUCache", "LOCALAPPDATA", `Google\Chrome\User Data\Default\GPUCache`, ""},
	{"浏览器", "Edge 缓存", "LOCALAPPDATA", `Microsoft\Edge\User Data\Default\Cache`, ""},
	{"浏览器", "Edge GPUCache", "LOCALAPPDATA", `Microsoft\Edge\User Data\Default\GPUCache`, ""},
	{"浏览器", "Firefox 缓存", "LOCALAPPDATA", `Mozilla\Firefox\Profiles`, ""},
	{"系统组件", "Windows 缩略图", "LOCALAPPDATA", `Microsoft\Windows\Explorer`, ""},
	{"系统组件", "IE/Edge 旧缓存", "LOCALAPPDATA", `Microsoft\Windows\INetCache`, ""},
	{"系统组件", "诊断数据", "LOCALAPPDATA", `Microsoft\Windows\WER`, ""},
	{"系统组件", "CrashDumps", "LOCALAPPDATA", `CrashDumps`, ""},
}

// ScanAppData 扫描 AppData 目录下的固定目标和所有"Cache"类子目录。
// pf 是可选的进度回调，传入 nil 表示不关心进度。
func ScanAppData(pf ProgressFunc) []ScanItem {
	items := make([]ScanItem, 0, 32)
	if pf != nil {
		pf(0, "开始扫描 AppData…")
	}

	// 固定项
	fixedTotal := len(appdataFixed)
	for i, t := range appdataFixed {
		if pf != nil {
			pf(float32(i)/float32(fixedTotal+1), "固定项: "+t.Name)
		}
		base := os.Getenv(t.EnvKey)
		if base == "" {
			continue
		}
		var path string
		if t.SubPath == "" {
			// 一些项是直接指向 base 自身（如 Roaming Temp 检查）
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

	// 动态发现：在 LOCALAPPDATA 与 APPDATA 下找 "Cache" / "CachedData" / "GPUCache" / "Code Cache" 目录
	items = append(items, scanAppDataCacheDirs(items, pf)...)
	if pf != nil {
		pf(1, "AppData 扫描完成")
	}
	return items
}

func appdataID(i int, name string) string {
	return "appdata-fixed-" + itoa(i) + "-" + sanitize(name)
}

func itoa(i int) string {
	// 避免引入 strconv 的小工具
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

// scanAppDataCacheDirs 扫描 LOCALAPPDATA / APPDATA / PROGRAMDATA 下名字含 cache 的子目录。
// pf 是可选的进度回调（AppData 扫描后期 50%~100% 段）。
func scanAppDataCacheDirs(fixed []ScanItem, pf ProgressFunc) []ScanItem {
	roots := []struct{ Env, Prefix string }{
		{"LOCALAPPDATA", "appdata-loc"},
		{"APPDATA", "appdata-roa"},
		{"PROGRAMDATA", "appdata-prog"},
	}
	cacheKeys := []string{"cache", "cacheddata", "gpucache", "code cache", "crashpad", "crashreports"}
	var out []ScanItem
	for ri, r := range roots {
		base := os.Getenv(r.Env)
		if base == "" {
			continue
		}
		if pf != nil {
			pf(0.5+float32(ri)/float32(len(roots))*0.5, "动态发现: "+r.Env)
		}
		entries, err := os.ReadDir(base)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			dir := filepath.Join(base, e.Name())
			// 跳过已经在固定项里的目录
			if hasFixedPath(fixed, dir) {
				continue
			}
			// 找其下含 cache 关键字的子目录
			_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
				if err != nil {
					return nil
				}
				if !d.IsDir() {
					return nil
				}
				low := strings.ToLower(d.Name())
				for _, k := range cacheKeys {
					if low == k || strings.Contains(low, k) {
						if hasFixedPath(out, p) {
							return nil
						}
						if pf != nil {
							pf(0.5+float32(ri)/float32(len(roots))*0.5+0.05, "发现: "+d.Name())
						}
						out = append(out, ScanItem{
							ID:       r.Prefix + "-" + sanitize(filepath.ToSlash(p)),
							Category: "动态发现",
							Name:     shorten(p, base),
							Path:     p,
							Size:     Util.DirSize(p),
							Selected: true, // 动态发现的 cache 目录，默认勾选
							IsDir:    true,
							Note:     "含 cache 关键字",
						})
						return filepath.SkipDir
					}
				}
				return nil
			})
		}
	}
	// 排序：按大小降序
	sort.Slice(out, func(i, j int) bool { return out[i].Size > out[j].Size })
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
