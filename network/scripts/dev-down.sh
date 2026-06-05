#!/usr/bin/env bash
# dev-down.sh — detiene Postgres del modo desarrollo.
#   --purge → además borra el volumen (datos perdidos)
set -euo pipefail

usage() {
  cat <<'EOF'
dev-down.sh — detiene el Postgres del modo desarrollo.

USO
   ./dev-down.sh           Detiene el contenedor (mantiene los datos)
   ./dev-down.sh --purge   ⚠ Detiene Y borra el volumen de la DB
   ./dev-down.sh --help    Muestra esta ayuda
EOF
}

PURGE=0
for arg in "$@"; do
  case "$arg" in
    --purge)   PURGE=1 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Argumento desconocido: $arg" >&2; exit 1 ;;
  esac
done

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$ROOT/.." && pwd)"
ENV_FILE="$PROJECT_ROOT/backend/.env"
COMPOSE_FILE="$ROOT/docker-compose.dev.yml"

if [[ $PURGE -eq 1 ]]; then
  echo "⚠  Bajando contenedores Y borrando volumen de la DB"
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" down -v
else
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" down
fi
echo "Listo"
