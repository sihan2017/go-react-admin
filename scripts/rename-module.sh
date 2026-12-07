#!/usr/bin/env bash
# Rewrite the Go module path so the kit can live inside another repository.
#
# Usage: ./scripts/rename-module.sh <new-module-base>
# Example: ./scripts/rename-module.sh gitlab.example.com/fde/admin-base
#
# After running: cd server && go mod tidy && go build ./...
set -euo pipefail

OLD="github.com/zhoujian/go-react-admin"

if [ $# -lt 1 ]; then
  echo "usage: $0 <new-module-base>" >&2
  echo "example: $0 gitlab.example.com/fde/admin-base" >&2
  exit 1
fi
NEW="$1"
ROOT="$(cd "$(dirname "$0")/.." && pwd)"

case "$NEW" in
  /*|*:)
    echo "new module base must be a domain-style Go import path (no scheme, no trailing slash)" >&2
    exit 1
    ;;
esac

if [ "$NEW" = "$OLD" ]; then
  echo "module path unchanged"
  exit 0
fi

find "$ROOT/server" -type f \( -name '*.go' -o -name 'go.mod' \) -print0 |
  xargs -0 sed -i.bak "s|${OLD}|${NEW}|g"
find "$ROOT/server" -name '*.bak' -delete

echo "Module renamed to: ${NEW}/server"
echo "Next: cd server && go mod tidy && go build ./..."
