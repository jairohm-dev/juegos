#!/usr/bin/env bash
# =============================================================================
# restart.sh — reconstruye + reinicia el container backend del modo full.
#
# La imagen `juego-impostor:latest` empaqueta frontend dist + binario Go en
# una sola unidad. Por eso un restart "del frontend" o "del backend" siempre
# implica rebuild de esa imagen y recreación del container `backend`.
#
# Aprovechamos el cache de capas de Docker:
#   - Si sólo cambiaste frontend/, la stage fe-build se invalida y go-build
#     se reutiliza completa (rebuild rápido).
#   - Si sólo cambiaste backend/, fe-build queda intacta y go-build se rehace.
#
# USO
#   ./restart.sh                    # rebuild + restart (auto-detecta cambios)
#   ./restart.sh --frontend         # explícito: estás actualizando el frontend
#   ./restart.sh --backend          # explícito: estás actualizando el backend
#   ./restart.sh --frontend --backend
#   ./restart.sh --no-cache         # fuerza rebuild ignorando cache
#   ./restart.sh --logs             # tail del backend tras reiniciar
#
# Los flags --frontend / --backend NO saltan capas (no se puede en imagen
# única) pero documentan tu intención y futuro tooling puede usarlas.
# =============================================================================
set -euo pipefail

FRONTEND=0
BACKEND=0
NO_CACHE=0
FOLLOW_LOGS=0
RUN_SEED=0
SKIP_MIGRATE=0

usage() {
  cat <<'EOF'
restart.sh — rebuild + restart del backend (modo full).

USO
   ./restart.sh                  Rebuild + migrate + restart completo
   ./restart.sh --frontend       Estás actualizando frontend (deja claro al log)
   ./restart.sh --backend        Estás actualizando backend
   ./restart.sh --frontend --backend
   ./restart.sh --no-cache       Fuerza rebuild ignorando cache de Docker
   ./restart.sh --skip-migrate   No corre migraciones SQL (úsalo si sabés lo que hacés)
   ./restart.sh --seed           Después de reiniciar, re-corre el seed (idempotente)
   ./restart.sh --logs           Adjunta logs del backend después de reiniciar
   ./restart.sh -h | --help      Esta ayuda

NOTAS
   - El frontend y el backend viven en una sola imagen. El cache de Docker
     hace que el rebuild sólo regenere las capas que cambiaron.
   - Las migraciones corren SIEMPRE por default (son idempotentes). Sin esto
     un INSERT con columnas nuevas falla con 500.
   - Sólo aplica al modo FULL. Si estás en dev, simplemente para tu
     `go run` o `pnpm dev` y vuélvelos a lanzar.
EOF
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --frontend)     FRONTEND=1; shift ;;
    --backend)      BACKEND=1;  shift ;;
    --all)          FRONTEND=1; BACKEND=1; shift ;;
    --no-cache)     NO_CACHE=1; shift ;;
    --logs)         FOLLOW_LOGS=1; shift ;;
    --seed)         RUN_SEED=1; shift ;;
    --skip-migrate) SKIP_MIGRATE=1; shift ;;
    -h|--help)      usage; exit 0 ;;
    *)
      echo "Argumento desconocido: $1" >&2
      echo "Usa --help para ver opciones." >&2
      exit 1
      ;;
  esac
done

# Si no se especifica nada, rebuild lo que sea (Docker decide vía cache)
if [[ $FRONTEND -eq 0 && $BACKEND -eq 0 ]]; then
  FRONTEND=1
  BACKEND=1
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$ROOT/.." && pwd)"
ENV_FILE="$PROJECT_ROOT/backend/.env"
COMPOSE_FILE="$ROOT/docker-compose.yml"

step() { printf "\n\033[1;36m▶ %s\033[0m\n" "$*"; }
ok()   { printf "  \033[1;32m✓\033[0m %s\n" "$*"; }
warn() { printf "  \033[1;33m!\033[0m %s\n" "$*"; }
die()  { printf "  \033[1;31m✗\033[0m %s\n" "$*" >&2; exit 1; }

