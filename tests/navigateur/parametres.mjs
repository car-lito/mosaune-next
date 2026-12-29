// Paramètres, dans un vrai navigateur : le vrai programme, Films et TMDB sans
// clé (rien ne peut être demandé à TMDB). Navigation continue entre les pages
// du noyau et d’une extension, thème, confirmation du retrait, petit écran.
//
//   node tests/navigateur/parametres.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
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
  await page.aller(`${base}/parametres/extensions`);
  const FENETRE = `document.querySelector("#retirer-films")`;
  await page.cliquer(`document.querySelector('[popovertarget="retirer-films"]')`);
  await page.jusqua(`${FENETRE}.matches(":popover-open")`, "confirmation ouverte");
  page.verifier(await page.eval(`${FENETRE}.textContent.includes("Lecteur vidéo") && ${FENETRE}.textContent.includes("effacées")`), "la confirmation dit ce qui part");
  await page.cliquer(`[...${FENETRE}.querySelectorAll("button")].find((b) => b.textContent === "Annuler")`);
  await page.jusqua(`!${FENETRE}.matches(":popover-open")`, "annulé");
  page.verifier((await fetch(`${base}/x/films/`)).status === 200, "annuler ne retire rien");
  await page.cliquer(`document.querySelector('[popovertarget="retirer-films"]')`);
  await page.cliquer(`${FENETRE}.querySelector('button[type="submit"]')`);
  await page.jusqua(`document.querySelector("#extension-films .state")?.textContent === "non installée" && document.querySelector("#extension-lecteur .state").textContent === "non installée" && ${MONTREE}`, "Films et son lecteur retirés");
  page.verifier((await fetch(`${base}/x/films/`)).status === 404 && (await page.eval(`!!${lien("/x/tmdb/")}`)), "Films ne répond plus ; TMDB reste");
  console.log("Parcours des paramètres réussi.");
} finally {
  await fermer();
  if (serveur.exitCode === null) await new Promise((r) => (serveur.once("exit", r), serveur.kill()));
  rmSync(dossier, { recursive: true, force: true });
}
