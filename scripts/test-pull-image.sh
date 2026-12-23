#!/usr/bin/env bash
# Checks pull-image.sh with a fake docker: success at once, after refusals,
# and a clear failure once the attempts are used up.
set -euo pipefail

here=$(cd "$(dirname "$0")" && pwd)
dir=$(mktemp -d)
trap 'rm -rf "$dir"' EXIT
cat > "$dir/docker" <<'FAKE'
#!/usr/bin/env bash
echo "$*" >> "$CALLS"
[ "$(wc -l < "$CALLS")" -gt "$REFUSALS" ] || { echo "not found" >&2; exit 1; }
FAKE
chmod +x "$dir/docker"
export CALLS="$dir/calls" PATH="$dir:$PATH" PULL_WAIT=0

check() { # refusals, expected exit code, expected calls
  : > "$CALLS"
  code=0
  out=$(REFUSALS=$1 bash "$here/pull-image.sh" linux/arm64 exemple:essai 2>&1) || code=$?
  calls=$(grep -cx 'pull --platform linux/arm64 exemple:essai' "$CALLS" || true)
  [ "$code" = "$2" ] && [ "$calls" = "$3" ] || { echo "ÉCHEC : $1 refus, code $code, $calls appels" >&2; echo "$out" >&2; exit 1; }
  if [ "$2" != 0 ]; then
    grep -q '^::error::Image impossible à télécharger' <<< "$out" || { echo "ÉCHEC : message d'erreur absent" >&2; exit 1; }
  fi
}
check 0 0 1
check 2 0 3
check 5 0 6
check 99 1 6
echo "Téléchargement avec nouvelles tentatives vérifié."
