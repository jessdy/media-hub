#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
if [[ -n "${DSH_NODE_BIN:-}" ]]; then
  export PATH="${DSH_NODE_BIN}:$PATH"
fi
cd "$ROOT/harness"
npm install --no-fund --no-audit
echo "DeepSeek Harness pinned at $(node -p "require('./package.json').dependencies['@deepseek-ai/dsh']")"
"$ROOT/harness/node_modules/.bin/dsh" --version || true
