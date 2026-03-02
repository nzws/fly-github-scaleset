// Package config provides configuration management for the Scale Set controller.
package config

import (
	"fmt"
	"os"
	"strconv"
)

// Config holds the controller configuration
type Config struct {
	// GitHub App configuration
	GitHubAppClientID   string
	GitHubAppPrivateKey string
	GitHubConfigURL     string
	RunnerScaleSet      string

	// Fly.io configuration
	FlyOrgSlug  string
	FlyAPIToken string

	// Runner configuration
	DefaultVMSize string
	AppNamePrefix string // Runner App 名のプレフィックス（例: "runner-"）

	// Numeric fields (better alignment)
	GitHubAppInstallationID int64
	MaxConcurrentRunners    int
}

// LoadFromEnv loads configuration from environment variables
func LoadFromEnv() (*Config, error) {
	cfg := &Config{}

	// GitHub App configuration
	cfg.GitHubAppClientID = os.Getenv("GITHUB_APP_CLIENT_ID")
	if cfg.GitHubAppClientID == "" {
		return nil, fmt.Errorf("GITHUB_APP_CLIENT_ID is required")
	}

	installationIDStr := os.Getenv("GITHUB_APP_INSTALLATION_ID")
	if installationIDStr == "" {
		return nil, fmt.Errorf("GITHUB_APP_INSTALLATION_ID is required")
	}
	installationID, err := strconv.ParseInt(installationIDStr, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid GITHUB_APP_INSTALLATION_ID: %w", err)
	}
	cfg.GitHubAppInstallationID = installationID

	cfg.GitHubAppPrivateKey = os.Getenv("GITHUB_APP_PRIVATE_KEY")
	if cfg.GitHubAppPrivateKey == "" {
		return nil, fmt.Errorf("GITHUB_APP_PRIVATE_KEY is required")
	}

	cfg.GitHubConfigURL = os.Getenv("GITHUB_CONFIG_URL")
	if cfg.GitHubConfigURL == "" {
		return nil, fmt.Errorf("GITHUB_CONFIG_URL is required (e.g. https://github.com/org or https://github.com/org/repo)")
	}

	cfg.RunnerScaleSet = os.Getenv("RUNNER_SCALE_SET")
	if cfg.RunnerScaleSet == "" {
		return nil, fmt.Errorf("RUNNER_SCALE_SET is required")
	}

	// Fly.io configuration
	cfg.FlyOrgSlug = os.Getenv("FLY_ORG_SLUG")
	if cfg.FlyOrgSlug == "" {
		return nil, fmt.Errorf("FLY_ORG_SLUG is required")
	}

	cfg.FlyAPIToken = os.Getenv("FLY_ORG_API_TOKEN")
	if cfg.FlyAPIToken == "" {
		return nil, fmt.Errorf("FLY_ORG_API_TOKEN is required")
	}

	// Scaling configuration
	maxRunnersStr := os.Getenv("MAX_CONCURRENT_RUNNERS")
	if maxRunnersStr == "" {
		cfg.MaxConcurrentRunners = 10 // デフォルト値
	} else {
		maxRunners, err := strconv.Atoi(maxRunnersStr)
		if err != nil {
			return nil, fmt.Errorf("invalid MAX_CONCURRENT_RUNNERS: %w", err)
		}
		if maxRunners < 1 {
			return nil, fmt.Errorf("MAX_CONCURRENT_RUNNERS must be at least 1, got %d", maxRunners)
		}
		cfg.MaxConcurrentRunners = maxRunners
	}

	// Runner configuration
	cfg.DefaultVMSize = os.Getenv("DEFAULT_VM_SIZE")
	if cfg.DefaultVMSize == "" {
		cfg.DefaultVMSize = "shared-cpu-1x"
	}

	cfg.AppNamePrefix = os.Getenv("APP_NAME_PREFIX")
	if cfg.AppNamePrefix == "" {
		cfg.AppNamePrefix = "flyscale-runner-"
	}

	return cfg, nil
}
