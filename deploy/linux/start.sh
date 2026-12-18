#!/usr/bin/env bash
# 启动 WRC11 离线服务端（默认 HTTPS :28067）
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"
export ADDR="${ADDR:-:28067}"
export DATA_DIR="${DATA_DIR:-$DIR/data}"
export LOG_DIR="${LOG_DIR:-$DATA_DIR/logs}"
export IP_WHITELIST_FILE="${IP_WHITELIST_FILE:-$DIR/ip_whitelist.txt}"
# 管理面板放行来源（留空=仅本机）
export ADMIN_ALLOW="${ADMIN_ALLOW:-}"
mkdir -p "$DATA_DIR" "$LOG_DIR"
exec ./wrclushu
