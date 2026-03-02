// Package tracker provides runner tracking and concurrency control for the Scale Set controller.
package tracker

import (
	"sync"
	"time"
)

// RunnerInfo は Runner の情報を保持する
type RunnerInfo struct {
	CreatedAt       time.Time
	Name            string
	AppName         string
	MachineID       string
	RunnerRequestID int64
}

// RunnerTracker は現在稼働中の Runner を追跡する
type RunnerTracker struct {
	runners           map[string]*RunnerInfo // key: runner name
	processingByReqID map[int64]bool         // 処理中の RunnerRequestID（冪等性確保）
	creatingApps      map[string]time.Time   // 作成中の App（key: app name, value: 作成開始時刻）
	semaphore         chan struct{}          // 同時実行数制御用セマフォ
	mu                sync.RWMutex
	maxRunners        int // 最大同時実行数
}

// NewRunnerTracker creates a new RunnerTracker
func NewRunnerTracker(maxRunners int) *RunnerTracker {
	return &RunnerTracker{
		runners:           make(map[string]*RunnerInfo),
		processingByReqID: make(map[int64]bool),
		creatingApps:      make(map[string]time.Time),
		semaphore:         make(chan struct{}, maxRunners),
		maxRunners:        maxRunners,
	}
}

// IsProcessing checks if a RunnerRequestID is already being processed (冪等性チェック)
func (t *RunnerTracker) IsProcessing(runnerRequestID int64) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.processingByReqID[runnerRequestID]
}

// MarkProcessing marks a RunnerRequestID as being processed
func (t *RunnerTracker) MarkProcessing(runnerRequestID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.processingByReqID[runnerRequestID] = true
}

// UnmarkProcessing unmarks a RunnerRequestID as being processed
func (t *RunnerTracker) UnmarkProcessing(runnerRequestID int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.processingByReqID, runnerRequestID)
}

// Acquire attempts to acquire a semaphore slot (non-blocking)
func (t *RunnerTracker) Acquire() bool {
	select {
	case t.semaphore <- struct{}{}:
		return true // 取得成功
	default:
		return false // 上限到達
	}
}

// Release releases a semaphore slot
func (t *RunnerTracker) Release() {
	<-t.semaphore
}

// AvailableCapacity returns the number of available slots
func (t *RunnerTracker) AvailableCapacity() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	used := len(t.semaphore)
	available := t.maxRunners - used
	if available < 0 {
		return 0
	}
	return available
}

// Add adds a runner to the tracker
func (t *RunnerTracker) Add(info *RunnerInfo) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.runners[info.Name] = info
}

// Remove removes a runner from the tracker
func (t *RunnerTracker) Remove(name string) *RunnerInfo {
	t.mu.Lock()
	defer t.mu.Unlock()
	info := t.runners[name]
	delete(t.runners, name)

	// RunnerRequestID の処理中フラグも削除
	if info != nil {
		delete(t.processingByReqID, info.RunnerRequestID)
		// セマフォを解放（JobCompleted時にリソースを解放）
		t.releaseSemaphoreUnsafe()
	}

	return info
}

// releaseSemaphoreUnsafe releases a semaphore slot (must be called with lock held)
// 非ブロッキングで解放を試みる（セマフォが取得されていない場合は何もしない）
func (t *RunnerTracker) releaseSemaphoreUnsafe() {
	select {
	case <-t.semaphore:
		// セマフォを正常に解放
	default:
		// セマフォがない（Acquire()されていなかった）場合は何もしない
	}
}

// Get gets a runner by name
func (t *RunnerTracker) Get(name string) *RunnerInfo {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.runners[name]
}

// Count returns the number of runners
func (t *RunnerTracker) Count() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.runners)
}

// List returns all runners
func (t *RunnerTracker) List() []*RunnerInfo {
	t.mu.RLock()
	defer t.mu.RUnlock()

	list := make([]*RunnerInfo, 0, len(t.runners))
	for _, info := range t.runners {
		list = append(list, info)
	}
	return list
}

// MarkAppCreating marks an app as being created (for cleanup race prevention)
func (t *RunnerTracker) MarkAppCreating(appName string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.creatingApps[appName] = time.Now()
}

// UnmarkAppCreating unmarks an app as being created
func (t *RunnerTracker) UnmarkAppCreating(appName string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	delete(t.creatingApps, appName)
}

// IsAppCreating checks if an app is currently being created
func (t *RunnerTracker) IsAppCreating(appName string) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	_, exists := t.creatingApps[appName]
	return exists
}
