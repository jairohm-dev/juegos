#!/usr/bin/env bash
# =============================================================================
# dev-up.sh — Modo desarrollo local
#
# Hace lo siguiente, en este orden:
#   1) Verifica dependencias (docker, openssl, go opcional)
#   2) Genera backend/.env si no existe (con secretos aleatorios y host=localhost)
#   3) Levanta SOLO Postgres en Docker
#   4) Espera a que el healthcheck de Postgres esté OK
#   5) Corre las migraciones (go run ./cmd/migrate) directamente en tu host
#   6) Corre el seed (go run ./cmd/seed) — categorías + palabras de ejemplo
#   7) Imprime las credenciales para conectarte desde VS Code u otra herramienta
#
# Uso:
#   ./dev-up.sh             # arranque normal
#   ./dev-up.sh --no-seed   # sin datos demo
#   ./dev-up.sh --reset     # destruye el volumen de la DB antes de levantar
# =============================================================================
set -euo pipefail

usage() {
  cat <<'EOF'
dev-up.sh — modo desarrollo local.

Levanta SOLO Postgres en Docker (puerto 5432 expuesto), corre las migraciones
y el seed con `go run` en tu host, y muestra las credenciales al final.

USO
   ./dev-up.sh             Arranque normal
   ./dev-up.sh --no-seed   No carga datos de ejemplo
   ./dev-up.sh --reset     Borra el volumen de la DB antes de levantar
   ./dev-up.sh --help      Muestra esta ayuda
EOF
}

SEED=1
RESET=0
for arg in "$@"; do
  case "$arg" in
    --no-seed) SEED=0 ;;
    --reset)   RESET=1 ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Argumento desconocido: $arg" >&2; exit 1 ;;
  esac
done

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$ROOT/.." && pwd)"
ENV_FILE="$PROJECT_ROOT/backend/.env"
COMPOSE_FILE="$ROOT/docker-compose.dev.yml"

C_RESET="\033[0m"
C_CYAN="\033[1;36m"
C_GREEN="\033[1;32m"
C_YELLOW="\033[1;33m"
C_RED="\033[1;31m"
C_BOLD="\033[1m"

step() { printf "\n${C_CYAN}▶ %s${C_RESET}\n" "$*"; }
ok()   { printf "  ${C_GREEN}✓${C_RESET} %s\n" "$*"; }
warn() { printf "  ${C_YELLOW}!${C_RESET} %s\n" "$*"; }
die()  { printf "  ${C_RED}✗${C_RESET} %s\n" "$*" >&2; exit 1; }

# 1) Dependencias --------------------------------------------------------------
step "Verificando dependencias"
command -v docker >/dev/null  || die "Docker no está instalado o no está en el PATH"
docker compose version >/dev/null 2>&1 || die "Necesitas Docker Compose v2 (docker compose ...)"
command -v openssl >/dev/null || die "openssl es necesario para generar secretos"
ok "Docker y OpenSSL disponibles"

if ! command -v go >/dev/null 2>&1; then
  warn "Go no encontrado en el PATH"
  warn "Instálalo desde https://go.dev/dl/ (1.22+) o con: brew install go"
  die  "Necesitas Go para correr las migraciones y el backend en tu host"
fi
ok "Go $(go version | awk '{print $3}') disponible"

if ! command -v pnpm >/dev/null 2>&1; then
  warn "pnpm no encontrado — el frontend usa pnpm"
  warn "Instálalo con: brew install pnpm  (o)  npm install -g pnpm"
else
  ok "pnpm $(pnpm --version) disponible"
fi

# 2) .env ----------------------------------------------------------------------
step "Asegurando backend/.env"
if [[ ! -f "$ENV_FILE" ]]; then
  cp "$PROJECT_ROOT/backend/.env.example" "$ENV_FILE"

  ACCESS=$(openssl rand -hex 48)
  REFRESH=$(openssl rand -hex 48)
  CSRF=$(openssl rand -hex 24)
  PEPPER=$(openssl rand -hex 24)
  PG_PASS=$(openssl rand -hex 16)

  # Reemplazamos los valores en .env. Usamos sed con un separador inusual (|)
  # para no chocar con caracteres del random hex.
  sed -i.bak \
    -e "s|^JWT_ACCESS_SECRET=.*|JWT_ACCESS_SECRET=${ACCESS}|" \
    -e "s|^JWT_REFRESH_SECRET=.*|JWT_REFRESH_SECRET=${REFRESH}|" \
    -e "s|^CSRF_SECRET=.*|CSRF_SECRET=${CSRF}|" \
    -e "s|^PASSWORD_PEPPER=.*|PASSWORD_PEPPER=${PEPPER}|" \
    -e "s|^POSTGRES_PASSWORD=.*|POSTGRES_PASSWORD=${PG_PASS}|" \
    "$ENV_FILE"
  rm -f "$ENV_FILE.bak"
  ok "Generado $ENV_FILE con secretos aleatorios"
else
  ok ".env ya existe (se conservan los secretos)"
fi

