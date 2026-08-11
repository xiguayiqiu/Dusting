package Util

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	modkernel32 = syscall.NewLazyDLL("kernel32.dll")
	modadvapi32 = syscall.NewLazyDLL("advapi32.dll")

	procGetCurrentProcess     = modkernel32.NewProc("GetCurrentProcess")
	procOpenProcessToken      = modadvapi32.NewProc("OpenProcessToken")
	procLookupPrivilegeValue  = modadvapi32.NewProc("LookupPrivilegeValueW")
	procAdjustTokenPrivileges = modadvapi32.NewProc("AdjustTokenPrivileges")
)

// Windows 特权名称
const (
	SE_BACKUP_NAME    = "SeBackupPrivilege"
	SE_RESTORE_NAME   = "SeRestorePrivilege"
	SE_DEBUG_NAME     = "SeDebugPrivilege"
	SE_TAKE_OWNERSHIP = "SeTakeOwnershipPrivilege"
)

// LUID 本地唯一标识符
type LUID struct {
	LowPart  uint32
	HighPart int32
}

// LUID_AND_ATTRIBUTES
type LUID_AND_ATTRIBUTES struct {
	Luid       LUID
	Attributes uint32
}

// TOKEN_PRIVILEGES
type TOKEN_PRIVILEGES struct {
	PrivilegeCount uint32
	Privileges     [1]LUID_AND_ATTRIBUTES
}

const (
	SE_PRIVILEGE_ENABLED    = 0x00000002
	TOKEN_ADJUST_PRIVILEGES = 0x0020
	TOKEN_QUERY             = 0x0008

	// Windows 系统错误码
	ERROR_SHARING_VIOLATION syscall.Errno = 32
	ERROR_LOCK_VIOLATION    syscall.Errno = 33
	ERROR_CURRENT_DIRECTORY syscall.Errno = 16
	ERROR_ACCESS_DENIED     syscall.Errno = 5
)

// EnablePrivilege 启用指定的 Windows 特权
func EnablePrivilege(privilegeName string) error {
	var token syscall.Token
	currentProcess, _, _ := procGetCurrentProcess.Call()

	r, _, err := procOpenProcessToken.Call(
		currentProcess,
		TOKEN_ADJUST_PRIVILEGES|TOKEN_QUERY,
		uintptr(unsafe.Pointer(&token)),
	)
	if r == 0 {
		return fmt.Errorf("OpenProcessToken failed: %v", err)
	}
	defer token.Close()

	var luid LUID
	namePtr, _ := syscall.UTF16PtrFromString(privilegeName)
	r, _, err = procLookupPrivilegeValue.Call(
		0,
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(unsafe.Pointer(&luid)),
	)
	if r == 0 {
		return fmt.Errorf("LookupPrivilegeValue for %s failed: %v", privilegeName, err)
	}

	tp := TOKEN_PRIVILEGES{
		PrivilegeCount: 1,
	}
	tp.Privileges[0].Luid = luid
	tp.Privileges[0].Attributes = SE_PRIVILEGE_ENABLED

	r, _, err = procAdjustTokenPrivileges.Call(
		uintptr(token),
		0,
		uintptr(unsafe.Pointer(&tp)),
		0,
		0,
		0,
	)
	if r == 0 {
		return fmt.Errorf("AdjustTokenPrivileges failed: %v", err)
	}

	return nil
}

// EnableAllBackupPrivileges 启用所有备份/还原/调试相关特权
func EnableAllBackupPrivileges() {
	privs := []string{SE_BACKUP_NAME, SE_RESTORE_NAME, SE_DEBUG_NAME, SE_TAKE_OWNERSHIP}
	for _, p := range privs {
		_ = EnablePrivilege(p)
	}
}

// GetCurrentUserRecycleBinPath 获取当前登录用户的回收站路径。
// 严格只返回当前用户的回收站目录；无法精确定位时返回空字符串
// （调用方应跳过，绝不用兜底路径，避免误扫其他用户的回收站）。
func GetCurrentUserRecycleBinPath() string {
	systemDrive := os.Getenv("SystemDrive")
	if systemDrive == "" {
		systemDrive = "C:"
	}

	// 通过 os/user 获取当前用户 SID，这是唯一可靠的方式
	u, err := user.Current()
	if err == nil && u.Uid != "" && len(u.Uid) > 8 {
		path := filepath.Join(systemDrive+"\\$Recycle.Bin", u.Uid)
		if PathExists(path) {
			return path
		}
		// SID 目录不存在时仍返回该路径（目录可能为空但路径有效，
		// 或者系统尚未创建）；让调用方按"当前用户回收站"处理。
		return path
	}

	// 无法获取 SID：不返回任何路径，避免扫到其他用户的回收站
	return ""
}

