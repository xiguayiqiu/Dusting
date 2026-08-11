// Package Util 提供通用工具函数。
package Util

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// FormatSize 将字节数格式化为人类可读的字符串（KB/MB/GB，1024 进制）。
func FormatSize(b int64) string {
	const (
		KB = 1024
		MB = 1024 * KB
		GB = 1024 * MB
		TB = 1024 * GB
	)
	switch {
	case b >= TB:
		return fmt.Sprintf("%.2f TB", float64(b)/TB)
	case b >= GB:
		return fmt.Sprintf("%.2f GB", float64(b)/GB)
	case b >= MB:
		return fmt.Sprintf("%.2f MB", float64(b)/MB)
	case b >= KB:
		return fmt.Sprintf("%.2f KB", float64(b)/KB)
	default:
		return fmt.Sprintf("%d B", b)
	}
}

// DirSize 递归累计目录的总大小（字节）。符号链接不会跟随。
func DirSize(path string) int64 {
	var total int64
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		total += info.Size()
		return nil
	})
	return total
}

// PathExists 判断路径是否存在。
func PathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
