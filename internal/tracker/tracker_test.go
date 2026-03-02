package tracker

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestNewRunnerTracker(t *testing.T) {
	maxRunners := 10
	tracker := NewRunnerTracker(maxRunners)

	if tracker == nil {
		t.Fatal("expected non-nil tracker")
	}

	if tracker.maxRunners != maxRunners {
		t.Errorf("expected maxRunners %d, got %d", maxRunners, tracker.maxRunners)
	}

	if tracker.Count() != 0 {
		t.Errorf("expected initial count 0, got %d", tracker.Count())
	}
}

func TestRunnerTracker_AddAndRemove(t *testing.T) {
	tracker := NewRunnerTracker(10)

	info := &RunnerInfo{
		Name:            "test-runner-1",
		AppName:         "test-app-1",
		MachineID:       "machine-1",
		RunnerRequestID: 12345,
		CreatedAt:       time.Now(),
	}

	tracker.Add(info)

	if tracker.Count() != 1 {
		t.Errorf("expected count 1, got %d", tracker.Count())
	}

	retrieved := tracker.Get("test-runner-1")
	if retrieved == nil {
		t.Fatal("expected to retrieve runner info")
	}

	if retrieved.Name != info.Name {
		t.Errorf("expected name %q, got %q", info.Name, retrieved.Name)
	}

	removed := tracker.Remove("test-runner-1")
	if removed == nil {
		t.Fatal("expected to remove runner info")
	}

	if removed.Name != info.Name {
		t.Errorf("expected removed name %q, got %q", info.Name, removed.Name)
	}

	if tracker.Count() != 0 {
		t.Errorf("expected count 0 after removal, got %d", tracker.Count())
	}
}

func TestRunnerTracker_IsProcessing(t *testing.T) {
	tracker := NewRunnerTracker(10)
	requestID := int64(12345)

	if tracker.IsProcessing(requestID) {
		t.Error("expected IsProcessing to return false initially")
	}

	tracker.MarkProcessing(requestID)

	if !tracker.IsProcessing(requestID) {
		t.Error("expected IsProcessing to return true after marking")
	}

	tracker.UnmarkProcessing(requestID)

	if tracker.IsProcessing(requestID) {
		t.Error("expected IsProcessing to return false after unmarking")
	}
}

func TestRunnerTracker_Semaphore(t *testing.T) {
	maxRunners := 3
	tracker := NewRunnerTracker(maxRunners)

	// 最大数まで取得できることを確認
	acquired := 0
	for range maxRunners {
		if tracker.Acquire() {
			acquired++
		}
	}

	if acquired != maxRunners {
		t.Errorf("expected to acquire %d slots, got %d", maxRunners, acquired)
	}

	// 上限を超えたら取得できないことを確認
	if tracker.Acquire() {
		t.Error("expected Acquire to fail when at max capacity")
	}

	// 1つ解放したら再度取得できることを確認
	tracker.Release()

	if !tracker.Acquire() {
		t.Error("expected Acquire to succeed after release")
	}

	// すべて解放
	for range maxRunners {
		tracker.Release()
	}
}

func TestRunnerTracker_AvailableCapacity(t *testing.T) {
	maxRunners := 5
	tracker := NewRunnerTracker(maxRunners)

	if capacity := tracker.AvailableCapacity(); capacity != maxRunners {
		t.Errorf("expected initial capacity %d, got %d", maxRunners, capacity)
	}

	tracker.Acquire()
	tracker.Acquire()

	if capacity := tracker.AvailableCapacity(); capacity != maxRunners-2 {
		t.Errorf("expected capacity %d, got %d", maxRunners-2, capacity)
	}

	tracker.Release()

	if capacity := tracker.AvailableCapacity(); capacity != maxRunners-1 {
		t.Errorf("expected capacity %d, got %d", maxRunners-1, capacity)
	}
}

