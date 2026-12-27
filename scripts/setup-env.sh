#!/usr/bin/env bash
# Cria deployments/docker/.env com senhas aleatórias. Nunca sobrescreve um arquivo existente.
set -euo pipefail
dir=$(cd "$(dirname "$0")/../deployments/docker" && pwd)
[ ! -e "$dir/.env" ] || { echo "$dir/.env já existe" >&2; exit 1; }
secret() { od -An -N24 -tx1 /dev/urandom | tr -d ' \n'; }
umask 077
sed -e "s/^POSTGRES_PASSWORD=$/POSTGRES_PASSWORD=$(secret)/" \
    -e "s/^DRAGONFLY_PASSWORD=$/DRAGONFLY_PASSWORD=$(secret)/" \
    -e "s/^MAILPIT_PASSWORD=$/MAILPIT_PASSWORD=$(secret)/" \
    -e "s/^APP_SECRET=$/APP_SECRET=$(secret)/" "$dir/.env.example" > "$dir/.env"
echo "Criado: $dir/.env"
