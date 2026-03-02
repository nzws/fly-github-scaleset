package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"testing"

	"github.com/actions/scaleset"
	"github.com/nzws/fly-github-scaleset/internal/tracker"
)

// TestProcessJobAssignedMessages_AllSuccess tests that all messages are processed successfully
func TestProcessJobAssignedMessages_AllSuccess(t *testing.T) {
	ctx := context.Background()
	runnerTracker := tracker.NewRunnerTracker(10)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	messages := []*scaleset.JobAssigned{
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 1}},
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 2}},
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 3}},
	}

	// 常に成功するモック
	createRunner := func(ctx context.Context, job *scaleset.JobAssigned) error {
		return nil
	}

	allSucceeded := processJobAssignedMessages(ctx, messages, runnerTracker, logger, createRunner)

	if !allSucceeded {
		t.Error("Expected allSucceeded=true when all runners created successfully")
	}

	// セマフォが3つ取得されているはず
	if runnerTracker.AvailableCapacity() != 7 {
		t.Errorf("Expected 7 available capacity, got %d", runnerTracker.AvailableCapacity())
	}
}

// TestProcessJobAssignedMessages_OneFailure tests that failure causes allSucceeded=false
func TestProcessJobAssignedMessages_OneFailure(t *testing.T) {
	ctx := context.Background()
	runnerTracker := tracker.NewRunnerTracker(10)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	messages := []*scaleset.JobAssigned{
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 1}},
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 2}}, // これが失敗する
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 3}}, // これは処理されない
	}

	callCount := 0
	createRunner := func(ctx context.Context, job *scaleset.JobAssigned) error {
		callCount++
		if job.RunnerRequestID == 2 {
			return errors.New("failed to create runner")
		}
		return nil
	}

	allSucceeded := processJobAssignedMessages(ctx, messages, runnerTracker, logger, createRunner)

	// 失敗したのでallSucceeded=false
	if allSucceeded {
		t.Error("Expected allSucceeded=false when runner creation fails")
	}

	// 2回呼ばれる（1つ目成功、2つ目失敗で中断）
	if callCount != 2 {
		t.Errorf("Expected 2 calls, got %d", callCount)
	}

	// 1つ目のセマフォは保持、2つ目は解放されている
	if runnerTracker.AvailableCapacity() != 9 {
		t.Errorf("Expected 9 available capacity (1 held, 1 released), got %d", runnerTracker.AvailableCapacity())
	}

	// 1つ目は処理中、2つ目は解放済み
	if !runnerTracker.IsProcessing(1) {
		t.Error("Expected RunnerRequestID 1 to still be processing")
	}
	if runnerTracker.IsProcessing(2) {
		t.Error("Expected RunnerRequestID 2 to be released after failure")
	}
}

// TestProcessJobAssignedMessages_MaxConcurrentReached tests that max concurrent limit is respected
func TestProcessJobAssignedMessages_MaxConcurrentReached(t *testing.T) {
	ctx := context.Background()
	runnerTracker := tracker.NewRunnerTracker(2) // 最大2つまで
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	messages := []*scaleset.JobAssigned{
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 1}},
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 2}},
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 3}}, // これは上限到達でスキップされる
	}

	callCount := 0
	createRunner := func(ctx context.Context, job *scaleset.JobAssigned) error {
		callCount++
		return nil
	}

	allSucceeded := processJobAssignedMessages(ctx, messages, runnerTracker, logger, createRunner)

	// 上限到達したのでallSucceeded=false（ACKしない）
	if allSucceeded {
		t.Error("Expected allSucceeded=false when max concurrent runners reached")
	}

	// 2回だけ呼ばれる
	if callCount != 2 {
		t.Errorf("Expected 2 calls, got %d", callCount)
	}

	// 全てのスロットが使用中
	if runnerTracker.AvailableCapacity() != 0 {
		t.Errorf("Expected 0 available capacity, got %d", runnerTracker.AvailableCapacity())
	}
}

// TestProcessJobAssignedMessages_Idempotency tests that duplicate RunnerRequestID is skipped
func TestProcessJobAssignedMessages_Idempotency(t *testing.T) {
	ctx := context.Background()
	runnerTracker := tracker.NewRunnerTracker(10)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	// RunnerRequestID 2 を事前に処理中としてマーク
	runnerTracker.MarkProcessing(2)

	messages := []*scaleset.JobAssigned{
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 1}},
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 2}}, // 既に処理中なのでスキップされる
		{JobMessageBase: scaleset.JobMessageBase{RunnerRequestID: 3}},
	}

	callCount := 0
	createRunner := func(ctx context.Context, job *scaleset.JobAssigned) error {
		callCount++
		return nil
	}

	allSucceeded := processJobAssignedMessages(ctx, messages, runnerTracker, logger, createRunner)

	if !allSucceeded {
		t.Error("Expected allSucceeded=true (skipped messages don't count as failures)")
	}

	// 2回だけ呼ばれる（RunnerRequestID 2 はスキップ）
	if callCount != 2 {
		t.Errorf("Expected 2 calls (skipped duplicate), got %d", callCount)
	}
}

// TestProcessJobAssignedMessages_EmptyMessages tests that empty message list returns true
func TestProcessJobAssignedMessages_EmptyMessages(t *testing.T) {
	ctx := context.Background()
	runnerTracker := tracker.NewRunnerTracker(10)
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))

	messages := []*scaleset.JobAssigned{}

	callCount := 0
	createRunner := func(ctx context.Context, job *scaleset.JobAssigned) error {
		callCount++
		return nil
	}

	allSucceeded := processJobAssignedMessages(ctx, messages, runnerTracker, logger, createRunner)

	if !allSucceeded {
		t.Error("Expected allSucceeded=true for empty messages")
	}

	if callCount != 0 {
		t.Errorf("Expected 0 calls, got %d", callCount)
	}
}
