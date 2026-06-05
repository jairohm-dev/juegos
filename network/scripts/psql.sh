#!/usr/bin/env bash
# psql.sh — abre psql contra la DB del modo dev.
set -euo pipefail

usage() {
  cat <<'EOF'
psql.sh — abre psql interactivo contra la DB del modo dev.

USO
   ./psql.sh           Abre la sesión
   ./psql.sh --help    Muestra esta ayuda
EOF
}

case "${1:-}" in
  -h|--help) usage; exit 0 ;;
esac

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$ROOT/.." && pwd)"
ENV_FILE="$PROJECT_ROOT/backend/.env"

# Detecta el compose activo (dev tiene contenedor `impostor-postgres-dev`).
if docker ps --format '{{.Names}}' | grep -qx impostor-postgres-dev 2>/dev/null; then
  COMPOSE="$ROOT/docker-compose.dev.yml"
else
  COMPOSE="$ROOT/docker-compose.yml"
fi

# Carga POSTGRES_USER / DB del .env
set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a

docker compose -f "$COMPOSE" --env-file "$ENV_FILE" exec postgres \
  psql -U "$POSTGRES_USER" -d "$POSTGRES_DB"
