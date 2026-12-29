#!/usr/bin/env bash
# Milestone 2 path on a real image, as in production:
#   empty kernel → install Films (the video player comes with it) → its
#   section and a film from a read-only test folder, served by ranges →
#   restart (still installed) → remove Films (the player leaves with it, the
#   data stay) → restart → install again (the data are found) → remove with
#   the data → restart → the kernel page still opens, Films answers 404 and
#   its data are gone. The player itself is tried in a browser by test-lecteur.sh.
# The media folder must be left exactly as it was.
#
#   scripts/test-films.sh <platform> <image>
set -euo pipefail

platform=$1
image=$2
port=47842
name=mosaune-films
base="http://127.0.0.1:$port"
data=$(mktemp -d)
media=$(mktemp -d)
cleanup() {
  docker rm -f "$name" >/dev/null 2>&1 || true
  sudo rm -rf "$data" "$media"
}
trap cleanup EXIT

# Synthetic test folder: one small file named like a film, plus noise.
mkdir -p "$media/Film d'essai (2026)" "$media/.cache"
head -c 4096 /dev/zero > "$media/Film d'essai (2026)/Film d'essai (2026).mp4"
echo "notes" > "$media/notes.txt"
echo "x" > "$media/.cache/caché (2020).mp4"
chmod -R a+rX "$media"
sudo chown 65532:65532 "$data"
sudo chmod 700 "$data"
fingerprint() { (cd "$media" && find . -printf '%p %s %T@ %m\n' | sort | sha256sum); }
before=$(fingerprint)

# The reason is also written as a GitHub annotation, readable on the run page.
fail() {
  echo "ÉCHEC : $*" >&2
  echo "::error title=Parcours Films ($platform)::$*"
  docker logs "$name" 2>&1 | tail -n 30 >&2 || true
  exit 1
}

