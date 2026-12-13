// La fiche d’un film dans un vrai navigateur, sur le vrai noyau avec Films,
// face à une source de fiches fictive qui sert le vrai fiche.js (#17) : le
// titre et l’année choisis dans « Modifier » restent affichés une fois la
// fiche chargée, après modification, actualisation et rétablissement ; un
// logo choisi dans la source reste montré, avec le titre choisi pour texte.
//
//   node tests/navigateur/fiche.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go : le serveur d’essai
// (tests/navigateur/serveur-fiche) est compilé et lancé ici.

import { spawn } from "node:child_process";
import { ouvrir } from "./cdp.mjs";

const serveur = spawn("go", ["run", "./tests/navigateur/serveur-fiche"], { stdio: ["pipe", "pipe", "inherit"], env: { ...process.env, CGO_ENABLED: "0" } });
const base = await new Promise((resoudre, rejeter) => {
  let texte = "";
  const minuterie = setTimeout(() => rejeter(new Error(`le serveur d’essai ne démarre pas : ${texte}`)), 180000);
  serveur.stdout.on("data", (d) => {
    texte += d;
    const m = texte.match(/PRET (http:\/\/\S+)/);
    if (m) {
      clearTimeout(minuterie);
      resoudre(m[1]);
    }
  });
  serveur.on("exit", (c) => rejeter(new Error(`le serveur d’essai s’est arrêté (${c}) : ${texte}`)));
});

const { page, fermer } = await ouvrir("Fiche personnalisée", process.argv[2]);
try {
  const H1 = `document.querySelector("[data-mosaune-fiche-titre]")`;
  const META = `[...document.querySelectorAll("[data-mosaune-fiche-meta] li")].filter((li) => !li.hidden).map((li) => li.textContent).join("|")`;
  const SOUS = `document.querySelector("[data-mosaune-fiche-sous-titre]").textContent`;

  async function charge() {
    await page.jusqua(`document.readyState === "complete" && !!document.querySelector("#fiche-en-ligne [data-fiche-chargee]")`, "fiche fictive chargée");
  }
  // Le bouton envoie le formulaire ; la page suivante est un nouveau document.
  async function envoyer(bouton, message) {
    await page.eval(`window.__avant = true`);
    await page.cliquer(bouton);
    await page.jusqua(`!window.__avant && document.readyState === "complete"`, message);
    await charge();
  }
  async function modifier(titre, annee) {
    await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
    await page.jusqua(`document.getElementById("modifier").matches(":popover-open")`, "fenêtre Modifier ouverte");
    await page.eval(`(() => { document.getElementById("modifier-titre-champ").value = ${JSON.stringify(titre)}; document.getElementById("modifier-annee").value = ${JSON.stringify(annee)}; return true; })()`);
    await envoyer(`document.querySelector('form[action$="/modifier"] button[type="submit"]')`, "modification enregistrée");
    await charge();
  }

  await page.aller(`${base}/x/films/`);
  await page.cliquer(`document.querySelector("#films a")`);
  await charge();
  page.verifier((await page.eval(`${H1}.textContent`)) === "Titre TMDB", "sans personnalisation : titre de la source");
  page.verifier((await page.eval(META)) === "2001|1 h 52", "sans personnalisation : année de la source", await page.eval(META));
  const adresse = await page.eval(`location.pathname`);

  // Modification : titre et année choisis.
  await modifier("Mon titre", "1999");
  page.verifier((await page.eval(`${H1}.textContent`)) === "Mon titre", "titre choisi gardé après la fiche", await page.eval(`${H1}.textContent`));
  page.verifier((await page.eval(META)) === "1999|1 h 52", "année choisie gardée, autres faits de la source", await page.eval(META));
  page.verifier((await page.eval(SOUS)).includes("Sur TMDB : Titre TMDB"), "titre de la source rappelé avec sa provenance", await page.eval(SOUS));
  page.verifier((await page.eval(`document.querySelector("#modifier-titre-champ").value`)) === "Mon titre", "Modifier montre le titre choisi");

  // Actualisation.
  await page.aller(`${base}${adresse}`);
  await charge();
  page.verifier((await page.eval(`${H1}.textContent`)) === "Mon titre" && (await page.eval(META)) === "1999|1 h 52", "après actualisation : titre et année choisis");

  // Logo choisi dans la source : montré, avec le titre choisi pour texte.
  await page.eval(`fetch("/x/faux/logo?oui=1", {method: "POST"}).then((r) => r.ok)`);
  await page.aller(`${base}${adresse}`);
  await charge();
  page.verifier(await page.eval(`${H1}.querySelector("img.mosaune-fiche-logo")?.alt === "Mon titre" && ${H1}.textContent.trim() === ""`), "logo choisi montré, texte : titre choisi", await page.eval(`${H1}.innerHTML`));
  page.verifier(!(await page.eval(SOUS)).includes("Sur TMDB"), "avec un logo, pas de rappel du titre");
  await page.eval(`fetch("/x/faux/logo?oui=0", {method: "POST"}).then((r) => r.ok)`);

  // Année laissée vide : inconnue, même si la source en a une.
  await modifier("Mon titre", "");
  page.verifier((await page.eval(META)) === "1 h 52", "année laissée inconnue malgré la source", await page.eval(META));

  // Rétablissement : la source reprend titre et année.
  await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
  await page.jusqua(`document.getElementById("modifier").matches(":popover-open")`, "fenêtre Modifier ouverte");
  await envoyer(`document.querySelector('form[action$="/retablir"] button[type="submit"]')`, "rétablissement");
  await charge();
  page.verifier((await page.eval(`${H1}.textContent`)) === "Titre TMDB" && (await page.eval(META)) === "2001|1 h 52", "après rétablissement : titre et année de la source", [await page.eval(`${H1}.textContent`), await page.eval(META)]);
  page.verifier(!(await page.eval(SOUS)).includes("Sur TMDB"), "après rétablissement : pas de rappel");
  console.log("Fiche personnalisée : réussi.");
} finally {
  await fermer();
  serveur.stdin.end();
  await new Promise((r) => (serveur.exitCode !== null ? r() : serveur.once("exit", r)));
}
