#!/usr/bin/env bash
# nuke.sh — borra absolutamente TODO el estado local del proyecto.
set -euo pipefail

usage() {
  cat <<'EOF'
nuke.sh — borra absolutamente TODO el estado local del proyecto.

⚠  DESTRUCTIVO. Elimina:
   • Contenedores del modo dev (impostor-postgres-dev)
   • Contenedores y volúmenes del modo full-Docker
     (postgres, redis, backend, nginx, migrate, seed)
   • Imagen Docker del backend (juego-impostor/backend:latest)
   • Volúmenes nombrados: pgdata, pgdata_dev, redisdata, uploads
   • backend/.env             (perderás los secretos generados)
   • network/nginx/tls/       (certificados autofirmados)
   • backend/uploads/         (archivos subidos localmente)

USO
   ./nuke.sh             Pide confirmación interactiva (escribe NUKE)
   ./nuke.sh --yes       No preguntar (CI / automatización)
   ./nuke.sh --dry-run   Imprime lo que haría sin tocar nada
   ./nuke.sh --help      Muestra esta ayuda
EOF
}

YES=0
DRY=0
for arg in "$@"; do
  case "$arg" in
    --yes|-y)    YES=1 ;;
    --dry-run|-n) DRY=1 ;;
    -h|--help)   usage; exit 0 ;;
    *)
      echo "Argumento desconocido: $arg" >&2
      echo "Usa --help para ver opciones" >&2
      exit 1
      ;;
  esac
done

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$ROOT/.." && pwd)"
ENV_FILE="$PROJECT_ROOT/backend/.env"
TLS_DIR="$ROOT/nginx/tls"
UPLOADS_DIR="$PROJECT_ROOT/backend/uploads"
COMPOSE_DEV="$ROOT/docker-compose.dev.yml"
COMPOSE_FULL="$ROOT/docker-compose.yml"

C_R="\033[1;31m"; C_Y="\033[1;33m"; C_G="\033[1;32m"; C_C="\033[1;36m"; C_RESET="\033[0m"; C_B="\033[1m"
say()  { printf "${C_C}▶${C_RESET} %s\n" "$*"; }
ok()   { printf "  ${C_G}✓${C_RESET} %s\n" "$*"; }
warn() { printf "  ${C_Y}!${C_RESET} %s\n" "$*"; }
hot()  { printf "  ${C_R}✗${C_RESET} %s\n" "$*"; }

run() {
  if [[ $DRY -eq 1 ]]; then
    printf "  ${C_Y}(dry-run)${C_RESET} %s\n" "$*"
  else
    eval "$@"
  fi
}

# Confirmación interactiva ----------------------------------------------------
if [[ $YES -eq 0 && $DRY -eq 0 ]]; then
  printf "\n${C_R}${C_B}⚠  ESTÁS A PUNTO DE BORRAR TODO EL ESTADO LOCAL.${C_RESET}\n\n"
  printf "Se eliminarán:\n"
  printf "  • Contenedores Docker (dev + full)\n"
  printf "  • Volúmenes (incluida la base de datos de Postgres)\n"
  printf "  • Imagen Docker del backend\n"
  printf "  • %s\n" "$ENV_FILE"
  printf "  • %s\n" "$TLS_DIR"
  printf "  • %s\n" "$UPLOADS_DIR"
  printf "\nEscribe ${C_B}NUKE${C_RESET} para confirmar: "
  read -r answer
  if [[ "$answer" != "NUKE" ]]; then
    echo "Cancelado."
    exit 1
  fi
fi

# 1) Bajar stacks --------------------------------------------------------------
say "Bajando stack DEV (si existe)"
if [[ -f "$COMPOSE_DEV" ]]; then
  run "docker compose -f '$COMPOSE_DEV' --env-file '$ENV_FILE' down -v --remove-orphans 2>/dev/null || true"
  ok "Stack DEV detenido"
fi

say "Bajando stack FULL (si existe)"
if [[ -f "$COMPOSE_FULL" ]]; then
  run "docker compose -f '$COMPOSE_FULL' --env-file '$ENV_FILE' down -v --remove-orphans 2>/dev/null || true"
  ok "Stack FULL detenido"
fi

# 2) Eliminar contenedores residuales por nombre -------------------------------
say "Eliminando contenedores residuales por nombre"
for c in impostor-postgres-dev juego-impostor-postgres-1 juego-impostor-redis-1 juego-impostor-backend-1 juego-impostor-nginx-1; do
  if [[ $DRY -eq 0 ]] && docker ps -a --format '{{.Names}}' | grep -qx "$c" 2>/dev/null; then
    docker rm -f "$c" >/dev/null 2>&1 || true
    ok "rm $c"
  else
    [[ $DRY -eq 1 ]] && printf "  ${C_Y}(dry-run)${C_RESET} docker rm -f %s\n" "$c"
  fi
done

# 3) Eliminar imagen del backend -----------------------------------------------
say "Eliminando imagen Docker del backend"
if [[ $DRY -eq 0 ]] && docker images -q juego-impostor/backend:latest 2>/dev/null | grep -q .; then
  docker rmi -f juego-impostor/backend:latest >/dev/null 2>&1 || true
  ok "imagen juego-impostor/backend:latest eliminada"
else
  warn "imagen no presente (o dry-run)"
fi

# 4) Eliminar volúmenes nombrados (por si quedaron sueltos) --------------------
say "Eliminando volúmenes residuales"
for v in juego-impostor_pgdata juego-impostor-dev_pgdata_dev juego-impostor_redisdata juego-impostor_uploads pgdata pgdata_dev redisdata uploads; do
  if [[ $DRY -eq 0 ]] && docker volume ls --format '{{.Name}}' 2>/dev/null | grep -qx "$v"; then
    docker volume rm "$v" >/dev/null 2>&1 || true
    ok "volumen $v eliminado"
  fi
done

# 5) Eliminar archivos locales -------------------------------------------------
say "Eliminando archivos locales"
for path in "$ENV_FILE" "$TLS_DIR" "$UPLOADS_DIR"; do
  if [[ -e "$path" ]]; then
    run "rm -rf '$path'"
    hot "borrado: $path"
  fi
done

printf "\n${C_G}${C_B}✓ Listo — estado local limpio.${C_RESET}\n"
printf "Para empezar de cero: ${C_C}./dev-up.sh${C_RESET}\n"
