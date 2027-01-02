#!/usr/bin/env bash
# 把新的前后端分离 SSE 控制台打入 macOS App 包：
#   Contents/Resources/harness9-server（SSE 服务）
#   Contents/Resources/harness9-swebench（评测与导出）
#   Contents/Resources/web/             （React 构建产物）
#
# 用法：
#   scripts/package-sse-console.sh [path/to/harness9.app]
#
# 默认路径为 desktop/build/bin/harness9.app。打包后会重新 ad-hoc 签名。
#
# 可选环境变量 HARNESS9_VERSION：写入 harness9-server 的 main.version（不要带 v 前缀）。
# 未设置时行为与以前相同，版本号保持 dev。
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
APP="${1:-$ROOT/desktop/build/bin/harness9.app}"

if [[ ! -d "$APP" ]]; then
  echo "error: app bundle not found: $APP" >&2
  echo "hint: run (cd desktop && wails build) first" >&2
  exit 1
fi

echo "==> building web client"
(cd "$ROOT/web" && npm run build)

echo "==> building harness9-server"
mkdir -p "$APP/Contents/Resources/web"
if [[ -n "${HARNESS9_VERSION:-}" ]]; then
  (cd "$ROOT" && go build -ldflags "-s -w -X main.version=${HARNESS9_VERSION}" -o "$APP/Contents/Resources/harness9-server" ./cmd/harness9-server)
else
  (cd "$ROOT" && go build -o "$APP/Contents/Resources/harness9-server" ./cmd/harness9-server)
fi
chmod 0755 "$APP/Contents/Resources/harness9-server"

echo "==> building SWE-bench runner"
(cd "$ROOT" && go build -ldflags "-s -w" -o "$APP/Contents/Resources/harness9-swebench" ./cmd/swebench)

echo "==> copying web assets"
rsync -a --delete "$ROOT/web/dist/" "$APP/Contents/Resources/web/"

echo "==> re-signing app bundle (ad-hoc)"
codesign --force --deep --sign - "$APP" >/dev/null

echo "==> done"
echo "    server: $APP/Contents/Resources/harness9-server"
echo "    web:    $APP/Contents/Resources/web"
