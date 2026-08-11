package Cleaner

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"unsafe"

	"Dusting/Window/Util"
)

var (
	userModKernel32        = syscall.NewLazyDLL("kernel32.dll")
	procGetFileAttributesW = userModKernel32.NewProc("GetFileAttributesW")
)

// fileAttributeHidden 对应 Windows FILE_ATTRIBUTE_HIDDEN。
const fileAttributeHidden = 0x2

// userSkipDirs USERPROFILE 根下"不作为清理项"的一级目录：
// 系统关键目录、用户数据目录，以及用户明确要求忽略的 AppData。
var userSkipDirs = map[string]bool{
	"appdata": true, "application data": true,
	"desktop": true, "documents": true, "downloads": true,
	"pictures": true, "music": true, "videos": true,
	"favorites": true, "links": true, "contacts": true,
	"saved games": true, "searches": true, "3d objects": true,
	"onedrive": true, "public": true, "default": true, "source": true,
}

// isHiddenPath 判断文件/目录是否隐藏：
// 名称以 "." 开头（.git / .vscode / .config 等），或带 Windows 隐藏属性。
func isHiddenPath(path string) bool {
	base := filepath.Base(path)
	if strings.HasPrefix(base, ".") {
		return true
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return false
	}
	attrs, _, _ := procGetFileAttributesW.Call(uintptr(unsafe.Pointer(p)))
	if attrs == 0xFFFFFFFF {
		return false
	}
	return attrs&fileAttributeHidden != 0
}

