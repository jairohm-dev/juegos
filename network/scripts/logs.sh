#!/usr/bin/env bash
# logs.sh — sigue los logs de un servicio del modo full-Docker.
set -euo pipefail

usage() {
  cat <<'EOF'
logs.sh — tail de logs de un servicio del modo full-Docker.

USO
   ./logs.sh [servicio]   Sigue logs del servicio (default: backend)
   ./logs.sh --help       Muestra esta ayuda

Servicios típicos:  backend  postgres  redis  nginx
EOF
}

case "${1:-}" in
  -h|--help) usage; exit 0 ;;
esac

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$ROOT/.." && pwd)"
SERVICE="${1:-backend}"
docker compose -f "$ROOT/docker-compose.yml" --env-file "$PROJECT_ROOT/backend/.env" logs -f "$SERVICE"
