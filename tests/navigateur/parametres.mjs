// Paramètres, dans un vrai navigateur : le vrai programme, Films et TMDB sans
// clé (rien ne peut être demandé à TMDB). Navigation continue entre les pages
// du noyau et d’une extension, thème, confirmation du retrait, petit écran.
//
//   node tests/navigateur/parametres.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";

const dossier = mkdtempSync(join(tmpdir(), "mosaune-parametres-"));
const media = join(dossier, "media");
mkdirSync(join(media, "Essai (2020)"), { recursive: true });
writeFileSync(join(media, "Essai (2020)", "Essai (2020).mp4"), "essai");
const binaire = join(dossier, process.platform === "win32" ? "mosaune.exe" : "mosaune");
if (spawnSync("go", ["build", "-o", binaire, "./cmd/mosaune"], { stdio: "inherit", env: { ...process.env, CGO_ENABLED: "0" } }).status !== 0) process.exit(1);
const port = await new Promise((r) => {
  const s = createServer().listen(0, "127.0.0.1", () => {
    const p = s.address().port;
    s.close(() => r(p));
  });
});
const base = `http://127.0.0.1:${port}`;
const serveur = spawn(binaire, ["-addr", `127.0.0.1:${port}`, "-data", join(dossier, "donnees"), "-media", media], { stdio: "ignore" });

