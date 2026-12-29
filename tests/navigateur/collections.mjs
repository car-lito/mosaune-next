// Collections automatiques, dans un vrai navigateur : le vrai programme,
// Films et TMDB sans clé, sur des fiches synthétiques déjà enregistrées.
// Rien ne peut donc être demandé à TMDB. Onglet, page d’une saga, filtre,
// masquage, réglage global, petit écran, sans script.
//
//   node tests/navigateur/collections.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";

const dossier = mkdtempSync(join(tmpdir(), "mosaune-collections-"));
const [media, donnees] = [join(dossier, "media"), join(dossier, "donnees")];
const tmdb = join(donnees, "extensions", "tmdb");
const binaire = join(dossier, process.platform === "win32" ? "mosaune.exe" : "mosaune");
if (spawnSync("go", ["build", "-o", binaire, "./cmd/mosaune"], { stdio: "inherit", env: { ...process.env, CGO_ENABLED: "0" } }).status !== 0) process.exit(1);
const port = await new Promise((r) => {
  const s = createServer().listen(0, "127.0.0.1", () => {
    const p = s.address().port;
    s.close(() => r(p));
  });
});
const base = `http://127.0.0.1:${port}`;
let serveur;
async function lancer() {
  serveur = spawn(binaire, ["-addr", `127.0.0.1:${port}`, "-data", donnees, "-media", media], { stdio: "ignore" });
  for (let i = 0; i < 200; i++) {
    if (await fetch(base).then((r) => r.ok, () => false)) return;
    await attendre(50);
  }
  throw new Error("le serveur ne démarre pas");
}
const arreter = () => new Promise((r) => (serveur.exitCode !== null ? r() : (serveur.once("exit", r), serveur.kill())));

const maintenant = new Date().toISOString();
const ecrire = (fichier, valeur) => writeFileSync(fichier, JSON.stringify(valeur));
// titre, année, identifiant TMDB (0 : pas encore associé), saga
const POSSEDES = [
  ["L’Archipel", 2003, 11, 501], ["La Route du nord", 2006, 12, 501], ["Les Eaux noires", 2013, 14, 501], ["Le Retour", 2021, 16, 501],
  ["La Carte perdue", 2017, 0, 0],
  ["Horizon perdu", 1999, 21, 502],
  ["Nuit une", 1980, 31, 503], ["Nuit deux", 1982, 32, 503],
  ["Solitaire", 1970, 41, 0],
];
const NOMS = { 501: "Chroniques de Vey", 502: "Horizon", 503: "Les Nuits" };
for (const [titre, an] of POSSEDES) {
  const nom = `${titre} (${an})`;
  mkdirSync(join(media, nom), { recursive: true });
  writeFileSync(join(media, nom, `${nom}.mp4`), "essai");
}
for (const d of ["fiches", "collections", "affiches"]) mkdirSync(join(tmdb, d), { recursive: true });
ecrire(join(donnees, "extensions.json"), { format: 1, installed: ["lecteur", "films", "tmdb"].map((id) => ({ id, installed: maintenant })) });

