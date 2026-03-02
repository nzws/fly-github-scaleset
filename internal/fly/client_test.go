package fly

import (
	"testing"
)

func TestParseMachineConfig(t *testing.T) {
	tests := []struct {
		name           string
		vmSize         string
		expectedCPU    string
		expectedCPUs   int
		expectedMemory int
	}{
		{
			name:           "shared-cpu-1x",
			vmSize:         "shared-cpu-1x",
			expectedCPU:    "shared",
			expectedCPUs:   1,
			expectedMemory: 256,
		},
		{
			name:           "shared-cpu-2x",
			vmSize:         "shared-cpu-2x",
			expectedCPU:    "shared",
			expectedCPUs:   2,
			expectedMemory: 512,
		},
		{
			name:           "shared-cpu-4x",
			vmSize:         "shared-cpu-4x",
			expectedCPU:    "shared",
			expectedCPUs:   4,
			expectedMemory: 1024,
		},
		{
			name:           "shared-cpu-8x",
			vmSize:         "shared-cpu-8x",
			expectedCPU:    "shared",
			expectedCPUs:   8,
			expectedMemory: 2048,
		},
		{
			name:           "performance-1x",
			vmSize:         "performance-1x",
			expectedCPU:    "performance",
			expectedCPUs:   1,
			expectedMemory: 2048,
		},
		{
			name:           "performance-4x",
			vmSize:         "performance-4x",
			expectedCPU:    "performance",
			expectedCPUs:   4,
			expectedMemory: 8192,
		},
		{
			name:           "performance-8x",
			vmSize:         "performance-8x",
			expectedCPU:    "performance",
			expectedCPUs:   8,
			expectedMemory: 16384,
		},
		{
			name:           "performance-16x",
			vmSize:         "performance-16x",
			expectedCPU:    "performance",
			expectedCPUs:   16,
			expectedMemory: 32768,
		},
		{
			name:           "不明なサイズ（デフォルト値）",
			vmSize:         "unknown-size",
			expectedCPU:    "shared",
			expectedCPUs:   1,
			expectedMemory: 256,
		},
		{
			name:           "空文字列（デフォルト値）",
			vmSize:         "",
			expectedCPU:    "shared",
			expectedCPUs:   1,
			expectedMemory: 256,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cpuKind, cpus, memoryMB := ParseMachineConfig(tt.vmSize)

			if cpuKind != tt.expectedCPU {
				t.Errorf("expected cpuKind %q, got %q", tt.expectedCPU, cpuKind)
			}

			if cpus != tt.expectedCPUs {
				t.Errorf("expected cpus %d, got %d", tt.expectedCPUs, cpus)
			}

			if memoryMB != tt.expectedMemory {
				t.Errorf("expected memoryMB %d, got %d", tt.expectedMemory, memoryMB)
			}
		})
	}
}

func TestParseMachineConfig_AllSizes(t *testing.T) {
	// 全てのVMサイズが正しくパースされることを確認
	sizes := []string{
		"shared-cpu-1x", "shared-cpu-2x", "shared-cpu-4x", "shared-cpu-6x", "shared-cpu-8x",
		"performance-1x", "performance-2x", "performance-4x", "performance-6x", "performance-8x",
		"performance-10x", "performance-12x", "performance-14x", "performance-16x",
	}

	for _, size := range sizes {
		t.Run(size, func(t *testing.T) {
			cpuKind, cpus, memoryMB := ParseMachineConfig(size)

			// CPUKindは "shared" か "performance" のいずれか
			if cpuKind != "shared" && cpuKind != "performance" {
				t.Errorf("unexpected cpuKind %q", cpuKind)
			}

			// CPUs は正の整数
			if cpus <= 0 {
				t.Errorf("expected positive cpus, got %d", cpus)
			}

			// メモリは正の整数
			if memoryMB <= 0 {
				t.Errorf("expected positive memoryMB, got %d", memoryMB)
			}

			// performance の場合、メモリは shared より多いはず
			if cpuKind == "performance" && memoryMB < 2048 {
				t.Errorf("expected performance memory >= 2048, got %d", memoryMB)
			}
		})
	}
}
