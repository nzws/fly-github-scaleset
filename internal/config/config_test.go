package config

import (
	"os"
	"testing"
)

func TestLoadFromEnv(t *testing.T) {
	// テスト前に環境変数をクリア
	cleanup := setupTestEnv(t, map[string]string{
		"GITHUB_APP_CLIENT_ID":       "test-client-id",
		"GITHUB_APP_INSTALLATION_ID": "12345",
		"GITHUB_APP_PRIVATE_KEY":     "test-private-key",
		"GITHUB_CONFIG_URL":          "https://github.com/test-org",
		"RUNNER_SCALE_SET":           "test-runner",
		"FLY_ORG_SLUG":               "test-org",
		"FLY_ORG_API_TOKEN":          "test-token",
	})
	defer cleanup()

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.GitHubAppClientID != "test-client-id" {
		t.Errorf("expected GitHubAppClientID %q, got %q", "test-client-id", cfg.GitHubAppClientID)
	}

	if cfg.GitHubAppInstallationID != 12345 {
		t.Errorf("expected GitHubAppInstallationID %d, got %d", 12345, cfg.GitHubAppInstallationID)
	}

	if cfg.GitHubAppPrivateKey != "test-private-key" {
		t.Errorf("expected GitHubAppPrivateKey %q, got %q", "test-private-key", cfg.GitHubAppPrivateKey)
	}

	if cfg.GitHubConfigURL != "https://github.com/test-org" {
		t.Errorf("expected GitHubConfigURL %q, got %q", "https://github.com/test-org", cfg.GitHubConfigURL)
	}

	if cfg.RunnerScaleSet != "test-runner" {
		t.Errorf("expected RunnerScaleSet %q, got %q", "test-runner", cfg.RunnerScaleSet)
	}

	if cfg.FlyOrgSlug != "test-org" {
		t.Errorf("expected FlyOrgSlug %q, got %q", "test-org", cfg.FlyOrgSlug)
	}

	if cfg.FlyAPIToken != "test-token" {
		t.Errorf("expected FlyAPIToken %q, got %q", "test-token", cfg.FlyAPIToken)
	}

	// デフォルト値の確認
	if cfg.MaxConcurrentRunners != 10 {
		t.Errorf("expected default MaxConcurrentRunners %d, got %d", 10, cfg.MaxConcurrentRunners)
	}

	if cfg.DefaultVMSize != "shared-cpu-1x" {
		t.Errorf("expected default DefaultVMSize %q, got %q", "shared-cpu-1x", cfg.DefaultVMSize)
	}

	if cfg.AppNamePrefix != "flyscale-runner-" {
		t.Errorf("expected default AppNamePrefix %q, got %q", "flyscale-runner-", cfg.AppNamePrefix)
	}
}

func TestLoadFromEnv_CustomValues(t *testing.T) {
	cleanup := setupTestEnv(t, map[string]string{
		"GITHUB_APP_CLIENT_ID":       "test-client-id",
		"GITHUB_APP_INSTALLATION_ID": "12345",
		"GITHUB_APP_PRIVATE_KEY":     "test-private-key",
		"GITHUB_CONFIG_URL":          "https://github.com/test-org",
		"RUNNER_SCALE_SET":           "test-runner",
		"FLY_ORG_SLUG":               "test-org",
		"FLY_ORG_API_TOKEN":          "test-token",
		"MAX_CONCURRENT_RUNNERS":     "20",
		"DEFAULT_VM_SIZE":            "performance-4x",
		"APP_NAME_PREFIX":            "custom-runner-",
	})
	defer cleanup()

	cfg, err := LoadFromEnv()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.MaxConcurrentRunners != 20 {
		t.Errorf("expected MaxConcurrentRunners %d, got %d", 20, cfg.MaxConcurrentRunners)
	}

	if cfg.DefaultVMSize != "performance-4x" {
		t.Errorf("expected DefaultVMSize %q, got %q", "performance-4x", cfg.DefaultVMSize)
	}

	if cfg.AppNamePrefix != "custom-runner-" {
		t.Errorf("expected AppNamePrefix %q, got %q", "custom-runner-", cfg.AppNamePrefix)
	}
}

