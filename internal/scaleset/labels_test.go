package scaleset

import (
	"testing"
)

func TestGenerateScaleSetLabels(t *testing.T) {
	labels := GenerateScaleSetLabels()

	// 少なくともいくつかのラベルが生成されることを確認
	if len(labels) == 0 {
		t.Error("expected labels to be generated, got empty slice")
	}

	// 実装済みイメージのラベルが含まれることを確認
	hasImageLabel := false
	for _, label := range labels {
		if label == "fly-image=runner-standard" {
			hasImageLabel = true
			break
		}
	}
	if !hasImageLabel {
		t.Error("expected to find fly-image=runner-standard label")
	}

	// VMサイズラベルが含まれることを確認
	hasVMSizeLabel := false
	for _, label := range labels {
		if label == "fly-vm-size=shared-cpu-1x" {
			hasVMSizeLabel = true
			break
		}
	}
	if !hasVMSizeLabel {
		t.Error("expected to find fly-vm-size=shared-cpu-1x label")
	}

	// 未実装のイメージ（registryPathが空）のラベルが含まれないことを確認
	for _, label := range labels {
		if label == "fly-image=runner-nodejs" {
			t.Error("expected runner-nodejs (unimplemented) not to be included in labels")
		}
	}
}

func TestParseLabels(t *testing.T) {
	tests := []struct {
		name            string
		requestLabels   []string
		defaultImage    string
		defaultVMSize   string
		expectedImage   string
		expectedVMSize  string
		expectError     bool
		errorContains   string
	}{
		{
			name:           "デフォルト値のみ",
			requestLabels:  []string{},
			defaultImage:   "runner-standard",
			defaultVMSize:  "shared-cpu-1x",
			expectedImage:  "ghcr.io/actions/actions-runner:latest",
			expectedVMSize: "shared-cpu-1x",
			expectError:    false,
		},
		{
			name:           "カスタムイメージ指定",
			requestLabels:  []string{"fly-image=runner-standard"},
			defaultImage:   "runner-standard",
			defaultVMSize:  "shared-cpu-1x",
			expectedImage:  "ghcr.io/actions/actions-runner:latest",
			expectedVMSize: "shared-cpu-1x",
			expectError:    false,
		},
		{
			name:           "カスタムVMサイズ指定",
			requestLabels:  []string{"fly-vm-size=performance-4x"},
			defaultImage:   "runner-standard",
			defaultVMSize:  "shared-cpu-1x",
			expectedImage:  "ghcr.io/actions/actions-runner:latest",
			expectedVMSize: "performance-4x",
			expectError:    false,
		},
		{
			name: "イメージとVMサイズ両方指定",
			requestLabels: []string{
				"fly-image=runner-standard",
				"fly-vm-size=shared-cpu-2x",
			},
			defaultImage:   "runner-standard",
			defaultVMSize:  "shared-cpu-1x",
			expectedImage:  "ghcr.io/actions/actions-runner:latest",
			expectedVMSize: "shared-cpu-2x",
			expectError:    false,
		},
		{
			name: "複数のラベルが混在",
			requestLabels: []string{
				"self-hosted",
				"fly-runner",
				"fly-image=runner-standard",
				"fly-vm-size=performance-2x",
				"linux",
			},
			defaultImage:   "runner-standard",
			defaultVMSize:  "shared-cpu-1x",
			expectedImage:  "ghcr.io/actions/actions-runner:latest",
			expectedVMSize: "performance-2x",
			expectError:    false,
		},
		{
			name:          "許可されていないイメージ",
			requestLabels: []string{"fly-image=malicious-image"},
			defaultImage:  "runner-standard",
			defaultVMSize: "shared-cpu-1x",
			expectError:   true,
			errorContains: "not in allowlist",
		},
		{
			name: "後から指定されたラベルが優先される",
			requestLabels: []string{
				"fly-vm-size=shared-cpu-1x",
				"fly-vm-size=performance-8x",
			},
			defaultImage:   "runner-standard",
			defaultVMSize:  "shared-cpu-2x",
			expectedImage:  "ghcr.io/actions/actions-runner:latest",
			expectedVMSize: "performance-8x",
			expectError:    false,
		},
		{
			name:          "不正なVMサイズ",
			requestLabels: []string{"fly-vm-size=invalid-vm-size"},
			defaultImage:  "runner-standard",
			defaultVMSize: "shared-cpu-1x",
			expectError:   true,
			errorContains: "not in allowlist",
		},
		{
			name:          "空のVMサイズ",
			requestLabels: []string{"fly-vm-size="},
			defaultImage:  "runner-standard",
			defaultVMSize: "shared-cpu-1x",
			expectError:   true,
			errorContains: "not in allowlist",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			image, vmSize, err := ParseLabels(tt.requestLabels, tt.defaultImage, tt.defaultVMSize, "test-org")

			if tt.expectError {
				if err == nil {
					t.Errorf("expected error but got nil")
					return
				}
				if tt.errorContains != "" && !contains(err.Error(), tt.errorContains) {
					t.Errorf("expected error to contain %q, got %q", tt.errorContains, err.Error())
				}
				return
			}

			if err != nil {
				t.Errorf("unexpected error: %v", err)
				return
			}

			if image != tt.expectedImage {
				t.Errorf("expected image %q, got %q", tt.expectedImage, image)
			}

			if vmSize != tt.expectedVMSize {
				t.Errorf("expected vmSize %q, got %q", tt.expectedVMSize, vmSize)
			}
		})
	}
}

func TestParseLabels_AllValidVMSizes(t *testing.T) {
	// 全ての許可されたVMサイズが正しく処理されることを確認
	for _, vmSize := range AllowedVMSizes {
		t.Run("VMSize_"+vmSize, func(t *testing.T) {
			requestLabels := []string{
				"fly-image=runner-standard",
				"fly-vm-size=" + vmSize,
			}

			image, resultVMSize, err := ParseLabels(requestLabels, "runner-standard", "shared-cpu-1x", "test-org")
			if err != nil {
				t.Errorf("Expected no error for VM size %s, got: %v", vmSize, err)
			}

			if image != "ghcr.io/actions/actions-runner:latest" {
				t.Errorf("Expected correct image, got: %s", image)
			}

			if resultVMSize != vmSize {
				t.Errorf("Expected vmSize %s, got %s", vmSize, resultVMSize)
			}
		})
	}
}

func TestIsValidVMSize(t *testing.T) {
	tests := []struct {
		vmSize string
		valid  bool
	}{
		// 有効なサイズ - shared-cpu シリーズ
		{"shared-cpu-1x", true},
		{"shared-cpu-2x", true},
		{"shared-cpu-4x", true},
		{"shared-cpu-6x", true},
		{"shared-cpu-8x", true},
		// 有効なサイズ - performance シリーズ
		{"performance-1x", true},
		{"performance-2x", true},
		{"performance-4x", true},
		{"performance-8x", true},
		{"performance-16x", true},
		// 無効なサイズ
		{"invalid-size", false},
		{"", false},
		{"shared-cpu-99x", false},
		{"performance-999x", false},
		{"super-cpu-1x", false},
	}

	for _, tt := range tests {
		t.Run(tt.vmSize, func(t *testing.T) {
			result := isValidVMSize(tt.vmSize)
			if result != tt.valid {
				t.Errorf("isValidVMSize(%q) = %v, expected %v", tt.vmSize, result, tt.valid)
			}
		})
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
