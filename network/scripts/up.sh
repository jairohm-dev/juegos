#!/usr/bin/env bash
# =============================================================================
# up.sh — modo Docker completo. UN solo binario (Go) sirve frontend + API + WS.
#
# Sólo Go publica un puerto al host. Postgres y Redis viven exclusivamente en
# la red interna de Docker. El frontend se compila dentro de la misma imagen
# y se sirve desde Go.
# =============================================================================
set -euo pipefail

usage() {
  cat <<'EOF'
up.sh — modo Docker completo (Go sirve frontend + API + WebSocket).

Genera secretos en backend/.env si no existe, construye una imagen única con
frontend+backend y la levanta exponiendo un único puerto.

USO
   ./up.sh                       Arranque normal (puerto 8080 por defecto)
   ./up.sh --port 3000           Publica Go en http://localhost:3000
   ./up.sh --rebuild             Fuerza rebuild de imágenes sin cache
   ./up.sh --no-seed             Arranca sin datos demo
   ./up.sh --prebuilt 0|1        Fuerza modo (0 = compila adentro, 1 = usa
                                 artefactos del repo). Por defecto se autodetecta
                                 según existan frontend/dist y backend/bin/.
   ./up.sh --help                Esta ayuda

ARQUITECTURA
   PÚBLICO  (host):  http://localhost:<PUERTO>  → Go (binario único)
                                  ├── /          → frontend (dist incrustado)
                                  ├── /api/*     → API REST
                                  └── /api/v1/ws → WebSocket
   INTERNO (docker red 'internal'):
                                  postgres:5432  (sólo backend la ve)
                                  redis:6379     (sólo backend la ve)
EOF
}

REBUILD=0
SEED=1
PUBLIC_PORT=8080
PREBUILT=""   # "" → autodetect más abajo

while [[ $# -gt 0 ]]; do
  case "$1" in
    --rebuild)     REBUILD=1; shift ;;
    --no-seed)     SEED=0; shift ;;
    --port)        PUBLIC_PORT="$2"; shift 2 ;;
    --port=*)      PUBLIC_PORT="${1#*=}"; shift ;;
    --prebuilt)    PREBUILT="$2"; shift 2 ;;
    --prebuilt=*)  PREBUILT="${1#*=}"; shift ;;
    -h|--help)     usage; exit 0 ;;
    *)
      echo "Argumento desconocido: $1" >&2
      echo "Usa --help para ver opciones." >&2
      exit 1
      ;;
  esac
done

if ! [[ "$PUBLIC_PORT" =~ ^[0-9]+$ ]] || (( PUBLIC_PORT < 1 || PUBLIC_PORT > 65535 )); then
  echo "Puerto inválido: $PUBLIC_PORT" >&2
  exit 1
fi

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PROJECT_ROOT="$(cd "$ROOT/.." && pwd)"
ENV_FILE="$PROJECT_ROOT/backend/.env"
COMPOSE_FILE="$ROOT/docker-compose.yml"

step() { printf "\n\033[1;36m▶ %s\033[0m\n" "$*"; }
ok()   { printf "  \033[1;32m✓\033[0m %s\n" "$*"; }
warn() { printf "  \033[1;33m!\033[0m %s\n" "$*"; }
die()  { printf "  \033[1;31m✗\033[0m %s\n" "$*" >&2; exit 1; }

# 1) Dependencias --------------------------------------------------------------
step "Verificando dependencias"
command -v docker >/dev/null  || die "Docker no está instalado o no está en el PATH"
docker compose version >/dev/null 2>&1 || die "Necesitas Docker Compose v2 (docker compose ...)"
command -v openssl >/dev/null || die "openssl es necesario para generar secretos"
ok "Docker y OpenSSL disponibles"

# 2) .env ----------------------------------------------------------------------
step "Asegurando archivo .env"
if [[ ! -f "$ENV_FILE" ]]; then
  cp "$PROJECT_ROOT/backend/.env.example" "$ENV_FILE"
  ACCESS=$(openssl rand -hex 48)
  REFRESH=$(openssl rand -hex 48)
  CSRF=$(openssl rand -hex 24)
  PEPPER=$(openssl rand -hex 24)
  PG_PASS=$(openssl rand -hex 16)

  python3 - "$ENV_FILE" "$ACCESS" "$REFRESH" "$CSRF" "$PEPPER" "$PG_PASS" <<'PY'
import sys, re
path, access, refresh, csrf, pepper, pg = sys.argv[1:]
text = open(path).read()
repl = {
  'JWT_ACCESS_SECRET':  access,
  'JWT_REFRESH_SECRET': refresh,
  'CSRF_SECRET':        csrf,
  'PASSWORD_PEPPER':    pepper,
  'POSTGRES_PASSWORD':  pg,
}
for k, v in repl.items():
    text = re.sub(rf'^{k}=.*$', f'{k}={v}', text, flags=re.M)
open(path, 'w').write(text)
PY

  ok "Generado $ENV_FILE con secretos aleatorios"
else
  ok ".env ya existe — no se sobrescribe"
fi

# Compose lee PUBLIC_PORT del entorno para ports: "${PUBLIC_PORT}:8080"
export PUBLIC_PORT

# Auto-detección de PREBUILT.
# Si el repo trae los artefactos (frontend/dist + backend/bin/{server,migrate,seed})
# usamos modo prebuilt — build casi instantáneo.
# Si falta algo, compilamos dentro del Dockerfile (PREBUILT=0).
if [[ -z "$PREBUILT" ]]; then
  if [[ -f "$PROJECT_ROOT/frontend/dist/index.html" \
     && -x "$PROJECT_ROOT/backend/bin/server" \
     && -x "$PROJECT_ROOT/backend/bin/migrate" \
     && -x "$PROJECT_ROOT/backend/bin/seed" ]]; then
    PREBUILT=1
  else
    PREBUILT=0
  fi
fi

if [[ "$PREBUILT" != "0" && "$PREBUILT" != "1" ]]; then
  die "Valor inválido para --prebuilt: '$PREBUILT' (esperado 0 o 1)"
fi
export PREBUILT

step "Modo de build"
if [[ "$PREBUILT" == "1" ]]; then
  ok "PREBUILT=1 — usando artefactos del repo (frontend/dist + backend/bin/*)"
else
  ok "PREBUILT=0 — compilando frontend y backend dentro del Dockerfile"
  ok "    (compila ~2-5 min la primera vez; luego se cachea)"
fi

# 3) Build (frontend + backend en una sola imagen) -----------------------------
step "Construyendo imagen (frontend + backend en una sola pasada)"
if [[ $REBUILD -eq 1 ]]; then
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" build --no-cache
else
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" build
fi
ok "Imagen lista: juego-impostor:latest"

# 4) Postgres + Redis ----------------------------------------------------------
step "Levantando Postgres y Redis"
docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" up -d postgres redis
ok "Servicios de datos arriba"

# 5) Migraciones ---------------------------------------------------------------
step "Aplicando migraciones SQL"
docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" run --rm migrate || die "Migraciones fallaron"
ok "Migraciones aplicadas"

# 6) Seed ----------------------------------------------------------------------
if [[ $SEED -eq 1 ]]; then
  step "Cargando datos semilla"
  docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" run --rm seed || warn "Seed falló — continúa"
  ok "Seed aplicado"
else
  warn "Seed omitido por --no-seed"
fi

# 7) Backend (con frontend embebido) -------------------------------------------
step "Arrancando backend en puerto $PUBLIC_PORT"
docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" up -d backend
ok "Backend arriba"

step "Estado actual"
docker compose -f "$COMPOSE_FILE" --env-file "$ENV_FILE" ps

# 8) Resumen final -------------------------------------------------------------
C_G=$'\033[1;32m'; C_B=$'\033[1m'; C_C=$'\033[1;36m'; C_DIM=$'\033[2m'; C_R=$'\033[0m'

cat <<EOF

${C_G}${C_B}╔════════════════════════════════════════════════════════╗${C_R}
${C_G}${C_B}║  LISTO — Stack completo en un solo puerto              ║${C_R}
${C_G}${C_B}╚════════════════════════════════════════════════════════╝${C_R}

${C_B}URL pública (lo único expuesto)${C_R}
   ${C_B}App:${C_R}        ${C_C}http://localhost:${PUBLIC_PORT}/${C_R}
   ${C_B}API:${C_R}        ${C_C}http://localhost:${PUBLIC_PORT}/api/v1/${C_R}
   ${C_B}WebSocket:${C_R}  ${C_C}ws://localhost:${PUBLIC_PORT}/api/v1/ws/rooms/<id>?access_token=…${C_R}
   ${C_B}Health:${C_R}     ${C_C}http://localhost:${PUBLIC_PORT}/health${C_R}

${C_DIM}Servicios internos (no accesibles desde el host):${C_R}
   ${C_DIM}  postgres:5432    ← sólo vía red 'internal'${C_R}
   ${C_DIM}  redis:6379       ← sólo vía red 'internal'${C_R}

${C_B}Detener${C_R}
   ${C_C}./impostor.sh full-down${C_R}        # mantiene volúmenes
   ${C_C}./impostor.sh full-down --purge${C_R} # borra los datos
EOF