func TestRunnerTracker_List(t *testing.T) {
	tracker := NewRunnerTracker(10)

	info1 := &RunnerInfo{Name: "runner-1", AppName: "app-1", MachineID: "machine-1", RunnerRequestID: 1}
	info2 := &RunnerInfo{Name: "runner-2", AppName: "app-2", MachineID: "machine-2", RunnerRequestID: 2}

	tracker.Add(info1)
	tracker.Add(info2)

	list := tracker.List()

	if len(list) != 2 {
		t.Errorf("expected list length 2, got %d", len(list))
	}

	// リスト内のアイテムを確認
	found := make(map[string]bool)
	for _, info := range list {
		found[info.Name] = true
	}

	if !found["runner-1"] || !found["runner-2"] {
		t.Error("expected both runners in the list")
	}
}

func TestRunnerTracker_ConcurrentAccess(t *testing.T) {
	tracker := NewRunnerTracker(10)
	var wg sync.WaitGroup

	// 並行してRunnerを追加・削除
	for i := range 100 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()

			info := &RunnerInfo{
				Name:            fmt.Sprintf("runner-%d", id),
				AppName:         "app",
				MachineID:       "machine",
				RunnerRequestID: int64(id),
			}

			tracker.Add(info)
			time.Sleep(time.Millisecond)
			tracker.Remove(info.Name)
		}(i)
	}

	wg.Wait()

	// 全て削除されているはず
	if tracker.Count() != 0 {
		t.Errorf("expected count 0 after concurrent operations, got %d", tracker.Count())
	}
}

func TestRunnerTracker_RemoveAlsoUnmarksProcessing(t *testing.T) {
	tracker := NewRunnerTracker(10)
	requestID := int64(12345)

	info := &RunnerInfo{
		Name:            "test-runner",
		AppName:         "test-app",
		MachineID:       "machine-1",
		RunnerRequestID: requestID,
		CreatedAt:       time.Now(),
	}

	tracker.MarkProcessing(requestID)
	tracker.Add(info)

	if !tracker.IsProcessing(requestID) {
		t.Error("expected request to be marked as processing")
	}

	tracker.Remove("test-runner")

	if tracker.IsProcessing(requestID) {
		t.Error("expected request to be unmarked after removal")
	}
}

// TestRunnerTracker_RemoveReleasesSemaphore は Remove() がセマフォを解放することを確認
// これはセマフォリーク防止のための重要なテスト
func TestRunnerTracker_RemoveReleasesSemaphore(t *testing.T) {
	maxRunners := 2
	tracker := NewRunnerTracker(maxRunners)

	// セマフォを1つ取得
	if !tracker.Acquire() {
		t.Fatal("expected Acquire to succeed")
	}

	initialCapacity := tracker.AvailableCapacity()
	if initialCapacity != maxRunners-1 {
		t.Errorf("expected capacity %d after 1 acquire, got %d", maxRunners-1, initialCapacity)
	}

	// Runnerを追加
	info := &RunnerInfo{
		Name:            "test-runner",
		AppName:         "test-app",
		MachineID:       "machine-1",
		RunnerRequestID: 12345,
		CreatedAt:       time.Now(),
	}
	tracker.Add(info)

	// Remove() を呼ぶとセマフォが解放される
	tracker.Remove("test-runner")

	// セマフォが解放されたので、capacity が増えているはず
	capacityAfterRemove := tracker.AvailableCapacity()
	if capacityAfterRemove != maxRunners {
		t.Errorf("expected capacity %d after Remove, got %d (semaphore leak detected!)", maxRunners, capacityAfterRemove)
	}
}

