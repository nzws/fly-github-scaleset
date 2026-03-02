// Package main implements the Fly.io GitHub Actions Scale Set Controller.
package main

import (
	"context"
	"errors"
	"fmt"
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

const (
	// DefaultRunnerGroupID はデフォルトのランナーグループID
	DefaultRunnerGroupID = 1

	// SystemName はシステム名
	SystemName = "fly-github-scaleset"

	// SubsystemName はサブシステム名
	SubsystemName = "controller"

	// Version はコントローラーのバージョン
	Version = "0.1.0"

	// DefaultHostname はホスト名取得失敗時のデフォルト値
	DefaultHostname = "controller"

	// MessagePollInterval はメッセージポーリングの間隔
	MessagePollInterval = 1 * time.Second

	// UUIDShortLength はUUIDを短縮する際の長さ
	UUIDShortLength = 8
)

func main() {
	// ロガーの初期化
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		AddSource: false,
		Level:     slog.LevelInfo,
	}))

	logger.Info("Starting Fly.io GitHub Actions Scale Set Controller")

	// 設定の読み込み
	cfg, err := config.LoadFromEnv()
	if err != nil {
		logger.Error("Failed to load configuration", slog.String("error", err.Error()))
		os.Exit(1) //nolint:gocritic // exitAfterDefer is intentional here
	}

	logger.Info("Configuration loaded",
		slog.String("githubConfigURL", cfg.GitHubConfigURL),
		slog.String("runnerScaleSet", cfg.RunnerScaleSet),
		slog.String("flyOrgSlug", cfg.FlyOrgSlug),
		slog.Int("maxConcurrentRunners", cfg.MaxConcurrentRunners))

	// Contextの設定（シグナルハンドリング）
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	if err := run(ctx, cfg, logger); err != nil && !errors.Is(err, context.Canceled) {
		cancel()
		logger.Error("Controller failed", slog.String("error", err.Error()))
		os.Exit(1) //nolint:gocritic // exitAfterDefer is intentional here
	}

	logger.Info("Controller stopped gracefully")
}