// ScanUserFolder 扫描用户目录下可清理的位置：
//  1. 固定大项：Downloads（默认不勾选）、Recent、缩略图缓存
//  2. 隐藏文件（.xxx 文件），含系统跳过规则
//  3. 隐藏目录（.xxx 文件夹）→ 多信号僵尸分析 + 已安装/便携判定
func ScanUserFolder(pf ProgressFunc) []ScanItem {
	userProfile := os.Getenv("USERPROFILE")
	items := make([]ScanItem, 0, 32)
	if pf != nil {
		pf(0, "开始扫描用户文件夹…")
	}

	// --- 固定大项 ---
	if userProfile != "" {
		dl := filepath.Join(userProfile, "Downloads")
		if pf != nil {
			pf(0.15, "扫描: Downloads")
		}
		if Util.PathExists(dl) {
			items = append(items, ScanItem{
				ID:       "user-downloads",
				Category: "下载",
				Name:     "下载目录（Downloads）",
				Path:     dl,
				Size:     Util.DirSize(dl),
				Selected: false,
				IsDir:    true,
				Note:     "请确认无重要文件后再清理",
			})
		}
	}

	// Recent
	if v := os.Getenv("APPDATA"); v != "" {
		p := filepath.Join(v, "Microsoft", "Windows", "Recent")
		if pf != nil {
			pf(0.3, "扫描: Recent")
		}
		if Util.PathExists(p) {
			items = append(items, ScanItem{
				ID:       "user-recent",
				Category: "系统",
				Name:     "最近访问 (Recent)",
				Path:     p,
				Size:     Util.DirSize(p),
				Selected: false,
				IsDir:    true,
				Note:     "快捷方式缓存，可安全清理",
			})
		}
	}

	// 缩略图
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		p := filepath.Join(v, "Microsoft", "Windows", "Explorer")
		if pf != nil {
			pf(0.45, "扫描: 缩略图")
		}
		if Util.PathExists(p) {
			items = append(items, ScanItem{
				ID:       "user-thumbs",
				Category: "系统",
				Name:     "缩略图缓存",
				Path:     p,
				Size:     Util.DirSize(p),
				Selected: false,
				IsDir:    true,
				Note:     "缩略图数据库",
			})
		}
	}

	// --- 隐藏目录：多信号动态分析 ---
	if userProfile != "" {
		// 初始化已安装程序列表与运行进程列表（复用 AppDataClean 的缓存）
		initInstalledSet()
		initRunningSet()

		if pf != nil {
			pf(0.6, "发现隐藏目录…")
		}
		entries, err := os.ReadDir(userProfile)
		if err == nil {
			total := 0
			for _, e := range entries {
				if e.IsDir() && !userSkipDirs[strings.ToLower(e.Name())] {
					total++
				}
			}
			idx := 0
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				name := e.Name()
				path := filepath.Join(userProfile, name)
				if userSkipDirs[strings.ToLower(name)] {
					continue
				}
				if !isHiddenPath(path) {
					continue
				}
				idx++
				if pf != nil && total > 0 {
					pf(0.6+float32(idx)/float32(total)*0.3, "分析隐藏目录: "+name)
				}

				// 已安装程序匹配 → 仅信息展示
				if fuzzyMatchInstalled(name) {
					running := isRunning(name)
					rn := ""
					if running {
						rn = "（程序正在运行）"
					}
					items = append(items, ScanItem{
						ID:       "user-installed-" + sanitize(filepath.ToSlash(path)),
						Category: "已安装程序",
						Name:     name + "（隐藏）",
						Path:     path,
						Size:     0,
						Selected: false,
						IsDir:    true,
						Note:     "程序仍安装，该目录为其用户级数据/缓存" + rn,
					})
					continue
				}

				// 多信号采样分析
				score := analyzeOrphanDir(path)
				lv := score.level()
				running := isRunning(name)

				switch {
				case lv == "sure":
					ageLabel := formatAgeDays(score.newestAge)
					if ageLabel != "" {
						ageLabel = " · " + ageLabel
					}
					items = append(items, ScanItem{
						ID:       "user-orphan-sure-" + sanitize(filepath.ToSlash(path)),
						Category: "僵尸目录·确认",
						Name:     name + ageLabel + "（隐藏）",
						Path:     path,
						Size:     Util.DirSize(path),
						Selected: false,
						IsDir:    true,
						Note:     score.note(lv),
					})

				case lv == "zombie":
					ageLabel := formatAgeDays(score.newestAge)
					if ageLabel != "" {
						ageLabel = " · " + ageLabel
					}
					items = append(items, ScanItem{
						ID:       "user-orphan-" + sanitize(filepath.ToSlash(path)),
						Category: "僵尸目录",
						Name:     name + ageLabel + "（隐藏）",
						Path:     path,
						Size:     Util.DirSize(path),
						Selected: false,
						IsDir:    true,
						Note:     score.note(lv),
					})

				case lv == "recent":
					ageLabel := formatAgeDays(score.newestAge)
					if ageLabel != "" {
						ageLabel = " · " + ageLabel
					}
					items = append(items, ScanItem{
						ID:       "user-orphan-recent-" + sanitize(filepath.ToSlash(path)),
						Category: "可能残留",
						Name:     name + ageLabel + "（隐藏）",
						Path:     path,
						Size:     Util.DirSize(path),
						Selected: false,
						IsDir:    true,
						Note:     score.note(lv),
					})

				case lv == "portable":
					rt := ""
					if running {
						rt = "，当前正在运行"
					}
					items = append(items, ScanItem{
						ID:       "user-portable-" + sanitize(filepath.ToSlash(path)),
						Category: "便携版应用",
						Name:     name + "（隐藏）",
						Path:     path,
						Size:     0,
						Selected: false,
						IsDir:    true,
						Note:     "含可执行文件，可能为便携版/绿色软件" + rt + "，不建议删除",
					})

				default:
					// 兜底：既不在已安装列表中，也无明确信号
					if running {
						items = append(items, ScanItem{
							ID:       "user-running-" + sanitize(filepath.ToSlash(path)),
							Category: "运行中应用",
							Name:     name + "（隐藏）",
							Path:     path,
							Size:     0,
							Selected: false,
							IsDir:    true,
							Note:     "对应进程正在运行，可能为绿色软件，不建议删除",
						})
					} else {
						// 传统行为：标记为隐藏文件夹，默认不勾选
						items = append(items, ScanItem{
							ID:       "user-hidden-dir-" + sanitize(name),
							Category: "隐藏文件夹",
							Name:     name + "（隐藏文件夹）",
							Path:     path,
							Size:     Util.DirSize(path),
							Selected: false,
							IsDir:    true,
							Note:     "隐藏/点开头文件夹，删除前请确认",
						})
					}
				}
			}
		}
	}

	// --- 隐藏文件（不参与分析，保持原有逻辑）---
	if userProfile != "" {
		if pf != nil {
			pf(0.92, "扫描隐藏文件…")
		}
		entries, err := os.ReadDir(userProfile)
		if err == nil {
			for _, e := range entries {
				if e.IsDir() {
					continue
				}
				path := filepath.Join(userProfile, e.Name())
				name := e.Name()
				low := strings.ToLower(name)
				if strings.HasPrefix(low, "ntuser") || low == "desktop.ini" {
					continue
				}
				if !isHiddenPath(path) {
					continue
				}
				size := int64(0)
				if info, ierr := e.Info(); ierr == nil {
					size = info.Size()
				}
				items = append(items, ScanItem{
					ID:       "user-hidden-file-" + sanitize(name),
					Category: "隐藏文件",
					Name:     name + "（隐藏文件）",
					Path:     path,
					Size:     size,
					Selected: false,
					IsDir:    false,
					Note:     "隐藏文件，删除前请确认",
				})
			}
		}
	}

	sort.Slice(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	if pf != nil {
		pf(1, "用户文件夹扫描完成")
	}
	return items
}
