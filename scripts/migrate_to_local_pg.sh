#!/usr/bin/env bash
# Point the config at an existing local PostgreSQL database and run migrations.
set -euo pipefail

PSQL="$(command -v psql || true)"
if [ -z "$PSQL" ]; then
  echo "ERROR: psql binary not found" >&2
  exit 1
fi

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
# shellcheck disable=SC1091
. "$ROOT_DIR/.env"

export PGPASSWORD="$PG_PASS"

TARGET_DB="$PG_NAME"
if ! "$PSQL" -h "$PG_HOST" -p "$PG_PORT" -U "$PG_USER" -d "$TARGET_DB" \
     -tAc "SELECT has_schema_privilege('$PG_USER', 'public', 'CREATE');" 2>/dev/null | grep -qx "t"; then
  echo "=================================================================="
  echo "User '$PG_USER' cannot create objects in database '$TARGET_DB'."
  echo "Create the database and grant schema privileges first:"
  echo ""
  echo "  CREATE DATABASE $TARGET_DB OWNER $PG_USER;"
  echo "  \\c $TARGET_DB"
  echo "  GRANT ALL ON SCHEMA public TO $PG_USER;"
  echo ""
  echo "Then run: make migrate-local-pg"
  echo "=================================================================="
  exit 0
fi

NEW_DSN="postgres://${PG_USER}:${PG_PASS}@${PG_HOST}:${PG_PORT}/${TARGET_DB}?sslmode=disable"
echo "Using database '$TARGET_DB'. Cutting over DSN -> ${PG_USER}@${PG_HOST}:${PG_PORT}/${TARGET_DB}"

NEW_DSN="$NEW_DSN" CFG_FILE="$ROOT_DIR/server/configs/config.yaml" python3 - <<'PY'
import os, re
from pathlib import Path

p = Path(os.environ["CFG_FILE"])
text = p.read_text()
dsn = os.environ["NEW_DSN"]
updated = re.sub(r'(dsn:\s*)"[^"]+"', rf'\1"{dsn}"', text, count=1)
p.write_text(updated)
PY

cd "$ROOT_DIR"
make migrate
make seed

echo "Cutover complete! Restart with: ./scripts/start.sh"
