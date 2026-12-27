#!/usr/bin/env bash
# Cria, mostra ou apaga a demonstração. O NotaX precisa estar em execução.
# Exemplos: scripts/demo.sh criar | ver | recriar | apagar
set -euo pipefail
cd "$(dirname "$0")/../deployments/docker"
export COMPOSE_IGNORE_ORPHANS=true
compose=(docker compose --progress quiet -f docker-compose.yml -f docker-compose.demo.yml)
[ -n "$("${compose[@]}" ps -q --status running postgres)" ] || { echo "O NotaX não está em execução. Inicie-o antes, como no README." >&2; exit 1; }
"${compose[@]}" build -q demo
exec "${compose[@]}" run --rm --no-deps -T demo "$@"
