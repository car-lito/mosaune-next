// Collections créées par l’utilisateur, dans un vrai navigateur : le vrai
// programme avec Films seul, sans TMDB, sur des fichiers synthétiques.
// Création, ajout, ordre (souris, doigt, clavier, boutons), dates, images
// envoyées, film introuvable, fiche d’un film, suppression, sans script.
//
//   node tests/navigateur/collections-manuelles.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readdirSync, readFileSync, renameSync, rmSync, utimesSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { deflateSync } from "node:zlib";
import { attendre, ouvrir } from "./cdp.mjs";

const dossier = mkdtempSync(join(tmpdir(), "mosaune-manuelles-"));
const [media, donnees] = [join(dossier, "media"), join(dossier, "donnees")];
const binaire = join(dossier, process.platform === "win32" ? "mosaune.exe" : "mosaune");
if (spawnSync("go", ["build", "-o", binaire, "./cmd/mosaune"], { stdio: "inherit", env: { ...process.env, CGO_ENABLED: "0" } }).status !== 0) process.exit(1);
const port = await new Promise((r) => {
  const s = createServer().listen(0, "127.0.0.1", () => {
    const p = s.address().port;
    s.close(() => r(p));
  });
});
const base = `http://127.0.0.1:${port}`;

const FILMS = [["Brume", 2004], ["Corail", 2001], ["Dune noire", 2010], ["Écume", 1998], ["Falaise", 2015]];
for (let i = 1; i <= 19; i++) FILMS.push([`Titre ${String(i).padStart(2, "0")}`, 1950 + i]);
FILMS.forEach(([titre, an], i) => {
  const nom = `${titre} (${an})`;
  mkdirSync(join(media, nom), { recursive: true });
  const video = join(media, nom, `${nom}.mp4`);
  writeFileSync(video, "x".repeat(i + 1));
  utimesSync(video, 1.7e9 - i, 1.7e9 - i); // les premiers sont les plus récents
});
mkdirSync(donnees, { recursive: true });
writeFileSync(join(donnees, "extensions.json"), JSON.stringify({ format: 1, installed: [{ id: "films", installed: new Date().toISOString() }] }));

// Une vraie image PNG, d’une seule couleur.
function image(l, h, [r, v, b]) {
  const crc = (o) => {
    let c = ~0;
    for (const x of o) for (let k = ((c ^= x), 0); k < 8; k++) c = c & 1 ? (c >>> 1) ^ 0xedb88320 : c >>> 1;
    return ~c >>> 0;
  };
  const bloc = (type, corps) => {
    const o = Buffer.concat([Buffer.from(type), corps]);
    const [n, c] = [Buffer.alloc(4), Buffer.alloc(4)];
    n.writeUInt32BE(corps.length);
    c.writeUInt32BE(crc(o));
    return Buffer.concat([n, o, c]);
  };
  const tete = Buffer.alloc(13);
  tete.writeUInt32BE(l, 0);
  tete.writeUInt32BE(h, 4);
  tete.set([8, 2, 0, 0, 0], 8);
  const ligne = Buffer.concat([Buffer.from([0]), Buffer.concat(Array(l).fill(Buffer.from([r, v, b])))]);
  return Buffer.concat([Buffer.from("89504e470d0a1a0a", "hex"), bloc("IHDR", tete), bloc("IDAT", deflateSync(Buffer.concat(Array(h).fill(ligne)))), bloc("IEND", Buffer.alloc(0))]);
}
const [affiche, fond, faux] = [join(dossier, "mon affiche.png"), join(dossier, "fond.png"), join(dossier, "faux.jpg")];
writeFileSync(affiche, image(1000, 1500, [180, 60, 40]));
writeFileSync(fond, image(1600, 900, [40, 70, 120]));
writeFileSync(faux, "ceci n’est pas une image");

let serveur;
async function lancer() {
  serveur = spawn(binaire, ["-addr", `127.0.0.1:${port}`, "-data", donnees, "-media", media], { stdio: "ignore" });
  for (let i = 0; i < 200; i++) {
    if (await fetch(base).then((r) => r.ok, () => false)) return;
    await attendre(50);
  }
  throw new Error("le serveur ne démarre pas");
}
const arreter = () => new Promise((r) => (!serveur || serveur.exitCode !== null ? r() : (serveur.once("exit", r), serveur.kill())));

