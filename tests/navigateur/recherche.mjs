// Recherches successives dans un vrai navigateur, face à un faux service
// dont les réponses arrivent dans le désordre (#15) : le panneau de
// recherche du noyau (/noyau/recherche.js) et l’onglet Correspondance de
// TMDB (fiche.js). Seule la dernière demande s’affiche ; une réponse tardive,
// réussie ou en erreur, est ignorée ; Entrée n’ouvre jamais un ancien choix.
//
//   node tests/navigateur/recherche.mjs [navigateur]
//
// Aucun serveur Mosaune n’est nécessaire : ce script sert lui-même les deux
// scripts du dépôt, des pages minimales qui reprennent leur balisage, et les
// réponses du faux service.

import { createServer } from "node:http";
import { readFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { ouvrir, attendre } from "./cdp.mjs";

const racine = fileURLToPath(new URL("../../", import.meta.url));
const LENT = 900; // ms

// Les mots « lent… » répondent après LENT ; « erreur… » répondent 500.
function delai(mot) {
  return mot.startsWith("lent") || mot.startsWith("erreur-lente") ? LENT : 0;
}

const pageRecherche = `<!doctype html><html lang="fr"><meta charset="utf-8"><title>Essai</title>
<link rel="stylesheet" href="/noyau/theme.css">
<style>#mosaune-recherche-resultats { max-height: 160px; }</style>
<body class="mosaune">
<div id="mosaune-recherche" class="mosaune-recherche" popover aria-label="Recherche">
<form class="mosaune-recherche-forme" role="search" method="get" action="/recherche">
<input type="hidden" name="filtres" value="1">
<input type="search" name="q" autocomplete="off" role="combobox" aria-expanded="false" aria-controls="mosaune-recherche-resultats">
</form>
<div id="mosaune-recherche-resultats" class="mosaune-recherche-resultats" role="listbox"></div>
</div>
<script type="module" src="/noyau/recherche.js"></script>`;

const pageFiche = `<!doctype html><html lang="fr"><meta charset="utf-8"><title>Correspondance</title>
<section>
<form method="get" action="/x/tmdb/films/correspondances" data-tmdb-recherche>
<input type="hidden" name="element" value="films/a">
<input name="titre" id="titre"><button type="submit">Chercher</button>
</form>
<div data-tmdb-resultats aria-live="polite"></div>
</section>
<script type="module" src="/x/tmdb/fiche.js"></script>`;

const fichiers = {
  "/noyau/recherche.js": "internal/core/web/recherche.js",
  "/x/tmdb/fiche.js": "extensions/tmdb/web/fiche.js",
  "/noyau/theme.css": "internal/core/web/theme.css",
};

// « liste… » : une seule liste, la bibliothèque d’abord (cochée), puis
// quinze résultats d’une source, de quoi faire défiler.
function reponse(q) {
  if (!q.startsWith("liste")) return { items: [{ title: `Résultat ${q}`, href: `/resultat/${encodeURIComponent(q)}` }] };
  const items = [{ title: "F10 - Fast X", year: 2023, href: "/resultat/local", inLibrary: true }];
  for (let i = 0; i < 15; i++) items.push({ title: `Fast X ${i}`, year: 2000 + i, href: `/resultat/tmdb-${i}`, source: "TMDB" });
  return { items, problems: [{ source: "Autre", problem: "pas de réponse à temps" }] };
}

const serveur = createServer(async (req, res) => {
  const url = new URL(req.url, "http://essai");
  const envoyer = (code, type, corps) => {
    res.writeHead(code, { "Content-Type": type, "Cache-Control": "no-store" });
    res.end(corps);
  };
  if (fichiers[url.pathname]) return envoyer(200, url.pathname.endsWith(".css") ? "text/css; charset=utf-8" : "text/javascript; charset=utf-8", await readFile(racine + fichiers[url.pathname]));
  if (url.pathname === "/page-recherche") return envoyer(200, "text/html; charset=utf-8", pageRecherche);
  if (url.pathname === "/page-fiche") return envoyer(200, "text/html; charset=utf-8", pageFiche);
  if (url.pathname === "/recherche" || url.pathname.startsWith("/resultat/")) return envoyer(200, "text/html; charset=utf-8", "<!doctype html><title>arrivée</title><p>arrivée</p>");
  if (url.pathname === "/api/recherche" && (url.searchParams.get("q") || "").startsWith("acteur")) {
    // « acteur… » : la bibliothèque aussitôt, puis la source simulée, lente
    // (acteur-lent) ou en panne (acteur-panne).
    const q = url.searchParams.get("q");
    const local = [
      { title: "Alex Martin", kind: "acteur", kindTitle: "Acteurs", href: "/resultat/personne-501", inLibrary: true },
      { title: "Alex Martin", kind: "acteur", kindTitle: "Acteurs", href: "/resultat/personne-502", inLibrary: true },
    ];
    if (url.searchParams.get("etape") === "bibliotheque") return envoyer(200, "application/json", JSON.stringify({ items: local, later: true, all: "/recherche?q=acteur" }));
    await attendre(LENT);
    if (q === "acteur-panne") return envoyer(500, "application/json", "{}");
    // Le noyau répond, mais la source a échoué : bibliothèque et problème.
    if (q === "acteur-erreur") return envoyer(200, "application/json", JSON.stringify({ items: local, problems: [{ source: "TMDB", problem: "indisponible" }], all: "/recherche?q=acteur" }));
    const items = [...local, { title: "Alex Martin", kind: "acteur", kindTitle: "Acteurs", href: "/resultat/personne-503", source: "TMDB" }];
    return envoyer(200, "application/json", JSON.stringify({ items, all: "/recherche?q=acteur" }));
  }
  if (url.pathname === "/api/recherche") {
    const q = url.searchParams.get("q") || "";
    await attendre(delai(q));
    if (q.startsWith("erreur")) return envoyer(500, "application/json", "{}");
    const notes = q.startsWith("note") ? ["Année de début invalide (quatre chiffres, de 1870 à 2200) : ignorée."] : undefined;
    return envoyer(200, "application/json", JSON.stringify({ ...reponse(q), all: `/recherche?q=${encodeURIComponent(q)}`, notes }));
  }
  if (url.pathname === "/x/tmdb/films/correspondances") {
    const t = url.searchParams.get("titre") || "";
    await attendre(delai(t));
    if (t.startsWith("erreur")) return envoyer(500, "text/plain", "erreur");
    return envoyer(200, "text/html; charset=utf-8", `<p data-resultat="${t.replace(/[^a-z-]/g, "")}">Résultat ${t.replace(/[^a-z-]/g, "")}</p><form method="post" action="/x/tmdb/films/correspondance"><button name="id" value="1">Choisir</button></form>`);
  }
  envoyer(404, "text/plain", "absent");
});
await new Promise((r) => serveur.listen(0, "127.0.0.1", r));
const base = `http://127.0.0.1:${serveur.address().port}`;

const { page, fermer } = await ouvrir("Recherches successives", process.argv[2]);
try {
  const RES = `document.querySelector(".mosaune-recherche-resultats")`;
  const titres = `[...${RES}.querySelectorAll(".mosaune-resultat-titre")].map((e) => e.textContent).join("|")`;

  async function panneau() {
    await page.aller(`${base}/page-recherche`);
    await page.touche("/");
    await page.jusqua(`document.activeElement?.name === "q"`, "le panneau s’ouvre au clavier");
    // L’ouverture sélectionne encore le champ juste après (événement toggle).
    await attendre(150);
  }
  async function remplacer(texte) {
    await page.eval(`document.querySelector('input[name="q"]').select(), true`);
    await page.saisir(texte);
  }

  // 1. Une recherche lente, puis une rapide : la lente n’écrase jamais.
  await panneau();
  await page.saisir("lent");
  await attendre(350); // la demande lente est partie
  await remplacer("vite");
  await page.jusqua(`${titres} === "Résultat vite"`, "panneau : la dernière saisie s’affiche");
  await attendre(LENT + 300);
  page.verifier((await page.eval(titres)) === "Résultat vite", "panneau : la réponse lente arrivée après est ignorée", await page.eval(titres));

  // 2. Une erreur tardive n’efface pas les résultats de la dernière saisie.
  await remplacer("erreur-lente");
  await attendre(350);
  await remplacer("vite");
  await page.jusqua(`${titres} === "Résultat vite" && !${RES}.hasAttribute("aria-busy")`, "panneau : la dernière saisie s’affiche après une erreur en cours");
  await attendre(LENT + 300);
  page.verifier((await page.eval(`${titres} === "Résultat vite" && !${RES}.textContent.includes("n’a pas abouti")`)), "panneau : l’erreur arrivée après est ignorée", await page.eval(`${RES}.textContent`));

  // Les valeurs ignorées par le serveur sont dites dans le panneau (#16).
  await remplacer("note");
  await page.jusqua(`${titres} === "Résultat note"`, "panneau : résultats avec une note");
  page.verifier(await page.eval(`${RES}.querySelector('.mosaune-recherche-note[role="status"]')?.textContent.startsWith("Année de début invalide")`), "panneau : la note du serveur est affichée");

  // Une seule liste, sans sections ni mention en bout de ligne : une coche
  // près du titre d’un film présent. La barre de défilement est masquée ;
  // la molette et les flèches du clavier font défiler.
  await remplacer("liste");
  await page.jusqua(`${RES}.querySelectorAll(".mosaune-resultat").length === 16`, "panneau : une seule liste");
  page.verifier(await page.eval(`${RES}.querySelectorAll(".mosaune-resultats-liste").length === 1 && !${RES}.textContent.includes("bibliothèque") && !${RES}.textContent.includes("Sur TMDB")`), "panneau : ni sections ni mention en bout de ligne", await page.eval(`${RES}.textContent`));
  page.verifier(await page.eval(`(() => { const r = ${RES}.querySelectorAll(".mosaune-resultat"); return r[0].querySelector(".mosaune-resultat-titre > .mosaune-present[aria-label='Dans la bibliothèque']") !== null && r[0].querySelector(".mosaune-resultat-nom").textContent === "F10 - Fast X" && [...r].slice(1).every((a) => !a.querySelector(".mosaune-present")); })()`), "panneau : coche près du titre du seul film présent");
  page.verifier(await page.eval(`${RES}.querySelectorAll(".mosaune-resultat")[1].querySelector(".mosaune-resultat-details").textContent === "2000 · TMDB"`), "panneau : la source d’un résultat absent est rappelée");
  page.verifier(await page.eval(`${RES}.textContent.includes("Autre : recherche impossible")`), "panneau : une source en panne est signalée");
  page.verifier(await page.eval(`(() => { const s = getComputedStyle(${RES}); return s.scrollbarWidth === "none" && s.overflowY === "auto" && ${RES}.offsetWidth === ${RES}.clientWidth && ${RES}.scrollHeight > ${RES}.clientHeight; })()`), "panneau : barre de défilement masquée, liste défilante");
  await page.touche("ArrowUp"); // le dernier résultat
  await page.jusqua(`${RES}.scrollTop > 0 && ${RES}.querySelector('[aria-selected="true"]')?.textContent.startsWith("Fast X 14")`, "panneau : les flèches font défiler jusqu’au choix");
  await page.touche("ArrowDown"); // retour au premier
  // (à un pixel près : arrondis du rendu)
  await page.jusqua(`${RES}.querySelector(".mosaune-resultat").getBoundingClientRect().top >= ${RES}.getBoundingClientRect().top - 1`, "panneau : retour au premier résultat au clavier");
  const zone = await page.eval(`(() => { const r = ${RES}.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2, haut: ${RES}.scrollTop }; })()`);
  await page.envoyer("Input.dispatchMouseEvent", { type: "mouseWheel", x: zone.x, y: zone.y, deltaX: 0, deltaY: 200 });
  await page.jusqua(`${RES}.scrollTop > ${zone.haut}`, "panneau : la molette fait défiler");

  // Pendant l’attente d’une nouvelle saisie, les anciens liens sont inertes :
  // un clic sur un ancien film ou l’activation au clavier de « Voir tous les
  // résultats » ne mènent nulle part. La nouvelle réponse les remplace.
  await remplacer("vite");
  await page.jusqua(`${titres} === "Résultat vite" && !${RES}.inert`, "panneau : résultats de « vite »");
  await remplacer("lent");
  await page.jusqua(`${RES}.inert`, "panneau : anciens résultats inertes dès la saisie");
  await page.cliquer(`${RES}.querySelector(".mosaune-resultat")`, { cache: true });
  await attendre(250);
  page.verifier((await page.eval(`location.pathname`)) === "/page-recherche", "panneau : un clic sur un ancien film pendant l’attente ne l’ouvre pas", await page.eval(`location.href`));
  const tout = `${RES}.querySelector(".mosaune-resultats-tout")`;
  page.verifier(!(await page.eval(`(${tout}.focus(), document.activeElement === ${tout})`)), "panneau : « Voir tous les résultats » ne prend pas le focus pendant l’attente");
  await page.touche("Enter");
  await attendre(250);
  page.verifier((await page.eval(`location.pathname`)) === "/page-recherche", "panneau : Entrée n’active pas l’ancien lien global", await page.eval(`location.href`));
  await page.jusqua(`${titres} === "Résultat lent" && !${RES}.inert`, "panneau : la nouvelle réponse remplace les anciens liens", LENT + 3000);
  page.verifier(await page.eval(`${tout}.getAttribute("href") === "/recherche?q=lent"`), "panneau : « Voir tous les résultats » mène à la recherche actuelle");
  await page.cliquer(`${RES}.querySelector(".mosaune-resultat")`);
  await page.jusqua(`location.pathname === "/resultat/lent"`, "panneau : le nouveau résultat s’ouvre au clic");
  await panneau();

  // 3. Un choix fait au clavier n’est plus ouvert par Entrée dès que la
  // saisie change : Entrée mène à la recherche complète du nouveau texte.
  await remplacer("ancien");
  await page.jusqua(`${titres} === "Résultat ancien"`, "panneau : résultats de « ancien »");
  await page.touche("ArrowDown");
  page.verifier(await page.eval(`${RES}.querySelector('[aria-selected="true"]')?.textContent.includes("ancien")`), "panneau : choix au clavier");
  await page.saisir("x");
  await page.touche("Enter");
  await page.jusqua(`document.readyState === "complete" && location.pathname !== "/page-recherche"`, "Entrée quitte le panneau");
  page.verifier((await page.eval(`location.pathname + location.search`)) === "/recherche?filtres=1&q=ancienx", "panneau : Entrée ouvre la recherche du texte actuel, pas l’ancien choix", await page.eval(`location.href`));

  // 4. Filtre Acteurs avec une source simulée lente : les acteurs de la
  // bibliothèque arrivent aussitôt et restent utilisables ; ceux de la source
  // viennent après, à la suite, sans doublon ; les homonymes restent deux
  // lignes, chacune à son adresse.
  await panneau();
  const adresses = `[...${RES}.querySelectorAll(".mosaune-resultat")].map((a) => a.getAttribute("href")).join(" ")`;
  const SUITE = `${RES}.querySelector(".mosaune-recherche-suite [data-mosaune-attente]")`;
  const PREMIERE = `${RES}.querySelector(".mosaune-resultat")`;
  await remplacer("acteur-lent");
  await page.jusqua(`${adresses} === "/resultat/personne-501 /resultat/personne-502" && !${RES}.inert && !${RES}.hasAttribute("aria-busy")`, "acteurs : la bibliothèque s’affiche avant la source", 600);
  page.verifier(await page.eval(`${SUITE} !== null`), "acteurs : la source en ligne est attendue");
  const haut = await page.eval(`(window.lignes = [...${RES}.querySelectorAll(".mosaune-resultat")], ${PREMIERE}.getBoundingClientRect().top)`);
  await page.touche("ArrowDown");
  page.verifier(await page.eval(`${RES}.querySelector('[aria-selected="true"]')?.getAttribute("href") === "/resultat/personne-501"`), "acteurs : choix au clavier pendant l’attente");
  // Bouton de la souris enfoncé sur le premier acteur avant la réponse…
  const centre = await page.eval(`(() => { const r = ${PREMIERE}.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`);
  await page.envoyer("Input.dispatchMouseEvent", { type: "mousePressed", x: centre.x, y: centre.y, button: "left", clickCount: 1 });
  await page.jusqua(`${adresses} === "/resultat/personne-501 /resultat/personne-502 /resultat/personne-503"`, "acteurs : la source s’ajoute après la bibliothèque, sans doublon", LENT + 3000);
  page.verifier(await page.eval(`${SUITE} === null && [...${RES}.querySelectorAll(".mosaune-resultat-nom")].every((n) => n.textContent === "Alex Martin")`), "acteurs : attente terminée, trois homonymes");
  page.verifier(await page.eval(`window.lignes.every((a, i) => a.isConnected && ${RES}.querySelectorAll(".mosaune-resultat")[i] === a)`), "acteurs : les liens de la bibliothèque sont gardés tels quels");
  page.verifier(await page.eval(`${RES}.querySelector('[aria-selected="true"]')?.getAttribute("href") === "/resultat/personne-501"`), "acteurs : le choix est gardé à l’arrivée de la source");
  page.verifier((await page.eval(`${PREMIERE}.getBoundingClientRect().top`)) === haut, "acteurs : les lignes de la bibliothèque n’ont pas bougé");
  page.verifier(await page.eval(`${RES}.querySelectorAll(".mosaune-resultat")[2].querySelector(".mosaune-resultat-details").textContent === "Acteurs · TMDB"`), "acteurs : la ligne de la source dit d’où elle vient");
  // … relâché après : le clic ouvre cet acteur.
  await page.envoyer("Input.dispatchMouseEvent", { type: "mouseReleased", x: centre.x, y: centre.y, button: "left", clickCount: 1 });
  await page.jusqua(`location.pathname === "/resultat/personne-501"`, "acteurs : un clic commencé avant la réponse et relâché après ouvre le bon acteur");

  // 5. Le noyau répond, mais la source a échoué (HTTP 200 avec problems) :
  // les liens locaux restent en place, le message vient dessous.
  await panneau();
  await remplacer("acteur-erreur");
  await page.jusqua(`${adresses} === "/resultat/personne-501 /resultat/personne-502" && ${SUITE} !== null && !${RES}.inert`, "erreur de source : la bibliothèque s’affiche", 600);
  const avant = await page.eval(`(window.lignes = [...${RES}.querySelectorAll(".mosaune-resultat")], ${PREMIERE}.getBoundingClientRect().top)`);
  await page.touche("ArrowDown");
  await page.touche("ArrowDown");
  await page.jusqua(`${RES}.textContent.includes("TMDB : recherche impossible (indisponible).")`, "erreur de source : le message arrive", LENT + 3000);
  page.verifier((await page.eval(`${PREMIERE}.getBoundingClientRect().top`)) === avant, "erreur de source : le premier acteur n’a pas bougé", `${avant} → ${await page.eval(`${PREMIERE}.getBoundingClientRect().top`)}`);
  page.verifier(await page.eval(`(() => { const r = [...${RES}.querySelectorAll(".mosaune-resultat")]; const m = [...${RES}.querySelectorAll(".mosaune-recherche-vide")].find((e) => e.textContent.includes("recherche impossible")); return r.every((a, i) => a === window.lignes[i]) && m.getBoundingClientRect().top >= r.at(-1).getBoundingClientRect().bottom && ${SUITE} === null; })()`), "erreur de source : message sous les résultats locaux, liens gardés");
  page.verifier(await page.eval(`${RES}.querySelector('[aria-selected="true"]')?.getAttribute("href") === "/resultat/personne-502"`), "erreur de source : choix au clavier gardé");

  // 6. Source en panne (erreur HTTP du panneau) : la bibliothèque reste, un
  // message remplace l’attente, et Entrée ouvre le choix fait pendant
  // l’attente.
  await remplacer("acteur-panne");
  await page.jusqua(`${adresses} === "/resultat/personne-501 /resultat/personne-502" && ${SUITE} !== null && !${RES}.inert`, "panne : la bibliothèque s’affiche", 600);
  await page.touche("ArrowDown");
  await page.touche("ArrowDown");
  await page.jusqua(`${RES}.textContent.includes("La recherche en ligne n’a pas abouti.")`, "panne : un message remplace l’attente", LENT + 3000);
  page.verifier(await page.eval(`${adresses} === "/resultat/personne-501 /resultat/personne-502" && ${SUITE} === null && ${RES}.querySelector('[aria-selected="true"]')?.getAttribute("href") === "/resultat/personne-502"`), "panne : bibliothèque et choix gardés", await page.eval(adresses));
  page.verifier(await page.eval(`(() => { const r = [...${RES}.querySelectorAll(".mosaune-resultat")]; const m = [...${RES}.querySelectorAll(".mosaune-recherche-vide")].find((e) => e.textContent.includes("n’a pas abouti")); return m.getBoundingClientRect().top >= r.at(-1).getBoundingClientRect().bottom; })()`), "panne : message sous les résultats locaux");
  await page.touche("Enter");
  await page.jusqua(`location.pathname === "/resultat/personne-502"`, "panne : Entrée ouvre l’homonyme choisi");

  // 7. Onglet Correspondance : une recherche lente puis une rapide.
  await page.aller(`${base}/page-fiche`);
  const ZONE = `document.querySelector("[data-tmdb-resultats]")`;
  async function chercherTitre(t) {
    await page.eval(`(() => { const c = document.getElementById("titre"); c.focus(); c.select(); return true; })()`);
    await page.saisir(t);
    await page.touche("Enter");
  }
  await chercherTitre("lent");
  await attendre(150);
  page.verifier(await page.eval(`${ZONE}.textContent.includes("Recherche sur TMDB")`), "Correspondance : recherche en cours");
  await chercherTitre("vite");
  await page.jusqua(`${ZONE}.querySelector("[data-resultat]")?.dataset.resultat === "vite"`, "Correspondance : la dernière recherche s’affiche");
  await attendre(LENT + 300);
  page.verifier((await page.eval(`[...${ZONE}.querySelectorAll("[data-resultat]")].map((e) => e.dataset.resultat).join("|")`)) === "vite", "Correspondance : la réponse lente arrivée après est ignorée");

  // 8. Une erreur tardive n’efface pas la dernière recherche.
  await chercherTitre("erreur-lente");
  await attendre(150);
  page.verifier(await page.eval(`!${ZONE}.querySelector("[data-resultat]")`), "Correspondance : les anciens choix disparaissent dès la nouvelle recherche");
  await chercherTitre("vite");
  await page.jusqua(`${ZONE}.querySelector("[data-resultat]")?.dataset.resultat === "vite"`, "Correspondance : la dernière recherche s’affiche après une erreur en cours");
  await attendre(LENT + 300);
  page.verifier((await page.eval(`${ZONE}.querySelector("[data-resultat]")?.dataset.resultat === "vite" && !${ZONE}.textContent.includes("n’a pas abouti")`)), "Correspondance : l’erreur arrivée après est ignorée");
  console.log("Recherches successives : réussi.");
} finally {
  await fermer();
  serveur.close();
}
