#!/usr/bin/env bash
# Compila o aplicativo Android. Requer Docker e Bun.
#   scripts/build-android.sh           APK de desenvolvimento
#   scripts/build-android.sh apk       APK para instalar direto no celular; exige NOTAX_KEYSTORE
#   scripts/build-android.sh release   AAB para a loja; assinado se NOTAX_KEYSTORE estiver definida
# NOTAX_SERVER define o endereço sugerido na primeira abertura, por exemplo https://notas.exemplo.com.br
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
case "${1:-debug}" in
  debug) task=assembleDebug out=apk/debug/app-debug.apk ;;
  apk) task=assembleRelease out=apk/release/app-release.apk ;;
  release) task=bundleRelease out=bundle/release/app-release.aab ;;
  *) echo "uso: $0 [debug|apk|release]" >&2; exit 1 ;;
esac
# O Android recusa um APK sem assinatura.
if [ "$task" = assembleRelease ] && [ -z "${NOTAX_KEYSTORE:-}" ]; then
  echo "defina NOTAX_KEYSTORE e as senhas da chave; veja \"Aplicativo móvel\" no README" >&2; exit 1
fi
cd "$root"
bun install --frozen-lockfile
VITE_NOTAX_SERVER="${NOTAX_SERVER:-}" bun run --cwd apps/mobile sync

docker build -q -t notax-android-build - < deployments/docker/android.Dockerfile >/dev/null
cache="${XDG_CACHE_HOME:-$HOME/.cache}/notax-android"
mkdir -p "$cache"
signing=()
if [ "$task" != assembleDebug ] && [ -n "${NOTAX_KEYSTORE:-}" ]; then
  signing=(-v "$(realpath "$NOTAX_KEYSTORE")":/keystore:ro -e NOTAX_KEYSTORE=/keystore
    -e NOTAX_KEYSTORE_PASSWORD -e NOTAX_KEY_ALIAS -e NOTAX_KEY_PASSWORD)
fi
# O usuário do computador, e não root, fica como dono dos arquivos gerados.
docker run --rm --user "$(id -u):$(id -g)" -v "$root":/src -v "$cache":/cache -w /src/apps/mobile/android \
  -e HOME=/cache -e GRADLE_USER_HOME=/cache/gradle -e ANDROID_USER_HOME=/cache/android "${signing[@]}" \
  notax-android-build ./gradlew --no-daemon --console=plain -q "$task"
echo "Gerado: apps/mobile/android/app/build/outputs/$out"
