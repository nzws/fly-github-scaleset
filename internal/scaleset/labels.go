// Package scaleset provides utilities for GitHub Actions Scale Set label parsing and validation.
package scaleset

import (
	"fmt"
	"slices"
	"strings"
)

// AllowedImages は許可されたイメージのリスト（セキュリティのため allowlist 化）
var AllowedImages = map[string]string{
	"runner-standard": "ghcr.io/actions/actions-runner:latest",
}

// AllowedVMSizes は許可されたVMサイズのリスト
var AllowedVMSizes = []string{
	// shared-cpu シリーズ
	"shared-cpu-1x",
	"shared-cpu-2x",
	"shared-cpu-4x",
	"shared-cpu-6x",
	"shared-cpu-8x",
	// performance シリーズ
	"performance-1x",
	"performance-2x",
	"performance-4x",
	"performance-6x",
	"performance-8x",
	"performance-10x",
	"performance-12x",
	"performance-14x",
	"performance-16x",
}

// GenerateScaleSetLabels は Scale Set に登録するラベルを動的に生成する
func GenerateScaleSetLabels() []string {
	labels := []string{}

	// イメージラベルを追加（実装済みのもののみ）
	for imageName, registryPath := range AllowedImages {
		if registryPath != "" {
			labels = append(labels, fmt.Sprintf("fly-image=%s", imageName))
		}
	}

	// VM サイズラベルを追加
	for _, vmSize := range AllowedVMSizes {
		labels = append(labels, fmt.Sprintf("fly-vm-size=%s", vmSize))
	}

	return labels
}

// ParseLabels は RequestLabels からイメージと VM サイズを解析する
func ParseLabels(requestLabels []string, defaultImage string, defaultVMSize string, _ string) (image string, vmSize string, err error) {
	// デフォルト値
	imageName := defaultImage
	vmSize = defaultVMSize

	for _, label := range requestLabels {
		// fly-image=runner-nodejs のような形式を解析
		if value, found := strings.CutPrefix(label, "fly-image="); found {
			imageName = value
		}
		// fly-vm-size=performance-2x のような形式を解析
		if value, found := strings.CutPrefix(label, "fly-vm-size="); found {
			vmSize = value
		}
	}

	image, ok := AllowedImages[imageName]
	if !ok {
		return "", "", fmt.Errorf("image '%s' is not in allowlist", imageName)
	}
	if image == "" {
		return "", "", fmt.Errorf("image '%s' is not yet implemented (registry path not configured)", imageName)
	}

	// VMサイズの検証
	if !isValidVMSize(vmSize) {
		return "", "", fmt.Errorf("vm-size '%s' is not in allowlist (available: %v)", vmSize, AllowedVMSizes)
	}

	return image, vmSize, nil
}

// isValidVMSize は VMサイズが許可リストに含まれているか確認する
func isValidVMSize(vmSize string) bool {
	return slices.Contains(AllowedVMSizes, vmSize)
}