let fermer = async () => {};
try {
  await lancer();
  let films = [];
  for (let i = 0; i < 200 && films.length < POSSEDES.length; i++) {
    await attendre(50);
    try {
      films = JSON.parse(readFileSync(join(donnees, "extensions", "films", "index.json"))).films;
    } catch {}
  }
  await arreter();
  const etats = {};
  for (const f of films) {
    const [, , id, saga] = POSSEDES.find(([titre, an]) => titre === f.title && an === f.year);
    if (!id) continue;
    etats[`films/${f.id}`] = { id, title: f.title, year: f.year, checked: maintenant, revision: 0 };
    ecrire(join(tmdb, "fiches", `m${id}.json`), { format: 6, fetched: maintenant, details: { id, title: f.title, release_date: `${f.year}-05-05`, overview: "Résumé fictif.", backdrop_path: id === 11 ? "/fond.jpg" : "", credits: { cast: [], crew: [] }, ...(saga ? { belongs_to_collection: { id: saga, name: NOMS[saga] } } : {}) } });
  }
  ecrire(join(tmdb, "films.json"), { format: 1, films: etats });
  // La saga 503 n’a jamais été demandée : pas de fichier.
  const film = (id, title, date) => ({ id, title, release_date: date, poster_path: "/film.jpg" });
  ecrire(join(tmdb, "collections", "c501.json"), { format: 1, fetched: maintenant, id: 501, title: NOMS[501], overview: "Une description fictive de la saga.", poster: "/saga.jpg", backdrop: "/fond.jpg", complete: true, films: [
    film(17, "Le Dernier Cap", "2199-04-01"), film(18, "Sans date", ""), film(16, "Le Retour", "2021-05-05"), film(15, "La Carte perdue", "2017-05-05"), film(14, "Les Eaux noires", "2013-05-05"),
    film(13, "Le Commandant", "2009-05-05"), film(12, "La Route du nord", "2006-05-05"), film(11, "L’Archipel", "2003-05-05")] });
  ecrire(join(tmdb, "collections", "c502.json"), { format: 1, fetched: maintenant, id: 502, title: NOMS[502], complete: true, films: [film(21, "Horizon perdu", "1999-05-05"), film(22, "Horizon trouvé", "2002-05-05")] });
  const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  for (const n of ["w342-saga.jpg", "w342-film.jpg", "w780-fond.jpg"]) writeFileSync(join(tmdb, "affiches", n), PIXEL);
  await lancer();

  const ouvert = await ouvrir("Collections", process.argv[2]);
  fermer = ouvert.fermer;
  const { page } = ouvert;
  const ecran = (width, height) => page.envoyer("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
  const erreurs = [];
  page.ws.addEventListener("message", (ev) => {
    const m = JSON.parse(ev.data);
    if (m.method === "Runtime.exceptionThrown") erreurs.push(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text);
  });
  await page.envoyer("Runtime.enable");
  const capture = async (nom) => {
    if (!process.env.CAPTURES) return;
    await attendre(400);
    writeFileSync(join(process.env.CAPTURES, `${nom}.png`), Buffer.from((await page.envoyer("Page.captureScreenshot")).data, "base64"));
  };
  const MONTREE = `document.readyState === "complete" && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`;
  const arrive = (chemin, titre) => page.jusqua(`location.pathname === ${JSON.stringify(chemin)} && document.querySelector("main h1")?.textContent === ${JSON.stringify(titre)} && ${MONTREE}`, `${chemin} : ${titre}`);
  const cartes = (liste) => page.eval(`[...document.querySelectorAll("#${liste} > li")].map((l) => l.querySelector(".mosaune-carte-titre").textContent + " · " + (l.querySelector(".mosaune-carte-annee")?.textContent || ""))`);
  const ONGLET = `[...document.querySelectorAll("[data-mosaune-pages] a")].find((a) => a.textContent === "Collections")`;
  const VEY = "/x/films/collections/auto/tmdb:501";

  await ecran(1280, 1100);
  // Les fiches sont lues en arrière-plan, peu après le démarrage.
  for (let i = 0; i < 200 && !(await (await fetch(`${base}/x/films/collections`)).text()).includes("tmdb:503"); i++) await attendre(100);
  await page.aller(`${base}/x/films/`);
  await page.eval(`(window.__doc = 1, true)`);
  await page.cliquer(ONGLET);
  await arrive("/x/films/collections", "Films");
  page.verifier(await page.eval(`window.__doc === 1 && ${ONGLET}.getAttribute("aria-current") === "page"`), "onglet Collections, sans recharger");
  let l = await cartes("collections-sagas");
  page.verifier(JSON.stringify(l) === JSON.stringify(["Chroniques de Vey · 4 films sur 6", "Les Nuits · 2 films"]), "vos sagas : par titre, total des films sortis, aucun total inventé", l);
  l = await cartes("collections-seuls");
  page.verifier(JSON.stringify(l) === JSON.stringify(["Horizon · 1 film sur 2"]), "un seul film : à part", l);
  await capture("collections-1280");

  await page.cliquer(`document.querySelector('a[href$="tmdb:501"]')`);
  await arrive(VEY, "Chroniques de Vey");
  const faits = await page.eval(`[...document.querySelectorAll("#collection-comptes li")].map((x) => x.textContent)`);
  page.verifier(JSON.stringify(faits) === JSON.stringify(["4 films sur 6", "2003 – 2021", "1 film à venir", "1 film à vérifier"]), "comptes de la saga", faits);
  const etatsFilms = await page.eval(`[...document.querySelectorAll("#collection-films > li")].map((x) => [x.querySelector(".mosaune-carte-titre").textContent, x.querySelector(".mosaune-suggestion-etat")?.textContent || "", x.querySelector("a").getAttribute("href").includes("externe")].join("|"))`);
  page.verifier(JSON.stringify(etatsFilms) === JSON.stringify(["L’Archipel|Bibliothèque|false", "La Route du nord|Bibliothèque|false", "Le Commandant|Absent|true", "Les Eaux noires|Bibliothèque|false", "La Carte perdue|À vérifier|true", "Le Retour|Bibliothèque|false", "Le Dernier Cap|À venir|true", "Sans date||true"]), "ordre de sortie, films présents, absents, incertains, à venir", etatsFilms);
  page.verifier(await page.eval(`(() => { const o = (n) => getComputedStyle(document.querySelectorAll("#collection-films > li .mosaune-jaquette")[n]).opacity; return o(0) === "1" && o(4) === "1" && Number(o(2)) < 1; })()`), "seuls les films hors de la bibliothèque sont atténués");
  page.verifier(await page.eval(`document.querySelector(".mosaune-fiche-fond img").naturalWidth > 0 && document.querySelector(".mosaune-fiche-affiche img").naturalWidth > 0`), "fond et affiche");
  await capture("saga-1280");

  // La fiche d’un film mène à sa saga.
  await page.cliquer(`document.querySelector("#collection-films a")`);
  await page.jusqua(`location.pathname.startsWith("/x/films/fiche/") && !!document.querySelector("#tmdb-collection a") && ${MONTREE}`, "fiche avec sa collection");
  await page.cliquer(`document.querySelector("#tmdb-collection a")`);
  await arrive(VEY, "Chroniques de Vey");

  // Bibliothèque filtrée.
  await page.cliquer(`document.querySelector("#voir-bibliotheque")`);
  await page.jusqua(`location.pathname === "/x/films/bibliotheque" && document.querySelectorAll("#films > li").length === 4 && ${MONTREE}`, "Bibliothèque filtrée par la saga");
  page.verifier(await page.eval(`document.querySelector("#puce-collection").textContent.includes("Collection : Chroniques de Vey") && document.querySelector("#filtre-collection").value === "tmdb:501"`), "filtre nommé, par identifiant");
  await page.aller(`${base}/x/films/bibliotheque?collection=${encodeURIComponent("Chroniques de Vey")}`);
  page.verifier((await page.eval(`document.querySelectorAll("#films > li").length`)) === 4, "ancienne adresse par nom : comprise");

  // Masquer depuis le menu, au clavier.
  await page.aller(base + VEY);
  await page.eval(`(window.__doc = 1, document.querySelector('[popovertarget="modifier"]').focus(), true)`);
  await page.touche("Enter");
  await page.jusqua(`document.querySelector("#modifier").matches(":popover-open")`, "menu de la collection ouvert");
  await capture("saga-menu-1280");
  await page.cliquer(`document.querySelector('#modifier button[type="submit"]')`);
  await arrive("/x/films/collections", "Films");
  page.verifier(await page.eval(`window.__doc === 1 && !document.querySelector('a[href$="tmdb:501"]') && document.body.textContent.includes("Collection masquée.")`), "masquée : partie de l’onglet, annoncé");
  await page.aller(`${base}/x/films/bibliotheque`);
  page.verifier(await page.eval(`!document.querySelector('#filtre-collection option[value="tmdb:501"]') && !!document.querySelector('#filtre-collection option[value="tmdb:503"]')`), "masquée : partie du filtre, les autres restent");
  const archipel = films.find((f) => f.year === 2003).id;
  await page.aller(`${base}/x/films/fiche/${archipel}`);
  await page.jusqua(`${MONTREE} && !!document.querySelector("#tmdb-resume")`, "fiche du film chargée");
  page.verifier(await page.eval(`!document.body.textContent.includes("Chroniques de Vey")`), "masquée : la fiche du film ne la nomme plus");
  await page.aller(base + VEY);
  page.verifier(await page.eval(`document.querySelector("#collection-etat").dataset.etat === "masquee"`), "adresse directe : dit qu’elle est masquée");

  // Toujours masquée après un redémarrage et une réindexation.
  await arreter();
  await lancer();
  await fetch(`${base}/x/films/reindex`, { method: "POST" });
  for (let i = 0; i < 200 && !(await (await fetch(`${base}/x/films/collections`)).text()).includes("tmdb:503"); i++) await attendre(100);
  page.verifier(!(await (await fetch(`${base}/x/films/collections`)).text()).includes("tmdb:501"), "masquée après redémarrage et réindexation");

  // Paramètres › Films.
  await page.aller(`${base}/parametres`);
  await page.eval(`(window.__doc = 1, true)`);
  await page.cliquer(`document.querySelector('.mosaune-parametres-menu a[href="/x/films/reglages"]')`);
  await arrive("/x/films/reglages", "Films");
  page.verifier(await page.eval(`window.__doc === 1 && document.querySelector("#masquees strong").textContent === "Chroniques de Vey" && document.querySelector("#masquees small").textContent === "4 films dans la bibliothèque" && document.querySelector('nav.mosaune-barre a[href="/parametres"]').getAttribute("aria-current") === "page"`), "collection masquée listée, avec ses films");
  await capture("reglages-1280");
  await page.cliquer(`document.querySelector("#masquees button")`);
  await page.jusqua(`!!document.querySelector("#aucune-masquee") && ${MONTREE}`, "affichée de nouveau");
  page.verifier((await fetch(base + VEY).then((r) => r.text())).includes("4 films sur 6"), "la saga revient aussitôt, avec ses données");
  await page.eval(`(document.querySelector("#auto").focus(), true)`);
  await page.touche(" ");
  await page.jusqua(`document.querySelector("#auto")?.getAttribute("aria-checked") === "false" && ${MONTREE}`, "désactivées, au clavier");
  await capture("reglages-off-1280");
  page.verifier(await page.eval(`window.__doc === 1`), "sans recharger");
  await page.aller(`${base}/x/films/`);
  page.verifier(await page.eval(`!!${ONGLET}`), "désactivées : l’onglet reste, pour les collections de l’utilisateur");
  await page.aller(`${base}/x/films/collections`);
  page.verifier(await page.eval(`!document.querySelector("#collections-sagas, #collections-seuls") && !!document.querySelector("#nouvelle")`), "désactivées : plus de saga, création possible");
  await page.aller(`${base}/x/films/reglages`);
  await page.cliquer(`document.querySelector("#auto")`);
  await page.jusqua(`document.querySelector("#auto")?.getAttribute("aria-checked") === "true" && ${MONTREE}`, "activées de nouveau");

  // Un choix fait ailleurs entre-temps est refusé, sur place.
  const perimee = await page.eval(`document.querySelector('form[action$="/collections"] [name="revision"]').value`);
  for (const [n, etat] of [[0, "desactivees"], [1, "activees"]]) await fetch(`${base}/x/films/reglages/collections`, { method: "POST", body: new URLSearchParams({ revision: String(Number(perimee) + n), etat }), redirect: "manual" });
  await page.cliquer(`document.querySelector("#auto")`);
  await page.jusqua(`document.body.textContent.includes("a changé depuis l’affichage") && document.querySelector("#auto").getAttribute("aria-checked") === "true" && ${MONTREE}`, "choix périmé refusé");
  await page.cliquer(`document.querySelector("#auto")`);
  await page.jusqua(`document.querySelector("#auto")?.getAttribute("aria-checked") === "false" && ${MONTREE}`, "la page du refus permet de recommencer");
  await page.cliquer(`document.querySelector("#auto")`);
  await page.jusqua(`document.querySelector("#auto")?.getAttribute("aria-checked") === "true" && ${MONTREE}`, "activées");

  // Une collection de l’utilisateur se range parmi les sagas et prend le fond
  // d’un de ses films.
  await fetch(`${base}/x/films/collections/creer`, { method: "POST", body: new URLSearchParams({ id: "00000000000000c1", titre: "Les Miens", film: archipel }), redirect: "manual" });
  await page.aller(`${base}/x/films/collections`);
  l = await cartes("collections-sagas");
  page.verifier(JSON.stringify(l) === JSON.stringify(["Chroniques de Vey · 4 films sur 6", "Les Miens · 1 film", "Les Nuits · 2 films"]), "les deux origines ensemble, par titre", l);
  await capture("mixtes-1280");
  await page.aller(`${base}/x/films/collections/00000000000000c1`);
  page.verifier(await page.eval(`document.querySelector(".mosaune-fiche-fond img")?.getAttribute("src") === "/x/tmdb/affiche/w780/fond.jpg" && document.querySelector(".mosaune-fiche-fond img").naturalWidth > 0`), "fond d’un film, donné par TMDB sans rien lui demander");

  // Petits écrans.
  for (const largeur of [400, 320]) {
    await ecran(largeur, 900);
    for (const [nom, chemin] of [["collections", "/x/films/collections"], ["saga", VEY], ["reglages", "/x/films/reglages"], ["bibliotheque", "/x/films/bibliotheque"]]) {
      await page.aller(base + chemin);
      page.verifier(await page.eval(`document.documentElement.scrollWidth <= document.documentElement.clientWidth`), `${largeur} px, ${nom} : rien ne dépasse`, await page.eval(`[...document.querySelectorAll("body *")].filter((e) => e.getBoundingClientRect().right > document.documentElement.clientWidth).slice(0, 4).map((e) => e.className || e.tagName)`));
      if (largeur === 400) await capture(`${nom}-400`);
    }
  }

  // Sans script : masquer et réafficher marchent aussi.
  await ecran(1280, 900);
  await page.envoyer("Emulation.setScriptExecutionDisabled", { value: true });
  const ouvrirSaga = async (attendu) => {
    await page.envoyer("Page.navigate", { url: base + VEY });
    await page.jusqua(`location.pathname === "${VEY}" && document.readyState === "complete" && !!document.querySelector("${attendu}")`, `sans script : ${attendu}`);
  };
  await ouvrirSaga("#collection-films");
  await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
  await page.cliquer(`document.querySelector('#modifier button[type="submit"]')`);
  await page.jusqua(`location.pathname === "/x/films/collections" && document.querySelector("#message")?.textContent.includes("Collection masquée")`, "sans script : masquée");
  await ouvrirSaga("#collection-etat button");
  await page.cliquer(`document.querySelector("#collection-etat button")`);
  await page.jusqua(`location.pathname === "${VEY}" && !!document.querySelector("#collection-films")`, "sans script : affichée de nouveau");
  page.verifier(erreurs.length === 0, "aucune erreur de script", erreurs);
  console.log("Collections : réussi.");
} finally {
  await fermer();
  await arreter();
  rmSync(dossier, { recursive: true, force: true });
}
