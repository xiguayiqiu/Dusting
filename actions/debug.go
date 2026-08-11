// Package actions 提供诊断辅助：把关键状态写到 debug.log 方便排查。
package actions

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

var debugMu sync.Mutex

// debugLog 追加一行到 $TEMP/dusting_debug.log（便于排查 UI 行为问题）。
// 不影响正常功能，仅做诊断。
func debugLog(format string, args ...interface{}) {
	debugMu.Lock()
	defer debugMu.Unlock()
	tmp := os.TempDir()
	path := filepath.Join(tmp, "dusting_debug.log")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	ts := time.Now().Format("15:04:05.000")
	fmt.Fprintf(f, "["+ts+"] "+format+"\n", args...)
}
