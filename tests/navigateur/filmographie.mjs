// Filmographie d’une personne, dans un vrai navigateur : le vrai programme et
// l’extension TMDB, sans clé, sur des fiches synthétiques déjà enregistrées.
// Rien ne peut donc être demandé à TMDB. Ordre, filtres, longueur, dates
// inconnues, films à venir, année personnalisée, retour depuis une fiche ;
// « Films connus » : ordre, coche, affiches absentes hors ligne.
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
  // Affiches des films connus déjà enregistrées : le serveur n’a rien à
  // télécharger. Une est illisible.
  const PIXEL = Buffer.from("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==", "base64");
  for (let i = 0; i < 122; i++) writeFileSync(join(tmdb, "affiches", `w342-affiche-${i}.jpg`), i === 60 ? "illisible" : PIXEL);
  credits.push({ id: 30000, title: "Demain", date: "2199-04-01", cast: true }, { id: 30001, title: "Sans date A", cast: true }, { id: 30002, title: "Sans date B", jobs: ["Réalisation"] });
  const CONNUS = [30000, ...Array.from({ length: 19 }, (_, i) => 20050 + i)]; // le 20060 est illisible
  const personne = (id, name, liste) => ecrire(join(tmdb, "personnes", `p${id}.json`), { format: 3, fetched: maintenant, person: { id, name, biography: "Biographie d’essai.", images: { profiles: [] }, mosaune_films: liste, mosaune_films_total: liste.length, mosaune_known: CONNUS.filter((k) => liste.some((f) => f.id === k)) } });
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
  const LIGNES = `[...document.querySelectorAll(".mosaune-chronologie li[data-date]:not([hidden])")]`;
  const ANNEES = `[...document.querySelectorAll(".mosaune-chronologie > li:not([hidden])")]`;
  const CARTES = `[...document.querySelectorAll("#personne-films > li")]`;
  const titres = () => page.eval(`${LIGNES}.map((l) => l.querySelector(".mosaune-chronologie-titre").firstChild.textContent.trim())`);
  const dates = () => page.eval(`${LIGNES}.map((l) => l.dataset.date)`);
  const compte = () => page.eval(`document.querySelector("[data-tmdb-compte]").textContent`);
  const SEL = (n) => `document.querySelector("[data-tmdb-${n}]")`;
  const PLUS = `document.querySelector("[data-tmdb-plus] button")`;
  const croissant = (d) => d.every((x, i) => i === 0 || d[i - 1] <= x);

  await page.aller(`${base}/x/films/personne/900`);
  await page.jusqua(PRETE, "personne : page montrée");
  page.verifier((await compte()) === "130 films", "tous les films sont comptés, chacun une fois", await compte());
  const cartes = await page.eval(`${CARTES}.map((l) => [l.querySelector(".mosaune-carte-titre").textContent.trim(), !!l.querySelector('.mosaune-carte-titre > .mosaune-present[role="img"][aria-label="Dans la bibliothèque"]'), l.querySelector("a").getAttribute("href")])`);
  page.verifier(cartes.length === 20 && cartes.slice(0, 5).every((c) => c[1] && c[2].startsWith("/x/films/fiche/")) && cartes.slice(5).every((c) => !c[1] && c[2].startsWith("/x/films/externe/")), "films connus : ceux du serveur d’abord, cochés, puis les autres, 20 en tout", cartes);
  page.verifier(new Set(cartes.map((c) => c[2])).size === 20 && cartes[5][0] === "Demain", "films connus : aucun doublon, dans l’ordre reçu", cartes[5]);
  page.verifier(await page.eval(`document.querySelector("#personne-bibliotheque").textContent === "Films connus" && !document.querySelector("main").innerText.includes("Dans la bibliothèque")`), "la mention « Dans la bibliothèque » n’est plus répétée");
  page.verifier(await page.eval(`!!document.querySelector("#personne-films").closest(".mosaune-rangee-cadre") && document.querySelector('[data-tmdb-personne-cible="compte"]').textContent === "5 films dans la bibliothèque"`), "bibliothèque : carrousel du noyau et nombre à jour");
  let d = await dates();
  page.verifier(d.length === 30 && croissant([...d].reverse()), "30 lignes, les plus récentes d’abord", d);
  page.verifier((await page.eval(`${LIGNES}[0].textContent`)).includes("À venir · 1er avril 2199"), "un film à venir est annoncé");
  const rangees = () => page.eval(`(() => { const a = ${ANNEES}; const noms = a.map((g) => g.firstElementChild.textContent); return new Set(noms).size === noms.length && a.every((g) => { const l = [...g.querySelectorAll("li:not([hidden])")]; return l.length > 0 && l.every((x) => (x.dataset.date.slice(0, 4) || "—Date inconnue") === g.firstElementChild.textContent); }); })()`);
  page.verifier(await rangees(), "chaque année est écrite une fois, au-dessus de ses films");
  page.verifier(await page.eval(`${LIGNES}.every((l) => l.hasAttribute("data-present") === !!l.querySelector(".mosaune-chronologie-titre > .mosaune-present")) && !document.querySelector(".mosaune-chronologie img")`), "liste sans affiche ; coche près du titre des films du serveur");
  await attendre(500);
  page.verifier(!demandes.some((u) => u.includes("/affiche/w92/")) && demandes.filter((u) => u.includes("/affiche/w342/")).length <= 19, "au plus une affiche par carte, aucune pour la liste", demandes.filter((u) => u.includes("/affiche/")).length);
  await page.eval(`${CARTES}.at(-1).scrollIntoView({ inline: "end", block: "nearest", behavior: "instant" })`);
  await page.jusqua(`${CARTES}[16].querySelector(".mosaune-jaquette > span")?.textContent === "Film 060"`, "affiche illisible : le titre reste sur la jaquette");
  page.verifier(await page.eval(`${CARTES}.every((l) => !l.querySelector("img") || !l.querySelector("img").complete || l.querySelector("img").naturalWidth > 0)`), "aucune image cassée");
  page.verifier(await page.eval(`${SEL("filtrer")}.getAttribute("aria-expanded") === "false" && document.querySelector("#tmdb-filtres").hidden`), "filtres rangés derrière leur bouton");

  // Ordre et filtres : aucune demande.
  demandes.length = 0;
  await page.cliquer(SEL("tri"));
  d = await dates();
  page.verifier(croissant(d) && d[0].startsWith("1950") && (await titres())[0] === "Titre choisi", "plus anciens d’abord ; l’année et le titre choisis priment", d);
  page.verifier(await rangees(), "plus anciens d’abord : toujours rangés par année");
  await page.cliquer(PLUS);
  await page.cliquer(PLUS);
  await page.cliquer(PLUS);
  let t = await titres();
  page.verifier(t.length === 130 && t.slice(-2).join() === "Sans date A,Sans date B", "dates inconnues à la fin, plus anciens d’abord", t.slice(-3));
  page.verifier(await page.eval(`document.querySelector("[data-tmdb-plus]").hidden`), "plus rien à afficher : pas de bouton");
  await page.cliquer(SEL("tri"));
  t = await titres();
  page.verifier(t[0] === "Demain" && t.slice(-2).join() === "Sans date A,Sans date B", "dates inconnues à la fin, plus récents d’abord", t.slice(-3));
  await page.cliquer(SEL("filtrer"));
  await page.cliquer(SEL("presents"));
  page.verifier((await page.eval(`${SEL("filtrer")}.textContent`)) === "Filtrer (1)", "le bouton dit combien de filtres servent");
  page.verifier((await compte()) === "5 sur 130 films" && (await titres()).length === 5 && (await page.eval(`${LIGNES}.every((l) => l.querySelector("a").getAttribute("href").startsWith("/x/films/fiche/"))`)), "dans ma bibliothèque : ses films seuls, vers leur fiche", await compte());
  const choisir = async (valeur) => {
    await page.eval(`(() => { const s = ${SEL("fonction")}; s.value = ${JSON.stringify(valeur)}; s.dispatchEvent(new Event("change", { bubbles: true })); })()`);
  };
  await choisir("Réalisation");
  page.verifier((await titres()).length === 0 && (await page.eval(`!document.querySelector("[data-tmdb-aucun]").hidden`)), "deux filtres sans film commun : c’est dit");
  await page.cliquer(SEL("presents"));
  page.verifier((await compte()) === "32 sur 130 films", "réalisation : ses films seuls", await compte());
  // Sauf l’icône du menu déroulant, montré pour la première fois.
  const autres = demandes.filter((u) => !u.includes("/noyau/icones/"));
  page.verifier(autres.length === 0, "ordre, filtres et longueur : aucune demande", autres);

  // Le menu déroulant du noyau suit et fonctionne.
  page.verifier((await page.eval(`${SEL("fonction")}.nextElementSibling.textContent`)).includes("Réalisation"), "le menu déroulant du noyau montre le choix");
  await choisir("");

  // Retour depuis une fiche, après avoir prolongé et trié.
  await page.aller(`${base}/x/films/`);
  await page.eval(`(() => { const a = document.createElement("a"); a.href = "/x/films/personne/900"; a.id = "vers"; document.querySelector("main").prepend(a); a.click(); })()`);
  await page.jusqua(`location.pathname.endsWith("/900") && ${PRETE}`, "personne : ouverte sur place");
  page.verifier((await titres()).length === 30 && (await titres())[0] === "Demain", "une nouvelle visite reprend les réglages de départ");
  await page.cliquer(SEL("tri"));
  await page.cliquer(PLUS);
  await page.cliquer(SEL("filtrer"));
  await choisir("Interprétation");
  const avant = await titres();
  await page.eval(`${LIGNES}[45].scrollIntoView({ block: "center" })`);
  await attendre(400);
  const y = await page.eval("scrollY");
  const MEME = `${PRETE} && location.pathname.endsWith("/900")`;
  // Le carrousel est avancé jusqu’à des films absents du serveur.
  const RANGEE = `document.querySelector("#personne-films")`;
  await page.eval(`${RANGEE}.scrollTo({ left: 900, behavior: "instant" })`);
  await attendre(300);
  const x = await page.eval(`${RANGEE}.scrollLeft`);
  page.verifier(x > 500, "films connus : le carrousel défile", x);
  const retrouve = async (quoi) => {
    await page.jusqua(MEME, `${quoi} : personne montrée`);
    await page.jusqua(`Math.abs(scrollY - ${y}) < 3`, `${quoi} : position`, 4000, "scrollY");
    await page.jusqua(`Math.abs(${RANGEE}.scrollLeft - ${x}) < 3`, `${quoi} : carrousel`, 4000, `${RANGEE}.scrollLeft`);
    const apres = await titres();
    page.verifier(apres.length === 60 && apres.join() === avant.join(), `${quoi} : ordre, filtre, longueur et position retrouvés`, apres.length);
    page.verifier(await page.eval(`!document.querySelector("#tmdb-filtres").hidden`), `${quoi} : le filtre en cours se voit`);
  };
  const LOCAL = `document.querySelector('.mosaune-chronologie li[data-present]:not([hidden]) a')`;
  await page.eval(`${LOCAL}.click()`);
  await page.jusqua(`location.pathname.startsWith("/x/films/fiche/") && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`, "fiche d’un film possédé ouverte");
  await page.eval("history.back()");
  await retrouve("retour d’une fiche");
  await page.eval(`${LIGNES}[45].querySelector("a").click()`);
  await page.jusqua(`location.pathname.startsWith("/x/films/externe/") && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`, "fiche d’un film absent ouverte");
  await page.eval("history.back()");
  await retrouve("retour d’un film absent");
  // Page entière rechargée, puis une autre personne : rien ne se mélange.
  await page.envoyer("Page.reload");
  await attendre(300);
  await page.jusqua(MEME, "rechargée : personne montrée");
  page.verifier((await titres()).join() === avant.join() && (await page.eval(`!document.querySelector("#tmdb-filtres").hidden && ${SEL("filtrer")}.textContent === "Filtrer (1)"`)), "rechargée : réglages gardés, filtre en vue");
  await page.eval(`(() => { const a = document.createElement("a"); a.href = "/x/films/personne/901"; document.querySelector("main").prepend(a); a.click(); })()`);
  await page.jusqua(`location.pathname.endsWith("/901") && ${PRETE}`, "autre personne");
  page.verifier(await page.eval(`document.querySelector("[data-tmdb-compte]").textContent !== "130 films" && !${SEL("filtrer")} && !${SEL("fonction")} && !${SEL("presents")}`), "peu de films, tous possédés : pas de filtre inutile");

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
      writeFileSync(join(process.env.CAPTURES, `personne-${w}.png`), Buffer.from((await page.envoyer("Page.captureScreenshot")).data, "base64"));
    }
  }
  console.log("Filmographie : réussi.");
} finally {
  await fermer();
  await arreter();
  rmSync(dossier, { recursive: true, force: true });
}
