package Cleaner

import (
	"crypto/md5"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// minDupFileSize 参与重复检测的最小文件大小（字节）。
// 太小的文件重复意义不大，且数量爆炸、浪费哈希时间。
const minDupFileSize = 1024 // 1 KB

// DefaultDupRoots 返回全盘扫描的根目录：本机所有固定硬盘/内存盘分区（跳过光驱、软驱、可移动盘）。
func DefaultDupRoots() []string {
	return FixedDrives()
}

// ScanDuplicateFiles 在指定根目录下扫描内容完全相同的重复文件。
// 算法：先按文件大小粗分组（快），再对同大小组计算 MD5 精确分组。
// 每组返回一个 DupGroup：保留第一份，其余为可删除副本。
// pf 是可选的进度回调（0~1）；cancel 非 nil 时，扫描期间会检查该标志，
// 一旦置位立即中止并返回 nil（丢弃部分结果）。
func ScanDuplicateFiles(roots []string, pf ProgressFunc, cancel *atomic.Bool) []DupGroup {
	if len(roots) == 0 {
		roots = DefaultDupRoots()
	}
	if pf != nil {
		pf(0, "开始扫描重复文件…")
	}

	// 第 1 步：按大小收集文件
	bySize := make(map[int64][]string) // 大小 → 文件路径列表
	for _, root := range roots {
		if canceled(cancel) {
			if pf != nil {
				pf(1, "扫描已取消")
			}
			return nil
		}
		walkCollect(root, bySize, pf, cancel)
	}

	// 第 2 步：同大小且数量 >= 2 的组才做哈希
	candidate := make([]string, 0)
	for size, files := range bySize {
		if size >= minDupFileSize && len(files) >= 2 {
			candidate = append(candidate, files...)
		}
	}
	if len(candidate) == 0 {
		if pf != nil {
			pf(1, "未发现重复文件")
		}
		return nil
	}

	// 第 3 步：按 MD5 精确分组
	if pf != nil {
		pf(0.85, fmt.Sprintf("校验 %d 个候选文件…", len(candidate)))
	}
	byHash := make(map[string][]string)
	for idx, f := range candidate {
		if canceled(cancel) {
			if pf != nil {
				pf(1, "扫描已取消")
			}
			return nil
		}
		if pf != nil {
			pf(0.85+float32(idx)/float32(len(candidate))*0.15, "校验: "+filepath.Base(f))
		}
		h, err := hashFileMD5(f)
		if err != nil {
			continue
		}
		byHash[h] = append(byHash[h], f)
	}

	// 第 4 步：组装结果
	groups := make([]DupGroup, 0)
	for h, files := range byHash {
		if len(files) < 2 {
			continue
		}
		// 只保留一份"主要的"：按位置优先级排序（桌面>文档>图片>下载>音乐/视频>其他），
		// 同级再按路径字典序，排在最前的那份作为保留项，其余全部可删。
		sort.Slice(files, func(i, j int) bool {
			ri, rj := dirPriority(files[i]), dirPriority(files[j])
			if ri != rj {
				return ri < rj
			}
			return files[i] < files[j]
		})
		info, err := os.Stat(files[0])
		if err != nil {
			continue
		}
		waste := info.Size() * int64(len(files)-1)
		groups = append(groups, DupGroup{
			ID:         "dup-" + h[:8],
			Name:       filepath.Base(files[0]),
			Size:       info.Size(),
			FileCount:  len(files),
			KeepPath:   files[0],
			DupPaths:   files[1:],
			WasteBytes: waste,
			Selected:   false, // 重复文件删除有风险，默认不勾选
		})
	}

	// 按可释放空间降序排列
	sort.Slice(groups, func(i, j int) bool {
		return groups[i].WasteBytes > groups[j].WasteBytes
	})

	if pf != nil {
		pf(1, fmt.Sprintf("扫描完成，发现 %d 组重复", len(groups)))
	}
	return groups
}

// dirPriority 返回文件所在目录的"主要程度"优先级（数值越小越主要）。
// 用于重复文件组里决定保留哪一份：优先保留桌面/文档里的副本，
// 删除下载、临时等次要位置的副本。
func dirPriority(p string) int {
	low := strings.ToLower(p)
	switch {
	case strings.Contains(low, `\desktop`):
		return 0
	case strings.Contains(low, `\documents`):
		return 1
	case strings.Contains(low, `\pictures`), strings.Contains(low, `\images`):
		return 2
	case strings.Contains(low, `\downloads`), strings.Contains(low, `\download`):
		return 3
	case strings.Contains(low, `\music`), strings.Contains(low, `\videos`):
		return 4
	default:
		return 5
	}
}

// --- 全盘驱动枚举 ----------------------------------------------------------

var (
	dupModKernel32      = syscall.NewLazyDLL("kernel32.dll")
	dupProcGetDriveType = dupModKernel32.NewProc("GetDriveTypeW")
)

const (
	driveFixed   = 3 // DRIVE_FIXED：固定磁盘
	driveRemote  = 4 // DRIVE_REMOTE：网络盘
	driveRamDisk = 6 // DRIVE_RAMDISK：内存盘
)

// driveType 返回盘符对应的驱动器类型（GetDriveTypeW）。
func driveType(rootPath string) uintptr {
	p, err := syscall.UTF16PtrFromString(rootPath)
	if err != nil {
		return 0
	}
	r, _, _ := dupProcGetDriveType.Call(uintptr(unsafe.Pointer(p)))
	return r
}

// FixedDrives 枚举所有固定硬盘/内存盘分区（A:~Z:）。
// 跳过光驱、软驱、可移动盘、网络盘，避免扫描卡在无盘或读取极慢的设备上。
func FixedDrives() []string {
	mask, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []string
	for i := 0; i < 26; i++ {
		if mask&(1<<uint(i)) == 0 {
			continue
		}
		root := string(rune('A'+i)) + `:\`
		t := driveType(root)
		if t == driveFixed || t == driveRamDisk {
			out = append(out, root)
		}
	}
	return out
}

// skipDirNames 全盘扫描时跳过的一级/任意层级目录（系统与程序目录）。
// 这些目录要么内容不可删、要么是程序安装/缓存，重复意义不大且扫描极慢。
var skipDirNames = map[string]bool{
	"windows":                   true,
	"program files":             true,
	"program files (x86)":       true,
	"programdata":               true,
	"$recycle.bin":              true,
	"system volume information": true,
	"perflogs":                  true,
	"recovery":                  true,
	"msocache":                  true,
	"boot":                      true,
	"appdata":                   true, // LocalAppData / Roaming（缓存交给其他 tab）
	"temp":                      true,
	"tmp":                       true,
	"$windows.~bt":              true,
	"$windows.~ws":              true,
	"windows.old":               true,
	"node_modules":              true, // 依赖目录（数量巨大且可重建）
}

// shouldSkipDir 判断是否跳过该目录（按目录名匹配，不区分大小写）。
func shouldSkipDir(name string) bool {
	return skipDirNames[strings.ToLower(name)]
}

// canceled 检查取消标志（nil 永不取消）。
func canceled(cancel *atomic.Bool) bool {
	return cancel != nil && cancel.Load()
}

// walkCollect 遍历 root，把文件按大小放入 bySize。
// 全盘扫描时跳过系统/程序目录（shouldSkipDir），避免拖慢速度、误删系统文件。
func walkCollect(root string, bySize map[int64][]string, pf ProgressFunc, cancel *atomic.Bool) {
	dirCount := 0
	_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if canceled(cancel) {
			return filepath.SkipDir // 取消：终止遍历（配合上层整体 return）
		}
		if err != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			// 跳过系统/程序/缓存目录
			if shouldSkipDir(d.Name()) {
				return filepath.SkipDir
			}
			dirCount++
			if pf != nil && dirCount%200 == 1 {
				pf(0, "遍历: "+p)
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		if info.Size() < minDupFileSize {
			return nil
		}
		bySize[info.Size()] = append(bySize[info.Size()], p)
		return nil
	})
}

// hashFileMD5 计算文件的 MD5 哈希（十六进制字符串）。
func hashFileMD5(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := md5.New()
	buf := make([]byte, 256*1024)
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			_, werr := h.Write(buf[:n])
			if werr != nil {
				return "", werr
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return "", rerr
		}
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
