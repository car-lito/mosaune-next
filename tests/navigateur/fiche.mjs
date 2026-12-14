// La fiche d’un film dans un vrai navigateur, sur le vrai noyau avec Films,
// face à une source de fiches fictive qui sert le vrai fiche.js (#17) : le
// titre et l’année choisis dans « Modifier » restent affichés une fois la
// fiche chargée, après modification, actualisation et rétablissement ; un
// logo choisi dans la source reste montré, avec le titre choisi pour texte.
// Puis le chargement : fiche en cache sans indicateur ni saut ; source lente
// avec indicateur, lecture et retour à la liste possibles, fiche et affiche
// montrées ensemble sans déplacer le bouton Lire ; échec de la source et
// image manquante, page locale entière et attente terminée.
//
//   node tests/navigateur/fiche.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go : le serveur d’essai
// (tests/navigateur/serveur-fiche) est compilé et lancé ici.

import { spawn } from "node:child_process";
import { attendre, ouvrir } from "./cdp.mjs";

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

  // ——— Chargement de la fiche : en cache, lente, en échec ———
  // Chaque document note si l’indicateur d’attente a été visible, et les
  // décalages de mise en page qui ne suivent pas une action de l’utilisateur.
  await page.envoyer("Page.addScriptToEvaluateOnNewDocument", {
    source: `window.__attenteVue = false; window.__decalages = 0;
      new PerformanceObserver((l) => { for (const e of l.getEntries()) if (!e.hadRecentInput) window.__decalages += e.value; }).observe({ type: "layout-shift", buffered: true });
      (function veille() { for (const a of document.querySelectorAll(".mosaune-attente")) if (+getComputedStyle(a).opacity > 0.5) window.__attenteVue = true; requestAnimationFrame(veille); })();`,
  });
  const mode = (q) => page.eval(`fetch("/x/faux/mode?${q}", {method: "POST"}).then((r) => r.ok)`);
  const ATTENTE = `document.querySelectorAll("[data-mosaune-attente]").length`;
  const LIRE = `(() => { const b = document.querySelector("#lire").getBoundingClientRect(); return [Math.round(b.left * 10) / 10, Math.round(b.top * 10) / 10]; })()`;
  const AFFICHE = `document.querySelector("[data-mosaune-fiche-affiche] img")`;
  const IMAGES_CASSEES = `[...document.images].filter((i) => i.complete && i.naturalWidth === 0).map((i) => i.src)`;
  const decalages = () => page.eval(`new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(window.__decalages))))`);

  // 1. Fiche en cache (réponse immédiate) : pas d’indicateur, pas de saut.
  await mode("lent=0&affiche=ok");
  await page.aller(`${base}${adresse}`);
  await charge();
  await page.aller(`${base}${adresse}`);
  await charge();
  await page.jusqua(`${AFFICHE}?.complete`, "affiche posée");
  page.verifier(!(await page.eval(`window.__attenteVue`)), "en cache : indicateur jamais visible");
  page.verifier((await page.eval(ATTENTE)) === 0 && !(await page.eval(`document.querySelector("#fiche-en-ligne").hasAttribute("aria-busy")`)), "en cache : attente terminée");
  page.verifier((await page.eval(`${AFFICHE}.naturalWidth`)) > 0 && (await page.eval(SOUS)).includes("Réalisé par"), "en cache : fiche et affiche montrées");
  page.verifier((await decalages()) < 0.01, "en cache : pas de saut de mise en page", await decalages());

  // 2. Source lente : indicateur après un court délai, lecture et
  // navigation possibles, puis fiche et affiche ensemble, sans saut.
  await mode("lent=2500&affiche=ok");
  await page.aller(`${base}${adresse}`);
  await page.jusqua(`window.__attenteVue`, "lente : indicateur visible", 2000);
  page.verifier((await page.eval(`document.querySelector("#fiche-en-ligne").getAttribute("aria-busy")`)) === "true" && !(await page.eval(AFFICHE)), "lente : fiche en attente, page locale affichée");
  const avant = await page.eval(LIRE);
  await page.cliquer(`document.querySelector("#lire")`);
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "grand"`, "lente : le lecteur s’ouvre pendant l’attente", 2000);
  await charge();
  page.verifier((await page.eval(ATTENTE)) === 0 && (await page.eval(SOUS)).includes("Réalisé par"), "lente : fiche montrée, attente terminée");
  page.verifier(await page.eval(`${AFFICHE}?.complete && ${AFFICHE}.naturalWidth > 0`), "lente : affiche montrée avec la fiche");
  page.verifier(JSON.stringify(await page.eval(LIRE)) === JSON.stringify(avant), "lente : le bouton Lire n’a pas bougé", [avant, await page.eval(LIRE)]);
  page.verifier((await decalages()) < 0.01, "lente : pas de saut de mise en page", await decalages());

  await page.aller(`${base}${adresse}`);
  await page.jusqua(`window.__attenteVue`, "lente : indicateur visible", 2000);
  await page.cliquer(`document.querySelector(".mosaune-fil a")`);
  await page.jusqua(`!!document.querySelector("#films")`, "lente : retour à la liste pendant l’attente", 2000);
  await attendre(3000);
  page.verifier(await page.eval(`!!document.querySelector("#films") && !document.querySelector("[data-mosaune-place], #fiche-en-ligne")`), "lente : la réponse tardive ne touche pas la liste");

  // 3. Échec de la source, puis image manquante : la fiche locale reste
  // utilisable et l’attente se termine.
  await mode("echec=1");
  await page.aller(`${base}${adresse}`);
  await page.jusqua(`document.querySelector("#fiche-en-ligne").textContent.includes("n’a pas pu être chargée")`, "échec : message");
  page.verifier((await page.eval(ATTENTE)) === 0 && !(await page.eval(`document.querySelector("#fiche-en-ligne").hasAttribute("aria-busy")`)), "échec : attente terminée");
  page.verifier((await page.eval(`${H1}.textContent`)) === "Film d'essai" && (await page.eval(`!!document.querySelector("#lire")`)), "échec : titre local et bouton Lire");
  await mode("affiche=absente");
  await page.aller(`${base}${adresse}`);
  await charge();
  page.verifier(!(await page.eval(AFFICHE)) && (await page.eval(`document.querySelector("[data-mosaune-fiche-affiche]").textContent.trim()`)) === "Film d'essai", "image manquante : jaquette locale gardée");
  page.verifier((await page.eval(`document.querySelector("[data-mosaune-fiche-fond]").children.length`)) === 0, "image manquante : pas de fond");
  page.verifier((await page.eval(IMAGES_CASSEES)).length === 0 && (await page.eval(ATTENTE)) === 0 && (await page.eval(SOUS)).includes("Réalisé par"), "image manquante : fiche montrée, aucune image cassée", await page.eval(IMAGES_CASSEES));
  await mode("");
  console.log("Chargement de la fiche : réussi.");
} finally {
  await fermer();
  serveur.stdin.end();
  await new Promise((r) => (serveur.exitCode !== null ? r() : serveur.once("exit", r)));
}
