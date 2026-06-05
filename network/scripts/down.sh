#!/usr/bin/env bash
# =============================================================================
# down.sh — detiene la plataforma.
#
# Uso:
#   ./down.sh           # detiene contenedores (mantiene volúmenes)
#   ./down.sh --purge   # detiene Y borra volúmenes (base de datos, redis, uploads)
# =============================================================================
set -euo pipefail

usage() {
  cat <<'EOF'
down.sh — detiene el modo full-Docker (Nginx + backend + postgres + redis).

USO
   ./down.sh             Detiene los contenedores (mantiene volúmenes)
   ./down.sh --purge     ⚠ Detiene Y borra los volúmenes (DB, Redis, uploads)
   ./down.sh --help      Muestra esta ayuda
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
COMPOSE_FILE="$ROOT/docker-compose.yml"

if [[ ! -f "$ENV_FILE" ]]; then
  echo "No existe $ENV_FILE — nada que detener" >&2
  exit 0
fi

if [[ $PURGE -eq 1 ]]; then
  echo "⚠  Borrando contenedores Y volúmenes (datos persistentes)"
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" down -v --remove-orphans
else
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" down --remove-orphans
fi
echo "Listo"
