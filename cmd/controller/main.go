// Package main implements the Fly.io GitHub Actions Scale Set Controller.
package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/actions/scaleset"
	"github.com/google/uuid"
	"github.com/nzws/fly-github-scaleset/internal/config"
	flyclient "github.com/nzws/fly-github-scaleset/internal/fly"
	scalesetutil "github.com/nzws/fly-github-scaleset/internal/scaleset"
	"github.com/nzws/fly-github-scaleset/internal/tracker"
)

func main() {
	log.Println("🚀 Starting Fly.io GitHub Actions Scale Set Controller")

	// 設定の読み込み
	cfg, err := config.LoadFromEnv()
	if err != nil {
		log.Fatalf("❌ Failed to load configuration: %v", err)
	}

	log.Printf("✅ Configuration loaded:")
	log.Printf("  - GitHub Config URL: %s", cfg.GitHubConfigURL)
	log.Printf("  - Runner Scale Set: %s", cfg.RunnerScaleSet)
	log.Printf("  - Fly.io Org: %s", cfg.FlyOrgSlug)
	log.Printf("  - Max Concurrent Runners: %d", cfg.MaxConcurrentRunners)

	// Context の設定（シグナルハンドリング）
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx, cfg); err != nil && !errors.Is(err, context.Canceled) {
		cancel()
		log.Fatalf("❌ Controller failed: %v", err) //nolint:gocritic
	}

	log.Println("👋 Controller stopped gracefully")
}

