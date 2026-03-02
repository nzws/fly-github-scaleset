package fly

import (
	"context"
	"fmt"

	"github.com/superfly/fly-go"
	"github.com/superfly/fly-go/flaps"
	"github.com/superfly/fly-go/tokens"
)

// Client is a wrapper for Fly.io API client
type Client struct {
	flapsClient *flaps.Client
	orgSlug     string
}

// NewClient creates a new Fly.io API client
func NewClient(ctx context.Context, apiToken, orgSlug string) (*Client, error) {
	flapsClient, err := flaps.NewWithOptions(ctx, flaps.NewClientOpts{
		Tokens: tokens.Parse(apiToken),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to create flaps client: %w", err)
	}

	return &Client{
		flapsClient: flapsClient,
		orgSlug:     orgSlug,
	}, nil
}

// CreateAppConfig は App 作成時の設定
type CreateAppConfig struct {
	Name        string
	NetworkName string
	OrgSlug     string
}

// CreateApp creates a new Fly.io App with a custom private network
func (c *Client) CreateApp(ctx context.Context, cfg CreateAppConfig) (*flaps.App, error) {
	req := flaps.CreateAppRequest{
		Name:    cfg.Name,
		Org:     cfg.OrgSlug,
		Network: cfg.NetworkName,
	}

	app, err := c.flapsClient.CreateApp(ctx, req)
	if err != nil {
		return nil, fmt.Errorf("failed to create app: %w", err)
	}

	return app, nil
}

// MachineConfig は Machine 作成時の設定
type MachineConfig struct {
	Env         map[string]string
	AppName     string
	Image       string
	CPUKind     string
	CPUs        int
	MemoryMB    int
	AutoDestroy bool
}

// CreateMachine creates a new Machine in the specified App
func (c *Client) CreateMachine(ctx context.Context, cfg MachineConfig) (string, error) {
	machineInput := fly.LaunchMachineInput{
		Name: "",
		Config: &fly.MachineConfig{
			Image: cfg.Image,
			Guest: &fly.MachineGuest{
				CPUKind:  cfg.CPUKind,
				CPUs:     cfg.CPUs,
				MemoryMB: cfg.MemoryMB,
			},
			Env:         cfg.Env,
			AutoDestroy: cfg.AutoDestroy,
			Restart: &fly.MachineRestart{
				Policy: fly.MachineRestartPolicyNo, // 再起動しない
			},
			DNS: &fly.DNSConfig{
				SkipRegistration: true, // DNS 登録をスキップ
			},
			Init: fly.MachineInit{
				Cmd: []string{"/home/runner/run.sh"},
			},
		},
		Region: "iad",
	}

	machine, err := c.flapsClient.Launch(ctx, cfg.AppName, machineInput)
	if err != nil {
		return "", fmt.Errorf("failed to create machine: %w", err)
	}

	return machine.ID, nil
}

// ListMachines returns all machines in the specified app
func (c *Client) ListMachines(ctx context.Context, appName string) ([]*fly.Machine, error) {
	machines, err := c.flapsClient.List(ctx, appName, "")
	if err != nil {
		return nil, fmt.Errorf("failed to list machines: %w", err)
	}

	return machines, nil
}

// DeleteApp deletes the specified app
func (c *Client) DeleteApp(ctx context.Context, appName string) error {
	err := c.flapsClient.DeleteApp(ctx, appName)
	if err != nil {
		return fmt.Errorf("failed to delete app: %w", err)
	}
	return nil
}

// ParseMachineConfig converts VM size to Fly.io machine configuration
func ParseMachineConfig(vmSize string) (cpuKind string, cpus int, memoryMB int) {
	// デフォルト: shared-cpu-1x
	cpuKind = "shared"
	cpus = 1
	memoryMB = 256

	switch vmSize {
	// shared-cpu シリーズ
	case "shared-cpu-1x":
		cpuKind, cpus, memoryMB = "shared", 1, 256
	case "shared-cpu-2x":
		cpuKind, cpus, memoryMB = "shared", 2, 512
	case "shared-cpu-4x":
		cpuKind, cpus, memoryMB = "shared", 4, 1024
	case "shared-cpu-6x":
		cpuKind, cpus, memoryMB = "shared", 6, 1536
	case "shared-cpu-8x":
		cpuKind, cpus, memoryMB = "shared", 8, 2048

	// performance シリーズ
	case "performance-1x":
		cpuKind, cpus, memoryMB = "performance", 1, 2048
	case "performance-2x":
		cpuKind, cpus, memoryMB = "performance", 2, 4096
	case "performance-4x":
		cpuKind, cpus, memoryMB = "performance", 4, 8192
	case "performance-6x":
		cpuKind, cpus, memoryMB = "performance", 6, 12288
	case "performance-8x":
		cpuKind, cpus, memoryMB = "performance", 8, 16384
	case "performance-10x":
		cpuKind, cpus, memoryMB = "performance", 10, 20480
	case "performance-12x":
		cpuKind, cpus, memoryMB = "performance", 12, 24576
	case "performance-14x":
		cpuKind, cpus, memoryMB = "performance", 14, 28672
	case "performance-16x":
		cpuKind, cpus, memoryMB = "performance", 16, 32768
	}

	return cpuKind, cpus, memoryMB
}
