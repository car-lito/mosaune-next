// Filmographie d’une personne, dans un vrai navigateur : le vrai programme et
// l’extension TMDB, sans clé, sur des fiches synthétiques déjà enregistrées.
// Rien ne peut donc être demandé à TMDB. Ordre, filtres, longueur, dates
// inconnues, films à venir, année personnalisée, retour depuis une fiche.
//
//   node tests/navigateur/filmographie.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";

const dossier = mkdtempSync(join(tmpdir(), "mosaune-filmographie-"));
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
// Cinq films possédés ; la personne 900 a 130 films, dont ceux-là.
const POSSEDES = [2001, 2004, 2007, 2010, 2013];
for (const an of POSSEDES) {
  const nom = `Possede ${an} (${an})`;
  mkdirSync(join(media, nom), { recursive: true });
  writeFileSync(join(media, nom, `${nom}.mp4`), "essai");
}
for (const d of ["fiches", "personnes", "affiches"]) mkdirSync(join(tmdb, d), { recursive: true });
ecrire(join(donnees, "extensions.json"), { format: 1, installed: ["lecteur", "films", "tmdb"].map((id) => ({ id, installed: maintenant })) });

let fermer = async () => {};
try {
  await lancer();
  const index = join(donnees, "extensions", "films", "index.json");
  let films = [];
  for (let i = 0; i < 200 && films.length < POSSEDES.length; i++) {
    await attendre(50);
    try {
      films = JSON.parse(readFileSync(index)).films;
    } catch {}
  }
  await arreter();
  const etats = {};
  films.forEach((f) => {
    const id = 10000 + f.year;
    etats[`films/${f.id}`] = { id, title: f.title, year: f.year, checked: maintenant, revision: 0 };
    // La personne n’est créditée que dans la fiche du premier : au-delà des
    // premiers noms pour les autres.
    const cast = f.year === 2001 ? [{ id: 900, name: "Sacha Longue", character: "Rôle local" }] : [{ id: 901, name: "Autre", character: "" }];
    ecrire(join(tmdb, "fiches", `m${id}.json`), { format: 6, fetched: maintenant, details: { id, title: f.title, release_date: `${f.year}-05-05`, credits: { cast, crew: [] } } });
  });
  const custom = films.find((f) => f.year === 2013);
  ecrire(join(donnees, "extensions", "films", "personnalisation.json"), { format: 1, films: { [custom.id]: { title: "Titre choisi", sortTitle: "Titre choisi", year: 1950, revision: 1 } } });
  etats[`films/${custom.id}`] = { id: 12013, checked: maintenant, manual: true, revision: 1 };
  ecrire(join(tmdb, "films.json"), { format: 1, films: etats });
  const credits = POSSEDES.map((an) => ({ id: 10000 + an, title: `Possede ${an}`, date: `${an}-05-05`, cast: true, characters: ["Rôle"] }));
  for (let i = 0; i < 122; i++) credits.push({ id: 20000 + i, title: `Film ${String(i).padStart(3, "0")}`, date: `${1960 + (i % 61)}-0${1 + (i % 9)}-15`, poster: `/affiche-${i}.jpg`, ...(i % 4 ? { cast: true, characters: ["Un", "Deux"] } : { jobs: ["Réalisation"] }) });
  // Affiches déjà enregistrées : le serveur n’a rien à télécharger. Une est
  // illisible.
  const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  for (let i = 0; i < 122; i++) writeFileSync(join(tmdb, "affiches", `w92-affiche-${i}.jpg`), i === 60 ? "illisible" : PIXEL);
  credits.push({ id: 30000, title: "Demain", date: "2199-04-01", cast: true }, { id: 30001, title: "Sans date A", cast: true }, { id: 30002, title: "Sans date B", jobs: ["Réalisation"] });
  const personne = (id, name, liste) => ecrire(join(tmdb, "personnes", `p${id}.json`), { format: 3, fetched: maintenant, person: { id, name, biography: "Biographie d’essai.", images: { profiles: [] }, mosaune_films: liste, mosaune_films_total: liste.length } });
  personne(900, "Sacha Longue", credits);
  personne(901, "Autre", [{ id: 12004, title: "Possede 2004", date: "2004-05-05", cast: true }]);
  await lancer();

  const ouvert = await ouvrir("Filmographie", process.argv[2]);
  fermer = ouvert.fermer;
  const { page } = ouvert;
  await page.envoyer("Emulation.setDeviceMetricsOverride", { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  const demandes = [];
  page.ws.addEventListener("message", (ev) => {
    const m = JSON.parse(ev.data);
    if (m.method === "Network.requestWillBeSent") demandes.push(m.params.request.url);
  });
  await page.envoyer("Network.enable");

  const PRETE = `!document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]") && !!document.querySelector("[data-tmdb-filmographie]")`;
  const LIGNES = `[...document.querySelectorAll(".mosaune-chronologie > li:not([hidden])")]`;
  const titres = () => page.eval(`${LIGNES}.map((l) => l.querySelector(".mosaune-chronologie-titre").firstChild.textContent)`);
  const dates = () => page.eval(`${LIGNES}.map((l) => l.dataset.date)`);
  const compte = () => page.eval(`document.querySelector("[data-tmdb-compte]").textContent`);
  const SEL = (n) => `document.querySelector("[data-tmdb-${n}]")`;
  const PLUS = `document.querySelector("[data-tmdb-plus] button")`;
  const croissant = (d) => d.every((x, i) => i === 0 || d[i - 1] <= x);

  await page.aller(`${base}/x/films/personne/900`);
  await page.jusqua(PRETE, "personne : page montrée");
  page.verifier((await compte()) === "130 films", "tous les films sont comptés, chacun une fois", await compte());
  page.verifier((await page.eval(`document.querySelectorAll("#personne-films > li").length`)) === 5, "bibliothèque : les films où elle est loin dans la distribution y sont aussi");
  page.verifier(await page.eval(`!!document.querySelector("#personne-films").closest(".mosaune-rangee-cadre") && document.querySelector('[data-tmdb-personne-cible="compte"]').textContent === "5 films dans la bibliothèque"`), "bibliothèque : carrousel du noyau et nombre à jour");
  let d = await dates();
  page.verifier(d.length === 20 && croissant([...d].reverse()), "20 lignes, les plus récentes d’abord", d);
  page.verifier((await page.eval(`${LIGNES}[0].textContent`)).includes("À venir · 1er avril 2199"), "un film à venir est annoncé");
  const repetees = await page.eval(`${LIGNES}.every((l, i, t) => l.hasAttribute("data-repete") === (i > 0 && t[i - 1].dataset.date.slice(0, 4) === l.dataset.date.slice(0, 4)))`);
  page.verifier(repetees, "l’année n’est écrite qu’une fois");
  await attendre(500);
  page.verifier(demandes.filter((u) => u.includes("/affiche/w92/")).length < 60, "les affiches non montrées ne sont pas demandées", demandes.filter((u) => u.includes("/affiche/w92/")).length);

  page.verifier(await page.eval(`(() => { const [a, b] = ${LIGNES}.slice(1, 3).map((l) => l.querySelector(".mosaune-jaquette")); return !a.querySelector("img") && b.querySelector("img").naturalWidth > 0; })()`), "une affiche illisible laisse la jaquette du thème, sans image cassée");

  // Ordre et filtres : aucune demande, sinon des affiches qui deviennent visibles.
  demandes.length = 0;
  await page.cliquer(SEL("tri"));
  d = await dates();
  page.verifier(croissant(d) && d[0].startsWith("1950") && (await titres())[0] === "Titre choisi", "plus anciens d’abord ; l’année et le titre choisis priment", d);
  await page.cliquer(PLUS);
  await page.cliquer(PLUS);
  await page.cliquer(PLUS);
  let t = await titres();
  page.verifier(t.length === 130 && t.slice(-2).join() === "Sans date A,Sans date B", "dates inconnues à la fin, plus anciens d’abord", t.slice(-3));
  page.verifier(await page.eval(`document.querySelector("[data-tmdb-plus]").hidden`), "plus rien à afficher : pas de bouton");
  await page.cliquer(SEL("tri"));
  t = await titres();
  page.verifier(t[0] === "Demain" && t.slice(-2).join() === "Sans date A,Sans date B", "dates inconnues à la fin, plus récents d’abord", t.slice(-3));
  await page.cliquer(SEL("presents"));
  page.verifier((await compte()) === "5 sur 130 films" && (await titres()).length === 5 && (await page.eval(`${LIGNES}.every((l) => l.querySelector("a").getAttribute("href").startsWith("/x/films/fiche/"))`)), "dans ma bibliothèque : ses films seuls, vers leur fiche", await compte());
  const choisir = async (valeur) => {
    await page.eval(`(() => { const s = ${SEL("fonction")}; s.value = ${JSON.stringify(valeur)}; s.dispatchEvent(new Event("change", { bubbles: true })); })()`);
  };
  await choisir("Réalisation");
  page.verifier((await titres()).length === 0 && (await page.eval(`!document.querySelector("[data-tmdb-aucun]").hidden`)), "deux filtres sans film commun : c’est dit");
  await page.cliquer(SEL("presents"));
  page.verifier((await compte()) === "32 sur 130 films", "réalisation : ses films seuls", await compte());
  const autres = demandes.filter((u) => !u.includes("/x/tmdb/affiche/"));
  page.verifier(autres.length === 0, "ordre, filtres et longueur : aucune demande", autres);

  // Le menu déroulant du noyau suit et fonctionne.
  page.verifier((await page.eval(`${SEL("fonction")}.nextElementSibling.textContent`)).includes("Réalisation"), "le menu déroulant du noyau montre le choix");
  await choisir("");

  // Retour depuis une fiche, après avoir prolongé et trié.
  await page.aller(`${base}/x/films/`);
  await page.eval(`(() => { const a = document.createElement("a"); a.href = "/x/films/personne/900"; a.id = "vers"; document.querySelector("main").prepend(a); a.click(); })()`);
  await page.jusqua(`location.pathname.endsWith("/900") && ${PRETE}`, "personne : ouverte sur place");
  page.verifier((await titres()).length === 20 && (await titres())[0] === "Demain", "une nouvelle visite reprend les réglages de départ");
  await page.cliquer(SEL("tri"));
  await page.cliquer(PLUS);
  await page.cliquer(PLUS);
  await choisir("Interprétation");
  const avant = await titres();
  await page.eval(`${LIGNES}[60].scrollIntoView({ block: "center" })`);
  await attendre(400);
  const y = await page.eval("scrollY");
  const MEME = `${PRETE} && location.pathname.endsWith("/900")`;
  const retrouve = async (quoi) => {
    await page.jusqua(MEME, `${quoi} : personne montrée`);
    await page.jusqua(`Math.abs(scrollY - ${y}) < 3`, `${quoi} : position`, 4000, "scrollY");
    const apres = await titres();
    page.verifier(apres.length === 80 && apres.join() === avant.join(), `${quoi} : ordre, filtre, longueur et position retrouvés`, apres.length);
  };
  const LOCAL = `document.querySelector('.mosaune-chronologie > li[data-present]:not([hidden]) a')`;
  await page.eval(`${LOCAL}.click()`);
  await page.jusqua(`location.pathname.startsWith("/x/films/fiche/") && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`, "fiche d’un film possédé ouverte");
  await page.eval("history.back()");
  await retrouve("retour d’une fiche");
  await page.eval(`${LIGNES}[60].querySelector("a").click()`);
  await page.jusqua(`location.pathname.startsWith("/x/films/externe/") && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`, "fiche d’un film absent ouverte");
  await page.eval("history.back()");
  await retrouve("retour d’un film absent");
  // Page entière rechargée, puis une autre personne : rien ne se mélange.
  await page.envoyer("Page.reload");
  await attendre(300);
  await page.jusqua(MEME, "rechargée : personne montrée");
  page.verifier((await titres()).join() === avant.join(), "rechargée : réglages gardés");
  await page.eval(`(() => { const a = document.createElement("a"); a.href = "/x/films/personne/901"; document.querySelector("main").prepend(a); a.click(); })()`);
  await page.jusqua(`location.pathname.endsWith("/901") && ${PRETE}`, "autre personne");
  page.verifier(await page.eval(`document.querySelector("[data-tmdb-compte]").textContent !== "130 films" && !${SEL("fonction")} && !${SEL("presents")}`), "peu de films, tous possédés : pas de filtre inutile");

  // Largeur réduite : rien ne déborde.
  await page.envoyer("Emulation.setDeviceMetricsOverride", { width: 400, height: 800, deviceScaleFactor: 1, mobile: false });
  await page.aller(`${base}/x/films/personne/900`);
  await page.jusqua(PRETE, "écran étroit : page montrée");
  page.verifier(await page.eval(`document.documentElement.scrollWidth <= innerWidth && ${LIGNES}.every((l) => l.scrollWidth <= l.clientWidth + 1)`), "écran étroit : rien ne déborde");
  if (process.env.CAPTURES) {
    for (const [w, h] of [[1280, 1300], [400, 1500]]) {
      await page.envoyer("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile: false });
      await page.eval(`document.querySelector("#personne-bibliotheque").scrollIntoView()`);
      await attendre(500);
      writeFileSync(join(process.env.CAPTURES, `lot1-${w}.png`), Buffer.from((await page.envoyer("Page.captureScreenshot")).data, "base64"));
    }
  }
  console.log("Filmographie : réussi.");
} finally {
  await fermer();
  await arreter();
  rmSync(dossier, { recursive: true, force: true });
}