func run(ctx context.Context, cfg *config.Config) error {
	// ロガーの作成
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: false,
		Level:     slog.LevelInfo,
	}))

	// Scale Set Client の作成
	scalesetClient, err := scaleset.NewClientWithGitHubApp(
		scaleset.ClientWithGitHubAppConfig{
			GitHubConfigURL: cfg.GitHubConfigURL,
			GitHubAppAuth: scaleset.GitHubAppAuth{
				ClientID:       cfg.GitHubAppClientID,
				InstallationID: cfg.GitHubAppInstallationID,
				PrivateKey:     cfg.GitHubAppPrivateKey,
			},
			SystemInfo: scaleset.SystemInfo{
				System:    "fly-github-scaleset",
				Subsystem: "controller",
				Version:   "0.1.0",
				CommitSHA: "dev",
			},
		},
	)
	if err != nil {
		return fmt.Errorf("failed to create scaleset client: %w", err)
	}

	logger.Info("✅ Scale Set client initialized")

	// 既存の Runner Scale Set を確認
	runnerGroupID := 1 // デフォルトグループ
	existingScaleSet, err := scalesetClient.GetRunnerScaleSet(ctx, runnerGroupID, cfg.RunnerScaleSet)
	if err == nil && existingScaleSet != nil {
		// 既存の Scale Set が見つかった場合は削除して再作成
		logger.Warn(
			"⚠️  Existing Runner Scale Set found, deleting and recreating",
			slog.Int("scaleSetID", existingScaleSet.ID),
			slog.String("name", existingScaleSet.Name),
		)

		if deleteErr := scalesetClient.DeleteRunnerScaleSet(ctx, existingScaleSet.ID); deleteErr != nil {
			logger.Error("Failed to delete existing scale set", slog.String("error", deleteErr.Error()))
			return fmt.Errorf("failed to delete existing runner scale set: %w", deleteErr)
		}

		logger.Info("✅ Deleted existing Runner Scale Set")
	} else if err != nil {
		// GetRunnerScaleSet がエラーを返した場合はログ出力のみ（存在しない可能性が高い）
		logger.Debug("GetRunnerScaleSet returned error (likely not found)", slog.String("error", err.Error()))
	}

	// Runner Scale Set を新規作成
	// 複数のラベルを登録して、runs-on で image= や vm-size= を指定可能にする
	// ラベルを動的に生成（AllowedImages と AllowedVMSizes から）
	labelStrings := scalesetutil.GenerateScaleSetLabels()
	labels := []scaleset.Label{
		// Scale Set の名前（必須）
		{Name: cfg.RunnerScaleSet},
	}
	for _, labelStr := range labelStrings {
		labels = append(labels, scaleset.Label{Name: labelStr})
	}

	scaleSet, err := scalesetClient.CreateRunnerScaleSet(ctx, &scaleset.RunnerScaleSet{
		Name:          cfg.RunnerScaleSet,
		RunnerGroupID: runnerGroupID,
		Labels:        labels,
		RunnerSetting: scaleset.RunnerSetting{
			DisableUpdate: true,
		},
	})
	if err != nil {
		return fmt.Errorf("failed to create runner scale set: %w", err)
	}

	logger.Info(
		"✅ Runner Scale Set ready",
		slog.Int("scaleSetID", scaleSet.ID),
		slog.String("name", scaleSet.Name),
	)

	// Scale Set を削除するための defer
	defer func() {
		logger.Info("🧹 Deleting runner scale set", slog.Int("scaleSetID", scaleSet.ID))
		if deleteErr := scalesetClient.DeleteRunnerScaleSet(context.WithoutCancel(ctx), scaleSet.ID); deleteErr != nil {
			logger.Error("Failed to delete runner scale set", slog.String("error", deleteErr.Error()))
		}
	}()

	// SystemInfo を更新（scale set ID を含める）
	scalesetClient.SetSystemInfo(scaleset.SystemInfo{
		System:     "fly-github-scaleset",
		Subsystem:  "controller",
		Version:    "0.1.0",
		CommitSHA:  "dev",
		ScaleSetID: scaleSet.ID,
	})

	// ホスト名を取得（オーナー名として使用）
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "controller"
		logger.Warn("Failed to get hostname, using default", slog.String("hostname", hostname))
	}

	// Message Session Client の作成
	sessionClient, err := scalesetClient.MessageSessionClient(ctx, scaleSet.ID, hostname)
	if err != nil {
		return fmt.Errorf("failed to create message session client: %w", err)
	}
	defer func() {
		if closeErr := sessionClient.Close(context.Background()); closeErr != nil {
			logger.Error("Failed to close session client", slog.String("error", closeErr.Error()))
		}
	}()

	logger.Info("✅ Message session established")

	// Fly.io Client の作成
	flyClient, err := flyclient.NewClient(ctx, cfg.FlyAPIToken, cfg.FlyOrgSlug)
	if err != nil {
		return fmt.Errorf("failed to create fly client: %w", err)
	}

	logger.Info("✅ Fly.io client initialized")

	// RunnerTracker の作成
	runnerTracker := tracker.NewRunnerTracker(cfg.MaxConcurrentRunners)

	// App 掃除処理を開始（RunnerTrackerを渡して作成中Appをスキップ）
	go flyClient.StartAppCleanup(ctx, logger.WithGroup("cleanup"), flyclient.NewAppCleanupConfig(cfg.AppNamePrefix), runnerTracker)

	logger.Info("📡 Starting message loop")

	// メッセージループ
	lastMessageID := 0

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// メッセージ取得
		msg, err := sessionClient.GetMessage(ctx, lastMessageID, runnerTracker.AvailableCapacity())
		if err != nil {
			logger.Error("Failed to get message", slog.String("error", err.Error()))
			time.Sleep(1 * time.Second)
			continue
		}

		if msg == nil {
			time.Sleep(1 * time.Second)
			continue
		}

		logger.Info(
			"📊 Received message",
			slog.Int("messageID", msg.MessageID),
			slog.Int("jobAssignedCount", len(msg.JobAssignedMessages)),
			slog.Int("jobCompletedCount", len(msg.JobCompletedMessages)),
		)

		// JobAssignedメッセージ処理
		// 全ての処理が成功した場合のみACKするため、同期的に処理する
		allSucceeded := processJobAssignedMessages(
			ctx,
			msg.JobAssignedMessages,
			runnerTracker,
			logger,
			func(ctx context.Context, job *scaleset.JobAssigned) error {
				return createRunnerForJob(ctx, job, scalesetClient, flyClient, cfg, scaleSet.ID, runnerTracker, logger)
			},
		)

		// JobCompletedメッセージ処理
		for _, jobCompleted := range msg.JobCompletedMessages {
			info := runnerTracker.Remove(jobCompleted.RunnerName)
			if info != nil {
				logger.Info("✅ Runner completed",
					slog.String("runnerName", jobCompleted.RunnerName),
					slog.String("result", jobCompleted.Result),
					slog.String("appName", info.AppName))
			}
		}

		// メッセージ削除（ACK）
		// 全てのJobAssignedが成功した場合のみACKする
		if allSucceeded {
			if err := sessionClient.DeleteMessage(ctx, msg.MessageID); err != nil {
				logger.Error("Failed to delete message", slog.String("error", err.Error()))
			}
			lastMessageID = msg.MessageID
		} else {
			logger.Warn("⚠️  Skipping ACK due to failures, message will be redelivered")
			// lastMessageIDは更新しない（同じメッセージを再度取得）
		}
	}
}

// runnerCreatorFunc は Runner を作成する関数の型
type runnerCreatorFunc func(ctx context.Context, job *scaleset.JobAssigned) error