func run(ctx context.Context, cfg *config.Config, logger *slog.Logger) error {

	// Scale Set Clientの作成
	scalesetClient, err := scaleset.NewClientWithGitHubApp(
		scaleset.ClientWithGitHubAppConfig{
			GitHubConfigURL: cfg.GitHubConfigURL,
			GitHubAppAuth: scaleset.GitHubAppAuth{
				ClientID:       cfg.GitHubAppClientID,
				InstallationID: cfg.GitHubAppInstallationID,
				PrivateKey:     cfg.GitHubAppPrivateKey,
			},
			SystemInfo: scaleset.SystemInfo{
				System:    SystemName,
				Subsystem: SubsystemName,
				Version:   Version,
				CommitSHA: "dev",
			},
		},
	)
	if err != nil {
		return fmt.Errorf("failed to create scaleset client: %w", err)
	}

	logger.Info("Scale Set client initialized")

	// 既存のRunner Scale Setを確認
	existingScaleSet, err := scalesetClient.GetRunnerScaleSet(ctx, DefaultRunnerGroupID, cfg.RunnerScaleSet)
	if err == nil && existingScaleSet != nil {
		// 既存のScale Setが見つかった場合は削除して再作成
		logger.Warn("Existing Runner Scale Set found, deleting and recreating",
			slog.Int("scaleSetID", existingScaleSet.ID),
			slog.String("name", existingScaleSet.Name))

		if deleteErr := scalesetClient.DeleteRunnerScaleSet(ctx, existingScaleSet.ID); deleteErr != nil {
			logger.Error("Failed to delete existing scale set", slog.String("error", deleteErr.Error()))
			return fmt.Errorf("failed to delete existing runner scale set: %w", deleteErr)
		}

		logger.Info("Deleted existing Runner Scale Set")
	} else if err != nil {
		// GetRunnerScaleSetがエラーを返した場合はログ出力のみ（存在しない可能性が高い）
		logger.Debug("GetRunnerScaleSet returned error (likely not found)", slog.String("error", err.Error()))
	}

	// Runner Scale Setを新規作成
	// runs-onでimage=やvm-size=を指定可能にするため、複数のラベルを登録
	scaleSet, err := createRunnerScaleSet(ctx, scalesetClient, cfg, logger)
	if err != nil {
		return err
	}

	logger.Info("Runner Scale Set ready",
		slog.Int("scaleSetID", scaleSet.ID),
		slog.String("name", scaleSet.Name))

	// Scale Setを削除するためのdefer
	defer func() {
		logger.Info("Deleting runner scale set", slog.Int("scaleSetID", scaleSet.ID))
		if deleteErr := scalesetClient.DeleteRunnerScaleSet(context.WithoutCancel(ctx), scaleSet.ID); deleteErr != nil {
			logger.Error("Failed to delete runner scale set", slog.String("error", deleteErr.Error()))
		}
	}()

	// SystemInfoを更新（scale set IDを含める）
	scalesetClient.SetSystemInfo(scaleset.SystemInfo{
		System:     SystemName,
		Subsystem:  SubsystemName,
		Version:    Version,
		CommitSHA:  "dev",
		ScaleSetID: scaleSet.ID,
	})

	// ホスト名を取得（オーナー名として使用）
	hostname, err := os.Hostname()
	if err != nil {
		hostname = DefaultHostname
		logger.Warn("Failed to get hostname, using default", slog.String("hostname", hostname))
	}

	// Message Session Clientの作成
	sessionClient, err := scalesetClient.MessageSessionClient(ctx, scaleSet.ID, hostname)
	if err != nil {
		return fmt.Errorf("failed to create message session client: %w", err)
	}
	defer func() {
		if closeErr := sessionClient.Close(context.Background()); closeErr != nil {
			logger.Error("Failed to close session client", slog.String("error", closeErr.Error()))
		}
	}()

	logger.Info("Message session established")

	// Fly.io Clientの作成
	flyClient, err := flyclient.NewClient(ctx, cfg.FlyAPIToken, cfg.FlyOrgSlug)
	if err != nil {
		return fmt.Errorf("failed to create fly client: %w", err)
	}

	logger.Info("Fly.io client initialized")

	// RunnerTrackerの作成
	runnerTracker := tracker.NewRunnerTracker(cfg.MaxConcurrentRunners)

	// App掃除処理を開始（RunnerTrackerを渡して作成中Appをスキップ）
	go flyClient.StartAppCleanup(ctx, logger.WithGroup("cleanup"), flyclient.NewAppCleanupConfig(cfg.AppNamePrefix), runnerTracker)

	logger.Info("Starting message loop")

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
			time.Sleep(MessagePollInterval)
			continue
		}

		if msg == nil {
			time.Sleep(MessagePollInterval)
			continue
		}

		logger.Info("Received message",
			slog.Int("messageID", msg.MessageID),
			slog.Int("jobAssignedCount", len(msg.JobAssignedMessages)),
			slog.Int("jobCompletedCount", len(msg.JobCompletedMessages)))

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
				logger.Info("Runner completed",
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
			logger.Warn("Skipping ACK due to failures, message will be redelivered")
			// lastMessageIDは更新しない（同じメッセージを再度取得）
		}
	}
}

// runnerCreatorFunc はRunnerを作成する関数の型
type runnerCreatorFunc func(ctx context.Context, job *scaleset.JobAssigned) error

// processJobAssignedMessages はJobAssignedメッセージを処理し、全て成功したかを返す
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
			logger.Warn("Already processing",
				slog.Int64("runnerRequestID", jobAssigned.RunnerRequestID))
			continue
		}

		// セマフォ取得
		if !runnerTracker.Acquire() {
			logger.Warn("Max concurrent runners reached, will retry later")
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

		logger.Info("Runner created successfully",
			slog.Int64("runnerRequestID", jobAssigned.RunnerRequestID))

		// 成功時：セマフォとマークはJobCompleted時まで保持
		// （RunnerTrackerに登録済みなので、JobCompleted時に解放される）
	}

	return allSucceeded
}