let fermer = async () => {};
try {
  for (let i = 0; i < 200 && !(await fetch(base).then((r) => r.ok, () => false)); i++) await attendre(50);
  const ouvert = await ouvrir("Paramètres", process.argv[2]);
  fermer = ouvert.fermer;
  const { page } = ouvert;
  const ecran = (width, height) => page.envoyer("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
  const MONTREE = `document.readyState === "complete" && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`;
  const arrive = (chemin, titre) => page.jusqua(`location.pathname === ${JSON.stringify(chemin)} && document.querySelector("main h1")?.textContent === ${JSON.stringify(titre)} && ${MONTREE}`, `${chemin} : ${titre}`);
  const lien = (href) => `document.querySelector('.mosaune-parametres-menu a[href="${href}"]')`;
  const barre = (href) => `document.querySelector('nav.mosaune-barre a[href="${href}"]')`;

  // Instance neuve : l’accueil mène aux extensions, où on les installe.
  await ecran(1280, 800);
  await page.aller(`${base}/`);
  await page.cliquer(`document.querySelector('main a[href="/parametres/extensions"]')`);
  await arrive("/parametres/extensions", "Extensions");
  for (const id of ["films", "tmdb"]) {
    await page.cliquer(`document.querySelector('form[action="/extensions/${id}/install"] button')`);
    await page.jusqua(`document.querySelector("#extension-${id} .state")?.textContent === "installée" && ${MONTREE}`, `${id} installée, retour sur la liste`);
  }

  // D’une rubrique à l’autre : un seul document, la même liste.
  await page.eval(`(window.__doc = 1, window.__menu = document.querySelector(".mosaune-parametres-menu"), true)`);
  for (const [href, titre] of [["/parametres", "Général"], ["/parametres/apparence", "Apparence"], ["/x/tmdb/", "TMDB"], ["/parametres/extensions", "Extensions"]]) {
    await page.cliquer(lien(href));
    await arrive(href, titre);
    page.verifier(await page.eval(`window.__doc === 1 && window.__menu === document.querySelector(".mosaune-parametres-menu")`), `${titre} : rien n’est rechargé, la liste reste`);
    page.verifier(await page.eval(`document.querySelectorAll(".mosaune-parametres-menu [aria-current]").length === 1 && ${lien(href)}.getAttribute("aria-current") === "page" && ${barre("/parametres")}.getAttribute("aria-current") === "page" && document.querySelectorAll("nav.mosaune-barre [aria-current]").length === 1`), `${titre} : page marquée dans la liste, Paramètres dans la barre`);
  }
  await page.eval(`(history.back(), true)`);
  await arrive("/x/tmdb/", "TMDB");
  await page.cliquer(barre("/x/films/"));
  await page.jusqua(`location.pathname === "/x/films/" && ${MONTREE}`, "Films");
  page.verifier(await page.eval(`window.__doc === 1 && !document.querySelector(".mosaune-parametres")`), "sortir des paramètres : la liste disparaît, même document");

  // Le thème se choisit après une navigation continue et vaut partout.
  await page.cliquer(barre("/parametres"));
  await arrive("/parametres", "Général");
  await page.cliquer(lien("/parametres/apparence"));
  await arrive("/parametres/apparence", "Apparence");
  await page.cliquer(`document.querySelector('[data-mosaune-theme-choix="sapin"]')`);
  await page.aller(`${base}/`);
  page.verifier((await page.eval(`document.documentElement.dataset.mosauneTheme`)) === "sapin", "thème choisi gardé sur l’accueil");

  // Petit écran : rien ne dépasse, aucune barre de défilement propre, l’icône
  // des paramètres est entière.
  for (const largeur of [400, 320]) {
    await ecran(largeur, 800);
    for (const chemin of ["/parametres", "/parametres/extensions", "/x/tmdb/"]) {
      await page.aller(base + chemin);
      const m = await page.eval(`(() => { const u = document.querySelector(".mosaune-parametres-menu ul"), a = ${barre("/parametres")}.getBoundingClientRect(), l = document.documentElement.clientWidth;
        return { page: document.documentElement.scrollWidth <= l, menu: u.scrollWidth <= u.clientWidth && getComputedStyle(u).overflowX === "visible", icone: a.width > 20 && a.left >= 0 && a.right <= l }; })()`);
      page.verifier(m.page && m.menu && m.icone, `${largeur} px, ${chemin} : rien de coupé`, m);
    }
  }

  // Retrait : demandé, annulé, puis confirmé ; le lecteur part avec Films.
  await ecran(1280, 800);
  const F = '#retirer-films', FENETRE = `document.querySelector("${F}")`, CASE = `${FENETRE}.querySelector('input[name="donnees"]')`;
  const ouvrirRetrait = async (id) => {
    await page.cliquer(`document.querySelector('[popovertarget="${id}"]')`);
    await page.jusqua(`document.querySelector("#${id}").matches(":popover-open")`, `confirmation ${id} ouverte`);
  };
  const liste = () => page.aller(`${base}/parametres/extensions`);
  const etat = (id, voulu) => page.jusqua(`document.querySelector("#extension-${id} .state")?.textContent === "${voulu}" && ${MONTREE}`, `${id} ${voulu}`);
  // Une autre session, qui confirme ce qu’elle voit.
  const ailleurs = async (id, action) => {
    const corps = new URLSearchParams();
    if (action !== "install") corps.set("confirmation", (await (await fetch(`${base}/parametres/extensions`)).text()).split(`action="/extensions/${id}/${action}"`)[1].match(/name="confirmation" value="([0-9a-f]+)"/)[1]);
    page.verifier((await fetch(`${base}/extensions/${id}/${action}`, { method: "POST", body: corps, redirect: "manual" })).status === 303, `autre session : ${action} ${id}`);
  };
  const donnees = (id, ...suite) => join(dossier, "donnees", "extensions", id, ...suite);
  await liste();
  await ouvrirRetrait("retirer-films");
  page.verifier(await page.eval(`${FENETRE}.textContent.includes("Lecteur vidéo") && !${CASE}.checked && ${FENETRE}.textContent.includes("Ses données restent")`), "la confirmation dit ce qui part, la case n’est pas cochée");
  await page.cliquer(`[...${FENETRE}.querySelectorAll("button")].find((b) => b.textContent === "Annuler")`);
  await page.jusqua(`!${FENETRE}.matches(":popover-open")`, "annulé");
  page.verifier((await fetch(`${base}/x/films/`)).status === 200, "annuler ne retire rien");

  // Un choix coché puis abandonné ne revient pas, quelle que soit la sortie.
  const sorties = {
    Annuler: () => page.cliquer(`[...${FENETRE}.querySelectorAll("button")].find((b) => b.textContent === "Annuler")`),
    croix: () => page.cliquer(`${FENETRE}.querySelector(".mosaune-fermer")`),
    "Échap": () => page.touche("Escape"),
    "clic à côté": async () => {
      for (const type of ["mousePressed", "mouseReleased"]) await page.envoyer("Input.dispatchMouseEvent", { type, x: 1200, y: 780, button: "left", clickCount: 1 });
    },
  };
  for (const [nom, sortir] of Object.entries(sorties)) {
    await ouvrirRetrait("retirer-films");
    page.verifier(await page.eval(`!${CASE}.checked && !${CASE}.disabled`), `avant ${nom} : case libre et décochée`);
    await page.cliquer(CASE);
    page.verifier(await page.eval(`${CASE}.checked`), `avant ${nom} : case cochée`);
    await sortir();
    await page.jusqua(`!${FENETRE}.matches(":popover-open")`, `${nom} : fermée`);
  }
  await ouvrirRetrait("retirer-films");
  page.verifier(await page.eval(`!${CASE}.checked && ${FENETRE}.querySelector('input[name="confirmation"]').value.length === 32`), "rouverte : décochée, confirmation intacte");
  await sorties.Annuler();

  // Confirmation périmée : une autre session a retiré puis réinstallé Films.
  await page.eval(`(window.__doc = 1, true)`);
  await ouvrirRetrait("retirer-films");
  await ailleurs("films", "remove");
  await ailleurs("films", "install");
  writeFileSync(donnees("films", "temoin.txt"), "essai");
  await page.cliquer(CASE);
  await page.cliquer(`${FENETRE}.querySelector('button[type="submit"]')`);
  await page.jusqua(`document.querySelector("#echec")?.textContent.includes("confirmez de nouveau") && ${MONTREE}`, "confirmation périmée refusée, sur place");
  page.verifier(existsSync(donnees("films", "temoin.txt")) && (await fetch(`${base}/x/films/`)).status === 200, "la nouvelle installation et ses données sont intactes");
  page.verifier(await page.eval(`window.__doc === 1 && !!document.querySelector(".mosaune-parametres-menu") && !${CASE}.checked`), "même document, liste des rubriques, case de nouveau décochée");

  // La page de réponse porte une confirmation à jour.
  await ouvrirRetrait("retirer-films");
  await page.cliquer(`${FENETRE}.querySelector('button[type="submit"]')`);
  await etat("films", "non installée");
  page.verifier((await fetch(`${base}/x/films/`)).status === 404 && existsSync(donnees("films", "temoin.txt")) && !existsSync(donnees("lecteur")), "Films retirée, données conservées, aucun dossier vide");
  page.verifier(await page.eval(`!!${lien("/x/tmdb/")} && document.querySelector("#extension-films .kept") !== null`), "TMDB reste ; données conservées annoncées");
  await page.cliquer(`document.querySelector('form[action="/extensions/films/install"] button')`);
  await etat("films", "installée");
  page.verifier(existsSync(donnees("films", "temoin.txt")), "réinstallation : données retrouvées");

  // TMDB : la clé part toujours, le reste non. Fichiers synthétiques.
  writeFileSync(donnees("tmdb", "cle.json"), "secret");
  writeFileSync(donnees("tmdb", "temoin.txt"), "essai");
  await ouvrirRetrait("retirer-tmdb");
  page.verifier(await page.eval(`document.querySelector("#retirer-tmdb").textContent.includes("clé TMDB")`), "la perte de la clé est annoncée");
  await page.cliquer(`document.querySelector('#retirer-tmdb button[type="submit"]')`);
  await etat("tmdb", "non installée");
  page.verifier(!existsSync(donnees("tmdb", "cle.json")) && existsSync(donnees("tmdb", "temoin.txt")), "clé effacée, données gardées");
  await ouvrirRetrait("effacer-tmdb");
  await page.cliquer(`document.querySelector('#effacer-tmdb button[type="submit"]')`);
  await page.jusqua(`!document.querySelector("#effacer-tmdb") && ${MONTREE}`, "données de TMDB effacées à la demande");
  page.verifier(!existsSync(donnees("tmdb")), "plus rien de TMDB");

  // Case cochée au clavier, petit écran.
  await ecran(400, 800);
  await liste();
  await ouvrirRetrait("retirer-films");
  page.verifier(await page.eval(`(() => { const r = ${FENETRE}.getBoundingClientRect(); return r.left >= 0 && r.right <= innerWidth && ${FENETRE}.scrollWidth <= ${FENETRE}.clientWidth; })()`), "400 px : confirmation entière");
  await page.eval(`(${CASE}.focus(), true)`);
  await page.touche(" ");
  page.verifier(await page.eval(`${CASE}.checked`), "case cochée au clavier");
  await page.cliquer(`${FENETRE}.querySelector('button[type="submit"]')`);
  await etat("films", "non installée");
  page.verifier(!existsSync(donnees("films")) && existsSync(join(media, "Essai (2020)", "Essai (2020).mp4")), "données de Films effacées, média intact");
  console.log("Parcours des paramètres réussi.");
} finally {
  await fermer();
  if (serveur.exitCode === null) await new Promise((r) => (serveur.once("exit", r), serveur.kill()));
  rmSync(dossier, { recursive: true, force: true });
}