# 1) Pre-checks ---------------------------------------------------------------
command -v docker >/dev/null  || die "Docker no está en el PATH"
docker compose version >/dev/null 2>&1 || die "Necesitas Docker Compose v2"
[[ -f "$ENV_FILE" ]]      || die "Falta backend/.env — corre primero: ./impostor.sh full"
[[ -f "$COMPOSE_FILE" ]]  || die "Falta docker-compose.yml en network/"

# Determina puerto publicado para mostrarlo al final
PUBLIC_PORT="${PUBLIC_PORT:-$(grep -E '^PUBLIC_PORT=' "$ENV_FILE" 2>/dev/null | cut -d= -f2- || true)}"
PUBLIC_PORT="${PUBLIC_PORT:-8080}"
export PUBLIC_PORT

# Verifica que el stack full esté arriba (al menos postgres). Si no, no hay
# nada que reiniciar: hay que correr `full` primero.
if ! docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" ps postgres 2>/dev/null | grep -qE 'Up|running'; then
  die "El stack full no está corriendo. Corre primero: ./impostor.sh full"
fi

# 2) Mensaje de qué vamos a hacer ---------------------------------------------
parts=()
[[ $FRONTEND -eq 1 ]] && parts+=("frontend")
[[ $BACKEND -eq 1 ]]  && parts+=("backend")
joined=$(IFS=' + '; echo "${parts[*]}")
step "Reiniciando: $joined"
[[ $NO_CACHE -eq 1 ]] && warn "Modo --no-cache: se descarta cache de Docker"

# 3) Rebuild de la imagen ------------------------------------------------------
step "Reconstruyendo imagen juego-impostor:latest"
if [[ $NO_CACHE -eq 1 ]]; then
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" build --no-cache backend
else
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" build backend
fi
ok "Imagen lista"

# 4) Migraciones SQL -----------------------------------------------------------
# Aplica nuevas migraciones ANTES de levantar el backend para que la imagen
# nueva no choque contra un schema viejo. La herramienta es idempotente: las
# migraciones ya aplicadas no se vuelven a correr.
if [[ $SKIP_MIGRATE -eq 0 ]]; then
  step "Aplicando migraciones (si hay nuevas)"
  if ! docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" run --rm migrate; then
    die "Las migraciones fallaron. Revísalas antes de continuar."
  fi
  ok "Migraciones al día"
else
  warn "Migraciones omitidas por --skip-migrate"
fi

# 5) Recrea el container backend ----------------------------------------------
# --no-deps evita tocar postgres/redis. --force-recreate garantiza que use la
# imagen nueva aunque el tag siga siendo :latest.
step "Recreando container backend"
docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" up -d --no-deps --force-recreate backend
ok "Backend recreado"

# 5.5) Seed opcional -----------------------------------------------------------
# Sólo si el usuario lo pide explícito (--seed). Es idempotente vía ON CONFLICT
# pero igual reseteo masivo no es lo que querés en cada restart.
if [[ $RUN_SEED -eq 1 ]]; then
  step "Cargando datos semilla"
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" run --rm seed || warn "Seed falló — continúa"
  ok "Seed aplicado"
fi

# 5) Espera un health rápido ---------------------------------------------------
step "Esperando que el backend responda /health"
attempts=0
max_attempts=20
ready=0
while (( attempts < max_attempts )); do
  if curl -fsS "http://localhost:${PUBLIC_PORT}/health" >/dev/null 2>&1; then
    ready=1
    break
  fi
  attempts=$((attempts+1))
  sleep 0.5
done

if [[ $ready -eq 1 ]]; then
  ok "Backend respondiendo en http://localhost:${PUBLIC_PORT}/"
else
  warn "Backend no respondió a /health tras $((max_attempts/2))s. Revisa logs: ./impostor.sh logs"
fi

# 6) Logs opcionales -----------------------------------------------------------
if [[ $FOLLOW_LOGS -eq 1 ]]; then
  step "Logs del backend (Ctrl+C para salir)"
  exec docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" logs -f backend
fi
