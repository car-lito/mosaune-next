// Collections automatiques, dans un vrai navigateur : le vrai programme,
// Films et TMDB sans clé, sur des fiches synthétiques déjà enregistrées.
// Rien ne peut donc être demandé à TMDB. Onglet, page d’une saga, filtre,
// masquage, fenêtre Modifier, réglage global, petit écran, sans script.
//
//   node tests/navigateur/collections.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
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
    { ...film(13, "Le Commandant", "2009-05-05"), poster_path: "/absent.jpg" }, film(12, "La Route du nord", "2006-05-05"), film(11, "L’Archipel", "2003-05-05")] });
  ecrire(join(tmdb, "collections", "c502.json"), { format: 1, fetched: maintenant, id: 502, title: NOMS[502], complete: true, films: [film(21, "Horizon perdu", "1999-05-05"), film(22, "Horizon trouvé", "2002-05-05")] });
  const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  // Images proposées, déjà reçues ; la grande p2 ne peut pas l’être.
  mkdirSync(join(tmdb, "collections-images"));
  ecrire(join(tmdb, "collections-images", "c501.json"), { format: 1, fetched: maintenant, id: 501, posters: [{ file_path: "/p1.jpg", iso_639_1: "fr" }, { file_path: "/p2.jpg" }], backdrops: [{ file_path: "/b1.jpg" }] });
  for (const n of ["w185-p1.jpg", "w185-p2.jpg", "w342-p1.jpg", "w300-b1.jpg", "w780-b1.jpg", "w342-saga.jpg", "w342-film.jpg", "w342-absent.jpg", "w780-fond.jpg"]) writeFileSync(join(tmdb, "affiches", n), PIXEL);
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

  // Films absents : masqués sur place, sans rien recharger, la vidéo continue.
  await page.cliquer(`document.querySelector("#collection-films a")`);
  await page.jusqua(`location.pathname.startsWith("/x/films/fiche/") && !!document.querySelector("#lire") && !!document.querySelector("#tmdb-collection a") && ${MONTREE}`, "fiche à lire");
  await page.cliquer(`document.querySelector("#lire")`);
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "grand"`, "lecteur ouvert");
  await page.touche("Escape");
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "bandeau"`, "lecteur en bandeau");
  await page.cliquer(`document.querySelector("#tmdb-collection a")`);
  await arrive(VEY, "Chroniques de Vey");
  const ABSENTS = `document.querySelector("#absents button")`;
  const titres = `[...document.querySelectorAll("#collection-films .mosaune-carte-titre")].map((x) => x.textContent).join()`;
  const COMPTES = `[...document.querySelectorAll("#collection-comptes li")].map((x) => x.textContent).join()`;
  const tous = await page.eval(titres);
  const comptes = await page.eval(COMPTES);
  await page.eval(`(${ABSENTS}.scrollIntoView({ block: "center", behavior: "instant" }), true)`);
  await attendre(300);
  await page.eval(`(window.__y = scrollY, window.__pages = history.length, window.__garde = [document.querySelector("mosaune-lecteur"), document.querySelector("main"), document.querySelector("h1"), ${ABSENTS}, ...document.querySelectorAll('#collection-films > li:not([data-absent]) img')], window.__vide = 0, new MutationObserver(() => { if (!document.querySelector("#collection-films > li") || document.querySelector("main[data-mosaune-preparation]")) window.__vide++; }).observe(document.body, { childList: true, subtree: true, attributes: true }), true)`);
  const surPlace = `window.__garde.every((e) => e.isConnected) && Math.abs(scrollY - window.__y) < 2 && history.length === window.__pages && window.__vide === 0 && location.pathname === "${VEY}"`;
  for (const fois of [1, 2]) {
    await page.cliquer(ABSENTS);
    await page.jusqua(`${ABSENTS}?.textContent === "Afficher les absents (1)" && ${MONTREE}`, `absents masqués, ${fois}`);
    page.verifier((await page.eval(titres)) === "L’Archipel,La Route du nord,Les Eaux noires,La Carte perdue,Le Retour,Le Dernier Cap,Sans date", "absents masqués : à vérifier, à venir et sans date restent", await page.eval(titres));
    page.verifier((await page.eval(COMPTES)) === comptes, "absents masqués : mêmes comptes");
    page.verifier(await page.eval(surPlace), "absents masqués : même position, mêmes éléments, lecteur gardé", await page.eval(`[scrollY, window.__y, window.__vide, window.__garde.map((e) => e.isConnected)]`));
    if (fois === 1) await capture("saga-absents-1280");
    // La seconde fois au clavier : le bouton a gardé le focus.
    if (fois === 1) await page.touche("Enter");
    else break;
    await page.jusqua(`${ABSENTS}?.textContent === "Masquer les absents (1)" && ${MONTREE}`, "absents montrés, au clavier");
    page.verifier((await page.eval(titres)) === tous && (await page.eval(surPlace)), "absents montrés : à leur place, sans bouger");
  }
  // Page ouverte de nouveau : l’affiche masquée n’est pas demandée.
  await page.aller(base + VEY);
  await page.eval(`(scrollTo(0, document.body.scrollHeight), true)`);
  await attendre(500);
  const vues = await page.eval(`performance.getEntriesByType("resource").map((r) => r.name).filter((n) => n.includes("/affiche/")).map((n) => n.split("/").pop()).join()`);
  page.verifier(vues.includes("film.jpg") && !vues.includes("absent.jpg"), "affiche masquée : jamais demandée", vues);
  // Changé ailleurs entre-temps : une page périmée est refusée, sans rien perdre.
  const envoyer = (revision, etat) => fetch(`${base}${VEY}/absents`, { method: "POST", body: new URLSearchParams({ revision, etat }), redirect: "manual" }).then((r) => r.status);
  page.verifier((await envoyer("3", "visibles")) === 303 && (await envoyer("4", "masques")) === 303 && (await envoyer("5", "visibles")) === 303 && (await envoyer("6", "masques")) === 303, "choix faits ailleurs");
  await page.cliquer(ABSENTS);
  await page.jusqua(`document.body.textContent.includes("a changé depuis l’affichage") && ${ABSENTS}?.textContent === "Afficher les absents (1)" && ${MONTREE}`, "page périmée refusée");
  await page.cliquer(ABSENTS);
  await page.jusqua(`location.pathname === "${VEY}" && ${ABSENTS}?.textContent === "Masquer les absents (1)" && ${MONTREE}`, "la page du refus permet de recommencer");

  // Bibliothèque : le filtre reste, le bouton de la collection n’y est plus.
  page.verifier(await page.eval(`!document.body.textContent.includes("Voir dans la Bibliothèque")`), "pas de bouton vers la Bibliothèque");
  await page.aller(`${base}/x/films/bibliotheque?collection=tmdb:501`);
  await page.jusqua(`location.pathname === "/x/films/bibliotheque" && document.querySelectorAll("#films > li").length === 4 && ${MONTREE}`, "Bibliothèque filtrée par la saga");
  page.verifier(await page.eval(`document.querySelector("#puce-collection").textContent.includes("Collection : Chroniques de Vey") && document.querySelector("#filtre-collection").value === "tmdb:501"`), "filtre nommé, par identifiant");
  await page.aller(`${base}/x/films/bibliotheque?collection=${encodeURIComponent("Chroniques de Vey")}`);
  page.verifier((await page.eval(`document.querySelectorAll("#films > li").length`)) === 4, "ancienne adresse par nom : comprise");

  // Fenêtre Modifier : textes et images, sans jamais perdre la saisie.
  const FENETRE = `document.querySelector("#modifier").matches(":popover-open")`;
  const onglet = (nom) => `[...document.querySelectorAll("#modifier [role=tab]")].find((b) => b.textContent === "${nom}")`;
  const val = (q, quoi = "value") => page.eval(`document.querySelector(${JSON.stringify(q)})?.${quoi}`);
  const taper = async (q, texte) => {
    await page.eval(`(document.querySelector("${q}").focus(), document.querySelector("${q}").select(), true)`);
    if (texte) await page.saisir(texte);
    else await page.touche("Backspace");
  };
  const fichier = async (q, chemin) => {
    const { root } = await page.envoyer("DOM.getDocument");
    const { nodeId } = await page.envoyer("DOM.querySelector", { nodeId: root.nodeId, selector: q });
    await page.envoyer("DOM.setFileInputFiles", { nodeId, files: [chemin] });
  };
  const listes = `performance.getEntriesByType("resource").filter((r) => r.name.includes("/images/")).map((r) => r.name.split("/").pop()).join()`;
  const image = join(dossier, "image.png");
  writeFileSync(image, PIXEL);

  await page.aller(base + VEY);
  await page.eval(`(window.__doc = 1, true)`);
  await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
  await page.jusqua(FENETRE, "fenêtre Modifier ouverte");
  page.verifier((await page.eval(`[...document.querySelectorAll("#modifier [role=tab]")].map((b) => b.textContent).join()`)) === "Général,Affiche,Fond,Visibilité" && (await page.eval(`!!document.querySelector("#absents button") && !document.querySelector("#modifier #absents")`)), "quatre onglets ; les absents restent sur la grille");
  await attendre(200);
  page.verifier((await page.eval(listes)) === "", "aucune image demandée avant d’ouvrir un onglet");
  await taper("#titre", "Mes chroniques");
  await taper("#description", "");
  await page.cliquer(onglet("Affiche"));
  await page.jusqua(`document.querySelectorAll("#images-affiche input").length > 2`, "affiches proposées");
  page.verifier(await page.eval(`document.querySelector("#images-affiche label").textContent.trim() === "Automatique (TMDB)" && document.querySelector("#images-affiche label img").naturalWidth > 0 && document.querySelector('#images-affiche input[value="auto"]').checked`), "Automatique (TMDB), avec sa vignette");
  await fichier("#fichier-affiche", image);
  await page.jusqua(`!document.querySelector("#apercu-affiche").hidden && !document.querySelector("#apercu-affiche canvas").hidden && !document.querySelector("#images-affiche input:checked")`, "fichier choisi : aperçu à côté, plus rien de coché");
  await page.cliquer(`document.querySelector('#images-affiche input[value="source:p1.jpg"]')`);
  page.verifier(await page.eval(`document.querySelector("#fichier-affiche").files.length === 0 && document.querySelector("#apercu-affiche canvas").hidden && document.querySelector("#apercu-affiche img").src.endsWith("p1.jpg") && !document.querySelector("#apercu-affiche img").hidden`), "image proposée : aperçu, fichier oublié");
  await capture("modifier-affiche-1280");
  await page.cliquer(onglet("Fond"));
  await page.jusqua(`document.querySelectorAll("#images-fond input").length > 1`, "fonds proposés");
  await page.cliquer(`document.querySelector('#images-fond input[value="source:b1.jpg"]')`);
  await page.cliquer(onglet("Général"));
  page.verifier((await val("#titre")) === "Mes chroniques" && (await val("#description")) === "", "saisie gardée d’un onglet à l’autre");
  await page.cliquer(onglet("Affiche"));
  page.verifier((await page.eval(`document.querySelector("#images-affiche input:checked").value`)) === "source:p1.jpg", "choix gardé d’un onglet à l’autre");
  await page.cliquer(`document.querySelector("#utiliser-affiche")`);
  await page.jusqua(`document.querySelector("#choix-affiche [name=revision]").value === "1" && ${MONTREE}`, "affiche enregistrée");
  page.verifier(await page.eval(`window.__doc === 1 && ${FENETRE} && !document.querySelector("#onglet-affiche").hidden && document.querySelector("#apercu-affiche").hidden && document.querySelector(".mosaune-fiche-affiche img").src.endsWith("/w342/p1.jpg")`), "fenêtre et onglet gardés, affiche changée derrière");
  page.verifier((await val("#titre")) === "Mes chroniques" && (await val("#description")) === "" && (await page.eval(`document.querySelector("#images-fond input:checked").value`)) === "source:b1.jpg" && (await val("h1", "textContent")) === "Chroniques de Vey", "textes et fond en attente gardés, pas enregistrés");
  await page.cliquer(onglet("Fond"));
  await page.cliquer(`document.querySelector("#utiliser-fond")`);
  await page.jusqua(`document.querySelector(".mosaune-fiche-fond img").src.endsWith("/w780/b1.jpg") && ${MONTREE}`, "fond enregistré");
  page.verifier((await page.eval(listes)) === "affiche,fond", "chaque liste lue une fois", await page.eval(listes));
  await page.cliquer(onglet("Général"));
  await page.cliquer(`document.querySelector("#enregistrer-textes")`);
  await page.jusqua(`document.querySelector("main h1").textContent === "Mes chroniques" && ${MONTREE}`, "textes enregistrés");
  page.verifier(await page.eval(`${FENETRE} && !document.querySelector("#collection-description") && document.querySelector("#textes").textContent.includes("Sur TMDB : Chroniques de Vey") && document.querySelector("#textes").textContent.includes("ne montrer aucune description") && !document.querySelector('#textes [data-mosaune-si="propre"]').hidden`), "description vide voulue, titre de TMDB rappelé, rien en attente");
  await capture("modifier-general-1280");

  // Deux pages ouvertes : la saisie de la seconde reste, l’autre est montrée.
  await taper("#titre", "Ma saisie");
  const autre = await fetch(`${base}${VEY}/textes`, { method: "POST", redirect: "manual", body: new URLSearchParams({ revision: "1", titre: "Ailleurs", "titre-vu": "Mes chroniques", "titre-repris": "", tri: "", "tri-vu": "", "tri-repris": "", description: "", "description-vu": "", "description-repris": "" }) });
  page.verifier(autre.status === 303, "titre changé ailleurs", autre.status);
  await page.cliquer(`document.querySelector("#enregistrer-textes")`);
  await page.jusqua(`document.querySelector("#textes")?.textContent.includes("Enregistré entre-temps") && ${MONTREE}`, "titre changé ailleurs : refus");
  page.verifier((await val("#titre")) === "Ma saisie" && (await val("#textes", "textContent")).includes("Ailleurs"), "saisie gardée, l’autre titre montré");
  if (!(await page.eval(FENETRE))) await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
  await taper("#titre", "Mes chroniques");
  await page.cliquer(`document.querySelector("#enregistrer-textes")`);
  await page.jusqua(`document.querySelector("main h1")?.textContent === "Mes chroniques" && ${MONTREE}`, "enregistré après vérification");

  // Le titre choisi, partout.
  await page.aller(`${base}/x/films/bibliotheque?collection=tmdb:501`);
  page.verifier(await page.eval(`document.querySelector("#puce-collection").textContent.includes("Mes chroniques") && document.querySelector('#filtre-collection option[value="tmdb:501"]').textContent.includes("Mes chroniques")`), "titre choisi : filtre");
  await page.aller(`${base}/x/films/fiche/${films.find((f) => f.year === 2003).id}`);
  await page.jusqua(`document.querySelector("#tmdb-collection a")?.textContent.includes("Mes chroniques")`, "titre choisi : fiche d’un film");
  page.verifier(!(await val("main", "textContent")).includes("Chroniques de Vey"), "titre choisi : l’ancien n’y est plus");

  // Une image qui ne vient plus : l’automatique la remplace, le choix reste.
  await page.aller(base + VEY);
  await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
  await page.cliquer(onglet("Affiche"));
  await page.jusqua(`!!document.querySelector('#images-affiche input[value="source:p2.jpg"]')`, "affiches proposées de nouveau");
  await page.cliquer(`document.querySelector('#images-affiche input[value="source:p2.jpg"]')`);
  await page.cliquer(`document.querySelector("#utiliser-affiche")`);
  await page.jusqua(`document.querySelector("#choix-affiche [name=revision]").value === "2" && document.querySelector(".mosaune-fiche-affiche img").src.endsWith("/saga.jpg") && document.querySelector(".mosaune-fiche-affiche img").naturalWidth > 0`, "image indisponible : l’automatique la remplace");
  page.verifier(await page.eval(`getComputedStyle(document.querySelector("#onglet-affiche .mosaune-si-repli")).display !== "none" && getComputedStyle(document.querySelector("#onglet-fond .mosaune-si-repli")).display === "none"`), "image indisponible : dit dans la fenêtre, sans erreur ailleurs");
  await capture("modifier-repli-1280");
  await page.aller(`${base}/x/films/collections`);
  await page.jusqua(`document.querySelector('a[href$="tmdb:501"] img').src.endsWith("/saga.jpg") && document.querySelector('a[href$="tmdb:501"] img').naturalWidth > 0`, "image indisponible : repli aussi sur les cartes");

  // Liste impossible à lire : le reste marche, et elle se redemande.
  await page.envoyer("Network.enable");
  await page.envoyer("Network.setBlockedURLs", { urls: ["*/images/fond"] });
  await page.aller(base + VEY);
  await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
  await page.cliquer(onglet("Fond"));
  await page.jusqua(`document.querySelector("#images-fond button")?.textContent === "Réessayer"`, "liste injoignable : dit, sans bloquer");
  await page.envoyer("Network.setBlockedURLs", { urls: [] });
  await page.cliquer(`document.querySelector("#images-fond button")`);
  await page.jusqua(`document.querySelectorAll("#images-fond input").length > 1`, "liste redemandée");
  // Une image de l’appareil, puis tout revient à TMDB.
  await page.cliquer(onglet("Affiche"));
  await fichier("#fichier-affiche", image);
  await page.jusqua(`!document.querySelector("#apercu-affiche canvas").hidden`, "aperçu du fichier");
  await page.cliquer(`document.querySelector("#utiliser-affiche")`);
  await page.jusqua(`document.querySelector(".mosaune-fiche-affiche img").src.includes("tmdb:501/image/") && document.querySelector(".mosaune-fiche-affiche img").naturalWidth === 1 && document.querySelector("#fichier-affiche").files.length === 0`, "image de l’appareil enregistrée");
  for (const [largeur, haut] of [[390, 844], [320, 640]]) {
    await ecran(largeur, haut);
    for (const [nom, bouton] of [["Général", "#enregistrer-textes"], ["Affiche", "#utiliser-affiche"], ["Fond", "#utiliser-fond"], ["Visibilité", "#masquer button"]]) {
      await page.cliquer(onglet(nom));
      await attendre(100);
      page.verifier(await page.eval(`(() => { const f = document.querySelector("#modifier"), r = f.getBoundingClientRect(), b = document.querySelector("${bouton}").getBoundingClientRect(); const larges = [...f.querySelectorAll("*")].filter((e) => e.getClientRects().length && !e.closest(".mosaune-onglets-liste") && e.getBoundingClientRect().right > r.right + 1); return larges.length === 0 && r.right <= innerWidth && b.top >= r.top && b.bottom <= r.bottom + 1; })()`), `${largeur} px, ${nom} : rien ne dépasse, le bouton reste visible`);
      if (largeur === 390) await capture(`modifier-${bouton.slice(1).split(" ")[0]}-390`);
    }
  }
  await ecran(1280, 1100);
  for (const [nom, sorte] of [["Affiche", "affiche"], ["Fond", "fond"]]) {
    await page.cliquer(onglet(nom));
    await page.jusqua(`!!document.querySelector('#images-${sorte} input[value="auto"]')`, `${nom} : choix`);
    await page.cliquer(`document.querySelector('#images-${sorte} input[value="auto"]')`);
    await page.cliquer(`document.querySelector("#utiliser-${sorte}")`);
    await page.jusqua(`document.querySelector("#choix-${sorte} figcaption").textContent.includes("automatique") && ${MONTREE}`, `${nom} : automatique de nouveau`);
  }
  await page.cliquer(onglet("Général"));
  await page.cliquer(`document.querySelector("#textes-origine button")`);
  await page.jusqua(`document.querySelector("main h1").textContent === "Chroniques de Vey" && !!document.querySelector("#collection-description") && !document.querySelector("#textes-origine") && ${MONTREE}`, "textes de TMDB rendus");

  // Une image choisie attend pendant que les textes sont enregistrés, et
  // qu’un autre appareil change l’image en place.
  const ailleurs = async (sorte, revision) => {
    const corps = new FormData();
    corps.set("revision", String(revision));
    corps.set("fichier", new Blob([PIXEL], { type: "image/png" }), "ailleurs.png");
    page.verifier((await fetch(`${base}${VEY}/${sorte}`, { method: "POST", body: corps, redirect: "manual" })).status === 303, `${sorte} : changé ailleurs`);
  };
  const bloc = (sorte) => JSON.parse(readFileSync(join(donnees, "extensions", "films", "collections-affichage.json"))).shared["tmdb:501"][sorte === "fond" ? "backdrop" : "poster"];
  const surDisque = (nom) => existsSync(join(donnees, "extensions", "films", "collections-auto", "images", nom));
  let textes = 0;
  const ecrireTextes = async () => {
    const titre = `Chroniques ${++textes}`;
    await page.cliquer(onglet("Général"));
    await taper("#titre", titre);
    await page.cliquer(`document.querySelector("#enregistrer-textes")`);
    await page.jusqua(`document.querySelector("main h1").textContent === "${titre}" && ${MONTREE}`, `textes enregistrés seuls : ${titre}`);
  };
  const etatChoix = (sorte) => page.eval(`(() => {
    const f = document.querySelector("#choix-${sorte}"), a = f.querySelector("#apercu-${sorte}"), c = a.querySelector("canvas"), i = a.querySelector("img");
    return JSON.stringify({
      choix: f.querySelector("input[name=image]:checked")?.value || "",
      fichier: f.querySelector("[type=file]").files.length,
      revision: f.elements.revision.value,
      apercu: !a.hidden && (!c.hidden ? c.getContext("2d").getImageData(0, 0, 1, 1).data[3] > 0 : !i.hidden && i.naturalWidth > 0) && !!a.querySelector("figcaption").textContent,
      conflit: !f.querySelector("[data-mosaune-si-conflit]").hidden,
      bouton: f.querySelector("[type=submit]").textContent,
      garder: !f.querySelector("[data-mosaune-abandonner]").hidden });
  })()`);
  const attendu = async (sorte, voulu, quoi) => {
    const vu = await etatChoix(sorte);
    page.verifier(vu === JSON.stringify(voulu), `${sorte}, ${quoi}`, vu);
  };
  for (const [nom, sorte, propose, remplacer] of [["Affiche", "affiche", "source:p1.jpg", "Remplacer l’affiche actuelle"], ["Fond", "fond", "source:b1.jpg", "Remplacer le fond actuel"]]) {
    for (const local of [true, false]) {
      const depart = bloc(sorte).revision;
      const bouton = `document.querySelector("#utiliser-${sorte}")`;
      const utiliser = () => page.cliquer(bouton);
      // Une confirmation : après l’attente qui suit un refus.
      const pret = () => page.jusqua(`!${bouton}.hasAttribute("aria-disabled")`, `${nom} : confirmation possible`);
      // Le geste qui a été refusé ne confirme rien, même poursuivi.
      const rienConfirme = async (fichierEnPlace, rev, geste) => {
        await attendre(300);
        page.verifier(bloc(sorte).file === fichierEnPlace && bloc(sorte).revision === rev && surDisque(fichierEnPlace) && (await page.eval(`!document.querySelector("#choix-${sorte} [data-mosaune-si-conflit]").hidden`)), `${sorte} : ${geste} ne confirme rien`);
      };
      const refuse = (rev) => page.jusqua(`!document.querySelector("#choix-${sorte} [data-mosaune-si-conflit]").hidden && document.querySelector("#choix-${sorte}").elements.revision.value === "${rev}" && ${MONTREE}`, `${nom} : refus, révision ${rev}`);
      const doubleClic = async (rev) => {
        const p = await page.eval(`(() => { const b = ${bouton}; b.scrollIntoView({ block: "nearest" }); const r = b.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`);
        const souris = async (clickCount) => {
          for (const type of ["mousePressed", "mouseReleased"]) await page.envoyer("Input.dispatchMouseEvent", { type, ...p, button: "left", clickCount });
        };
        await page.envoyer("Input.dispatchMouseEvent", { type: "mouseMoved", ...p });
        await souris(1);
        await refuse(rev);
        await souris(2);
        await souris(1); // deux touchers d’un doigt comptent chacun pour un
        await attendre(700);
        await souris(3); // double clic réglé très lent
      };
      const entree = (type, autoRepeat = false) => page.envoyer("Input.dispatchKeyEvent", { type, autoRepeat, key: "Enter", code: "Enter", windowsVirtualKeyCode: 13, text: type === "keyDown" ? "\r" : undefined });
      const entreeTenue = async (rev) => {
        await page.eval(`(${bouton}.focus({ preventScroll: true }), true)`);
        await entree("keyDown");
        await refuse(rev);
        await attendre(700); // une répétition tardive, puis de plus en plus serrées
        for (let i = 0; i < 25; i++) {
          await entree("keyDown", true);
          await attendre(33);
        }
        await entree("keyUp");
      };
      // Appui commencé pendant l’attente, relâché une fois le bouton réactivé.
      const appuiLong = async (souris) => {
        const p = await page.eval(`(() => { const b = ${bouton}, r = b.getBoundingClientRect(); b.focus({ preventScroll: true }); return { x: r.x + r.width / 2, y: r.y + r.height / 2 }; })()`);
        const geste = (debut) =>
          souris
            ? page.envoyer("Input.dispatchMouseEvent", { type: debut ? "mousePressed" : "mouseReleased", ...p, button: "left", clickCount: 1 })
            : page.envoyer("Input.dispatchKeyEvent", { type: debut ? "keyDown" : "keyUp", key: " ", code: "Space", windowsVirtualKeyCode: 32, text: debut ? " " : undefined });
        // La suite d’un double clic, ignorée, relance l’attente.
        for (const type of ["mousePressed", "mouseReleased"]) await page.envoyer("Input.dispatchMouseEvent", { type, ...p, button: "left", clickCount: 2 });
        await geste(true);
        page.verifier(await page.eval(`${bouton}.getAttribute("aria-disabled") === "true"`), `${sorte} : appui commencé pendant l’attente`);
        await pret();
        await geste(false);
      };
      // Au clavier : la touche relâchée, puis pressée de nouveau.
      const confirmerAuClavier = async () => {
        page.verifier(await page.eval(`document.activeElement === ${bouton}`), `${sorte} : le bouton garde le focus`);
        await pret();
        await entree("keyDown");
        await entree("keyUp");
      };
      await page.cliquer(onglet(nom));
      await page.jusqua(`!!document.querySelector('#images-${sorte} input[value="${propose}"]')`, `${nom} : images`);
      if (local) await fichier(`#fichier-${sorte}`, image);
      else await page.cliquer(`document.querySelector('#images-${sorte} input[value="${propose}"]')`);
      const attente = { choix: local ? "" : propose, fichier: local ? 1 : 0, revision: String(depart), apercu: true, conflit: false, bouton: "Utiliser cette image", garder: true };
      await page.jusqua(`!document.querySelector("#apercu-${sorte} ${local ? "canvas" : "img"}").hidden`, `${nom} : aperçu`);
      await ecrireTextes();
      await page.cliquer(onglet(nom));
      await attendu(sorte, attente, "seul : choix, aperçu et avertissement gardés");
      await ailleurs(sorte, depart);
      const autreImage = bloc(sorte).file;
      await ecrireTextes();
      await page.cliquer(onglet(nom));
      await attendu(sorte, attente, "changé ailleurs : le choix garde sa révision");
      page.verifier(await page.eval(`document.querySelector("#choix-${sorte} figure img").src.endsWith("${autreImage}")`), `${sorte} : l’image de l’autre est l’actuelle`);
      if (local) await doubleClic(depart + 1);
      else await entreeTenue(depart + 1);
      await rienConfirme(autreImage, depart + 1, local ? "le double clic" : "la touche Entrée tenue");
      page.verifier(bloc(sorte).file === autreImage && bloc(sorte).revision === depart + 1 && surDisque(autreImage), `${sorte} : l’image de l’autre est gardée`);
      const refus = { ...attente, revision: String(depart + 1), conflit: true, bouton: remplacer };
      await attendu(sorte, refus, "refus : tout est gardé, à confirmer");
      if (local) {
        await capture(`conflit-${sorte}-1280`);
        await ecran(320, 640);
        await attendre(100);
        page.verifier(await page.eval(`(() => { const r = document.querySelector("#modifier").getBoundingClientRect(); return r.right <= innerWidth && [...document.querySelectorAll("#choix-${sorte} .mosaune-fenetre-pied button")].every((b) => { const x = b.getBoundingClientRect(); return x.width > 0 && x.left >= r.left && x.right <= r.right && x.bottom <= r.bottom + 1; }); })()`), `${sorte}, 320 px : les deux boutons restent visibles`);
        await capture(`conflit-${sorte}-320`);
        await ecran(1280, 1100);
      }
      await ecrireTextes();
      await page.cliquer(onglet(nom));
      await attendu(sorte, refus, "refus gardé après d’autres textes");
      // La confirmation ne vaut que pour l’image montrée.
      await ailleurs(sorte, depart + 1);
      const derniere = bloc(sorte).file;
      await pret();
      if (local) await entreeTenue(depart + 2);
      else await doubleClic(depart + 2);
      await rienConfirme(derniere, depart + 2, local ? "la touche tenue, au second refus," : "le double clic, au second refus,");
      for (const souris of [false, true]) {
        await appuiLong(souris);
        await rienConfirme(derniere, depart + 2, `${souris ? "la souris" : "Espace"}, pendant l’attente puis relâché après,`);
      }
      // Activation sans appui, comme un lecteur d’écran : l’envoi est retenu
      // ici, seul compte qu’il parte ou non.
      const sansAppui = () => page.eval(`(() => { let parti = false; const voir = (ev) => { parti = true; ev.preventDefault(); ev.stopImmediatePropagation(); }; window.addEventListener("submit", voir, true); ${bouton}.click(); window.removeEventListener("submit", voir, true); return parti; })()`);
      await pret();
      page.verifier(await sansAppui(), `${sorte} : activation sans appui acceptée après l’attente`);
      page.verifier(bloc(sorte).file === derniere && surDisque(derniere), `${sorte} : encore changé, encore refusé`);
      if (local) {
        if (sorte === "affiche") await confirmerAuClavier();
        else {
          await pret();
          await utiliser();
        }
        await page.jusqua(`document.querySelector("#apercu-${sorte}").hidden && ${MONTREE}`, `${nom} : confirmé`);
        page.verifier(bloc(sorte).revision === depart + 3 && bloc(sorte).file !== derniere && !surDisque(derniere), `${sorte} : remplacée après confirmation`);
      } else {
        await page.cliquer(`document.querySelector("#choix-${sorte} [data-mosaune-abandonner]")`);
        page.verifier(bloc(sorte).file === derniere, `${sorte} : abandon, rien n’est écrit`);
      }
      const fin = String(bloc(sorte).revision);
      await attendu(sorte, { choix: "", fichier: 0, revision: fin, apercu: false, conflit: false, bouton: "Utiliser cette image", garder: false }, local ? "enregistré : plus rien en attente" : "abandonné : plus rien en attente");
      // Sans choix en attente, le formulaire suit la page.
      await ailleurs(sorte, fin);
      await ecrireTextes();
      await page.cliquer(onglet(nom));
      await page.jusqua(`document.querySelector("#choix-${sorte}").elements.revision.value === "${Number(fin) + 1}"`, `${nom} : suit la page`);
      await page.cliquer(`document.querySelector('#images-${sorte} input[value="auto"]')`);
      await utiliser();
      await page.jusqua(`document.querySelector("#choix-${sorte} figcaption").textContent.includes("automatique") && document.querySelector("#apercu-${sorte}").hidden && ${MONTREE}`, `${nom} : automatique à la fin`);
    }
  }
  await page.cliquer(onglet("Général"));
  await page.cliquer(`document.querySelector("#textes-origine button")`);
  await page.jusqua(`document.querySelector("main h1").textContent === "Chroniques de Vey" && ${MONTREE}`, "textes rendus après les conflits");

  // Masquer depuis le menu, au clavier.
  await page.aller(base + VEY);
  await page.eval(`(window.__doc = 1, document.querySelector('[popovertarget="modifier"]').focus(), true)`);
  await page.touche("Enter");
  await page.jusqua(`document.querySelector("#modifier").matches(":popover-open")`, "menu de la collection ouvert");
  await capture("saga-menu-1280");
  await page.cliquer(onglet("Visibilité"));
  await page.cliquer(`document.querySelector("#masquer button")`);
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
  await page.cliquer(`document.querySelector("#absents button")`);
  await page.jusqua(`document.readyState === "complete" && location.pathname === "${VEY}" && document.querySelector("#absents button")?.textContent === "Afficher les absents (1)"`, "sans script : absents masqués");
  const ouvrirFenetre = async () => {
    await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
    await page.jusqua(FENETRE, "sans script : fenêtre ouverte");
  };
  await ouvrirFenetre();
  await page.cliquer(`document.querySelector("#images-affiche a")`);
  await page.jusqua(`location.search === "?images=1" && document.readyState === "complete" && !!document.querySelector('#images-affiche input[value="source:p1.jpg"]')`, "sans script : images à choisir dans la page");
  await ouvrirFenetre();
  await page.cliquer(`document.querySelector('#images-affiche input[value="source:p1.jpg"]')`);
  await page.cliquer(`document.querySelector("#utiliser-affiche")`);
  await page.jusqua(`document.readyState === "complete" && document.querySelector(".mosaune-fiche-affiche img")?.src.endsWith("/w342/p1.jpg")`, "sans script : affiche choisie");
  await ouvrirFenetre();
  await page.cliquer(`document.querySelector("#masquer button")`);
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
