// La fiche d’un film dans un vrai navigateur, sur le vrai noyau avec Films,
// face à une source de fiches fictive qui sert le vrai fiche.js (#17) : le
// titre et l’année choisis dans « Modifier » restent affichés une fois la
// fiche chargée, après modification, actualisation et rétablissement ; un
// logo choisi dans la source reste montré, avec le titre choisi pour texte.
// Puis le chargement : fiche en cache sans indicateur ni saut ; source lente,
// écran de chargement uni, puis fiche, affiche et boutons montrés ensemble,
// à leur place définitive ; échec, délai dépassé ou image manquante, page
// locale entière, lecture possible. Les transitions sont dans navigation.mjs.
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

  const MONTREE = `!document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`;

  async function charge() {
    await page.jusqua(`document.readyState === "complete" && !!document.querySelector("#fiche-en-ligne [data-fiche-chargee]") && ${MONTREE}`, "fiche fictive chargée");
  }
  // Le bouton envoie le formulaire ; la page suivante est un nouveau contenu.
  async function envoyer(bouton, message) {
    await page.eval(`document.querySelector("main").__avant = true`);
    await page.cliquer(bouton);
    await page.jusqua(`!document.querySelector("main").__avant && ${MONTREE}`, message);
    await charge();
  }
  async function modifier(titre, annee) {
    await page.cliquer(`document.querySelector('[popovertarget="modifier"]')`);
    await page.jusqua(`document.getElementById("modifier").matches(":popover-open")`, "fenêtre Modifier ouverte");
    await page.eval(`(() => { document.getElementById("modifier-titre-champ").value = ${JSON.stringify(titre)}; document.getElementById("modifier-annee").value = ${JSON.stringify(annee)}; return true; })()`);
    await envoyer(`document.querySelector('form[action$="/modifier"] button[type="submit"]')`, "modification enregistrée");
    await charge();
  }

  await page.aller(`${base}/x/films/bibliotheque`);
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
  // Chaque document note si l’écran de chargement a été visible, et les
  // décalages de mise en page qui ne suivent pas une action de l’utilisateur.
  await page.envoyer("Page.addScriptToEvaluateOnNewDocument", {
    source: `window.__attenteVue = false; window.__decalages = 0;
      new PerformanceObserver((l) => { for (const e of l.getEntries()) if (!e.hadRecentInput) window.__decalages += e.value; }).observe({ type: "layout-shift", buffered: true });
      (function veille() { const m = document.querySelector("main[data-mosaune-preparation]:not([data-mosaune-arrive])"); if (m && +getComputedStyle(m, "::after").opacity > 0.5) window.__attenteVue = true; requestAnimationFrame(veille); })();`,
  });
  const mode = (q) => page.eval(`fetch("/x/faux/mode?${q}", {method: "POST"}).then((r) => r.ok)`);
  const ATTENTE = `document.querySelectorAll("[data-mosaune-preparation], [data-mosaune-preparer], main[aria-busy]").length`;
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

  // 2. Source lente : écran uni, rien de la page à moitié faite, puis tout
  // ensemble et sans saut.
  const CACHES = `[...document.querySelectorAll("main > *")].every((e) => getComputedStyle(e).visibility === "hidden")`;
  await mode("lent=2500&affiche=ok");
  await page.aller(`${base}${adresse}`);
  await page.jusqua(`window.__attenteVue`, "lente : écran de chargement visible", 2000);
  page.verifier((await page.eval(`document.querySelector("main").getAttribute("aria-busy")`)) === "true" && (await page.eval(CACHES)), "lente : aucun contenu montré pendant l’attente");
  page.verifier(await page.eval(`!!document.querySelector("nav.mosaune-barre a")?.checkVisibility()`), "lente : barre latérale en place");
  await charge();
  page.verifier((await page.eval(ATTENTE)) === 0 && (await page.eval(SOUS)).includes("Réalisé par"), "lente : fiche montrée, attente terminée");
  page.verifier(await page.eval(`${AFFICHE}?.complete && ${AFFICHE}.naturalWidth > 0`), "lente : affiche montrée avec la fiche");
  page.verifier((await decalages()) < 0.01, "lente : pas de saut de mise en page", await decalages());

  await page.aller(`${base}${adresse}`);
  await page.jusqua(`window.__attenteVue`, "lente : écran de chargement visible", 2000);
  await page.cliquer(`document.querySelector('nav.mosaune-barre a[href="/x/films/"]')`);
  await page.jusqua(`location.pathname === "/x/films/" && !document.querySelector("#fiche-en-ligne")`, "lente : retour à Films pendant l’attente", 2000);
  await attendre(3000);
  page.verifier(await page.eval(`location.pathname === "/x/films/" && !document.querySelector("[data-mosaune-place], #fiche-en-ligne")`), "lente : la réponse tardive ne touche pas la page");

  // 3. Échec de la source, puis image manquante : la fiche locale reste
  // utilisable et l’attente se termine.
  await mode("echec=1");
  await page.aller(`${base}${adresse}`);
  await page.jusqua(`document.querySelector("#fiche-en-ligne").textContent.includes("n’a pas pu être chargée") && ${MONTREE}`, "échec : message");
  page.verifier((await page.eval(ATTENTE)) === 0 && !(await page.eval(`document.querySelector("#fiche-en-ligne").hasAttribute("aria-busy")`)), "échec : attente terminée");
  page.verifier((await page.eval(`${H1}.textContent`)) === "Film d'essai" && (await page.eval(`!!document.querySelector("#lire")`)), "échec : titre local et bouton Lire");
  await mode("affiche=absente");
  await page.aller(`${base}${adresse}`);
  await charge();
  page.verifier(!(await page.eval(AFFICHE)) && (await page.eval(`document.querySelector("[data-mosaune-fiche-affiche]").textContent.trim()`)) === "Film d'essai", "image manquante : jaquette locale gardée");
  page.verifier((await page.eval(`document.querySelector("[data-mosaune-fiche-fond]").children.length`)) === 0, "image manquante : pas de fond");
  page.verifier((await page.eval(IMAGES_CASSEES)).length === 0 && (await page.eval(ATTENTE)) === 0 && (await page.eval(SOUS)).includes("Réalisé par"), "image manquante : fiche montrée, aucune image cassée", await page.eval(IMAGES_CASSEES));
  // 4. et 5. (#20) Lire et Modifier sont montrés à leur place définitive :
  // grand logo (500 × 220) à la place du titre, et délai dépassé (8 s).
  const BOUTONS = `[document.querySelector("#lire"), document.querySelector('.mosaune-actions [popovertarget="modifier"]')].map((e) => { const b = e.getBoundingClientRect(); return [Math.round(b.left * 10) / 10, Math.round(b.top * 10) / 10]; })`;
  const LOGO = `document.querySelector("[data-mosaune-fiche-titre] img.mosaune-fiche-logo")`;
  const stables = async (nom) => {
    const avant = await page.eval(BOUTONS);
    await attendre(600);
    page.verifier(JSON.stringify(await page.eval(BOUTONS)) === JSON.stringify(avant) && (await decalages()) < 0.01, `${nom} : Lire et Modifier ne bougent plus`, [avant, await page.eval(BOUTONS), await decalages()]);
  };

  await mode("lent=1300&affiche=ok&logo=grand");
  await page.aller(`${base}${adresse}`);
  await page.jusqua(`window.__attenteVue`, "grand logo : écran de chargement visible", 1200);
  await charge();
  page.verifier(await page.eval(`${LOGO}?.complete && ${LOGO}.naturalWidth === 500`), "grand logo posé dès que la page est montrée");
  const logo = await page.eval(`(() => { const b = ${LOGO}.getBoundingClientRect(); return { l: Math.round(b.width), h: Math.round(b.height), alt: ${LOGO}.alt }; })()`);
  await stables("grand logo");
  page.verifier(logo.h >= 30 && logo.l >= 60 && logo.alt === "Titre TMDB", `grand logo : lisible (${logo.l} × ${logo.h})`, logo);

  await mode("lent=16000&affiche=ok");
  await page.aller(`${base}${adresse}`);
  await page.jusqua(`document.querySelector("#fiche-en-ligne").textContent.includes("n’a pas pu être chargée") && ${MONTREE}`, "délai de 8 s passé : page locale et message", 10000);
  page.verifier((await page.eval(ATTENTE)) === 0 && (await page.eval(SOUS)) === "", "délai passé : attente terminée, sous-titre vide");
  await stables("délai passé");
  await page.cliquer(`document.querySelector("#lire")`);
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "grand"`, "source en panne : le lecteur s’ouvre", 2000);
  // 6. (#21) Titre et sous-titre longs, en fenêtre étroite (390 × 844) puis
  // large : ils se lisent en entier, rien ne bouge.
  const TITRE_LONG = "Le Seigneur des anneaux : La Communauté de l’anneau";
  for (const [nom, taille] of [["étroite", { width: 390, height: 844, deviceScaleFactor: 1, mobile: true }], ["large", null]]) {
    if (taille) await page.envoyer("Emulation.setDeviceMetricsOverride", taille);
    else await page.envoyer("Emulation.clearDeviceMetricsOverride");
    await mode("lent=1000&affiche=ok&long=1");
    await page.aller(`${base}${adresse}`);
    await charge();
    const titre = await page.eval(`(() => { const h = ${H1}, s = document.querySelector("[data-mosaune-fiche-sous-titre]");
      return { texte: h.textContent, lignes: Math.round(h.getBoundingClientRect().height / parseFloat(getComputedStyle(h).lineHeight)), coupe: h.scrollWidth > h.clientWidth + 1 || s.scrollWidth > s.clientWidth + 1 || getComputedStyle(h).textOverflow === "ellipsis", sous: s.textContent }; })()`);
    await stables(`titre long, fenêtre ${nom}`);
    page.verifier(titre.texte === TITRE_LONG && titre.sous.includes("Fellowship of the Ring") && !titre.coupe, `titre long, fenêtre ${nom} : titre (${titre.lignes} lignes) et sous-titre entiers`, titre);
  }
  await mode("");
  console.log("Chargement de la fiche : réussi.");

  // 7. Fiche d’une personne : depuis la distribution d’un film, la page de
  // la personne montre le film de la bibliothèque avec son rôle, puis ce que
  // TMDB sait d’autre. Deux homonymes ont chacun leur page. TMDB hors ligne :
  // le film de la bibliothèque reste, l’attente se termine par un message.
  const CARTE = `document.querySelector("#personne-films a")`;
  const ROLE = `document.querySelector("#personne-films .mosaune-carte-personnage")?.textContent`;
  await page.aller(`${base}${adresse}`);
  await charge();
  await page.cliquer(`document.querySelector('[data-mosaune-fiche-suite] a[href="/x/films/personne/501"]')`);
  await page.jusqua(`location.pathname === "/x/films/personne/501" && ${H1}?.textContent === "Alex Martin" && !!${CARTE}`, "personne : page ouverte depuis la distribution");
  page.verifier((await page.eval(ROLE)) === "Le juge" && (await page.eval(`${CARTE}.pathname`)) === adresse, "personne : film de la bibliothèque, avec le rôle", await page.eval(ROLE));
  await page.jusqua(`!!document.querySelector("#tmdb-filmographie")`, "personne : informations TMDB ajoutées");
  await page.jusqua(MONTREE, "personne : page montrée");
  page.verifier((await page.eval(ATTENTE)) === 0 && (await page.eval(`document.querySelector("#personne-biographie").textContent`)).includes("501"), "personne : attente terminée, biographie à côté du portrait");

  await page.aller(`${base}/x/films/personne/502`);
  await page.jusqua(`${H1}?.textContent === "Alex Martin" && !!${CARTE}`, "homonyme : page chargée");
  page.verifier((await page.eval(ROLE)) === "Le pilote", "homonyme : sa propre page, son propre rôle", await page.eval(ROLE));

  await mode("personne=hors-ligne");
  await page.aller(`${base}/x/films/personne/502`);
  await page.jusqua(`document.querySelector("[data-mosaune-fiche-suite]").textContent.includes("n’ont pas pu être chargées") && ${MONTREE}`, "hors ligne : message");
  page.verifier((await page.eval(ATTENTE)) === 0 && (await page.eval(ROLE)) === "Le pilote", "hors ligne : attente terminée, film et rôle gardés");
  await mode("");
  console.log("Fiche d’une personne : réussi.");
} finally {
  await fermer();
  serveur.stdin.end();
  await new Promise((r) => (serveur.exitCode !== null ? r() : serveur.once("exit", r)));
}
