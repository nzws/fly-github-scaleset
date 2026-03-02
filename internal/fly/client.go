package fly

import (
	"context"
	"fmt"

	"github.com/superfly/fly-go"
	"github.com/superfly/fly-go/flaps"
	"github.com/superfly/fly-go/tokens"
)

const (
	// DefaultRegion はマシンをデプロイするデフォルトのFly.ioリージョン
	DefaultRegion = "iad"

	// DefaultCPUKind はデフォルトのCPU種別
	DefaultCPUKind = "shared"

	// DefaultCPUs はデフォルトのCPU数
	DefaultCPUs = 1

	// DefaultMemoryMB はデフォルトのメモリサイズ（MB単位）
	DefaultMemoryMB = 256
)

// Client はFly.io APIクライアントのラッパー
type Client struct {
	flapsClient *flaps.Client
	orgSlug     string
}

// NewClient は新しいFly.io APIクライアントを作成する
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

// CreateAppConfig はApp作成時の設定
type CreateAppConfig struct {
	OrgSlug     string
	Name        string
	NetworkName string
}

// CreateApp はカスタムプライベートネットワーク付きの新しいFly.io Appを作成する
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

// MachineConfig はMachine作成時の設定
type MachineConfig struct {
	Env         map[string]string
	Image       string
	AppName     string
	CPUKind     string
	MemoryMB    int
	CPUs        int
	AutoDestroy bool
}

// CreateMachine は指定されたApp内に新しいMachineを作成する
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
				Policy: fly.MachineRestartPolicyNo,
			},
			DNS: &fly.DNSConfig{
				SkipRegistration: true,
			},
			Init: fly.MachineInit{
				Cmd: []string{"/home/runner/run.sh"},
			},
		},
		Region: DefaultRegion,
	}

	machine, err := c.flapsClient.Launch(ctx, cfg.AppName, machineInput)
	if err != nil {
		return "", fmt.Errorf("failed to create machine: %w", err)
	}

	return machine.ID, nil
}

// ListMachines は指定されたApp内の全てのMachineを返す
func (c *Client) ListMachines(ctx context.Context, appName string) ([]*fly.Machine, error) {
	machines, err := c.flapsClient.List(ctx, appName, "")
	if err != nil {
		return nil, fmt.Errorf("failed to list machines: %w", err)
	}

	return machines, nil
}

// DeleteApp は指定されたAppを削除する
func (c *Client) DeleteApp(ctx context.Context, appName string) error {
	err := c.flapsClient.DeleteApp(ctx, appName)
	if err != nil {
		return fmt.Errorf("failed to delete app: %w", err)
	}
	return nil
}

// VMSizeSpec はVMサイズの仕様を表す
type VMSizeSpec struct {
	CPUKind  string
	CPUs     int
	MemoryMB int
}

// vmSizeSpecs はVMサイズ名からスペックへのマッピング
var vmSizeSpecs = map[string]VMSizeSpec{
	// shared-cpuシリーズ
	"shared-cpu-1x": {CPUKind: "shared", CPUs: 1, MemoryMB: 256},
	"shared-cpu-2x": {CPUKind: "shared", CPUs: 2, MemoryMB: 512},
	"shared-cpu-4x": {CPUKind: "shared", CPUs: 4, MemoryMB: 1024},
	"shared-cpu-6x": {CPUKind: "shared", CPUs: 6, MemoryMB: 1536},
	"shared-cpu-8x": {CPUKind: "shared", CPUs: 8, MemoryMB: 2048},

	// performanceシリーズ
	"performance-1x":  {CPUKind: "performance", CPUs: 1, MemoryMB: 2048},
	"performance-2x":  {CPUKind: "performance", CPUs: 2, MemoryMB: 4096},
	"performance-4x":  {CPUKind: "performance", CPUs: 4, MemoryMB: 8192},
	"performance-6x":  {CPUKind: "performance", CPUs: 6, MemoryMB: 12288},
	"performance-8x":  {CPUKind: "performance", CPUs: 8, MemoryMB: 16384},
	"performance-10x": {CPUKind: "performance", CPUs: 10, MemoryMB: 20480},
	"performance-12x": {CPUKind: "performance", CPUs: 12, MemoryMB: 24576},
	"performance-14x": {CPUKind: "performance", CPUs: 14, MemoryMB: 28672},
	"performance-16x": {CPUKind: "performance", CPUs: 16, MemoryMB: 32768},
}

// ParseMachineConfig はVMサイズをFly.io Machineの設定に変換する
func ParseMachineConfig(vmSize string) (cpuKind string, cpus int, memoryMB int) {
	spec, ok := vmSizeSpecs[vmSize]
	if !ok {
		return DefaultCPUKind, DefaultCPUs, DefaultMemoryMB
	}
	return spec.CPUKind, spec.CPUs, spec.MemoryMB
}
