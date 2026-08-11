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
//  2. 发现式扫描 USERPROFILE 根下一级：忽略 AppData 与用户数据目录，
//     把隐藏文件与 .xxx 隐藏文件夹列为可清理项
func ScanUserFolder(pf ProgressFunc) []ScanItem {
	userProfile := os.Getenv("USERPROFILE")
	items := make([]ScanItem, 0, 8)
	if pf != nil {
		pf(0, "开始扫描用户文件夹…")
	}

	// --- 固定大项 ---
	// Downloads - 整目录
	if userProfile != "" {
		dl := filepath.Join(userProfile, "Downloads")
		if pf != nil {
			pf(0.2, "扫描: Downloads")
		}
		if Util.PathExists(dl) {
			items = append(items, ScanItem{
				ID:       "user-downloads",
				Category: "下载",
				Name:     "下载目录（Downloads）",
				Path:     dl,
				Size:     Util.DirSize(dl),
				Selected: false, // Downloads 含用户文件，默认不勾选（需用户明确决定）
				IsDir:    true,
				Note:     "请确认无重要文件后再清理",
			})
		}
	}

	// Recent（最近访问的快捷方式）
	if v := os.Getenv("APPDATA"); v != "" {
		p := filepath.Join(v, "Microsoft", "Windows", "Recent")
		if pf != nil {
			pf(0.4, "扫描: Recent")
		}
		if Util.PathExists(p) {
			items = append(items, ScanItem{
				ID:       "user-recent",
				Category: "系统",
				Name:     "最近访问 (Recent)",
				Path:     p,
				Size:     Util.DirSize(p),
				Selected: true, // 默认勾选（缓存文件，安全）
				IsDir:    true,
				Note:     "快捷方式缓存，可安全清理",
			})
		}
	}

	// 缩略图
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		p := filepath.Join(v, "Microsoft", "Windows", "Explorer")
		if pf != nil {
			pf(0.6, "扫描: 缩略图")
		}
		if Util.PathExists(p) {
			items = append(items, ScanItem{
				ID:       "user-thumbs",
				Category: "系统",
				Name:     "缩略图缓存",
				Path:     p,
				Size:     Util.DirSize(p),
				Selected: true, // 默认勾选（缩略图数据库，可重新生成）
				IsDir:    true,
				Note:     "缩略图数据库",
			})
		}
	}

	// --- 隐藏文件 / .xxx 文件夹（忽略 AppData 与用户数据目录）---
	if userProfile != "" {
		if pf != nil {
			pf(0.7, "扫描隐藏文件与隐藏文件夹…")
		}
		entries, err := os.ReadDir(userProfile)
		if err == nil {
			for _, e := range entries {
				path := filepath.Join(userProfile, e.Name())
				name := e.Name()
				if e.IsDir() {
					// 忽略 AppData / 用户数据目录
					if userSkipDirs[strings.ToLower(name)] {
						continue
					}
					if !isHiddenPath(path) {
						continue
					}
					items = append(items, ScanItem{
						ID:       "user-hidden-dir-" + sanitize(name),
						Category: "隐藏文件夹",
						Name:     name + "（隐藏文件夹）",
						Path:     path,
						Size:     Util.DirSize(path),
						Selected: false, // 默认不勾选，删除前请确认
						IsDir:    true,
						Note:     "隐藏/点开头文件夹，删除前请确认",
					})
				} else {
					// 跳过系统配置文件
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
						Selected: false, // 默认不勾选，删除前请确认
						IsDir:    false,
						Note:     "隐藏文件，删除前请确认",
					})
				}
			}
		}
	}

	sort.Slice(items, func(i, j int) bool { return items[i].Size > items[j].Size })
	if pf != nil {
		pf(1, "用户文件夹扫描完成")
	}
	return items
}
