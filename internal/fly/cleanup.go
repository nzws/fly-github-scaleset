// Package fly provides Fly.io Machines API client and app cleanup functionality.
package fly

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"github.com/superfly/fly-go/flaps"
)

// AppCleanupConfig は App 掃除処理の設定
type AppCleanupConfig struct {
	AppNamePrefix string        // 対象とする App 名のプレフィックス
	Interval      time.Duration // 掃除処理の実行間隔
}

// AppCreationChecker は App が作成中かどうかをチェックするインターフェース
type AppCreationChecker interface {
	IsAppCreating(appName string) bool
}

// NewAppCleanupConfig creates a new cleanup configuration
func NewAppCleanupConfig(appNamePrefix string) AppCleanupConfig {
	return AppCleanupConfig{
		Interval:      5 * time.Minute,
		AppNamePrefix: appNamePrefix,
	}
}

// StartAppCleanup starts the periodic app cleanup process
func (c *Client) StartAppCleanup(ctx context.Context, logger *slog.Logger, cfg AppCleanupConfig, checker AppCreationChecker) {
	ticker := time.NewTicker(cfg.Interval)
	defer ticker.Stop()

	logger.Info(
		"🧹 Starting app cleanup process",
		slog.Duration("interval", cfg.Interval),
	)

	// 初回実行
	c.cleanupOrphanedApps(ctx, logger, cfg, checker)

	for {
		select {
		case <-ctx.Done():
			logger.Info("🛑 Stopping app cleanup process")
			return
		case <-ticker.C:
			c.cleanupOrphanedApps(ctx, logger, cfg, checker)
		}
	}
}

// cleanupOrphanedApps deletes orphaned apps (apps with no machines)
func (c *Client) cleanupOrphanedApps(ctx context.Context, logger *slog.Logger, cfg AppCleanupConfig, checker AppCreationChecker) {
	logger.Info("🧹 Running app cleanup")

	// すべての App をリスト
	apps, err := c.flapsClient.ListApps(ctx, flaps.ListAppsRequest{
		OrgSlug: c.orgSlug,
	})
	if err != nil {
		logger.Error("Failed to list apps", slog.String("error", err.Error()))
		return
	}

	orphanedCount := 0
	deletedCount := 0
	skippedCreatingCount := 0

	for _, app := range apps {
		// runner-* パターンの App のみ対象
		if !strings.HasPrefix(app.Name, cfg.AppNamePrefix) {
			continue
		}

		// 作成中の App はスキップ（レースコンディション防止）
		if checker.IsAppCreating(app.Name) {
			skippedCreatingCount++
			logger.Debug(
				"Skipping app (currently being created)",
				slog.String("appName", app.Name),
			)
			continue
		}

		// App 内の Machine を確認
		machines, err := c.flapsClient.List(ctx, app.Name, "")
		if err != nil {
			logger.Error(
				"Failed to list machines",
				slog.String("appName", app.Name),
				slog.String("error", err.Error()),
			)
			continue
		}

		// Machine が存在しない場合は削除
		if len(machines) == 0 {
			orphanedCount++
			logger.Info(
				"🗑️  Deleting orphaned app",
				slog.String("appName", app.Name),
			)

			if err := c.flapsClient.DeleteApp(ctx, app.Name); err != nil {
				logger.Error(
					"Failed to delete app",
					slog.String("appName", app.Name),
					slog.String("error", err.Error()),
				)
			} else {
				deletedCount++
			}
		} else {
			logger.Debug(
				"App has machines, keeping",
				slog.String("appName", app.Name),
				slog.Int("machineCount", len(machines)),
			)
		}
	}

	if orphanedCount > 0 || skippedCreatingCount > 0 {
		logger.Info(
			"✅ App cleanup completed",
			slog.Int("orphanedApps", orphanedCount),
			slog.Int("deletedApps", deletedCount),
			slog.Int("skippedCreating", skippedCreatingCount),
		)
	} else {
		logger.Info("✅ App cleanup completed (no orphaned apps)")
	}
}
