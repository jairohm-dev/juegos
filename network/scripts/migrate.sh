#!/usr/bin/env bash
# migrate.sh — corre migraciones SQL nuevas contra la DB activa.
set -euo pipefail

usage() {
  cat <<'EOF'
migrate.sh — aplica migraciones SQL nuevas.

Detecta automáticamente si estás en modo dev o full y corre el migrador
apropiado.

USO
   ./migrate.sh           Aplica las migraciones pendientes
   ./migrate.sh --help    Muestra esta ayuda
EOF
}

case "${1:-}" in
  -h|--help) usage; exit 0 ;;
esac

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$ROOT/.." && pwd)"
ENV_FILE="$PROJECT_ROOT/backend/.env"

# Si el contenedor del modo dev está activo, corremos `go run ./cmd/migrate`
# en el host (más rápido). Si no, usamos el job migrate del compose full.
if docker ps --format '{{.Names}}' | grep -qx impostor-postgres-dev 2>/dev/null; then
  if ! command -v go >/dev/null 2>&1; then
    echo "Go no encontrado — instálalo para correr migraciones en modo dev" >&2
    exit 1
  fi
  cd "$PROJECT_ROOT/backend"
  exec go run ./cmd/migrate ./migrations
fi

docker compose -f "$ROOT/docker-compose.yml" --env-file "$ENV_FILE" build migrate
exec docker compose -f "$ROOT/docker-compose.yml" --env-file "$ENV_FILE" run --rm migrate
