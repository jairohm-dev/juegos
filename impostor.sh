#!/usr/bin/env bash
# =============================================================================
# impostor.sh — launcher central del proyecto.
#
#   Funciona como un menú para no recordar rutas largas:
#
#     ./impostor.sh dev            # modo dev: Postgres en Docker, backend/frontend local
#     ./impostor.sh down           # baja el modo dev (mantiene la DB)
#     ./impostor.sh reset          # baja Y borra los datos del modo dev
#     ./impostor.sh nuke           # ⚠ borra TODO (containers, volúmenes, imagen, .env, certs)
#     ./impostor.sh full           # modo full-Docker: backend (con frontend) + postgres + redis
#     ./impostor.sh full-down      # baja el modo full
#     ./impostor.sh restart        # rebuild + restart del backend (--frontend/--backend/--no-cache)
#     ./impostor.sh switch         # baja full y sube dev (cambio de modo)
#     ./impostor.sh migrate        # aplica nuevas migraciones
#     ./impostor.sh logs [svc]     # tail de logs (default: backend)
#     ./impostor.sh psql           # abre psql contra la DB
#     ./impostor.sh ps             # estado de los contenedores
#     ./impostor.sh status         # diagnóstico rápido del entorno
#     ./impostor.sh help           # esta ayuda
#
#   Cualquier flag adicional se pasa al script subyacente.
#   Ej: ./impostor.sh dev --reset
# =============================================================================
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
S="$ROOT/network/scripts"

C_C=$'\033[1;36m'; C_G=$'\033[1;32m'; C_Y=$'\033[1;33m'; C_R=$'\033[1;31m'
C_RESET=$'\033[0m'; C_B=$'\033[1m'; C_DIM=$'\033[2m'