// FileDeleteError 记录删除失败的详细信息
type FileDeleteError struct {
	Path string
	Err  error
}

// SmartDeleteResult 智能删除结果
type SmartDeleteResult struct {
	DeletedCount int
	FailedCount  int
	SkippedBusy  int // 被占用/锁定跳过的
	FreedBytes   int64
	Errors       []FileDeleteError
}

// isFileLocked 判断错误是否表示文件被占用/锁定
func isFileLocked(err error) bool {
	if err == nil {
		return false
	}
	if pathErr, ok := err.(*os.PathError); ok {
		switch pathErr.Err {
		case ERROR_SHARING_VIOLATION,
			ERROR_LOCK_VIOLATION,
			ERROR_CURRENT_DIRECTORY:
			return true
		}
	}
	errStr := err.Error()
	if contains(errStr, "used by another process") ||
		contains(errStr, "being used") ||
		contains(errStr, "sharing violation") ||
		contains(errStr, "进程无法访问") ||
		contains(errStr, "另一个程序正在使用") {
		return true
	}
	return false
}

func contains(s, substr string) bool {
	if len(s) < len(substr) {
		return false
	}
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}

// removeFileSmart 尝试删除文件，先清除只读属性
func removeFileSmart(path string) error {
	_ = os.Chmod(path, 0666)
	return os.Remove(path)
}

// CleanProgressFunc 清理进度回调类型
// processed: 已处理文件数, total: 总文件数, currentPath: 当前正在处理的路径
type CleanProgressFunc func(processed, total int, currentPath string)

// removeDirContents 智能删除目录内容，不删除根目录本身
func removeDirContents(rootPath string, progressFn CleanProgressFunc) (deleted int, skipped int, freed int64, errs []FileDeleteError) {
	errs = make([]FileDeleteError, 0)

	var files []string
	var dirs []string

	_ = filepath.WalkDir(rootPath, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			if path != rootPath {
				errs = append(errs, FileDeleteError{Path: path, Err: err})
				if d != nil && d.IsDir() {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if path == rootPath {
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, path)
		} else {
			files = append(files, path)
			info, ierr := d.Info()
			if ierr == nil {
				freed += info.Size()
			}
		}
		return nil
	})

	total := len(files)
	// 删除文件
	for idx, f := range files {
		if progressFn != nil {
			progressFn(idx, total, f)
		}
		err := removeFileSmart(f)
		if err != nil {
			if isFileLocked(err) {
				skipped++
			} else {
				errs = append(errs, FileDeleteError{Path: f, Err: err})
			}
		} else {
			deleted++
		}
	}

	// 从最深层开始删除空目录
	for i := len(dirs) - 1; i >= 0; i-- {
		d := dirs[i]
		_ = os.Chmod(d, 0777)
		_ = os.Remove(d)
	}

	return
}

// SmartCleanPath 智能清理指定路径（文件或目录）
func SmartCleanPath(path string, isDir bool, progressFn CleanProgressFunc) SmartDeleteResult {
	result := SmartDeleteResult{
		Errors: make([]FileDeleteError, 0),
	}

	EnableAllBackupPrivileges()

	if !PathExists(path) {
		return result
	}

	if isDir {
		// 对于回收站：只删除当前用户的 SID 目录内容。
		// 注意：不使用 SHEmptyRecycleBin API——它会清空所有用户的回收站，
		// 违反"仅清理当前登录用户"的要求。
		if contains(path, "$Recycle.Bin") {
			// 校验路径确实是当前用户的回收站（含当前用户 SID），
			// 避免误删其他用户目录。
			current := GetCurrentUserRecycleBinPath()
			if current == "" || path != current {
				result.Errors = append(result.Errors, FileDeleteError{
					Path: path,
					Err:  fmt.Errorf("非当前用户回收站路径，已跳过（当前: %s）", current),
				})
				result.FailedCount = 1
				return result
			}
		}
		deleted, skipped, freed, errs := removeDirContents(path, progressFn)
		result.DeletedCount += deleted
		result.SkippedBusy += skipped
		result.FreedBytes += freed
		result.Errors = append(result.Errors, errs...)
	} else {
		info, err := os.Stat(path)
		size := int64(0)
		if err == nil {
			size = info.Size()
		}
		if progressFn != nil {
			progressFn(0, 1, path)
		}
		err = removeFileSmart(path)
		if err != nil {
			if isFileLocked(err) {
				result.SkippedBusy++
			} else {
				result.Errors = append(result.Errors, FileDeleteError{Path: path, Err: err})
				result.FailedCount++
			}
		} else {
			result.DeletedCount++
			result.FreedBytes += size
		}
	}

	result.FailedCount += len(result.Errors)
	return result
}
