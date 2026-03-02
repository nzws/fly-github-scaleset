#!/bin/bash
set -e

echo "🚀 Starting GitHub Actions Runner..."

# JIT 設定の確認
if [ -z "$ACTIONS_RUNNER_INPUT_JITCONFIG" ]; then
    echo "❌ ERROR: ACTIONS_RUNNER_INPUT_JITCONFIG environment variable is not set"
    exit 1
fi

echo "✅ JIT Config found"

# Runner の作業ディレクトリに移動
cd /actions-runner

# JIT 設定でランナーを起動（ジョブ完了後に終了）
echo "🏃 Running job with JIT config..."
./run.sh --jitconfig "$ACTIONS_RUNNER_INPUT_JITCONFIG"

echo "✅ Job completed successfully"

# 正常終了（Fly.io が autoDestroy で自動削除）
exit 0
