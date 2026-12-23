#!/usr/bin/env bash
# Starts the stack and the live presentation (http://localhost:8082).
# Usage: ./scripts/present.sh [down]
set -euo pipefail
cd "$(dirname "$0")/.."

if [ "${1:-}" = "down" ]; then
  docker compose --profile docs --profile present down
  exit
fi

docker compose up -d --build --wait db api
docker compose --profile present up -d --build --wait presentation
echo "Presentation: http://localhost:${PRESENT_PORT:-8082}"
