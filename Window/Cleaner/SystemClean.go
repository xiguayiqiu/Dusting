package Cleaner

import (
	"fmt"
	"os"
	"path/filepath"

	"Dusting/Window/Util"
)

// 常见系统级垃圾目录（相对固定）。
var systemPaths = []struct {
	Category string
	Name     string
	Path     string
	Note     string
}{
	{"Windows 临时", "系统临时目录", `C:\Windows\Temp`, "需管理员权限"},
	{"Windows 临时", "用户临时目录", "", "当前用户 %TEMP%"},
	{"预读取", "Prefetch", `C:\Windows\Prefetch`, "系统启动加速缓存"},
	{"系统缓存", "缩略图缓存", "", "Explorer 缩略图数据库"},
	{"系统缓存", "IE/Edge 旧缓存", "", "IE/Edge 旧版 Internet 缓存"},
	{"日志/报告", "Windows 错误报告", `C:\ProgramData\Microsoft\Windows\WER`, "WER 报告"},
	{"日志/报告", "Windows 日志", `C:\Windows\Logs`, "系统/应用程序日志"},
	{"更新残留", "Windows 更新下载", `C:\Windows\SoftwareDistribution\Download`, "Windows Update 下载缓存"},
	{"回收站", "回收站", `C:\$Recycle.Bin`, "当前登录用户的回收站（扫描时动态定位）"},
}

// ScanSystemJunk 扫描常见系统垃圾目录，返回 ScanItem 列表。
// 每个项目默认勾选，UI 可在扫描结果中反选。
// pf 是可选的进度回调，传入 nil 表示不关心进度。
func ScanSystemJunk(pf ProgressFunc) []ScanItem {
	items := make([]ScanItem, 0, len(systemPaths))
	total := len(systemPaths)
	if pf != nil {
		pf(0, "开始扫描系统垃圾…")
	}
	for i, p := range systemPaths {
		if pf != nil {
			pf(float32(i)/float32(total), "扫描: "+p.Name)
		}
		path := p.Path
		// 特殊处理回收站：动态获取当前用户的回收站路径
		if p.Name == "回收站" {
			path = Util.GetCurrentUserRecycleBinPath()
		}
		if path == "" {
			// 动态展开
			switch p.Name {
			case "用户临时目录":
				path = os.TempDir()
			case "缩略图缓存":
				if v := os.Getenv("LOCALAPPDATA"); v != "" {
					path = filepath.Join(v, "Microsoft", "Windows", "Explorer")
				}
			case "IE/Edge 旧缓存":
				if v := os.Getenv("LOCALAPPDATA"); v != "" {
					path = filepath.Join(v, "Microsoft", "Windows", "INetCache")
				}
			}
		}
		if path == "" {
			continue
		}
		size := int64(0)
		if Util.PathExists(path) {
			size = Util.DirSize(path)
		}
		// 回收站项目名称标注是"当前用户"
		itemName := p.Name
		itemNote := p.Note
		if p.Name == "回收站" {
			itemName = "当前用户回收站"
			itemNote = "当前登录用户的回收站"
		}
		items = append(items, ScanItem{
			ID:       fmt.Sprintf("sys-%d", i),
			Category: p.Category,
			Name:     itemName,
			Path:     path,
			Size:     size,
			Selected: true, // 默认勾选，用户可手动取消
			IsDir:    true,
			Note:     itemNote,
		})
	}
	if pf != nil {
		pf(1, "系统垃圾扫描完成")
	}
	return items
}

// CleanResult 包含单个项目的清理结果
type CleanResult struct {
	Path    string
	Success bool
	Skipped bool // 因文件被占用/锁定而跳过
	Err     error
	Size    int64
}

// CleanItems 删除 items 中所有已勾选且存在的目录/文件。
// 使用 Windows 特权提升和智能删除，跳过被占用的文件。
// 返回 (已删除数量, 失败数量, 释放字节, 详细结果)。
// progressFn: 可选的进度回调，参数为 (当前大项索引, 总大项数, 子项已处理, 子项总数, 当前路径)
// cancel: 可选的取消回调，非 nil 时每个大项处理前调用；返回 true 则停止后续清理。
func CleanItems(items []ScanItem, progressFn func(itemIdx, totalItems, fileProcessed, fileTotal int, currentPath string), cancel func() bool) (deleted, failed int, freed int64, results []CleanResult) {
	results = make([]CleanResult, 0)
	
	// 先启用所有 Windows 特权
	Util.EnableAllBackupPrivileges()
	
	// 统计总选中项数
	totalSelected := 0
	for _, it := range items {
		if it.Selected && it.Path != "" {
			totalSelected++
		}
	}
	currentItemIdx := 0
	
	for _, it := range items {
		// 支持取消：处理前检查，取消则停止后续清理
		if cancel != nil && cancel() {
			results = append(results, CleanResult{
				Path:    "(用户取消)",
				Success: false,
				Err:     fmt.Errorf("清理已取消"),
				Size:    0,
			})
			break
		}
		if !it.Selected || it.Path == "" {
			continue
		}
		
		currentItemIdx++
		
		if !Util.PathExists(it.Path) {
			results = append(results, CleanResult{Path: it.Path, Success: false, Err: fmt.Errorf("路径不存在"), Size: it.Size})
			failed++
			continue
		}
		
		// 使用智能删除，传入子进度回调
		itemProgressFn := func(fileProcessed, fileTotal int, currentPath string) {
			if progressFn != nil {
				progressFn(currentItemIdx-1, totalSelected, fileProcessed, fileTotal, currentPath)
			}
		}
		
		result := Util.SmartCleanPath(it.Path, it.IsDir, itemProgressFn)
		
		// 记录成功删除的项
		if result.DeletedCount > 0 {
			deleted++
			freed += result.FreedBytes
			results = append(results, CleanResult{Path: it.Path, Success: true, Err: nil, Size: it.Size})
		}
		
		// 记录被占用跳过的文件
		if result.SkippedBusy > 0 {
			results = append(results, CleanResult{
				Path:    it.Path,
				Success: false,
				Skipped: true,
				Err:     fmt.Errorf("有 %d 个文件/文件夹被占用，已跳过", result.SkippedBusy),
				Size:    0,
			})
		}
		
		// 记录其他错误
		for _, e := range result.Errors {
			results = append(results, CleanResult{Path: e.Path, Success: false, Err: e.Err, Size: 0})
			failed++
		}
	}
	
	// 完成
	if progressFn != nil {
		progressFn(totalSelected, totalSelected, 0, 0, "清理完成")
	}
	
	return
}