// processJobAssignedMessages は JobAssigned メッセージを処理し、全て成功したかを返す
// テスタブルにするため、Runner作成ロジックを関数として注入できるようにしている
func processJobAssignedMessages(
	ctx context.Context,
	messages []*scaleset.JobAssigned,
	runnerTracker *tracker.RunnerTracker,
	logger *slog.Logger,
	createRunner runnerCreatorFunc,
) bool {
	allSucceeded := true

	for _, jobAssigned := range messages {
		// 冪等性チェック
		if runnerTracker.IsProcessing(jobAssigned.RunnerRequestID) {
			logger.Warn(
				"⚠️  Already processing",
				slog.Int64("runnerRequestID", jobAssigned.RunnerRequestID),
			)
			continue
		}

		// セマフォ取得
		if !runnerTracker.Acquire() {
			logger.Warn("⚠️  Max concurrent runners reached, will retry later")
			allSucceeded = false
			break
		}

		// 処理中マーク
		runnerTracker.MarkProcessing(jobAssigned.RunnerRequestID)

		// Runner作成（同期処理で、成功確認してからACK）
		err := createRunner(ctx, jobAssigned)

		if err != nil {
			logger.Error("Failed to create runner",
				slog.Int64("runnerRequestID", jobAssigned.RunnerRequestID),
				slog.String("error", err.Error()))
			// 失敗時：セマフォ解放、処理中マーク解除、ACKしない
			runnerTracker.Release()
			runnerTracker.UnmarkProcessing(jobAssigned.RunnerRequestID)
			allSucceeded = false
			// 失敗したのでループを抜ける（メッセージ全体を再配信させる）
			break
		}

		logger.Info("✅ Runner created successfully",
			slog.Int64("runnerRequestID", jobAssigned.RunnerRequestID))

		// 成功時：セマフォとマークはJobCompleted時まで保持
		// （RunnerTrackerに登録済みなので、JobCompleted時に解放される）
	}

	return allSucceeded
}

// createRunnerForJob は JobAssigned メッセージから Runner を作成する
func createRunnerForJob(
	ctx context.Context,
	job *scaleset.JobAssigned,
	scalesetClient *scaleset.Client,
	flyClient *flyclient.Client,
	cfg *config.Config,
	scaleSetID int,
	runnerTracker *tracker.RunnerTracker,
	logger *slog.Logger,
) error {
	// 一意な Runner 名を生成
	runnerName := fmt.Sprintf("%s%s", cfg.AppNamePrefix, uuid.NewString()[:8])
	appName := fmt.Sprintf("%s%s", cfg.AppNamePrefix, uuid.NewString()[:8])

	// RequestLabels から イメージと VM サイズを解析
	image, vmSize, err := scalesetutil.ParseLabels(
		job.RequestLabels,
		"runner-standard",
		cfg.DefaultVMSize,
		cfg.FlyOrgSlug,
	)
	if err != nil {
		return fmt.Errorf("failed to parse labels: %w", err)
	}

	logger.Info(
		"🏗️  Creating runner",
		slog.String("runnerName", runnerName),
		slog.String("appName", appName),
		slog.String("image", image),
		slog.String("vmSize", vmSize),
		slog.Int64("runnerRequestID", job.RunnerRequestID),
	)

	// JIT 設定を生成
	jitConfig, err := scalesetClient.GenerateJitRunnerConfig(
		ctx,
		&scaleset.RunnerScaleSetJitRunnerSetting{
			Name: runnerName,
		},
		scaleSetID,
	)
	if err != nil {
		return fmt.Errorf("failed to generate JIT config: %w", err)
	}

	logger.Info("✅ Generated JIT config", slog.String("runnerName", runnerName))

	// VM サイズから CPU 種別、CPU 数、メモリを決定
	cpuKind, cpus, memoryMB := flyclient.ParseMachineConfig(vmSize)

	// App 作成開始をマーク（クリーンアップとの競合防止）
	runnerTracker.MarkAppCreating(appName)
	defer runnerTracker.UnmarkAppCreating(appName)

	// App を作成（カスタムプライベートネットワーク付き）
	networkName := fmt.Sprintf("%s-net", appName)
	_, err = flyClient.CreateApp(ctx, flyclient.CreateAppConfig{
		Name:        appName,
		NetworkName: networkName,
		OrgSlug:     cfg.FlyOrgSlug,
	})
	if err != nil {
		return fmt.Errorf("failed to create app %s: %w", appName, err)
	}

	logger.Info(
		"✅ Created app",
		slog.String("appName", appName),
		slog.String("network", networkName),
	)

	// Machine を作成
	machineID, err := flyClient.CreateMachine(ctx, flyclient.MachineConfig{
		AppName:  appName,
		Image:    image,
		CPUKind:  cpuKind,
		CPUs:     cpus,
		MemoryMB: memoryMB,
		Env: map[string]string{
			"ACTIONS_RUNNER_INPUT_JITCONFIG": jitConfig.EncodedJITConfig,
			"APP_NAME":                       appName,
		},
		AutoDestroy: true,
	})
	if err != nil {
		logger.Error("Failed to create machine", slog.String("error", err.Error()))
		// Machine 作成失敗時は App を削除
		if delErr := flyClient.DeleteApp(ctx, appName); delErr != nil {
			logger.Error("Failed to delete orphaned app", slog.String("error", delErr.Error()))
		}
		return fmt.Errorf("failed to create machine: %w", err)
	}

	logger.Info(
		"✅ Created machine",
		slog.String("machineID", machineID),
		slog.String("appName", appName),
		slog.String("image", image),
		slog.String("vmSize", vmSize),
	)

	// Runner を追跡リストに追加
	runnerTracker.Add(&tracker.RunnerInfo{
		Name:            runnerName,
		AppName:         appName,
		MachineID:       machineID,
		RunnerRequestID: job.RunnerRequestID,
		CreatedAt:       time.Now(),
	})

	return nil
}