usage() {
  cat <<EOF
${C_B}impostor.sh${C_RESET} — launcher del juego del Impostor

${C_C}USO${C_RESET}
  ./impostor.sh <comando> [opciones]

${C_C}COMANDOS PRINCIPALES${C_RESET}
  ${C_B}dev${C_RESET}           Levanta el modo desarrollo (Postgres en Docker, backend/frontend local)
                Imprime las credenciales al final.
  ${C_B}down${C_RESET}          Baja el modo dev. Mantiene los datos.
  ${C_B}reset${C_RESET}         Baja el modo dev Y borra el volumen de la DB. Mantiene .env.
  ${C_B}nuke${C_RESET}          ${C_R}⚠ Destructivo${C_RESET}. Borra TODO: containers, volúmenes,
                imagen Docker, .env, certificados TLS, uploads.

${C_C}MODO COMPLETO (Docker, una imagen única para front + back)${C_RESET}
  ${C_B}full${C_RESET} [--port N] Levanta el stack completo (frontend + backend + DBs).
                Sólo el backend publica un puerto al host (default 8080).
                Ej.: ${C_DIM}./impostor.sh full --port 3000${C_RESET}
  ${C_B}full-down${C_RESET}     Baja el modo full. ${C_DIM}(--purge para borrar volúmenes)${C_RESET}
  ${C_B}restart${C_RESET}       Reconstruye + reinicia el backend del modo full.
                ${C_DIM}--frontend / --backend / --no-cache / --logs${C_RESET}
                Ej.: ${C_DIM}./impostor.sh restart --frontend${C_RESET}
  ${C_B}switch${C_RESET}        Cambia de modo full → dev (baja full, sube dev).

${C_C}UTILIDADES${C_RESET}
  ${C_B}migrate${C_RESET}       Aplica nuevas migraciones SQL.
  ${C_B}logs${C_RESET} [svc]    Tail de logs. Default: backend. Ej: \`logs postgres\`.
  ${C_B}psql${C_RESET}          Abre psql interactivo contra la DB del modo dev.
  ${C_B}ps${C_RESET}            Lista contenedores del proyecto.
  ${C_B}status${C_RESET}        Diagnóstico: muestra Docker, Postgres, backend, .env.
  ${C_B}help${C_RESET}          Esta ayuda.

${C_C}EJEMPLOS${C_RESET}
  ${C_DIM}# Empezar a desarrollar:${C_RESET}
  ./impostor.sh dev
  cd backend && go run ./cmd/server          ${C_DIM}# en otra terminal${C_RESET}
  cd frontend && pnpm install && pnpm dev    ${C_DIM}# en otra terminal${C_RESET}

  ${C_DIM}# Reset rápido (mantiene .env):${C_RESET}
  ./impostor.sh reset && ./impostor.sh dev

  ${C_DIM}# Borrar todo y empezar limpio:${C_RESET}
  ./impostor.sh nuke && ./impostor.sh dev

  ${C_DIM}# Ver qué está corriendo ahora:${C_RESET}
  ./impostor.sh status
EOF
}

status() {
  printf "\n${C_C}▶ Diagnóstico${C_RESET}\n"

  if command -v docker >/dev/null 2>&1; then
    ok_check "Docker instalado: $(docker --version | awk '{print $3}' | tr -d ,)"
  else
    fail_check "Docker no encontrado"
    return
  fi

  if docker compose version >/dev/null 2>&1; then
    ok_check "Docker Compose v2"
  else
    fail_check "Docker Compose v2 requerido"
  fi

  if command -v go >/dev/null 2>&1; then
    ok_check "Go disponible: $(go version | awk '{print $3}')"
  else
    warn_check "Go no encontrado — necesario para correr el backend localmente"
  fi

  if command -v pnpm >/dev/null 2>&1; then
    ok_check "pnpm disponible: $(pnpm --version)"
  else
    warn_check "pnpm no encontrado — instálalo con: brew install pnpm"
  fi

  if [[ -f "$ROOT/backend/.env" ]]; then
    ok_check "backend/.env existe"
    host=$(grep -E '^POSTGRES_HOST=' "$ROOT/backend/.env" | cut -d= -f2-)
    printf "    ${C_DIM}POSTGRES_HOST=$host${C_RESET}\n"
  else
    warn_check "backend/.env no existe (corre ./impostor.sh dev para generarlo)"
  fi

  printf "\n${C_C}▶ Contenedores activos del proyecto${C_RESET}\n"
  if docker ps --filter "name=impostor" --format 'table  {{.Names}}\t{{.Status}}\t{{.Ports}}' 2>/dev/null | tail -n +2 | grep -q .; then
    docker ps --filter "name=impostor" --format 'table  {{.Names}}\t{{.Status}}\t{{.Ports}}'
  else
    printf "  ${C_DIM}(ninguno)${C_RESET}\n"
  fi
}

ok_check()   { printf "  ${C_G}✓${C_RESET} %s\n" "$*"; }
warn_check() { printf "  ${C_Y}!${C_RESET} %s\n" "$*"; }
fail_check() { printf "  ${C_R}✗${C_RESET} %s\n" "$*"; }

if [[ $# -eq 0 ]]; then
  usage
  exit 0
fi

cmd="$1"; shift || true

case "$cmd" in
  dev)        exec "$S/dev-up.sh"        "$@" ;;
  down)       exec "$S/dev-down.sh"      "$@" ;;
  reset)      exec "$S/dev-down.sh" --purge "$@" ;;
  nuke)       exec "$S/nuke.sh"          "$@" ;;
  full)       exec "$S/up.sh"            "$@" ;;
  full-down)  exec "$S/down.sh"          "$@" ;;
  restart)    exec "$S/restart.sh"       "$@" ;;
  switch)     exec "$S/switch-to-dev.sh" "$@" ;;
  migrate)    exec "$S/migrate.sh"       "$@" ;;
  logs)       exec "$S/logs.sh"          "$@" ;;
  psql)       exec "$S/psql.sh"          "$@" ;;
  ps)         docker ps --filter "name=impostor"; exit 0 ;;
  status)     status; exit 0 ;;
  help|-h|--help)
    usage
    ;;
  *)
    printf "${C_R}Comando desconocido:${C_RESET} %s\n\n" "$cmd"
    usage
    exit 1
    ;;
esac
