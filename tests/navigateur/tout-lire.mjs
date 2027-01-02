// « Tout lire » d’une collection, dans un vrai navigateur : le vrai programme,
// Films, lecteur et TMDB sans clé, sur des films synthétiques. Collection
// automatique et manuelle : ordre, navigation, bandeau, plein écran,
// modification, suppression et disparition après l’affichage de la page.
//
//   node tests/navigateur/tout-lire.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { copyFileSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";

const dossier = mkdtempSync(join(tmpdir(), "mosaune-tout-lire-"));
const [media, donnees] = [join(dossier, "media"), join(dossier, "donnees")];
const binaire = join(dossier, process.platform === "win32" ? "mosaune.exe" : "mosaune");
const go = (...args) => spawnSync("go", args, { stdio: "inherit", env: { ...process.env, CGO_ENABLED: "0" } }).status === 0 || process.exit(1);
go("build", "-o", binaire, "./cmd/mosaune");
const video = join(dossier, "essai.mp4");
go("run", "./scripts/mp4-essai", video, "20");

// titre, année, identifiant TMDB (0 : pas encore associé)
const FILMS = [["Cap premier", 2003, 11], ["Cap second", 2006, 12], ["Cap perdu", 2009, 0], ["Cap dernier", 2013, 14], ["Ailleurs", 2020, 0]];
const chemin = ([titre, an]) => `${titre} (${an})/${titre} (${an}).mp4`;
const id = (nom) => createHash("sha256").update(chemin(FILMS.find(([t]) => t === nom))).digest("hex").slice(0, 16);
const maintenant = new Date().toISOString();
const ecrire = (fichier, valeur) => writeFileSync(fichier, JSON.stringify(valeur));
const [tmdb, films] = ["tmdb", "films"].map((e) => join(donnees, "extensions", e));
for (const d of [join(tmdb, "fiches"), join(tmdb, "collections"), join(films, "collections")]) mkdirSync(d, { recursive: true });
ecrire(join(donnees, "extensions.json"), { format: 1, installed: ["lecteur", "films", "tmdb"].map((e) => ({ id: e, installed: maintenant })) });
const etats = {};
for (const f of FILMS) {
  const [title, year, n] = f;
  mkdirSync(join(media, `${title} (${year})`), { recursive: true });
  copyFileSync(video, join(media, chemin(f)));
  if (!n) continue;
  etats[`films/${id(title)}`] = { id: n, title, year, checked: maintenant, revision: 0 };
  ecrire(join(tmdb, "fiches", `m${n}.json`), { format: 6, fetched: maintenant, details: { id: n, title, release_date: `${year}-05-05`, overview: "Résumé fictif.", credits: { cast: [], crew: [] }, belongs_to_collection: { id: 501, name: "Les Caps" } } });
}
ecrire(join(tmdb, "films.json"), { format: 1, films: etats });
const fiche = (n, title, release_date) => ({ id: n, title, release_date });
ecrire(join(tmdb, "collections", "c501.json"), { format: 1, fetched: maintenant, id: 501, title: "Les Caps", complete: true, films: [
  fiche(17, "Cap futur", "2199-04-01"), fiche(14, "Cap dernier", "2013-05-05"), fiche(13, "Cap perdu", "2009-05-05"), fiche(15, "Cap manquant", "2007-05-05"), fiche(12, "Cap second", "2006-05-05"), fiche(11, "Cap premier", "2003-05-05")] });
const [MIENNE, VIDE] = ["0123456789abcdef", "fedcba9876543210"];
const membres = (...noms) => noms.map((n) => ({ id: id(n), title: n, year: FILMS.find(([t]) => t === n)[1] }));
const collection = (title, liste) => ({ format: 1, title, byDate: false, films: liste, poster: {}, backdrop: {}, revision: 1 });
ecrire(join(films, "collections", `${MIENNE}.json`), collection("Ma soirée", membres("Ailleurs", "Cap dernier", "Cap premier")));
ecrire(join(films, "collections", `${VIDE}.json`), collection("Rien ici", [{ id: "00000000000000aa", title: "Film parti", year: 1999 }]));

const port = await new Promise((r) => {
  const s = createServer().listen(0, "127.0.0.1", () => {
    const p = s.address().port;
    s.close(() => r(p));
  });
});
const base = `http://127.0.0.1:${port}`;
const serveur = spawn(binaire, ["-addr", `127.0.0.1:${port}`, "-data", donnees, "-media", media], { stdio: "ignore" });