start() {
  docker rm -f "$name" >/dev/null 2>&1 || true
  docker run -d --name "$name" --platform "$platform" \
    --read-only --cap-drop ALL --security-opt no-new-privileges:true \
    -p "127.0.0.1:$port:47841" -v "$data:/data" -v "$media:/media:ro" "$image" >/dev/null || fail "démarrage du conteneur"
  for _ in $(seq 1 60); do
    curl -fsS "$base/healthz" >/dev/null 2>&1 && return 0
    sleep 1
  done
  fail "le serveur ne répond pas"
}
page() { curl -fsS "$base$1"; }
code() { curl -s -o /dev/null -w '%{http_code}' "$base$1"; }
# Like a browser posting a form of the page itself (issue #5).
post() { curl -s -o /dev/null -w '%{http_code}' -X POST -H "Origin: $base" -H 'Sec-Fetch-Site: same-origin' "$base$1"; }
# remove <id> [effacer] : as its confirmation does, from the page as it is now.
confirmation() {
  page /parametres/extensions | sed -n "/action=\"\/extensions\/$1\/$2\"/,/<\/form>/s/.*name=\"confirmation\" value=\"\([0-9a-f]*\)\".*/\1/p"
}
remove() {
  local fields=(--data-urlencode "confirmation=$(confirmation "$1" remove)")
  [ $# -lt 2 ] || fields+=(--data-urlencode "donnees=$2")
  curl -s -o /dev/null -w '%{http_code}' -X POST -H "Origin: $base" -H 'Sec-Fetch-Site: same-origin' "${fields[@]}" "$base/extensions/$1/remove"
}
# An opaque or foreign origin is refused before any change.
post_from() { curl -s -o /dev/null -w '%{http_code}' -X POST -H "Origin: $2" "$base$1"; }
has() { grep -qF -- "$2" <<<"$1" || fail "$3 (attendu : $2 ; lignes media : $(grep -o 'id="media[^<]*' <<<"$1" | tr '\n' ' '))"; }
hasnt() { ! grep -qF -- "$2" <<<"$1" || fail "$3 (inattendu : $2)"; }

echo "== Noyau vide"
start
home=$(page /)
has "$home" 'href="/parametres/extensions"' "accueil vide : lien vers les extensions"
list=$(page /parametres/extensions)
has "$list" "Aucune extension installée" "aucune extension"
hasnt "$home" 'id="sections"' "aucune rubrique avant installation"
has "$list" 'action="/extensions/films/install"' "Films proposée à l'installation"
has "$(page /parametres)" '<dd id="media-read-only">oui</dd>' "médias montés en lecture seule"
[ "$(code /x/films/)" = 404 ] || fail "Films répond avant installation"
# With no-referrer, browsers post our own forms with "Origin: null" (#5).
curl -fsSI "$base/" | tr -d '\r' | grep -qix 'referrer-policy: same-origin' || fail "Referrer-Policy same-origin"
[ "$(post_from /extensions/films/install null)" = 403 ] || fail "origine opaque refusée"
[ "$(post_from /extensions/films/install http://autre.example)" = 403 ] || fail "origine étrangère refusée"
hasnt "$(page /)" 'href="/x/films/"' "rien installé par une demande refusée"

echo "== Installer Films"
[ "$(post /extensions/films/install)" = 303 ] || fail "installation"
home=$(page /)
has "$home" '<a class="mosaune-tuile" href="/x/films/" data-icone="films">Films</a>' "rubrique Films sur l'accueil"
has "$home" '<a href="/x/films/" data-icone="films">Films</a>' "rubrique Films dans la barre"
[ "$(code /noyau/icones/films.svg)" = 200 ] || fail "icônes du thème servies"
[ "$(code /noyau/themes/sapin.css)" = 200 ] || fail "thèmes servis"
list=$(page /parametres/extensions)
has "$list" 'id="retirer-films"' "retrait de Films confirmé"
has "$list" "Utilisée par Films : installée avec" "lecteur vidéo installé avec Films"
[ "$(code /x/lecteur/lecteur.js)" = 200 ] || fail "lecteur vidéo servi"
[ "$(post /extensions/lecteur/remove)" = 409 ] || fail "lecteur retiré alors que Films en a besoin"
films=$(page /x/films/bibliotheque)
has "$films" '<span class="mosaune-carte-titre">Film d&#39;essai</span><span class="mosaune-carte-annee">2026</span>' "film du dossier d'essai"
has "$films" "1 film(s)" "un seul film (fichiers cachés et non vidéo ignorés)"
fiche=$(sed -n 's/.*href="\(fiche\/[0-9a-f]*\)".*/\1/p' <<<"$films" | head -n1)
[ -n "$fiche" ] || fail "lien vers la fiche"
detail=$(page "/x/films/$fiche")
has "$detail" "Film d&#39;essai (2026)/Film d&#39;essai (2026).mp4" "fiche : fichier"
has "$detail" '<dd id="year">2026</dd>' "fiche : année"
has "$detail" 'data-mosaune-lire data-src="../fichier/' "fiche : bouton Lire"
[ "$(curl -s -o /dev/null -w '%{http_code}' -H 'Range: bytes=0-99' "$base/x/films/fichier/${fiche#fiche/}")" = 206 ] || fail "fichier servi par plages"
has "$(page /x/films/)" 'id="rangee-ajouts"' "Découvrir : rangée des ajouts"
sudo test -s "$data/extensions/films/ajouts.json" || fail "dates d'ajout enregistrées"
[ "$(post /x/films/reindex)" = 303 ] || fail "réindexer"
has "$(page /x/films/bibliotheque)" "1 film(s)" "film après réindexation"

echo "== TMDB, sans clé"
# HTTPS needs root certificates, absent from an empty image (FROM scratch).
cid=$(docker create --platform "$platform" "$image")
# Read whole before searching: grep -q would stop the pipe early (pipefail).
certs=$(docker cp "$cid:/etc/ssl/certs/ca-certificates.crt" - | tar -xO) || certs=""
docker rm "$cid" >/dev/null
[ "$(grep -c "BEGIN CERTIFICATE" <<<"$certs")" -gt 50 ] || fail "certificats racine absents de l'image"
[ "$(post /extensions/tmdb/install)" = 303 ] || fail "installation de TMDB"
has "$(page /x/tmdb/)" "Clé enregistrée : <strong>non</strong>" "réglages TMDB"
has "$(page /parametres)" '<a href="/x/tmdb/">TMDB</a>' "TMDB dans les paramètres"
has "$(page /x/tmdb/)" '<a href="/x/tmdb/" aria-current="page">TMDB</a>' "page TMDB parmi les paramètres"
detail=$(page "/x/films/$fiche")
has "$detail" '<script type="module" src="/x/tmdb/fiche.js"></script>' "fiche : script TMDB"
film_id=${fiche#fiche/}
has "$detail" "data-mosaune-fiche-film data-element=\"films/$film_id\" data-externe=\"../externe/\"" "fiche : emplacement TMDB"
has "$detail" 'data-mosaune-fiche-onglets' "fiche : place des onglets TMDB"
has "$(page "/x/tmdb/films/fiche?element=films%2F$film_id")" "Aucune clé TMDB" "fiche TMDB sans clé"
has "$(page /x/films/externe/603)" 'data-mosaune-fiche-film data-reference="603"' "page d'un film hors bibliothèque"
# Recherche du noyau : l'index publié par Films.
has "$(page "/recherche?q=essai&type=film")" "href=\"/x/films/$fiche\"" "recherche : film trouvé"
has "$(page "/api/recherche?q=essai")" "\"href\":\"/x/films/$fiche\"" "recherche en direct : film trouvé"
[ "$(code /x/tmdb/fiche.js)" = 200 ] || fail "script TMDB servi"
[ "$(post /x/tmdb/cle)" = 400 ] || fail "formulaire de clé vide refusé"
sudo test ! -e "$data/extensions/tmdb/cle.json" || fail "clé écrite sans saisie"
# Synthetic files: a secret, and something else.
sudo sh -c 'echo secret > "$1/cle.json"; echo choix > "$1/temoin.json"' _ "$data/extensions/tmdb"
old=$(confirmation tmdb remove)
[ "$(post /extensions/tmdb/remove)" = 409 ] || fail "retrait de TMDB sans confirmation refusé"
[ "$(remove tmdb)" = 303 ] || fail "retrait de TMDB"
sudo test ! -e "$data/extensions/tmdb/cle.json" || fail "clé de TMDB restée dans le volume"
sudo test -s "$data/extensions/tmdb/temoin.json" || fail "données de TMDB conservées"
has "$(page /parametres/extensions)" "Données conservées" "données conservées annoncées"
[ "$(post /extensions/tmdb/install)" = 303 ] || fail "réinstallation de TMDB"
[ "$(curl -s -o /dev/null -w '%{http_code}' -X POST -H "Origin: $base" --data-urlencode "confirmation=$old" --data-urlencode donnees=effacer "$base/extensions/tmdb/remove")" = 409 ] || fail "ancienne confirmation refusée"
sudo test -s "$data/extensions/tmdb/temoin.json" || fail "données effacées par une ancienne confirmation"
[ "$(remove tmdb effacer)" = 303 ] || fail "retrait de TMDB avec ses données"
sudo test ! -e "$data/extensions/tmdb" || fail "données de TMDB restées dans le volume"
hasnt "$(page "/x/films/$fiche")" "data-mosaune-fiche-film" "fiche locale seule après retrait de TMDB"

echo "== Redémarrer : Films reste installée"
docker stop -t 20 "$name" >/dev/null
start
has "$(page /x/films/)" '<span class="mosaune-carte-titre">Film d&#39;essai</span>' "film après redémarrage"

echo "== Retirer Films en gardant ses données, redémarrer, réinstaller"
added=$(sudo sha256sum "$data/extensions/films/ajouts.json")
[ "$(remove films)" = 303 ] || fail "retrait"
[ "$(code /x/films/)" = 404 ] || fail "Films répond encore après retrait"
docker stop -t 20 "$name" >/dev/null
start
[ "$(sudo sha256sum "$data/extensions/films/ajouts.json")" = "$added" ] || fail "données de Films conservées"
[ "$(post /extensions/films/install)" = 303 ] || fail "réinstallation"
has "$(page "/x/films/$fiche")" '<dd id="year">2026</dd>' "même fiche après réinstallation"
[ "$(sudo sha256sum "$data/extensions/films/ajouts.json")" = "$added" ] || fail "dates d'ajout retrouvées"

echo "== Retirer Films et ses données"
[ "$(remove films effacer)" = 303 ] || fail "retrait avec les données"
[ "$(code /x/films/)" = 404 ] || fail "Films répond encore après retrait"
sudo test ! -e "$data/extensions/films" || fail "données de Films restées dans le volume"
[ "$(code /x/lecteur/lecteur.js)" = 404 ] || fail "le lecteur installé avec Films est parti avec lui"
has "$(page /parametres/extensions)" "Aucune extension installée" "aucune extension après retrait"

echo "== Redémarrer : le noyau seul"
docker stop -t 20 "$name" >/dev/null
start
home=$(page /)
has "$(page /parametres/extensions)" "Aucune extension installée" "aucune extension après redémarrage"
hasnt "$home" 'id="sections"' "aucune rubrique après retrait"
has "$home" '<strong id="version">' "page du noyau"
[ "$(code /x/films/)" = 404 ] || fail "Films répond après redémarrage"
health=""
for _ in $(seq 1 60); do
  health=$(docker inspect -f '{{.State.Health.Status}}' "$name")
  [ "$health" = healthy ] && break
  sleep 2
done
[ "$health" = healthy ] || fail "contrôle de santé : $health"
docker stop -t 20 "$name" >/dev/null

[ "$(fingerprint)" = "$before" ] || fail "le dossier médias a changé"
echo "Parcours Films réussi."