let fermer = async () => {};
try {
  await lancer();
  const ouvert = await ouvrir("Collections manuelles", process.argv[2]);
  fermer = ouvert.fermer;
  const { page } = ouvert;
  const ecran = (width, height) => page.envoyer("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
  const erreurs = [];
  page.ws.addEventListener("message", (ev) => {
    const m = JSON.parse(ev.data);
    if (m.method === "Runtime.exceptionThrown") erreurs.push(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text);
  });
  const capture = async (nom) => {
    if (!process.env.CAPTURES) return;
    await attendre(400);
    writeFileSync(join(process.env.CAPTURES, `${nom}.png`), Buffer.from((await page.envoyer("Page.captureScreenshot")).data, "base64"));
  };
  const MONTREE = `document.readyState === "complete" && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`;
  const lignes = () => page.eval(`[...document.querySelectorAll("#films-ordre > li")].map((l) => l.dataset.mosauneNom).join(",")`);
  const cartes = () => page.eval(`[...document.querySelectorAll("#collection-films .mosaune-carte-titre")].map((l) => l.textContent).join(",")`);
  let id = "";
  // Lu une fois les changements finis : sous Windows, un fichier ouvert ne peut
  // pas être remplacé. Pour les attendre, on demande au serveur.
  const garde = () => JSON.parse(readFileSync(join(donnees, "extensions", "films", "collections", `${id}.json`)));
  const garder = async (attendu, message) => {
    let vu;
    for (let i = 0; i < 100; i++) {
      vu = [...(await (await fetch(`${base}/x/films/collections/${id}/modifier`)).text()).matchAll(/data-mosaune-nom="([^"]*)"/g)].map((m) => m[1]).join(",");
      if (vu === attendu) break;
      await attendre(50);
    }
    page.verifier(vu === attendu, message, vu);
  };
  const fichier = async (champ, chemin) => {
    const { root } = await page.envoyer("DOM.getDocument");
    const { nodeId } = await page.envoyer("DOM.querySelector", { nodeId: root.nodeId, selector: champ });
    await page.envoyer("DOM.setFileInputFiles", { nodeId, files: [chemin] });
  };
  const poignee = (n) => `document.querySelectorAll("#films-ordre > li")[${n}].querySelector("[data-mosaune-poignee]")`;
  const centre = (e) => page.eval(`(() => { const b = ${e}.getBoundingClientRect(); return { x: b.left + b.width / 2, y: b.top + b.height / 2 }; })()`);
  const souris = (type, x, y) => page.envoyer("Input.dispatchMouseEvent", { type, x, y, button: "left", buttons: type === "mouseReleased" ? 0 : 1, clickCount: 1 });

  // Créer.
  await ecran(1280, 1000);
  await page.aller(`${base}/x/films/`);
  await page.eval(`(window.__doc = 1, true)`);
  await page.cliquer(`[...document.querySelectorAll("[data-mosaune-pages] a")].find((a) => a.textContent === "Collections")`);
  await page.jusqua(`location.pathname === "/x/films/collections" && ${MONTREE}`, "onglet Collections, sans saga ni TMDB");
  page.verifier(await page.eval(`!document.querySelector("#origines")`), "sans collection : pas de filtre inutile");
  await page.cliquer(`document.querySelector("#nouvelle")`);
  await page.jusqua(`document.activeElement?.id === "nouvelle-titre"`, "le titre attend la saisie");
  await page.saisir("Soirs de pluie");
  await page.touche("Enter");
  await page.jusqua(`location.pathname.endsWith("/modifier") && document.querySelector("#titre")?.value === "Soirs de pluie" && ${MONTREE}`, "créée, page de modification");
  id = await page.eval(`location.pathname.split("/")[4]`);
  const PAGE = `/x/films/collections/${id}`;
  page.verifier(await page.eval(`window.__doc === 1 && getComputedStyle(document.querySelector("#films-ordre")).display === "none" && document.querySelector(".mosaune-ordre-vide").getClientRects().length > 0`), "vide, et c’est dit, sans recharger");

  // Ajouter.
  await page.cliquer(`document.querySelector(".mosaune-section-tete a[href='ajouter']")`);
  await page.jusqua(`location.pathname === "${PAGE}/ajouter" && document.querySelectorAll("#films-proposes li").length === 24 && ${MONTREE}`, "derniers ajouts proposés");
  await page.eval(`(document.querySelector("#q").focus(), true)`);
  await page.saisir("ecume");
  await page.touche("Enter");
  await page.jusqua(`location.search.includes("q=ecume") && document.querySelectorAll("#films-proposes li").length === 1 && ${MONTREE}`, "recherche sans accent");
  await page.cliquer(`document.querySelector("#films-proposes label")`);
  await page.cliquer(`document.querySelector(".mosaune-pied-fixe button")`);
  await page.jusqua(`document.querySelector("#films-proposes")?.textContent.includes("Déjà dans la collection") && ${MONTREE}`, "ajouté, la recherche reste");
  await page.aller(`${base}${PAGE}/ajouter`);
  for (const t of ["Brume", "Corail", "Dune noire", "Falaise"]) await page.eval(`([...document.querySelectorAll("#films-proposes li")].find((l) => l.textContent.includes(${JSON.stringify(t)})).querySelector("input").checked = true)`);
  await capture("ajouter-1280");
  await page.cliquer(`document.querySelector(".mosaune-pied-fixe button")`);
  await page.jusqua(`document.body.textContent.includes("Films ajoutés à la collection") && ${MONTREE}`, "plusieurs films à la fois");
  await garder("Écume,Brume,Corail,Dune noire,Falaise", "à la suite, dans l’ordre de la page");

  // Ranger.
  await page.aller(`${base}${PAGE}/modifier`);
  await page.jusqua(`!${poignee(0)}.hidden && ${MONTREE}`, "poignées montrées par le script");
  await capture("modifier-1280");
  await page.eval(`(window.__doc = 2, document.querySelector("#films-ordre").scrollIntoView({ block: "center" }), ${poignee(1)}.focus(), true)`);
  await page.touche("ArrowDown");
  await page.touche("ArrowDown");
  page.verifier((await lignes()) === "Écume,Corail,Dune noire,Brume,Falaise" && (await page.eval(`document.activeElement.closest("li")?.dataset.mosauneNom === "Brume"`)), "clavier : déplacé, le focus suit", await lignes());
  page.verifier((await page.eval(`document.querySelector("#films-ordre + [role=status]").textContent`)) === "Brume : place 4 sur 5", "place annoncée");
  await garder("Écume,Corail,Dune noire,Brume,Falaise", "clavier : deux changements enregistrés à la suite");
  await page.touche("Home");
  await garder("Brume,Écume,Corail,Dune noire,Falaise", "Début : en tête");
  await page.cliquer(`document.querySelectorAll('#films-ordre [data-mosaune-pas="1"]')[0]`);
  await garder("Écume,Brume,Corail,Dune noire,Falaise", "bouton ↓");
  page.verifier(await page.eval(`document.querySelectorAll('#films-ordre [data-mosaune-pas="-1"]')[0].disabled && !document.querySelectorAll('#films-ordre [data-mosaune-pas="-1"]')[1].disabled`), "le premier ne monte plus");

  const glisser = async (de, vers, fin) => {
    const [a, b] = [await centre(poignee(de)), await centre(poignee(vers))];
    await souris("mousePressed", a.x, a.y);
    for (let i = 1; i <= 8; i++) {
      await souris("mouseMoved", a.x + 3, a.y + ((b.y - a.y) * i) / 8 + (i === 8 ? Math.sign(b.y - a.y) * 6 : 0));
      await attendre(25);
    }
    await attendre(80);
    await fin(a, b);
  };
  await glisser(0, 3, async (a, b) => {
    page.verifier((await lignes()) === "Brume,Corail,Dune noire,Écume,Falaise", "souris : les voisines s’écartent pendant le geste", await lignes());
    await capture("glisser-1280");
    await souris("mouseReleased", b.x, b.y);
  });
  await garder("Brume,Corail,Dune noire,Écume,Falaise", "souris : lâché, enregistré");
  await glisser(4, 0, async (a, b) => {
    await page.touche("Escape");
    page.verifier((await lignes()) === "Brume,Corail,Dune noire,Écume,Falaise", "Échap : revient à sa place", await lignes());
    await souris("mouseReleased", b.x, b.y);
  });
  {
    const [a, b] = [await centre(poignee(4)), await centre(poignee(2))];
    const doigt = (type, x, y) => page.envoyer("Input.dispatchTouchEvent", { type, touchPoints: type === "touchEnd" ? [] : [{ x, y }] });
    await page.envoyer("Emulation.setTouchEmulationEnabled", { enabled: true });
    const avant = await page.eval(`scrollY`);
    await doigt("touchStart", a.x, a.y);
    for (let i = 1; i <= 8; i++) {
      await doigt("touchMove", a.x, a.y + ((b.y - a.y) * i) / 8 - (i === 8 ? 6 : 0));
      await attendre(25);
    }
    await attendre(80);
    await doigt("touchEnd");
    await garder("Brume,Corail,Falaise,Dune noire,Écume", "doigt : déplacé et enregistré");
    page.verifier((await page.eval(`scrollY`)) === avant, "doigt : la page ne défile pas en même temps");
    await page.envoyer("Emulation.setTouchEmulationEnabled", { enabled: false });
  }
  page.verifier(await page.eval(`window.__doc === 2`), "tout cela sans recharger");

  // Le texte saisi part après l’ordre, avec la bonne révision.
  await page.eval(`(document.querySelector("#description").focus(), true)`);
  await page.saisir("Première ligne.\nSeconde.");
  await page.eval(`(${poignee(0)}.focus(), true)`);
  await page.touche("ArrowDown");
  await page.cliquer(`document.querySelector("#textes button")`);
  await page.jusqua(`document.body.textContent.includes("Modifications enregistrées") && ${MONTREE}`, "textes enregistrés juste après un déplacement");
  page.verifier(garde().overview === "Première ligne.\nSeconde.", "description", garde().overview);
  await garder("Corail,Brume,Falaise,Dune noire,Écume", "et le déplacement aussi");

  // Une autre page a changé la collection : refus, liste relue, saisie gardée.
  const ailleurs = garde();
  await fetch(`${base}${PAGE}/retirer`, { method: "POST", body: new URLSearchParams({ revision: ailleurs.revision, retirer: ailleurs.films[4].id }), redirect: "manual" });
  await page.eval(`(document.querySelector("#titre").value = "Saisie en cours", ${poignee(0)}.focus(), true)`);
  await page.touche("ArrowDown");
  await page.jusqua(`document.querySelectorAll("#films-ordre > li").length === 4 && document.body.textContent.includes("a changé depuis l’affichage")`, "changée ailleurs : refusé, dit, liste relue");
  page.verifier((await lignes()) === "Corail,Brume,Falaise,Dune noire" && (await page.eval(`document.querySelector("#titre").value`)) === "Saisie en cours", "l’ordre enregistré est montré, la saisie reste", await lignes());
  await page.jusqua(`!${poignee(0)}.hidden`, "liste relue : poignées prêtes");
  await page.eval(`(${poignee(0)}.focus(), true)`);
  await page.touche("ArrowDown");
  await garder("Brume,Corail,Falaise,Dune noire", "et l’on peut continuer");

  // Pendant la relecture, la liste ne se manipule pas : l’écran et le disque
  // ne peuvent pas diverger.
  const autrement = (action, champs) => fetch(`${base}${PAGE}/${action}`, { method: "POST", body: new URLSearchParams({ revision: garde().revision, ...champs }), redirect: "manual" });
  await autrement("deplacer", { deplacer: `${garde().films[3].id}:0` });
  await page.eval(`(() => { const f = window.fetch; window.fetch = async (url, options) => { const r = await f(url, options); if (options?.headers?.Accept === "text/html" && url === location.href) await new Promise((suite) => (window.continuer = () => { window.fetch = f; suite(); })); return r; }; ${poignee(0)}.focus(); return true; })()`);
  await page.touche("ArrowDown");
  await page.jusqua(`!!window.continuer`, "relecture en attente");
  await page.eval(`(${poignee(2)}.focus(), true)`);
  await page.touche("ArrowUp");
  await page.eval(`(document.querySelectorAll('#films-ordre [data-mosaune-oter]')[1].click(), true)`);
  const p2 = await centre(poignee(2));
  await souris("mousePressed", p2.x, p2.y);
  await souris("mouseMoved", p2.x, p2.y - 160);
  await attendre(80);
  await souris("mouseReleased", p2.x, p2.y - 160);
  await page.eval(`(window.continuer(), true)`);
  await page.jusqua(`!document.querySelector("#films-ordre").inert && !${poignee(0)}.hidden`, "relue : de nouveau utilisable");
  await garder("Dune noire,Brume,Corail,Falaise", "relecture : aucun geste perdu en route n’est enregistré");
  page.verifier((await lignes()) === "Dune noire,Brume,Corail,Falaise", "l’écran montre ce qui est enregistré", await lignes());
  await page.eval(`(${poignee(0)}.focus(), true)`);
  await page.touche("End");
  await garder("Brume,Corail,Falaise,Dune noire", "puis les gestes reprennent");

  // Une autre page a changé les textes. Le refus d’un déplacement, puis un
  // déplacement réussi, ne doivent pas donner leur révision à cette saisie.
  await page.aller(`${base}${PAGE}/modifier`);
  await autrement("modifier", { titre: "Soirs de pluie", tri: "Ailleurs", description: "Texte d’ailleurs" });
  await page.eval(`(document.querySelector("#titre").value = "Mon titre", ${poignee(0)}.focus(), true)`);
  await page.touche("ArrowDown");
  await page.jusqua(`document.body.textContent.includes("a changé depuis l’affichage") && !document.querySelector("#films-ordre").inert`, "textes changés ailleurs : refusé, relu");
  await page.eval(`(${poignee(0)}.focus(), true)`);
  await page.touche("ArrowDown");
  await garder("Corail,Brume,Falaise,Dune noire", "la liste continue de se ranger");
  await page.cliquer(`document.querySelector("#textes button")`);
  await page.jusqua(`document.body.textContent.includes("rien n’a encore été enregistré") && ${MONTREE}`, "enregistrer : le conflit est dit");
  let c = garde();
  page.verifier(c.overview === "Texte d’ailleurs" && c.sortTitle === "Ailleurs" && c.title === "Soirs de pluie", "rien n’est écrasé", c);
  page.verifier(await page.eval(`document.querySelector("#titre").value === "Mon titre" && document.querySelector("#description").value === "Texte d’ailleurs" && document.querySelector("#tri").value === "Ailleurs" && !document.querySelector(".mosaune-autre-texte")`), "ma saisie et les textes d’ailleurs sont réunis");
  await autrement("modifier", { titre: "Titre d’ailleurs", tri: "Ailleurs", description: "Texte d’ailleurs" });
  await page.cliquer(`document.querySelector("#textes button")`);
  await page.jusqua(`document.querySelector("#textes .mosaune-autre-texte")?.textContent.includes("Titre d’ailleurs") && ${MONTREE}`, "changé des deux côtés : les deux textes sont montrés");
  await capture("conflit-1280");
  await page.eval(`(document.querySelector("#titre").value = "Soirs de pluie", true)`);
  await page.cliquer(`document.querySelector("#textes button")`);
  await page.jusqua(`document.body.textContent.includes("Modifications enregistrées") && ${MONTREE}`, "choix confirmé");
  c = garde();
  page.verifier(c.title === "Soirs de pluie" && c.overview === "Texte d’ailleurs" && c.sortTitle === "Ailleurs", "enregistré en connaissance de cause", c);
  await autrement("deplacer", { deplacer: `${c.films[0].id}:1` });

  // Par date, puis l’ordre choisi.
  await page.aller(`${base}${PAGE}/modifier`);
  await page.cliquer(`document.querySelector('button[name="ordre"][value="date"]')`);
  await page.jusqua(`document.querySelector('button[name="ordre"][value="date"]')?.getAttribute("aria-pressed") === "true" && ${MONTREE}`, "par date de sortie");
  page.verifier((await lignes()) === "Corail,Brume,Dune noire,Falaise" && (await page.eval(`!document.querySelector("[data-mosaune-poignee]")`)), "par date : rien à déplacer", await lignes());
  await page.cliquer(`document.querySelector('button[name="ordre"][value="choisi"]')`);
  await page.jusqua(`document.querySelector('button[name="ordre"][value="choisi"]')?.getAttribute("aria-pressed") === "true" && ${MONTREE}`, "mon ordre");
  page.verifier((await lignes()) === "Brume,Corail,Falaise,Dune noire", "l’ordre choisi est retrouvé", await lignes());

  // Images.
  await page.cliquer(`document.querySelector('a[href="affiche"]')`);
  await page.jusqua(`location.pathname === "${PAGE}/affiche" && ${MONTREE}`, "page de l’affiche");
  await fichier("#fichier", faux);
  await page.cliquer(`document.querySelector("#envoi-image button")`);
  await page.jusqua(`document.body.textContent.includes("n’est pas une image JPEG ou PNG lisible") && ${MONTREE}`, "faux JPEG refusé");
  await fichier("#fichier", affiche);
  await page.cliquer(`document.querySelector("#envoi-image button")`);
  await page.jusqua(`document.querySelector('input[value="envoyee"]')?.checked && ${MONTREE}`, "affiche envoyée et utilisée");
  await capture("affiche-1280");
  await page.aller(`${base}${PAGE}/fond`);
  await fichier("#fichier", fond);
  await page.cliquer(`document.querySelector("#envoi-image button")`);
  await page.jusqua(`document.querySelector('input[value="envoyee"]')?.checked && ${MONTREE}`, "fond envoyé");
  const images = join(donnees, "extensions", "films", "collections", "images");
  page.verifier(readdirSync(images).length === 2, "deux images gardées, rien d’autre", readdirSync(images));
  await page.aller(base + PAGE);
  page.verifier(await page.eval(`document.querySelector(".mosaune-fiche-affiche img").naturalWidth === 780 && document.querySelector(".mosaune-fiche-fond img").naturalWidth === 1600`), "page de la collection : affiche réduite, fond");
  page.verifier((await cartes()) === "Brume,Corail,Falaise,Dune noire", "films dans l’ordre choisi", await cartes());
  await capture("collection-1280");

  // Film introuvable, puis retrouvé à la main.
  renameSync(join(media, "Corail (2001)"), join(media, "Corail, version longue (2001)"));
  writeFileSync(join(media, "Corail, version longue (2001)", "Corail (2001).mp4"), "autre contenu, autre taille");
  rmSync(join(media, "Corail, version longue (2001)", "Corail (2001).mp4.old"), { force: true });
  await fetch(`${base}/x/films/reindex`, { method: "POST" });
  for (let i = 0; i < 100 && !(await (await fetch(base + PAGE)).text()).includes("Introuvable"); i++) await attendre(50);
  await page.aller(base + PAGE);
  page.verifier((await cartes()) === "Brume,Corail,Falaise,Dune noire" && (await page.eval(`document.querySelector("#collection-comptes").textContent.includes("1 film introuvable")`)), "introuvable : sa place est gardée", await cartes());
  await page.cliquer(`[...document.querySelectorAll("#collection-films a")].find((a) => a.textContent.includes("Introuvable"))`);
  await page.jusqua(`location.pathname === "${PAGE}/retrouver" && !!document.querySelector("#q") && ${MONTREE}`, "page pour le retrouver");
  await page.eval(`(document.querySelector("#q").focus(), true)`);
  await page.saisir("corail");
  await page.touche("Enter");
  await page.jusqua(`location.search.includes("q=corail") && !!document.querySelector('button[name="par"]') && ${MONTREE}`, "proposé par la recherche");
  await capture("retrouver-1280");
  await page.cliquer(`document.querySelector('button[name="par"]')`);
  await page.jusqua(`document.body.textContent.includes("il a repris sa place") && !document.querySelector("[data-perdu]") && ${MONTREE}`, "retrouvé, à sa place");

  // Depuis la fiche d’un film.
  await page.aller(`${base}/x/films/bibliotheque?q=`);
  const titre03 = await page.eval(`[...document.querySelectorAll("#films a")].find((a) => a.textContent.includes("Titre 03")).pathname`);
  await page.aller(base + titre03);
  await page.eval(`(document.querySelector('[popovertarget="mes-collections"]').focus(), true)`);
  await page.touche("Enter");
  await page.jusqua(`document.querySelector("#mes-collections").matches(":popover-open")`, "fenêtre des collections, au clavier");
  await capture("fiche-collections-1280");
  await page.cliquer(`document.querySelector("#choix-collections button")`);
  await page.jusqua(`document.querySelector("#dans-collections")?.textContent.includes("Soirs de pluie") && ${MONTREE}`, "ajouté depuis la fiche");
  page.verifier(garde().films.at(-1).title === "Titre 03", "à la suite des autres");
  await page.cliquer(`document.querySelector('[popovertarget="mes-collections"]')`);
  await page.eval(`(document.querySelector("#nouvelle-titre").focus(), true)`);
  await page.saisir("Une autre");
  await page.touche("Enter");
  await page.jusqua(`document.querySelectorAll("#dans-collections a").length === 2 && ${MONTREE}`, "nouvelle collection avec ce film, sans quitter la fiche");
  await page.cliquer(`document.querySelector("#dans-collections a")`);
  await page.jusqua(`location.pathname.startsWith("/x/films/collections/") && ${MONTREE}`, "la fiche mène à la collection");

  await page.aller(`${base}/x/films/collections`);
  page.verifier(await page.eval(`!!document.querySelector("#origines") && document.querySelectorAll("#collections-sagas > li").length === 2`), "les deux dans l’onglet, avec le filtre");
  await capture("onglet-1280");
  await page.aller(`${base}/x/films/bibliotheque?collection=manuelle:${id}`);
  page.verifier(await page.eval(`document.querySelectorAll("#films > li").length === 5 && document.querySelector("#puce-collection").textContent.includes("Soirs de pluie")`), "Bibliothèque filtrée");

  // Petits écrans.
  for (const largeur of [400, 320]) {
    await ecran(largeur, 900);
    for (const [nom, chemin] of [["onglet", "/x/films/collections"], ["collection", PAGE], ["modifier", `${PAGE}/modifier`], ["ajouter", `${PAGE}/ajouter`], ["affiche", `${PAGE}/affiche`], ["fiche", titre03]]) {
      await page.aller(base + chemin);
      page.verifier(await page.eval(`document.documentElement.scrollWidth <= document.documentElement.clientWidth`), `${largeur} px, ${nom} : rien ne dépasse`, await page.eval(`[...document.querySelectorAll("body *")].filter((e) => e.getBoundingClientRect().right > document.documentElement.clientWidth).slice(0, 4).map((e) => e.className || e.tagName)`));
      if (largeur === 400) await capture(`${nom}-400`);
    }
  }

  // Sans script.
  await ecran(1280, 1000);
  await page.envoyer("Emulation.setScriptExecutionDisabled", { value: true });
  await page.envoyer("Page.navigate", { url: `${base}${PAGE}/modifier` });
  await page.jusqua(`location.pathname === "${PAGE}/modifier" && document.readyState === "complete" && ${poignee(0)}.hidden`, "sans script : pas de poignée");
  await page.cliquer(`document.querySelectorAll('#films-ordre [data-mosaune-pas="1"]')[0]`);
  await page.jusqua(`location.search.includes("etat=ordre") && document.readyState === "complete"`, "sans script : le bouton ↓ marche");
  page.verifier(garde().films[1].title === "Brume", "sans script : enregistré", garde().films);
  await page.cliquer(`document.querySelector('[popovertarget="supprimer"]')`);
  await page.cliquer(`document.querySelector('#supprimer button[type="submit"]')`);
  await page.jusqua(`location.pathname === "/x/films/collections" && document.querySelector("#message")?.textContent.includes("Vos films n’ont pas été touchés")`, "supprimée après confirmation");
  page.verifier(readdirSync(images).length === 0 && readdirSync(media).length === FILMS.length, "ses images sont parties, les films sont là");
  page.verifier(erreurs.length === 0, "aucune erreur de script", erreurs);
  console.log("Collections manuelles : réussi.");
} finally {
  await fermer();
  await arreter();
  rmSync(dossier, { recursive: true, force: true });
}
