#!/usr/bin/env bash
# Load PG/Redis connection parameters from .env and start the server.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

set -a
# shellcheck disable=SC1091
. "$ROOT/.env"
set +a

export FDE_DATABASE_DSN="postgres://${PG_USER}:${PG_PASS}@${PG_HOST}:${PG_PORT}/${PG_NAME}?sslmode=disable"
export FDE_REDIS_ADDR="${REDIS_ADDR}"

exec "$ROOT/bin/fde-server" -config "$ROOT/server/configs/config.yaml" "$@"
