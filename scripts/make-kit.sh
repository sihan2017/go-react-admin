#!/usr/bin/env bash
# Package the repository as a secondary-development kit.
# Excludes local artifacts: .git, bin/, node_modules/, build outputs,
# Redis dump, OS/tooling metadata. The embedded frontend dist is reset to a
# placeholder so `go build` works before `make build-web`.
#
# Usage: ./scripts/make-kit.sh [output-name]
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
STAMP="$(date +%Y%m%d)"
NAME="${1:-fde-scaffold-kit-${STAMP}}"
WORK="$(mktemp -d)"
STAGE="${WORK}/${NAME}"
mkdir -p "$STAGE"

rsync -a \
  --exclude='.git/' \
  --exclude='.DS_Store' \
  --exclude='.workbuddy/' \
  --exclude='bin/' \
  --exclude='node_modules/' \
  --exclude='.pnpm-store/' \
  --exclude='web/admin/dist/' \
  --exclude='server/internal/platform/web/dist/' \
  --exclude='dump.rdb' \
  --exclude='*.log' \
  "$ROOT/" "$STAGE/"

# go:embed requires at least one file in the dist directory.
mkdir -p "$STAGE/server/internal/platform/web/dist"
printf '<!doctype html><html><body><p>FDE Admin UI not built yet. Run make build-web.</p></body></html>\n' \
  > "$STAGE/server/internal/platform/web/dist/index.html"

# Ship a clean standalone config: PostgreSQL only, no Redis dependency.
cat > "$STAGE/server/configs/config.yaml" <<'YAML'
# Deployment mode: "standalone" or "distributed"
# standalone needs only PostgreSQL; distributed additionally uses Redis + APISIX.
mode: standalone

server:
  addr: ":8080"
  mode: "debug" # PRODUCTION: set to "release"
  cors_origins:
    - "http://localhost:5173"
    - "http://localhost:8080"
    - "http://localhost:9080"

database:
  # `make db-up` provides this PostgreSQL via docker compose (host port 5433).
  # PRODUCTION: point at your managed database and use sslmode=require.
  dsn: "postgres://postgres:change_me@127.0.0.1:5432/go_react_admin?sslmode=disable"
  max_open_conns: 20
  max_idle_conns: 5

# Redis is only required in distributed mode (or when a driver below is set to "redis").
redis:
  addr: "127.0.0.1:6379"
  password: ""
  db: 0

# Driver selections (empty = inherit from top-level `mode`).
# standalone defaults: cache=memory, kv=postgres, ratelimit=memory, eventbus=memory, locker=postgres
# distributed defaults: all redis
cache:
  driver: ""
kv:
  driver: ""
ratelimit:
  driver: ""
  requests_per_sec: 100
  burst: 200
eventbus:
  driver: ""
locker:
  driver: ""

web:
  embed: true
  title: "FDE Admin Platform"
  api_base_url: "" # Empty means same-origin

auth:
  issuer: "http://localhost:8080" # PRODUCTION: your public https origin
  access_token_ttl: 15m
  refresh_token_ttl: 168h # 7 days
  # PRODUCTION REQUIRED: set a unique random 32-byte secret.
  # Release mode refuses to start with the built-in development key below.
  op_crypto_secret: "fde-scaffold-32-byte-crypto-key!"
  dev_mock_upstream: true # PRODUCTION: set false (built-in OrgSync demo upstream)

gateway:
  enabled: false
  verify_mode: "both" # local | gateway | both
  shared_secret: "" # PRODUCTION: set before enabling the gateway
  principal_header: "X-Auth-Principal"
YAML

cd "$WORK"
tar czf "${ROOT}/${NAME}.tar.gz" "$NAME"
rm -rf "$WORK"

echo "Kit created: ${ROOT}/${NAME}.tar.gz"
echo "Next steps for the target project:"
echo "  1. tar xzf ${NAME}.tar.gz && cd ${NAME}"
echo "  2. ./scripts/rename-module.sh <your.module/path>"
echo "  3. See KIT.md for the landing checklist"
