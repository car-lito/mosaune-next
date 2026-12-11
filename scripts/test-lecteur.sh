#!/usr/bin/env bash
# Milestone 3 path on a real image, in a real browser (Chrome without
# window): install Films (the player comes with it), play the synthetic MP4
# from a read-only test folder, pause, resume, seek, volume, full screen,
# strip while moving through Mosaune, preview back to full size, keyboard.
# The media folder must be left exactly as it was.
#
#   scripts/test-lecteur.sh <platform> <image>
set -euo pipefail

platform=$1
image=$2
port=47843
name=mosaune-lecteur
base="http://127.0.0.1:$port"
data=$(mktemp -d)
media=$(mktemp -d)
cleanup() {
  docker rm -f "$name" >/dev/null 2>&1 || true
  sudo rm -rf "$data" "$media"
}
trap cleanup EXIT

fail() {
  echo "ÉCHEC : $*" >&2
  echo "::error title=Lecteur ($platform)::$*"
  docker logs "$name" 2>&1 | tail -n 30 >&2 || true
  exit 1
}

mkdir -p "$media/Film d'essai (2026)"
go run ./scripts/mp4-essai "$media/Film d'essai (2026)/Film d'essai (2026).mp4" 20
chmod -R a+rX "$media"
sudo chown 65532:65532 "$data"
sudo chmod 700 "$data"
fingerprint() { (cd "$media" && find . -printf '%p %s %T@ %m\n' | sort | sha256sum); }
before=$(fingerprint)

docker rm -f "$name" >/dev/null 2>&1 || true
docker run -d --name "$name" --platform "$platform" \
  --read-only --cap-drop ALL --security-opt no-new-privileges:true \
  -p "127.0.0.1:$port:47841" -v "$data:/data" -v "$media:/media:ro" "$image" >/dev/null || fail "démarrage du conteneur"
ready=""
for _ in $(seq 1 60); do
  curl -fsS "$base/healthz" >/dev/null 2>&1 && { ready=1; break; }
  sleep 1
done
[ -n "$ready" ] || fail "le serveur ne répond pas"

node tests/navigateur/lecteur.mjs "$base" "${NAVIGATEUR:-$(command -v google-chrome)}" || fail "parcours du lecteur dans le navigateur"
docker stop -t 20 "$name" >/dev/null
[ "$(fingerprint)" = "$before" ] || fail "le dossier médias a changé"
echo "Parcours du lecteur réussi."
