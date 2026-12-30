// Catégories, dans un vrai navigateur : le vrai programme, Films et TMDB
// sans clé, sur des fiches synthétiques déjà enregistrées. Onglet, critères,
// Bibliothèque filtrée puis retour, recherche, suite, petit écran, sans
// script.
//
//   node tests/navigateur/categories.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, renameSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";

const dossier = mkdtempSync(join(tmpdir(), "mosaune-categories-"));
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
const PAYS = [["FR", "France"], ["US", "United States of America"], ["JP", "Japan"], ["XG", "East Germany"]];
const GENRES = ["Comédie", "Science-Fiction", "Drame", "Aventure"];
// 40 films : chacun a son interprète et tous partagent les mêmes premiers rôles.
const POSSEDES = Array.from({ length: 40 }, (_, i) => ({ titre: `Essai ${String.fromCharCode(65 + (i % 26))}${i}`, an: 1975 + i, id: 100 + i, n: i }));
for (const { titre, an } of POSSEDES) {
  const nom = `${titre} (${an})`;
  mkdirSync(join(media, nom), { recursive: true });
  writeFileSync(join(media, nom, `${nom}.mp4`), "essai");
}
for (const d of ["fiches", "affiches"]) mkdirSync(join(tmdb, d), { recursive: true });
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
    const { id, n } = POSSEDES.find((p) => p.titre === f.title && p.an === f.year);
    etats[`films/${f.id}`] = { id, title: f.title, year: f.year, checked: maintenant, revision: 0, art: "/film.jpg" };
    const jeu = (k, name, photo) => ({ id: k, name, character: "Rôle", order: k, profile_path: photo });
    ecrire(join(tmdb, "fiches", `m${id}.json`), { format: 6, fetched: maintenant, details: {
      id, title: f.title, release_date: `${f.year}-05-05`, poster_path: "/film.jpg", vote_average: 6, vote_count: 10 + n,
      genres: [{ id: n % 4, name: GENRES[n % 4] }],
      production_countries: [{ iso_3166_1: PAYS[n % 4][0], name: PAYS[n % 4][1] }],
      production_companies: Array.from({ length: 4 }, (_, k) => ({ id: 1 + ((n + k) % 12), name: `Studio ${1 + ((n + k) % 12)}` })),
      credits: { cast: [jeu(1, "Zoé Martin", "/zoe.jpg"), ...(n % 2 ? [jeu(2, "Anne Petit", null)] : []), ...Array.from({ length: 4 }, (_, k) => jeu(1000 + n * 4 + k, `Second rôle ${n * 4 + k}`, null))],
        crew: [{ id: 3 + (n % 3), name: `Cinéaste ${n % 3}`, job: "Director", department: "Directing", profile_path: "/zoe.jpg" }] },
    } });
  }
  ecrire(join(tmdb, "films.json"), { format: 1, films: etats });
  const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  for (const n of ["w342-film.jpg", "w185-zoe.jpg"]) writeFileSync(join(tmdb, "affiches", n), PIXEL);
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
  const ONGLET = `[...document.querySelectorAll("[data-mosaune-pages] a")].find((a) => a.textContent === "Catégories")`;
  const lien = (liste, nom) => `[...document.querySelectorAll("#${liste} a")].find((a) => a.textContent.includes(${JSON.stringify(nom)}))`;
  const compte = (n) => page.jusqua(`document.querySelector("#count")?.textContent.startsWith("${n} film") && ${MONTREE}`, `${n} films`);
  const deborde = async (nom) => page.verifier(await page.eval(`document.documentElement.scrollWidth <= innerWidth`), `${nom} : rien ne dépasse`);

  await ecran(1280, 1100);
  await page.aller(`${base}/x/films/`);
  // Les fiches sont lues en arrière-plan, peu après le démarrage.
  for (let i = 0; i < 100; i++) {
    if ((await fetch(`${base}/x/films/categories`).then((r) => r.text())).includes("Tous les acteurs (162)")) break;
    await attendre(100);
  }
  await page.cliquer(ONGLET);
  await arrive("/x/films/categories", "Films");
  const titres = await page.eval(`[...document.querySelectorAll("main section h2")].map((h) => h.textContent.trim()).join()`);
  page.verifier(titres === "Genres,Décennies,Années,Acteurs,Réalisateurs,Pays,Studios", "sept critères", titres);
  await page.jusqua(`[...document.querySelectorAll("#categories-genre img, #categories-acteur li:first-child img")].every((i) => i.complete && i.naturalWidth)`, "affiches et portrait chargés");
  page.verifier(await page.eval(`document.querySelectorAll("#categories-genre li").length === 4 && document.querySelectorAll("#categories-genre .mosaune-jaquette").length === 12 && document.querySelector("#categories-acteur li").textContent.includes("Zoé Martin") && document.querySelectorAll("#categories-acteur li").length === 20`), "trois affiches par genre, les plus présents d’abord");
  const pays = await page.eval(`[...document.querySelectorAll("#categories-pays .mosaune-categorie-nom")].map((n) => n.textContent).join()`);
  page.verifier(pays === "Allemagne de l’Est,États-Unis,France,Japon", "pays en français", pays);
  page.verifier(await page.eval(`[...document.querySelectorAll(".mosaune-categorie")].every((c) => { const t = c.querySelector(".mosaune-categorie-texte").getBoundingClientRect(), a = c.querySelector(".mosaune-categorie-affiches").getBoundingClientRect(); return t.width >= 100 && t.right <= a.left + 1; })`), "les noms ont leur place");
  await capture("categories-1280");
  await deborde("1280 px");

  // Un genre, puis affiner, puis revenir où l’on était.
  await page.eval(`(document.querySelector("#titre-pays").scrollIntoView({ behavior: "instant" }), true)`);
  await attendre(300);
  const haut = await page.eval("scrollY");
  await page.cliquer(lien("categories-pays", "Japon"));
  await compte(10);
  page.verifier(await page.eval(`document.querySelector("#puce-pays").textContent.includes("Pays : Japon") && document.querySelector("details.mosaune-filtres-choix").open && document.querySelector("#filtre-pays").value === "JP"`), "Bibliothèque filtrée, filtres ouverts pour affiner");
  await page.eval(`(() => { const s = document.querySelector("#filtre-decennie"); s.value = "2010"; s.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`);
  await compte(1);
  await page.cliquer(`document.querySelector("#puce-decennie")`);
  await compte(10);
  await page.eval(`(history.back(), true)`);
  await page.jusqua(`location.pathname === "/x/films/categories" || (history.back(), false)`, "retour");
  await arrive("/x/films/categories", "Films");
  await page.jusqua(`Math.abs(scrollY - ${haut}) < 3`, "retour à la même hauteur");

  // Tous les acteurs : ordre, recherche, suite.
  await page.cliquer(`document.querySelector("#tous-acteur")`);
  await page.jusqua(`document.querySelector("h2")?.textContent.startsWith("Acteurs") && ${MONTREE}`, "tous les acteurs");
  page.verifier(await page.eval(`document.querySelectorAll("#categories > li").length === 120`), "120 d’abord");
  await capture("acteurs-1280");
  await page.eval(`(scrollTo({ top: document.body.scrollHeight, behavior: "instant" }), true)`);
  await page.jusqua(`document.querySelectorAll("#categories > li").length === 162 && !document.querySelector(".mosaune-suite")`, "la suite arrive en défilant");
  page.verifier(await page.eval(`new Set([...document.querySelectorAll("#categories a")].map((a) => a.href)).size === 162`), "personne deux fois");
  await page.eval(`(scrollTo({ top: 0, behavior: "instant" }), true)`);
  await page.cliquer(`[...document.querySelectorAll("#ordre a")].find((a) => a.textContent === "De A à Z")`);
  await page.jusqua(`document.querySelector("#categories li")?.textContent.includes("Anne Petit") && ${MONTREE}`, "de A à Z");
  // Un nom de tri choisi pour Zoé Martin la place d’abord, sous son nom.
  const triee = await fetch(`${base}/x/films/categories?par=acteur&tri=nom`).then((r) => r.text());
  page.verifier(triee.indexOf("Zoé Martin") > triee.indexOf("Anne Petit") || !triee.includes("Zoé Martin"), "sans nom de tri : à son nom");
  const personne = await fetch(`${base}/x/tmdb/personnes/modifier`, { method: "POST", body: new URLSearchParams({ reference: "1", revision: "0", nom: "Zoé Martin", "nom-initial": "Zoé Martin", tri: "Aaa Martin" }), redirect: "manual" });
  page.verifier(personne.status === 303, "nom de tri enregistré", personne.status);
  await page.aller(`${base}/x/films/categories?par=acteur&tri=nom`);
  page.verifier(await page.eval(`document.querySelector("#categories li .mosaune-personne-nom").textContent === "Zoé Martin" && !document.body.textContent.includes("Aaa Martin")`), "le nom de tri décide, le nom montré reste");

  // Un film part : en chargeant la suite, les cartes déjà là sont corrigées,
  // sans perdre la place ni le focus.
  await page.eval(`(document.querySelectorAll("#categories a")[20].focus({ preventScroll: true }), document.querySelectorAll("#categories li")[14].scrollIntoView({ block: "start", behavior: "instant" }), true)`);
  const parti = `${POSSEDES[24].titre} (${POSSEDES[24].an})`;
  renameSync(join(media, parti), join(dossier, parti));
  await fetch(`${base}/x/films/reindex`, { method: "POST", redirect: "manual" });
  for (let i = 0; i < 100 && !(await fetch(`${base}/x/films/categories?par=acteur`).then((r) => r.text())).includes("39 films</span>"); i++) await attendre(100);
  page.verifier(await page.eval(`document.querySelector("#categories li").textContent.includes("40 films")`), "la page montre encore l’ancien nombre");
  const repere = await page.eval(`(() => { const l = document.querySelectorAll("#categories li")[14]; window.focalise = document.activeElement.href; window.repere = l.querySelector("a").href; return l.getBoundingClientRect().top; })()`);
  await page.eval(`(document.querySelector(".mosaune-suite a").click(), true)`);
  await page.jusqua(`document.querySelector("#nombre").textContent === "158" && document.querySelectorAll("#categories > li").length === 158`, "suite chargée après le départ d’un film");
  page.verifier(await page.eval(`document.querySelector("#categories li").textContent.includes("39 films")`), "le nombre déjà affiché est corrigé");
  const apres = await page.eval(`({ focus: document.activeElement.href === window.focalise, haut: [...document.querySelectorAll("#categories a")].find((a) => a.href === window.repere)?.closest("li").getBoundingClientRect().top })`);
  page.verifier(apres.focus && Math.abs(apres.haut - repere) < 3, "place et focus gardés", { repere, apres });
  renameSync(join(dossier, parti), join(media, parti));
  await fetch(`${base}/x/films/reindex`, { method: "POST", redirect: "manual" });
  for (let i = 0; i < 100 && !(await fetch(`${base}/x/films/categories?par=acteur`).then((r) => r.text())).includes("40 films</span>"); i++) await attendre(100);

  await page.eval(`(document.querySelector("#q").value = "ZOE", document.querySelector("#chercher button").click(), true)`);
  await page.jusqua(`document.querySelectorAll("#categories > li").length === 1 && document.querySelector("#nombre").textContent === "1 sur 162" && ${MONTREE}`, "recherche sans accent");
  await page.cliquer(lien("categories", "Zoé Martin"));
  await compte(40);
  page.verifier(await page.eval(`document.querySelector("#puce-acteur").textContent.includes("Zoé Martin")`), "l’acteur filtre la Bibliothèque");

  // Au clavier : la carte se voit et s’ouvre.
  await page.aller(`${base}/x/films/categories`);
  await page.eval(`(${lien("categories-genre", "Drame")}.focus(), true)`);
  await page.touche("Enter");
  await compte(10);

  for (const [largeur, hauteur] of [[390, 844], [320, 640]]) {
    await ecran(largeur, hauteur);
    for (const [chemin, nom] of [["categories", "critères"], ["categories?par=acteur", "acteurs"], ["categories?par=studio", "studios"]]) {
      await page.aller(`${base}/x/films/${chemin}`);
      await deborde(`${largeur} px, ${nom}`);
      await page.jusqua(`(() => { const a = document.querySelector('[data-mosaune-pages] a[aria-current="page"]'), l = a.getBoundingClientRect(); return a.textContent === "Catégories" && l.left >= 0 && l.right <= innerWidth; })()`, `${largeur} px, ${nom} : l’onglet en cours se voit`);
      await capture(`${nom}-${largeur}`);
    }
  }
  await ecran(1280, 1100);
  await page.envoyer("Emulation.setScriptExecutionDisabled", { value: true });
  await page.envoyer("Page.navigate", { url: `${base}/x/films/categories?par=acteur&tri=nom` });
  await page.jusqua(`location.search.endsWith("tri=nom") && document.readyState === "complete" && !!document.querySelector("#q")`, "sans script : acteurs");
  await page.eval(`(document.querySelector("#q").value = "zoe", true)`);
  await page.cliquer(`document.querySelector("#chercher button")`);
  await page.jusqua(`document.querySelectorAll("#categories > li").length === 1`, "sans script : recherche");
  await page.cliquer(lien("categories", "Zoé Martin"));
  await page.jusqua(`document.querySelector("#count")?.textContent.startsWith("40 film")`, "sans script : Bibliothèque filtrée");
  await page.envoyer("Emulation.setScriptExecutionDisabled", { value: false });
  page.verifier(erreurs.length === 0, "aucune erreur de script", erreurs);
  console.log("Catégories : réussi.");
} finally {
  await fermer();
  await arreter();
  rmSync(dossier, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 });
}
