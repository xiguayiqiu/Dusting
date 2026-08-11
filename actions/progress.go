package actions

import (
	"sync"
	"time"

	g "github.com/AllenDang/giu"

	"Dusting/Window/Cleaner"
)

// ProgressTicker 控制 g.Update() 的调用频率。
// scanner 在每步完成后调用 Tick()，ticker 会判断是否该刷 UI。
//
// 注意：ticker 不再写 state（state 由调用方写 per-tab 字段，避免串味），
// 只负责节流 + 触发 g.Update()。
type ProgressTicker struct {
	mu       sync.Mutex
	lastTick int64
	minSpan  int64
}

// NewProgressTicker 创建一个节流器，minSpan 是两次 UI 刷新的最小间隔。
// 推荐 80~150ms：既能保证进度条流畅，又不会让主线程被狂刷。
func NewProgressTicker(minSpan time.Duration) *ProgressTicker {
	return &ProgressTicker{minSpan: int64(minSpan)}
}

// Fn 把 ticker 包装成 Cleaner.ProgressFunc，供 scanner 回调。
func (t *ProgressTicker) Fn() Cleaner.ProgressFunc {
	return func(pct float32, msg string) {
		t.Tick()
	}
}

// Tick 报告一次进度变化，并按 minSpan 决定是否触发 UI 刷新。
// 进度数据由调用方写到 per-tab state（ScanProgressByTab / ScanLabelByTab），
// 这里只负责节流触发 g.Update()。
func (t *ProgressTicker) Tick() {
	// 节流：避免每步都刷 UI 导致主线程卡顿
	now := time.Now().UnixNano()
	t.mu.Lock()
	ok := now-t.lastTick >= t.minSpan
	if ok {
		t.lastTick = now
	}
	t.mu.Unlock()
	if ok {
		g.Update()
	}
}

// Force 立即强制刷新一次（用于"扫描完成"等收尾节点）。
func (t *ProgressTicker) Force() {
	t.mu.Lock()
	t.lastTick = time.Now().UnixNano()
	t.mu.Unlock()
	g.Update()
}