let fermer = async () => {};
try {
  const SAGA = "/x/films/collections/auto/tmdb:501", PAGE = `/x/films/collections/${MIENNE}`;
  // Les fiches sont lues en arrière-plan, peu après le démarrage.
  let pret = false;
  for (let i = 0; i < 200 && !pret; i++) {
    await attendre(50);
    pret = await fetch(base + SAGA).then((r) => r.text(), () => "").then((t) => t.includes("3 films sur 5"));
  }
  // Un autre appareil modifie la collection.
  let revision = 1;
  const modifier = async (action, champs) => {
    const r = await fetch(`${base}${PAGE}/${action}`, { method: "POST", redirect: "manual", body: new URLSearchParams({ revision, ...champs }) });
    if (r.status !== 303) throw new Error(`${action} : ${r.status} ${await r.text()}`);
    revision++;
  };

  const ouvert = await ouvrir("Tout lire", process.argv[2]);
  fermer = ouvert.fermer;
  const { page } = ouvert;
  const ecran = (width, height) => page.envoyer("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
  await ecran(1280, 800);
  await page.envoyer("Runtime.enable");
  await page.envoyer("Network.enable");
  await page.envoyer("Browser.setPermission", { permission: { name: "fullscreen", allowWithoutGesture: true }, setting: "granted", origin: base });
  const erreurs = [], demandes = [];
  page.ws.addEventListener("message", (ev) => {
    const { method, params } = JSON.parse(ev.data);
    if (method === "Runtime.exceptionThrown") erreurs.push(params.exceptionDetails.exception?.description || params.exceptionDetails.text);
    if (method === "Network.requestWillBeSent") demandes.push(new URL(params.request.url).pathname);
  });
  const capture = async (nom) => {
    if (!process.env.CAPTURES) return;
    await attendre(400);
    writeFileSync(join(process.env.CAPTURES, `${nom}.png`), Buffer.from((await page.envoyer("Page.captureScreenshot")).data, "base64"));
  };
  const L = `document.querySelector("mosaune-lecteur")`, V = `${L}.video`;
  const o = (sel) => `${L}.shadowRoot.querySelector(${JSON.stringify(sel)})`;
  const commande = (c) => page.cliquer(o(`[data-commande="${c}"]`), { cache: true });
  const TOUT = `document.querySelector("main:not([inert]) #tout-lire")`;
  const joue = async (nom, rang, quoi) => {
    await page.jusqua(`${V}?.getAttribute("src")?.endsWith("${id(nom)}") && ${o(".titre")}.textContent.startsWith(${JSON.stringify(nom + rang)})`, quoi, 10000, `${o(".titre")}?.textContent`);
    await page.jusqua(`!${V}.paused && ${V}.currentTime > 0`, `${quoi} : en lecture`);
  };
  const finir = () => page.jusqua(`${V}.readyState > 0 && (${V}.currentTime = ${V}.duration - 0.4, true)`, "près de la fin");
  const mode = (m) => page.jusqua(`${L}?.mode === "${m}"`, `mode ${m}`);
  const aller = async (ou) => {
    await page.eval(`(() => { const a = document.createElement("a"); a.href = "${ou}"; document.querySelector("main").append(a); a.click(); return true; })()`);
    await page.jusqua(`location.pathname === "${ou}" && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`, `page ${ou}`);
  };
  const libelle = (texte, quoi) => page.jusqua(`${TOUT}?.textContent === "${texte}"`, quoi, 10000, `${TOUT}?.textContent`);
  const listes = () => demandes.filter((d) => d.endsWith("/file")).length;
  const PLACES = `[...${L}.shadowRoot.querySelectorAll(".element-file")].map((e) => e.textContent).join("|")`;

  // ——— Collection automatique ———
  await page.aller(base + SAGA);
  await page.jusqua(`!!customElements.get("mosaune-lecteur")`, "lecteur prêt");
  await page.eval(`(window.__doc = 1, true)`);
  await libelle("Tout lire", "bouton de la saga");
  page.verifier(listes() === 0 && !demandes.some((d) => /file\.js|enchainement/.test(d)), "rien n’est demandé avant le clic");
  await capture("saga-1280");
  await page.cliquer(TOUT);
  await joue("Cap premier", " (2003)", "premier film de la saga");
  await commande("file");
  const places = await page.eval(PLACES);
  const noms = ["Cap premier", "Cap second", "Cap dernier"];
  page.verifier(places.split("|").length === 3 && noms.every((n, i) => places.split("|")[i].includes(n)), "ordre de sortie ; ni absent, ni à venir, ni à vérifier", places);
  await commande("file");

  // Plein écran gardé au passage du film suivant.
  await commande("plein-ecran");
  await page.jusqua(`!!document.fullscreenElement`, "plein écran");
  await finir();
  await joue("Cap second", " (2006)", "film suivant après le décompte");
  page.verifier(await page.eval(`!!document.fullscreenElement`), "toujours en plein écran");
  await commande("plein-ecran");
  await page.jusqua(`!document.fullscreenElement`, "plein écran quitté");

  // Bandeau et navigation : même lecteur, même page du navigateur.
  await commande("reduire");
  await mode("bandeau");
  await libelle("Pause", "la saga montre Pause");
  await capture("saga-pause-1280");
  await page.cliquer(TOUT);
  await page.jusqua(`${V}.paused`, "Pause depuis la saga");
  await libelle("Reprendre", "la saga montre Reprendre");
  await page.cliquer(TOUT);
  await aller(PAGE);
  await libelle("Tout lire", "l’autre collection propose la sienne");
  page.verifier(await page.eval(`window.__doc === 1 && ${L}.mode === "bandeau" && !${V}.paused`), "navigation sans rechargement, lecture continue");
  await aller(SAGA);
  await libelle("Pause", "retour sur la saga : Pause");
  // Masquer les absents garde la même liste.
  await page.cliquer(`document.querySelector("main:not([inert]) #absents button")`);
  await page.jusqua(`document.querySelector("main:not([inert]) #absents button")?.textContent.startsWith("Afficher")`, "absents masqués");
  await libelle("Pause", "absents masqués : toujours Pause");
  page.verifier(listes() === 1, "une seule demande de liste jusqu’ici", listes());

  // ——— Collection manuelle, modifiée entre l’affichage et le clic ———
  await aller(PAGE);
  await libelle("Tout lire", "bouton de la collection manuelle");
  await capture("manuelle-1280");
  await modifier("deplacer", { deplacer: `${id("Cap premier")}:0` });
  await page.cliquer(TOUT);
  await joue("Cap premier", " (2003)", "l’ordre est celui du moment du clic");
  await commande("suivant");
  await joue("Ailleurs", " (2020)", "ordre choisi, pas celui des dates");
  await commande("reduire");
  await mode("bandeau");

  // Modifiée pendant la lecture : la file lancée ne change pas ; la page
  // propose la nouvelle liste.
  await modifier("retirer", { retirer: id("Cap dernier") });
  await modifier("ordre", { ordre: "date" });
  await aller(SAGA);
  await aller(PAGE);
  await libelle("Tout lire", "liste changée : Tout lire, pas Pause");
  page.verifier(await page.eval(`${V}.getAttribute("src").endsWith("${id("Ailleurs")}") && !${V}.paused`), "la file en cours continue");
  await commande("file");
  page.verifier((await page.eval(PLACES)).includes("Cap dernier"), "la file en cours est inchangée");
  await commande("file");
  await page.cliquer(TOUT);
  await joue("Cap premier", " (2003)", "nouvelle liste, par date");
  await commande("reduire");
  await mode("bandeau");
  await libelle("Pause", "nouvelle liste en lecture : Pause");

  // Fichier disparu sans nouvelle indexation : le suivant est lu.
  await commande("fermer");
  await libelle("Tout lire", "fermé : Tout lire");
  rmSync(join(media, chemin(FILMS[0])));
  await page.envoyer("Network.setCacheDisabled", { cacheDisabled: true }); // le navigateur l’a déjà lu
  await page.cliquer(TOUT);
  await joue("Ailleurs", " (2020)", "fichier disparu : film suivant");
  await commande("reduire");
  await mode("bandeau");

  // Supprimée depuis l’affichage : dit, et la lecture en place continue.
  await aller(SAGA);
  await page.cliquer(TOUT);
  await joue("Cap second", " (2006)", "saga, sans son premier film");
  await commande("reduire");
  await mode("bandeau");
  await aller(PAGE);
  await modifier("supprimer", {});
  await page.cliquer(TOUT);
  const AVIS = `[...document.querySelectorAll(".mosaune-notification-contenu")].map((n) => n.textContent).join("|")`;
  await page.jusqua(`${AVIS}.includes("plus disponible")`, "collection supprimée : c’est dit", 10000, AVIS);
  page.verifier(await page.eval(`${V}.getAttribute("src").endsWith("${id("Cap second")}") && !${V}.paused && !${TOUT}.hasAttribute("aria-busy")`), "la lecture en place continue");
  await capture("supprimee-1280");

  // Aucun film présent : pas de bouton.
  await aller(`/x/films/collections/${VIDE}`);
  page.verifier(await page.eval(`!${TOUT} && !!document.querySelector("#collection-films li")`), "aucun film présent : pas de bouton");

  // Petits écrans : le bouton et ses voisins tiennent.
  await aller(SAGA);
  for (const largeur of [390, 320]) {
    await ecran(largeur, 800);
    const r = await page.eval(`(() => { const b = ${TOUT}.getBoundingClientRect(); return { l: b.left, r: b.right, h: b.height, page: document.documentElement.scrollWidth }; })()`);
    page.verifier(r.l >= 0 && r.r <= largeur && r.h >= 40 && r.page <= largeur, `bouton à ${largeur} px`, r);
    await capture(`saga-${largeur}`);
  }
  page.verifier(erreurs.length === 0, "aucune erreur de script", erreurs);
} finally {
  await fermer();
  await new Promise((r) => (serveur.exitCode !== null ? r() : (serveur.once("exit", r), serveur.kill())));
  rmSync(dossier, { recursive: true, force: true });
}
