#!/usr/bin/env bash
# Starts one or several images in turn on the SAME fresh data volume and
# checks, for each, the version served and the previous start recorded.
#
#   scripts/test-image.sh <platform> <image>=<version> [<image>=<version> ...]
#
# Example, update then rollback:
#   scripts/test-image.sh linux/arm64 old:0.1.0=0.1.0 new:0.1.1=0.1.1 old:0.1.0=0.1.0
#
# The container runs as on the NAS: read-only root, no capability, own port,
# own volume, no media.
set -euo pipefail

platform=$1
shift
data=$(mktemp -d)
sudo chown 65532:65532 "$data"
sudo chmod 700 "$data"
port=47841
name=mosaune-essai
cleanup() {
  docker rm -f "$name" >/dev/null 2>&1 || true
  sudo rm -rf "$data"
}
trap cleanup EXIT

previous=""
for pair in "$@"; do
  image=${pair%=*}
  expected=${pair##*=}
  echo "== $image (attendu : $expected, précédent : ${previous:-aucun})"
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker run -d --name "$name" --platform "$platform" \
    --read-only --cap-drop ALL --security-opt no-new-privileges:true \
    -p "127.0.0.1:$port:47841" -v "$data:/data" "$image" >/dev/null

  served=""
  for _ in $(seq 1 60); do
    served=$(curl -fsS "http://127.0.0.1:$port/api/version" 2>/dev/null | sed -n 's/.*"version":"\([^"]*\)".*/\1/p') && [ -n "$served" ] && break
    sleep 1
  done
  if [ "$served" != "$expected" ]; then
    docker logs "$name" || true
    echo "Version servie : '${served}', attendue : '${expected}'" >&2
    exit 1
  fi
  page=$(curl -fsS "http://127.0.0.1:$port/")
  grep -q "<strong id=\"version\">$expected</strong>" <<<"$page" || { echo "Page sans la version $expected" >&2; exit 1; }
  if grep -q "Problème" <<<"$page"; then
    echo "Volume signalé en défaut :" >&2; grep "Problème" <<<"$page" >&2; exit 1
  fi
  if [ -z "$previous" ]; then
    grep -q "premier démarrage" <<<"$page" || { echo "Premier démarrage non signalé" >&2; exit 1; }
  else
    grep -q "version $previous" <<<"$page" || { echo "Démarrage précédent $previous absent" >&2; exit 1; }
  fi

  health=""
  for _ in $(seq 1 60); do
    health=$(docker inspect -f '{{.State.Health.Status}}' "$name")
    [ "$health" = healthy ] && break
    sleep 2
  done
  [ "$health" = healthy ] || { echo "Contrôle de santé : $health" >&2; exit 1; }

  docker stop -t 20 "$name" >/dev/null
  echo "   version $served servie, santé $health, arrêt propre"
  previous=$expected
done
echo "Essai réussi."
