#!/usr/bin/env bash
# Starts one or several images in turn on the SAME fresh data volume and
# checks, for each, the version served and the previous start recorded.
#
#   scripts/test-image.sh <platform> <image>=<version> [<image>=<version> ...]
#
# Example, update then rollback:
#   scripts/test-image.sh linux/arm64 old:0.1.0=0.1.0 new:0.1.1=0.1.1 old:0.1.0=0.1.0
#
# The container runs as in production: read-only root, no capability, own port,
# own volume, no media. The page is checked by the release tool (cmd/release,
# path in $RELEASE, default build/release): version, creation version (the
# first image of the list) and previous start, each from its own marker (#2).
set -euo pipefail

platform=$1
shift
release=${RELEASE:-build/release}
[ -x "$release" ] || { echo "Outil de contrôle absent : $release (go build -o build/release ./cmd/release)" >&2; exit 1; }
first=${1##*=}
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
    -e TZ=Europe/Brussels -p "127.0.0.1:$port:47841" -v "$data:/data" "$image" >/dev/null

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
  # Version, creation version and previous start, each checked on its own
  # (an empty previous means "first start" is expected).
  # Since 0.16.0 they are in the settings; before, on the home page.
  state="http://127.0.0.1:$port/parametres"
  answer=$(curl -s -o /dev/null -w '%{http_code}' "$state")
  case $answer in
    200) ;;
    404) state="http://127.0.0.1:$port/" ;;
    *) echo "Paramètres : réponse $answer" >&2; exit 1 ;;
  esac
  if [ -z "$previous" ]; then
    "$release" check-page "$state" "$expected" "$first"
  else
    "$release" check-page "$state" "$expected" "$first" "$previous"
  fi

  # The image has no time zone file: the names come with the program. The
  # versions before 0.15.3 do not show the zone.
  page=$(curl -fsS "$state")
  if grep -q 'id="zone"' <<<"$page" && ! grep -q '<dd id="zone">Europe/Brussels</dd>' <<<"$page"; then
    echo "Fuseau horaire non reconnu dans l'image" >&2
    exit 1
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