# Importante: aunque el .env exista (p. ej. lo creó up.sh con POSTGRES_HOST=postgres
# para el modo full-Docker), aquí FORZAMOS los hosts/URLs al modo dev local.
# Sin esto, el backend ejecutado en el host no puede resolver "postgres" como hostname.
step "Normalizando configuración a modo dev local (localhost)"
sed -i.bak \
  -e "s|^POSTGRES_HOST=.*|POSTGRES_HOST=localhost|" \
  -e "s|^REDIS_ADDR=.*|REDIS_ADDR=localhost:6379|" \
  -e "s|^PUBLIC_BASE_URL=.*|PUBLIC_BASE_URL=http://localhost:8080|" \
  -e "s|^FRONTEND_BASE_URL=.*|FRONTEND_BASE_URL=http://localhost:5173|" \
  -e "s|^CORS_ALLOWED_ORIGINS=.*|CORS_ALLOWED_ORIGINS=http://localhost:5173|" \
  "$ENV_FILE"
rm -f "$ENV_FILE.bak"
ok "POSTGRES_HOST=localhost · FRONTEND_BASE_URL=http://localhost:5173"

# Cargamos vars del .env para usarlas en el script
set -a
# shellcheck disable=SC1090
. "$ENV_FILE"
set +a

# 3) Reset opcional ------------------------------------------------------------
if [[ $RESET -eq 1 ]]; then
  step "Borrando volumen de la DB (reset total)"
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" down -v
  ok "Volumen eliminado"
fi

# 4) Postgres ------------------------------------------------------------------
step "Levantando Postgres en Docker (puerto ${POSTGRES_PORT:-5432})"
docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" up -d postgres
ok "Contenedor arriba"

step "Esperando healthcheck de Postgres"
for i in $(seq 1 60); do
  status=$(docker inspect --format='{{.State.Health.Status}}' impostor-postgres-dev 2>/dev/null || echo "starting")
  if [[ "$status" == "healthy" ]]; then
    ok "Postgres listo"
    break
  fi
  printf "  esperando... (%s)\r" "$status"
  sleep 2
done
[[ "$status" == "healthy" ]] || die "Postgres no quedó saludable a tiempo"

# 5) Migraciones ---------------------------------------------------------------
step "Aplicando migraciones SQL (.up.sql)"
(
  cd "$PROJECT_ROOT/backend"
  go run ./cmd/migrate ./migrations
)
ok "Migraciones aplicadas"

# 6) Seed ----------------------------------------------------------------------
if [[ $SEED -eq 1 ]]; then
  step "Cargando datos semilla"
  (
    cd "$PROJECT_ROOT/backend"
    go run ./cmd/seed
  )
  ok "Seed aplicado"
else
  warn "Seed omitido (--no-seed)"
fi

# 7) Resumen final -------------------------------------------------------------
PG_HOST="localhost"
PG_PORT="${POSTGRES_PORT:-5432}"
PG_USER="${POSTGRES_USER}"
PG_DB="${POSTGRES_DB}"
PG_PASS="${POSTGRES_PASSWORD}"

DSN="postgres://${PG_USER}:${PG_PASS}@${PG_HOST}:${PG_PORT}/${PG_DB}?sslmode=disable"

printf "\n${C_GREEN}${C_BOLD}╔═══════════════════════════════════════════════════════════╗${C_RESET}\n"
printf   "${C_GREEN}${C_BOLD}║  POSTGRES LISTO — DATOS DE CONEXIÓN                      ║${C_RESET}\n"
printf   "${C_GREEN}${C_BOLD}╚═══════════════════════════════════════════════════════════╝${C_RESET}\n\n"

printf "  ${C_BOLD}Host:${C_RESET}      ${PG_HOST}\n"
printf "  ${C_BOLD}Puerto:${C_RESET}    ${PG_PORT}\n"
printf "  ${C_BOLD}Database:${C_RESET}  ${PG_DB}\n"
printf "  ${C_BOLD}Usuario:${C_RESET}   ${PG_USER}\n"
printf "  ${C_BOLD}Password:${C_RESET}  ${PG_PASS}\n"
printf "  ${C_BOLD}SSL Mode:${C_RESET}  disable\n\n"

printf "  ${C_BOLD}DSN completo:${C_RESET}\n  ${C_CYAN}${DSN}${C_RESET}\n\n"

printf "  ${C_BOLD}Conectarse desde VS Code:${C_RESET}\n"
printf "    Extensión recomendada: ${C_CYAN}'PostgreSQL'${C_RESET} (cweijan o ms-ossdata.vscode-postgresql)\n"
printf "    O usa ${C_CYAN}'Database Client'${C_RESET} (cweijan.vscode-database-client2)\n"
printf "    Pega esos valores en 'New Connection'.\n\n"

printf "  ${C_BOLD}Próximos pasos:${C_RESET}\n"
printf "    1) Backend:  ${C_CYAN}cd backend && go run ./cmd/server${C_RESET}\n"
printf "    2) Frontend: ${C_CYAN}cd frontend && pnpm install && pnpm dev${C_RESET}\n"
printf "    3) Detener Postgres: ${C_CYAN}./dev-down.sh${C_RESET}\n\n"