func TestLoadFromEnv_MissingRequired(t *testing.T) {
	tests := []struct {
		name      string
		envVars   map[string]string
		errorText string
	}{
		{
			name: "missing GITHUB_APP_CLIENT_ID",
			envVars: map[string]string{
				"GITHUB_APP_INSTALLATION_ID": "12345",
				"GITHUB_APP_PRIVATE_KEY":     "test-private-key",
				"GITHUB_CONFIG_URL":          "https://github.com/test-org",
				"RUNNER_SCALE_SET":           "test-runner",
				"FLY_ORG_SLUG":               "test-org",
				"FLY_ORG_API_TOKEN":          "test-token",
			},
			errorText: "GITHUB_APP_CLIENT_ID is required",
		},
		{
			name: "missing GITHUB_APP_INSTALLATION_ID",
			envVars: map[string]string{
				"GITHUB_APP_CLIENT_ID":   "test-client-id",
				"GITHUB_APP_PRIVATE_KEY": "test-private-key",
				"GITHUB_CONFIG_URL":      "https://github.com/test-org",
				"RUNNER_SCALE_SET":       "test-runner",
				"FLY_ORG_SLUG":           "test-org",
				"FLY_ORG_API_TOKEN":      "test-token",
			},
			errorText: "GITHUB_APP_INSTALLATION_ID is required",
		},
		{
			name: "missing FLY_ORG_SLUG",
			envVars: map[string]string{
				"GITHUB_APP_CLIENT_ID":       "test-client-id",
				"GITHUB_APP_INSTALLATION_ID": "12345",
				"GITHUB_APP_PRIVATE_KEY":     "test-private-key",
				"GITHUB_CONFIG_URL":          "https://github.com/test-org",
				"RUNNER_SCALE_SET":           "test-runner",
				"FLY_ORG_API_TOKEN":          "test-token",
			},
			errorText: "FLY_ORG_SLUG is required",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cleanup := setupTestEnv(t, tt.envVars)
			defer cleanup()

			_, err := LoadFromEnv()
			if err == nil {
				t.Fatal("expected error but got nil")
			}

			if err.Error() != tt.errorText {
				t.Errorf("expected error %q, got %q", tt.errorText, err.Error())
			}
		})
	}
}

func TestLoadFromEnv_InvalidInstallationID(t *testing.T) {
	cleanup := setupTestEnv(t, map[string]string{
		"GITHUB_APP_CLIENT_ID":       "test-client-id",
		"GITHUB_APP_INSTALLATION_ID": "invalid",
		"GITHUB_APP_PRIVATE_KEY":     "test-private-key",
		"GITHUB_CONFIG_URL":          "https://github.com/test-org",
		"RUNNER_SCALE_SET":           "test-runner",
		"FLY_ORG_SLUG":               "test-org",
		"FLY_ORG_API_TOKEN":          "test-token",
	})
	defer cleanup()

	_, err := LoadFromEnv()
	if err == nil {
		t.Fatal("expected error but got nil")
	}

	if !contains(err.Error(), "invalid GITHUB_APP_INSTALLATION_ID") {
		t.Errorf("expected error about invalid installation ID, got %q", err.Error())
	}
}

func TestLoadFromEnv_InvalidMaxRunners(t *testing.T) {
	cleanup := setupTestEnv(t, map[string]string{
		"GITHUB_APP_CLIENT_ID":       "test-client-id",
		"GITHUB_APP_INSTALLATION_ID": "12345",
		"GITHUB_APP_PRIVATE_KEY":     "test-private-key",
		"GITHUB_CONFIG_URL":          "https://github.com/test-org",
		"RUNNER_SCALE_SET":           "test-runner",
		"FLY_ORG_SLUG":               "test-org",
		"FLY_ORG_API_TOKEN":          "test-token",
		"MAX_CONCURRENT_RUNNERS":     "invalid",
	})
	defer cleanup()

	_, err := LoadFromEnv()
	if err == nil {
		t.Fatal("expected error but got nil")
	}

	if !contains(err.Error(), "invalid MAX_CONCURRENT_RUNNERS") {
		t.Errorf("expected error about invalid max runners, got %q", err.Error())
	}
}

// setupTestEnv は環境変数をセットアップし、クリーンアップ関数を返す
func setupTestEnv(t *testing.T, envVars map[string]string) func() {
	t.Helper()

	// 既存の環境変数を保存
	oldEnv := make(map[string]string)
	allKeys := []string{
		"GITHUB_APP_CLIENT_ID",
		"GITHUB_APP_INSTALLATION_ID",
		"GITHUB_APP_PRIVATE_KEY",
		"GITHUB_CONFIG_URL",
		"RUNNER_SCALE_SET",
		"FLY_ORG_SLUG",
		"FLY_ORG_API_TOKEN",
		"MAX_CONCURRENT_RUNNERS",
		"DEFAULT_VM_SIZE",
		"APP_NAME_PREFIX",
	}

	for _, key := range allKeys {
		if val, ok := os.LookupEnv(key); ok {
			oldEnv[key] = val
		}
		_ = os.Unsetenv(key) //nolint:errcheck
	}

	// 新しい環境変数をセット
	for key, val := range envVars {
		_ = os.Setenv(key, val) //nolint:errcheck
	}

	// クリーンアップ関数
	return func() {
		for _, key := range allKeys {
			_ = os.Unsetenv(key) //nolint:errcheck
		}
		for key, val := range oldEnv {
			_ = os.Setenv(key, val) //nolint:errcheck
		}
	}
}

func contains(s, substr string) bool {
	return len(s) >= len(substr) && (s == substr || len(s) > len(substr) && containsSubstring(s, substr))
}

func containsSubstring(s, substr string) bool {
	for i := 0; i <= len(s)-len(substr); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
