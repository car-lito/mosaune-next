// Catégories, dans un vrai navigateur : le vrai programme, Films et TMDB
// sans clé, sur des fiches synthétiques déjà enregistrées. Onglet, critères,
// page d’une catégorie, suite, retour, lecture en cours, tous les pays, petit
// écran, sans script.
//
//   node tests/navigateur/categories.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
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
const PAYS = [["FR", "France"], ["US", "United States of America"], ["JP", "Japan"], ["XG", "East Germany"], ["IT", "Italy"], ["ES", "Spain"], ["DE", "Germany"], ["BE", "Belgium"], ["CA", "Canada"], ["BR", "Brazil"]];
const GENRES = ["Comédie", "Science-Fiction", "Drame", "Aventure"];
// 157 films : 130 français, trois de chacun des autres pays.
const POSSEDES = Array.from({ length: 157 }, (_, i) => ({ titre: `Essai ${String(i).padStart(3, "0")}`, an: 1975 + (i % 40), id: 100 + i, n: i }));
const paysDe = (n) => PAYS[n < 130 ? 0 : 1 + ((n - 130) % 9)];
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
      production_countries: [{ iso_3166_1: paysDe(n)[0], name: paysDe(n)[1] }],
      production_companies: Array.from({ length: 4 }, (_, k) => ({ id: 1 + ((n + k) % 12), name: `Studio ${1 + ((n + k) % 12)}` })),
      credits: { cast: [jeu(1, "Zoé Martin", "/zoe.jpg"), ...(n % 2 ? [jeu(2, "Anne Petit", null)] : []), ...Array.from({ length: 4 }, (_, k) => jeu(1000 + n * 4 + k, `Second rôle ${n * 4 + k}`, null))],
        crew: [{ id: 3 + (n % 3), name: `Cinéaste ${n % 3}`, job: "Director", department: "Directing", profile_path: "/zoe.jpg" }] },
    } });
  }
  ecrire(join(tmdb, "films.json"), { format: 1, films: etats });
  const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  for (const n of ["w342-film.jpg", "w185-zoe.jpg"]) writeFileSync(join(tmdb, "affiches", n), PIXEL);
  await lancer();

  const ouvert = await ouvrir("Catégories", process.argv[2]);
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
  // La page d’une catégorie : son titre, son nombre, sa grille.
  const categorie = (titre, n) => page.jusqua(`document.querySelector("#titre-categorie")?.textContent === "${titre} ${n} films" && ${MONTREE}`, `${titre} : ${n} films`, 5000, `document.querySelector("main h2")?.textContent`);
  const NOMBRE = `document.querySelectorAll("#films > li").length`;
  const deborde = async (nom) => page.verifier(await page.eval(`document.documentElement.scrollWidth <= innerWidth`), `${nom} : rien ne dépasse`);

  await ecran(1280, 1100);
  await page.aller(`${base}/x/films/`);
  // Les fiches sont lues en arrière-plan, peu après le démarrage : les dix pays
  // peuvent être là avant toutes les fiches. Chaque film a un seul pays, donc
  // tout est lu quand leurs nombres font le total.
  let nombres = [];
  for (let i = 0; i < 200; i++) {
    const html = await fetch(`${base}/x/films/categories?par=pays`).then((r) => r.text());
    nombres = [...html.matchAll(/class="mosaune-categorie-nombre">(\d+) film/g)].map((m) => Number(m[1]));
    if (nombres.length === PAYS.length && nombres.reduce((a, b) => a + b, 0) === POSSEDES.length) break;
    if (i === 199) throw new Error(`fiches incomplètes : ${nombres}`);
    await attendre(100);
  }
  await page.cliquer(ONGLET);
  await arrive("/x/films/categories", "Films");
  const titres = await page.eval(`[...document.querySelectorAll("main section h2")].map((h) => h.textContent.trim()).join()`);
  page.verifier(titres === "Genres,Décennies,Années,Pays", "quatre critères", titres);
  await page.jusqua(`[...document.querySelectorAll("#categories-genre img")].every((i) => i.complete && i.naturalWidth)`, "affiches chargées");
  page.verifier(await page.eval(`document.querySelectorAll("#categories-genre li").length === 4 && document.querySelectorAll("#categories-genre .mosaune-jaquette").length === 12`), "trois affiches par genre");
  const pays = await page.eval(`[...document.querySelectorAll("#categories-pays .mosaune-categorie-nom")].map((n) => n.textContent).join()`);
  page.verifier(pays === "France,Allemagne,Allemagne de l’Est,Belgique,Brésil,Canada,Espagne,États-Unis", "pays en français, les plus présents d’abord", pays);
  page.verifier(await page.eval(`[...document.querySelectorAll(".mosaune-categorie")].every((c) => { const t = c.querySelector(".mosaune-categorie-texte").getBoundingClientRect(), a = c.querySelector(".mosaune-categorie-affiches").getBoundingClientRect(); return t.width >= 100 && t.right <= a.left + 1; })`), "les noms ont leur place");
  await capture("categories-1280");
  await deborde("1280 px");

  // Un pays : sa page, sans les commandes de la Bibliothèque.
  await page.eval(`(document.querySelector("#titre-pays").scrollIntoView({ behavior: "instant" }), true)`);
  await attendre(300);
  const haut = await page.eval("scrollY");
  await page.cliquer(lien("categories-pays", "France"));
  await categorie("France", 130);
  page.verifier(await page.eval(`location.pathname + location.search === "/x/films/categories?pays=FR" && document.title.startsWith("France · Films")`), "la catégorie a son adresse et son titre");
  page.verifier(await page.eval(`!document.querySelector("main :is(select, .mosaune-filtres, .mosaune-modes, .mosaune-puce, input)")`), "ni tri ni filtre");
  page.verifier((await page.eval(NOMBRE)) === 120, "120 films d’abord");
  await capture("categorie-1280");
  await page.eval(`(scrollTo({ top: document.body.scrollHeight, behavior: "instant" }), true)`);
  await page.jusqua(`${NOMBRE} === 130 && !document.querySelector(".mosaune-suite")`, "la suite arrive en défilant");
  page.verifier(await page.eval(`new Set([...document.querySelectorAll("#films a")].map((a) => a.href)).size === 130`), "aucun film deux fois");

  // Une fiche, puis le retour au même film, par l’historique puis par le lien.
  const FILM = `document.querySelectorAll("#films a")[124]`;
  const FICHE = `location.pathname.startsWith("/x/films/fiche/") && !!document.querySelector("#lire") && ${MONTREE}`;
  await page.eval(`(${FILM}.scrollIntoView({ block: "center", behavior: "instant" }), true)`);
  await attendre(400);
  const y = await page.eval("scrollY");
  const revenu = (quoi) => page.jusqua(`location.search.startsWith("?pays=FR") && ${NOMBRE} === 130 && Math.abs(scrollY - ${y}) < 3 && ${MONTREE}`, quoi, 5000, `[location.href, scrollY, ${y}, ${NOMBRE}]`);
  await page.cliquer(FILM);
  await page.jusqua(FICHE, "fiche ouverte");
  await page.eval(`(history.back(), true)`);
  await revenu("retour : même film, même hauteur");
  await page.cliquer(FILM);
  await page.jusqua(FICHE, "fiche ouverte de nouveau");
  await page.cliquer(`document.querySelector("#lire")`);
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "grand"`, "lecteur ouvert");
  await page.touche("Escape");
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "bandeau"`, "lecteur en bandeau");
  await page.eval(`(window.__lecteur = document.querySelector("mosaune-lecteur"), true)`);
  await page.cliquer(`document.querySelector(".mosaune-fil a")`);
  await revenu("lien « Films » : même catégorie, même hauteur");
  await page.eval(`(scrollTo({ top: 0, behavior: "instant" }), true)`);
  await page.cliquer(`document.querySelector(".mosaune-fil a")`);
  await page.jusqua(`location.pathname === "/x/films/categories" && !location.search && ${MONTREE}`, "lien « Catégories »");
  await page.cliquer(lien("categories-genre", "Drame"));
  await categorie("Drame", 39);
  page.verifier(await page.eval(`!!window.__lecteur && window.__lecteur === document.querySelector("mosaune-lecteur")`), "d’une catégorie à l’autre, le même lecteur reste");
  await page.aller(`${base}/x/films/categories`);
  await page.eval(`(scrollTo({ top: ${haut}, behavior: "instant" }), true)`);
  await attendre(300);
  await page.cliquer(lien("categories-pays", "Canada"));
  await categorie("Canada", 3);
  await page.eval(`(history.back(), true)`);
  await page.jusqua(`location.pathname === "/x/films/categories" && !location.search && ${MONTREE} && Math.abs(scrollY - ${haut}) < 3`, "retour aux catégories, à la même hauteur");

  // La taille choisie dans la Bibliothèque est suivie ; une liste reste une grille.
  for (const [choisie, vue] of [["grande", "grande"], ["liste", "normale"], ["normale", "normale"]]) {
    await page.eval(`fetch("/x/films/bibliotheque?taille=${choisie}&garder=1").then((r) => r.ok)`);
    await page.aller(`${base}/x/films/categories?genre=Drame`);
    page.verifier((await page.eval(`document.querySelector("#films").dataset.taille`)) === vue, `affiches : ${choisie} donne ${vue}`);
  }
  page.verifier(await page.eval(`document.querySelector("#films .mosaune-carte-titre").textContent === "Essai 002"`), "par titre");

  // Tous les pays : ordre et recherche.
  await page.aller(`${base}/x/films/categories`);
  await page.cliquer(`document.querySelector("#tous-pays")`);
  await page.jusqua(`document.querySelectorAll("#categories > li").length === 10 && ${MONTREE}`, "tous les pays");
  await page.cliquer(`[...document.querySelectorAll("#ordre a")].find((a) => a.textContent === "De A à Z")`);
  await page.jusqua(`document.querySelector("#categories li")?.textContent.includes("Allemagne") && ${MONTREE}`, "de A à Z");
  await page.eval(`(document.querySelector("#q").value = "etats", document.querySelector("#chercher button").click(), true)`);
  await page.jusqua(`document.querySelectorAll("#categories > li").length === 1 && document.querySelector("#nombre").textContent === "1 sur 10" && ${MONTREE}`, "recherche sans accent");
  await page.cliquer(lien("categories", "États-Unis"));
  await categorie("États-Unis", 3);

  // Au clavier : la carte se voit et s’ouvre.
  await page.aller(`${base}/x/films/categories`);
  await page.eval(`(${lien("categories-genre", "Drame")}.focus(), true)`);
  await page.touche("Enter");
  await categorie("Drame", 39);
  // Acteurs, réalisateurs et studios restent des filtres de la Bibliothèque.
  await page.aller(`${base}/x/films/bibliotheque`);
  page.verifier(await page.eval(`["acteur", "realisateur", "studio"].every((n) => document.querySelector("#filtre-" + n))`), "Bibliothèque : filtres gardés");

  for (const [largeur, hauteur] of [[390, 844], [320, 640]]) {
    await ecran(largeur, hauteur);
    for (const [chemin, nom] of [["categories", "critères"], ["categories?genre=Drame", "genre"], ["categories?par=pays", "pays"]]) {
      await page.aller(`${base}/x/films/${chemin}`);
      await deborde(`${largeur} px, ${nom}`);
      await page.jusqua(`(() => { const a = document.querySelector('[data-mosaune-pages] a[aria-current="page"]'), l = a.getBoundingClientRect(); return a.textContent === "Catégories" && l.left >= 0 && l.right <= innerWidth; })()`, `${largeur} px, ${nom} : l’onglet en cours se voit`);
      await capture(`${nom}-${largeur}`);
    }
  }
  await ecran(1280, 1100);
  await page.envoyer("Emulation.setScriptExecutionDisabled", { value: true });
  await page.envoyer("Page.navigate", { url: `${base}/x/films/categories?pays=FR` });
  await page.jusqua(`document.readyState === "complete" && ${NOMBRE} === 120`, "sans script : catégorie");
  await page.cliquer(`document.querySelector(".mosaune-suite a")`);
  await page.jusqua(`document.readyState === "complete" && ${NOMBRE} === 130`, "sans script : la suite");
  await page.envoyer("Emulation.setScriptExecutionDisabled", { value: false });
  page.verifier(erreurs.length === 0, "aucune erreur de script", erreurs);
  console.log("Catégories : réussi.");
} finally {
  await fermer();
  await arreter();
  rmSync(dossier, { recursive: true, force: true, maxRetries: 5, retryDelay: 200 });
}
