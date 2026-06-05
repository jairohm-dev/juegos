#!/usr/bin/env bash
# switch-to-dev.sh — cambia del modo Docker completo (up.sh) al modo dev local.
set -euo pipefail

usage() {
  cat <<'EOF'
switch-to-dev.sh — cambia del modo full-Docker al modo dev local.

Hace:
   1) Baja el stack de up.sh (libera 80/443 y purga volúmenes del modo full)
   2) Levanta el stack de dev (sólo Postgres en :5432)
   3) Aplica migraciones y seed
   4) Imprime las credenciales

USO
   ./switch-to-dev.sh             Hace el cambio
   ./switch-to-dev.sh --no-seed   Sin datos de ejemplo
   ./switch-to-dev.sh --help      Muestra esta ayuda

Cualquier otra opción se pasa a dev-up.sh.
EOF
}

for arg in "$@"; do
  case "$arg" in
    -h|--help) usage; exit 0 ;;
  esac
done

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

C_CYAN=$'\033[1;36m'; C_GREEN=$'\033[1;32m'; C_RESET=$'\033[0m'
step() { printf "\n%s▶ %s%s\n" "$C_CYAN" "$*" "$C_RESET"; }
ok()   { printf "  %s✓%s %s\n" "$C_GREEN" "$C_RESET" "$*"; }

step "Bajando el modo Docker completo (libera 80/443)"
"$ROOT/down.sh" --purge || true
ok "Stack full-Docker detenido"

step "Levantando modo dev"
exec "$ROOT/dev-up.sh" "$@"