// TestRunnerTracker_FullLifecycleSemaphoreManagement は
// Acquire → Add → Remove の完全なライフサイクルでセマフォが正しく管理されることを確認
func TestRunnerTracker_FullLifecycleSemaphoreManagement(t *testing.T) {
	maxRunners := 3
	tracker := NewRunnerTracker(maxRunners)

	// 初期状態：全てのスロットが利用可能
	if tracker.AvailableCapacity() != maxRunners {
		t.Fatalf("expected initial capacity %d, got %d", maxRunners, tracker.AvailableCapacity())
	}

	// 3つのRunnerを作成（本番と同じフロー）
	for i := 0; i < maxRunners; i++ {
		// 1. セマフォを取得
		if !tracker.Acquire() {
			t.Fatalf("expected Acquire to succeed for runner %d", i)
		}

		// 2. 処理中マーク
		requestID := int64(100 + i)
		tracker.MarkProcessing(requestID)

		// 3. Runner情報を追加
		info := &RunnerInfo{
			Name:            string(rune('a' + i)),
			AppName:         "app",
			MachineID:       "machine",
			RunnerRequestID: requestID,
			CreatedAt:       time.Now(),
		}
		tracker.Add(info)
	}

	// 全てのスロットが使用中
	if tracker.AvailableCapacity() != 0 {
		t.Errorf("expected capacity 0 when all slots used, got %d", tracker.AvailableCapacity())
	}

	// 追加のAcquireは失敗するはず
	if tracker.Acquire() {
		t.Error("expected Acquire to fail when at max capacity")
	}

	// JobCompleted時の処理をシミュレート（Remove）
	for i := 0; i < maxRunners; i++ {
		tracker.Remove(string(rune('a' + i)))
	}

	// 全てのスロットが再び利用可能になるはず
	if tracker.AvailableCapacity() != maxRunners {
		t.Errorf("expected capacity %d after all Removes, got %d (semaphore leak!)", maxRunners, tracker.AvailableCapacity())
	}

	// 再度Acquireできることを確認
	if !tracker.Acquire() {
		t.Error("expected Acquire to succeed after all slots released")
	}
	tracker.Release()
}

// TestRunnerTracker_RemoveNonexistentRunner は存在しないRunnerの削除時にパニックしないことを確認
func TestRunnerTracker_RemoveNonexistentRunner(t *testing.T) {
	tracker := NewRunnerTracker(10)

	// セマフォを1つ取得しておく
	if !tracker.Acquire() {
		t.Fatal("expected Acquire to succeed")
	}

	initialCapacity := tracker.AvailableCapacity()

	// 存在しないRunnerを削除（infoはnilになる）
	info := tracker.Remove("nonexistent-runner")
	if info != nil {
		t.Error("expected Remove to return nil for nonexistent runner")
	}

	// セマフォは解放されないはず（infoがnilの場合）
	capacityAfterRemove := tracker.AvailableCapacity()
	if capacityAfterRemove != initialCapacity {
		t.Errorf("expected capacity to remain %d, got %d", initialCapacity, capacityAfterRemove)
	}
}

// TestRunnerTracker_AppCreationTracking tests app creation tracking for race prevention
func TestRunnerTracker_AppCreationTracking(t *testing.T) {
	tracker := NewRunnerTracker(10)
	appName := "test-app-123"

	// 初期状態：作成中ではない
	if tracker.IsAppCreating(appName) {
		t.Error("expected IsAppCreating to return false initially")
	}

	// 作成中としてマーク
	tracker.MarkAppCreating(appName)

	// 作成中フラグが立つ
	if !tracker.IsAppCreating(appName) {
		t.Error("expected IsAppCreating to return true after marking")
	}

	// マーク解除
	tracker.UnmarkAppCreating(appName)

	// 作成中フラグが消える
	if tracker.IsAppCreating(appName) {
		t.Error("expected IsAppCreating to return false after unmarking")
	}
}

// TestRunnerTracker_ConcurrentAppCreationTracking tests concurrent app creation tracking
func TestRunnerTracker_ConcurrentAppCreationTracking(t *testing.T) {
	tracker := NewRunnerTracker(10)
	var wg sync.WaitGroup

	// 並行して複数のAppを作成中としてマーク
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			appName := fmt.Sprintf("app-%d", id)
			tracker.MarkAppCreating(appName)
			time.Sleep(time.Millisecond)
			tracker.UnmarkAppCreating(appName)
		}(i)
	}

	wg.Wait()

	// 全て解除されているはず
	for i := 0; i < 100; i++ {
		appName := string(rune('a' + i))
		if tracker.IsAppCreating(appName) {
			t.Errorf("expected app %s to not be marked as creating after concurrent operations", appName)
		}
	}
}
