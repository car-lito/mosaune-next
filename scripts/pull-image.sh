#!/usr/bin/env bash
# Downloads an image that has just been pushed. The registry may answer
# "not found" for a moment after the push: the download is tried again a few
# times, waiting longer each time, then fails for good.
#
#   scripts/pull-image.sh <platform> <image>
#
# $PULL_WAIT is the first wait in seconds (2 by default), doubled each time:
# 6 attempts, about one minute of waiting in all.
set -euo pipefail

platform=$1
image=$2
attempts=6
wait=${PULL_WAIT:-2}
for attempt in $(seq 1 "$attempts"); do
  if docker pull --platform "$platform" "$image"; then
    [ "$attempt" = 1 ] || echo "Image téléchargée à la tentative $attempt."
    exit 0
  fi
  [ "$attempt" = "$attempts" ] && break
  echo "Téléchargement refusé (tentative $attempt sur $attempts), nouvel essai dans $wait s." >&2
  sleep "$wait"
  wait=$((wait * 2))
done
echo "::error::Image impossible à télécharger après $attempts tentatives : $image ($platform)"
exit 1