// createRunnerScaleSet はRunner Scale Setを作成する
func createRunnerScaleSet(
	ctx context.Context,
	scalesetClient *scaleset.Client,
	cfg *config.Config,
	_ *slog.Logger,
) (*scaleset.RunnerScaleSet, error) {
	// ラベルを動的に生成（AllowedImagesとAllowedVMSizesから）
	labelStrings := scalesetutil.GenerateScaleSetLabels()
	labels := []scaleset.Label{
		// Scale Setの名前（必須）
		{Name: cfg.RunnerScaleSet},
	}
	for _, labelStr := range labelStrings {
		labels = append(labels, scaleset.Label{Name: labelStr})
	}

	scaleSet, err := scalesetClient.CreateRunnerScaleSet(ctx, &scaleset.RunnerScaleSet{
		Name:          cfg.RunnerScaleSet,
		RunnerGroupID: DefaultRunnerGroupID,
		Labels:        labels,
		RunnerSetting: scaleset.RunnerSetting{
			DisableUpdate: true,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create runner scale set: %w", err)
	}

	return scaleSet, nil
}

// generateRunnerName は一意なRunner名を生成する
func generateRunnerName(prefix string) string {
	return fmt.Sprintf("%s%s", prefix, uuid.NewString()[:UUIDShortLength])
}

// createRunnerForJob はJobAssignedメッセージからRunnerを作成する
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
	// 一意なRunner名を生成
	runnerName := generateRunnerName(cfg.AppNamePrefix)
	appName := generateRunnerName(cfg.AppNamePrefix)

	// RequestLabelsからイメージとVMサイズを解析
	image, vmSize, err := scalesetutil.ParseLabels(
		job.RequestLabels,
		"runner-standard",
		cfg.DefaultVMSize,
		cfg.FlyOrgSlug,
	)
	if err != nil {
		return fmt.Errorf("failed to parse labels: %w", err)
	}

	logger.Info("Creating runner",
		slog.String("runnerName", runnerName),
		slog.String("appName", appName),
		slog.String("image", image),
		slog.String("vmSize", vmSize),
		slog.Int64("runnerRequestID", job.RunnerRequestID))

	// JIT設定を生成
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

	logger.Info("Generated JIT config", slog.String("runnerName", runnerName))

	// Appとマシンを作成
	machineID, err := createAppAndMachine(ctx, flyClient, cfg, appName, image, vmSize, jitConfig.EncodedJITConfig, runnerTracker, logger)
	if err != nil {
		return err
	}

	logger.Info("Created machine",
		slog.String("machineID", machineID),
		slog.String("appName", appName),
		slog.String("image", image),
		slog.String("vmSize", vmSize))

	// Runnerを追跡リストに追加
	runnerTracker.Add(&tracker.RunnerInfo{
		Name:            runnerName,
		AppName:         appName,
		MachineID:       machineID,
		RunnerRequestID: job.RunnerRequestID,
		CreatedAt:       time.Now(),
	})

	return nil
}

// createAppAndMachine はAppとMachineを作成する
func createAppAndMachine(
	ctx context.Context,
	flyClient *flyclient.Client,
	cfg *config.Config,
	appName string,
	image string,
	vmSize string,
	jitConfig string,
	runnerTracker *tracker.RunnerTracker,
	logger *slog.Logger,
) (string, error) {
	// VMサイズからCPU種別、CPU数、メモリを決定
	cpuKind, cpus, memoryMB := flyclient.ParseMachineConfig(vmSize)

	// App作成開始をマーク（クリーンアップとの競合防止）
	runnerTracker.MarkAppCreating(appName)
	defer runnerTracker.UnmarkAppCreating(appName)

	// Appを作成（カスタムプライベートネットワーク付き）
	networkName := fmt.Sprintf("%s-net", appName)
	_, err := flyClient.CreateApp(ctx, flyclient.CreateAppConfig{
		OrgSlug:     cfg.FlyOrgSlug,
		Name:        appName,
		NetworkName: networkName,
	})
	if err != nil {
		return "", fmt.Errorf("failed to create app %s: %w", appName, err)
	}

	logger.Info("Created app",
		slog.String("appName", appName),
		slog.String("network", networkName))

	// Machineを作成
	machineID, err := flyClient.CreateMachine(ctx, flyclient.MachineConfig{
		Env: map[string]string{
			"ACTIONS_RUNNER_INPUT_JITCONFIG": jitConfig,
			"APP_NAME":                       appName,
		},
		Image:       image,
		AppName:     appName,
		CPUKind:     cpuKind,
		MemoryMB:    memoryMB,
		CPUs:        cpus,
		AutoDestroy: true,
	})
	if err != nil {
		logger.Error("Failed to create machine", slog.String("error", err.Error()))
		// Machine作成失敗時はAppを削除
		if delErr := flyClient.DeleteApp(ctx, appName); delErr != nil {
			logger.Error("Failed to delete orphaned app", slog.String("error", delErr.Error()))
		}
		return "", fmt.Errorf("failed to create machine: %w", err)
	}

	return machineID, nil
}
