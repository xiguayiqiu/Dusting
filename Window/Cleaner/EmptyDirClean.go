package Cleaner

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
)

// ScanEmptyDirs 扫描指定根目录下的空文件夹。
// 空文件夹 = 没有文件也没有子文件夹的目录。
// 结果按目录层级从深到浅排序，清理时先删深层，父目录才能变空被删。
// pf 是可选的进度回调；cancel 非 nil 时每步检查，置位立即中止并返回 nil。
func ScanEmptyDirs(roots []string, pf ProgressFunc, cancel *atomic.Bool) []ScanItem {
	if len(roots) == 0 {
		roots = DefaultDupRoots()
	}
	if pf != nil {
		pf(0, "开始扫描空文件夹…")
	}

	dirs := make(map[string]string) // 目录路径 → 目录名（候选空目录）
	nonEmpty := make(map[string]bool)

	for ri, root := range roots {
		if canceled(cancel) {
			if pf != nil {
				pf(1, "扫描已取消")
			}
			return nil
		}
		if pf != nil {
			pf(float32(ri)/float32(len(roots)), "扫描: "+root)
		}
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if canceled(cancel) {
				return filepath.SkipDir
			}
			if err != nil {
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				if p == root {
					return nil // 根目录本身不作为清理对象
				}
				// 跳过系统/程序/缓存目录（整棵跳过，但它们的存在使父目录非空）
				if shouldSkipDir(d.Name()) {
					if parent := filepath.Dir(p); parent != p && parent != root {
						nonEmpty[parent] = true
					}
					return filepath.SkipDir
				}
				dirs[p] = d.Name()
				// 该子目录存在 → 父目录非空
				if parent := filepath.Dir(p); parent != p && parent != root {
					nonEmpty[parent] = true
				}
				return nil
			}
			// 存在文件 → 父目录非空
			nonEmpty[filepath.Dir(p)] = true
			return nil
		})
	}

	// 组装：候选目录中不在 nonEmpty 里的即为空文件夹
	// 说明：遍历不跳过 .xxx 点开头与 Windows 隐藏目录（shouldSkipDir 不含它们），
	// 因此隐藏空文件夹同样会被扫到；结果中单独标注分类，便于用户识别。
	items := make([]ScanItem, 0, len(dirs))
	for p, name := range dirs {
		if nonEmpty[p] {
			continue
		}
		category := "空文件夹"
		note := "无任何文件或子文件夹"
		if isHiddenPath(p) {
			category = "隐藏空文件夹"
			note = "无任何文件或子文件夹（隐藏/点开头文件夹）"
		}
		items = append(items, ScanItem{
			ID:       "empty-" + sanitize(filepath.ToSlash(p)),
			Category: category,
			Name:     name,
			Path:     p,
			Size:     0,
			Selected: false, // 删除目录默认不勾选，避免误删
			IsDir:    false, // 走文件分支删除：空目录可直接 os.Remove
			Note:     note,
		})
	}

	// 按目录层级从深到浅排序（先删深层）
	sort.Slice(items, func(i, j int) bool {
		di := strings.Count(items[i].Path, `\`)
		dj := strings.Count(items[j].Path, `\`)
		if di != dj {
			return di > dj
		}
		return items[i].Path < items[j].Path
	})

	if pf != nil {
		pf(1, "空文件夹扫描完成")
	}
	return items
}
