#!/usr/bin/env bash
# 启动 WRC11 离线服务端（默认 HTTPS :28067）
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"
export ADDR="${ADDR:-:28067}"
export DATA_DIR="${DATA_DIR:-$DIR/data}"
export LOG_DIR="${LOG_DIR:-$DATA_DIR/logs}"
export IP_WHITELIST_FILE="${IP_WHITELIST_FILE:-$DIR/ip_whitelist.txt}"

# systemd LoadCredential 注入的凭据文件（只在环境变量未设置时读取）。
if [ -n "${CREDENTIALS_DIRECTORY:-}" ]; then
  if [ -z "${ADMIN_PASSWORD_HASH:-}" ] && [ -s "$CREDENTIALS_DIRECTORY/admin-password-hash.txt" ]; then
    export ADMIN_PASSWORD_HASH="$(tr -d '\r\n' < "$CREDENTIALS_DIRECTORY/admin-password-hash.txt")"
  fi
  if [ -z "${CDN_ORIGIN_SECRET:-}" ] && [ -s "$CREDENTIALS_DIRECTORY/cdn-origin-secret.txt" ]; then
    export CDN_ORIGIN_SECRET="$(cat "$CREDENTIALS_DIRECTORY/cdn-origin-secret.txt")"
  fi
fi
mkdir -p "$DATA_DIR" "$LOG_DIR"
exec ./wrclushu
