// Menus déroulants du noyau et modes d’affichage de la Bibliothèque, dans un
// vrai navigateur : souris, clavier, doigt, sans script, ordinateur et
// téléphone.
//
//   node tests/navigateur/affichage.mjs [navigateur] [dossier des captures]

import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";
import { preparer } from "./serveur.mjs";

const serveurs = preparer();
const base = await serveurs.demarrer("-films", "400");
const { page, fermer } = await ouvrir("Affichage", process.argv[2]);
const captures = process.argv[3];

try {
  const ecran = (width, height, mobile = false) => page.envoyer("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile });
  const capture = async (nom) => {
    if (!captures) return;
    await attendre(100);
    const { data } = await page.envoyer("Page.captureScreenshot", { format: "png" });
    writeFileSync(join(captures, `${nom}.png`), Buffer.from(data, "base64"));
  };
  const B = (nom) => `document.querySelector('select[name="${nom}"] + .mosaune-deroulant')`;
  const LISTE = `document.querySelector(".mosaune-deroulant-liste:popover-open")`;
  const ACTIF = `document.getElementById(document.activeElement.getAttribute("aria-activedescendant"))`;
  const valeur = (nom) => page.eval(`document.querySelector('select[name="${nom}"]').value`);
  const ouverte = async (nom, message) => {
    await page.jusqua(`${B(nom)}.getAttribute("aria-expanded") === "true" && !!${LISTE}`, message);
    await page.eval(`new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(true))))`);
  };
  const fermee = (message) => page.jusqua(`!${LISTE} && !document.querySelector('.mosaune-deroulant[aria-expanded="true"]')`, message);
  const place = (nom) => page.eval(`(() => { const b = ${B(nom)}.getBoundingClientRect(), l = ${LISTE}.getBoundingClientRect(); return { dessous: l.top >= b.bottom, dessus: l.bottom <= b.top, dedans: l.top >= 0 && l.left >= 0 && l.bottom <= innerHeight && l.right <= document.documentElement.clientWidth, large: l.width >= b.width - 1, l: [l.top, l.bottom, l.left, l.right], b: [b.top, b.bottom] }; })()`);
  const charge = (nom, v, message) => page.jusqua(`document.readyState === "complete" && document.querySelector('select[name="${nom}"]')?.value === ${JSON.stringify(v)} && location.search.includes("${nom}=${encodeURIComponent(v)}") && !!${B(nom)}`, message);
  const sansDebord = async (nom) => page.verifier(await page.eval(`document.documentElement.scrollWidth <= innerWidth`), `${nom} : rien ne dépasse en largeur`, await page.eval(`[document.documentElement.scrollWidth, innerWidth]`));

  // 1. Souris.
  await ecran(1280, 800);
  await page.aller(`${base}/x/films/bibliotheque`);
  page.verifier(await page.eval(`(() => { const s = [...document.querySelectorAll("main select")]; return s.length === 6 && s.every((x) => x.nextElementSibling.matches(".mosaune-deroulant") && x.offsetWidth <= 1 && x.tabIndex === -1); })()`), "chaque select a son bouton");
  await page.cliquer(B("tri"));
  await ouverte("tri", "liste ouverte au clic");
  const options = await page.eval(`[...${LISTE}.querySelectorAll("[role=option]")].map((o) => o.textContent + (o.getAttribute("aria-selected") === "true" ? "*" : ""))`);
  page.verifier(options.join("|") === "Titre*|Date d’ajout|Date du fichier|Date de sortie|Note|Durée", "les six tris, celui en cours marqué", options);
  let p = await place("tri");
  page.verifier(p.dessous && p.dedans && p.large, "liste sous le bouton, dans la fenêtre", p);
  page.verifier(await page.eval(`(() => { const t = document.createElement("i"); t.style.background = "var(--mosaune-surface-2)"; document.body.append(t); const ok = getComputedStyle(t).backgroundColor === getComputedStyle(${LISTE}).backgroundColor && parseFloat(getComputedStyle(${LISTE}).borderRadius) > 0; t.remove(); return ok; })()`), "couleurs et arrondis du thème");
  page.verifier(await page.eval(`(() => { const b = ${B("tri")}, l = ${LISTE}; const nom = document.getElementById(b.getAttribute("aria-labelledby")); return b.getAttribute("role") === "combobox" && b.getAttribute("aria-controls") === l.id && l.getAttribute("role") === "listbox" && nom.textContent === "Trier par" && ${ACTIF}.textContent === "Titre"; })()`), "rôles et nom accessibles");
  await capture("menu-tri");
  await page.cliquer(B("tri"));
  await fermee("le bouton referme sa liste");
  await page.cliquer(B("tri"));
  await ouverte("tri", "rouverte");
  await page.cliquer(`document.querySelector("h1")`);
  await fermee("un clic ailleurs ferme");
  page.verifier((await valeur("tri")) === "titre", "fermer ne change rien");
  await page.cliquer(`document.querySelector('select[name="tri"]').closest("label").querySelector("span")`);
  page.verifier(await page.eval(`document.activeElement === ${B("tri")}`), "l’étiquette mène au bouton");
  await page.cliquer(B("tri"));
  await ouverte("tri", "rouverte");
  await page.cliquer(`[...${LISTE}.querySelectorAll("[role=option]")].find((o) => o.textContent === "Note")`);
  await charge("tri", "note", "option choisie à la souris");
  page.verifier(await page.eval(`document.activeElement === ${B("tri")} && ${B("tri")}.textContent === "Note"`), "le bouton garde le focus et montre le choix");

  // 2. Clavier.
  await page.touche("ArrowDown");
  await ouverte("tri", "Flèche bas ouvre");
  page.verifier((await page.eval(`${ACTIF}.textContent`)) === "Note", "ouverte sur le choix en cours");
  await page.touche("ArrowDown");
  await page.touche("ArrowDown");
  page.verifier((await page.eval(`${ACTIF}.textContent`)) === "Durée", "arrêt à la dernière option");
  await page.touche("Escape");
  await fermee("Échap ferme");
  page.verifier((await valeur("tri")) === "note" && (await page.eval(`document.activeElement === ${B("tri")}`)), "Échap ne change rien et garde le focus");
  await page.touche("d");
  await ouverte("tri", "une lettre ouvre");
  const premier = await page.eval(`${ACTIF}.textContent`);
  await page.touche("d");
  const second = await page.eval(`${ACTIF}.textContent`);
  page.verifier(premier === "Durée" && second === "Date d’ajout", "une lettre répétée passe à l’option suivante", [premier, second]);
  await page.touche("Home");
  await page.touche("Enter");
  await charge("tri", "titre", "Entrée choisit");
  await page.eval(`(document.querySelector("details").open = true)`);
  await page.eval(`(${B("genre")}.focus(), true)`);
  await page.touche(" ");
  await ouverte("genre", "Espace ouvre");
  await page.touche("ArrowDown");
  await page.touche(" ");
  await charge("genre", "Action", "Espace choisit, sans rouvrir");
  await fermee("liste fermée après le choix");
  await page.touche("ArrowDown");
  await ouverte("genre", "rouverte au clavier");
  await page.touche("Tab");
  await fermee("Tab ferme");
  page.verifier(await page.eval(`document.activeElement === ${B("decennie")}`), "Tab passe au menu suivant");

  // 3. Longue liste : nombres à droite, titre de groupe absent ici, hauteur
  // limitée, ouverture vers le haut quand il manque de place en bas.
  await page.aller(`${base}/x/films/bibliotheque`);
  await page.eval(`(document.querySelector("details").open = true)`);
  await page.cliquer(B("annee"));
  await ouverte("annee", "années");
  p = await page.eval(`(() => { const l = ${LISTE}; return { defile: l.scrollHeight > l.clientHeight, haut: l.offsetHeight, nombre: l.querySelectorAll("[role=option]")[1].querySelector(".mosaune-deroulant-nombre")?.textContent, texte: l.querySelectorAll("[role=option]")[1].querySelector(".mosaune-deroulant-texte").textContent }; })()`);
  page.verifier(p.defile && p.haut <= 353 && /^\d+$/.test(p.nombre) && /^\d{4}$/.test(p.texte), "liste défilante, nombre à part", p);
  await page.touche("End");
  page.verifier(await page.eval(`(() => { const o = ${ACTIF}.getBoundingClientRect(), l = ${LISTE}.getBoundingClientRect(); return o.top >= l.top && o.bottom <= l.bottom + 1; })()`), "Fin : l’option désignée est visible");
  await capture("menu-annees");
  await page.touche("Escape");
  await ecran(1280, 460);
  await page.eval(`(window.scrollTo(0, 0), true)`);
  await page.cliquer(B("annee"));
  await ouverte("annee", "fenêtre basse");
  p = await place("annee");
  page.verifier(p.dessus && p.dedans, "peu de place en bas : liste au-dessus, dans la fenêtre", p);
  await page.touche("Escape");
  await fermee("refermée");

  // Le composant, seul, dans une page quelconque : ajouté après coup, avec
  // groupe, option impossible et options changées.
  await page.aller(`${base}/`);
  await page.eval(`(() => {
    const p = document.createElement("p");
    p.innerHTML = '<label for="essai">Essai</label> <select id="essai" name="essai" data-mosaune-deroulant><option value="a">Un</option><optgroup label="Groupe"><option value="b" disabled>Deux</option><option value="c">Trois</option></optgroup></select>';
    window.__evenements = [];
    for (const t of ["input", "change"]) p.addEventListener(t, (ev) => window.__evenements.push(t + ev.target.value));
    document.querySelector("main").prepend(p);
    return true;
  })()`);
  await page.jusqua(`!!${B("essai")}`, "menu équipé à son ajout");
  await page.cliquer(B("essai"));
  await ouverte("essai", "menu seul ouvert");
  page.verifier(await page.eval(`${LISTE}.querySelector("[role=group]").getAttribute("aria-label") === "Groupe" && ${LISTE}.querySelectorAll("[role=option]")[1].getAttribute("aria-disabled") === "true"`), "groupe et option impossible annoncés");
  await page.cliquer(`${LISTE}.querySelectorAll("[role=option]")[1]`);
  page.verifier((await valeur("essai")) === "a" && (await page.eval(`!!${LISTE}`)), "une option impossible n’est pas choisie");
  await page.touche("ArrowDown");
  await page.touche("Enter");
  page.verifier((await page.eval(`window.__evenements.join()`)) === "inputc,changec", "option impossible sautée, événements du select émis", await page.eval(`window.__evenements`));
  await page.eval(`(document.querySelector("#essai [value=c]").textContent = "Trois bis", true)`);
  await page.jusqua(`${B("essai")}.textContent === "Trois bis"`, "le bouton suit un changement des options");

  // Options changées pendant que la liste est ouverte : l’option désignée est
  // reconnue par sa valeur, pas par sa place.
  await page.eval(`(() => {
    const s = document.querySelector("#essai");
    window.__remplir = (valeurs, choisie) => s.replaceChildren(...valeurs.map((v) => new Option("Option " + v + " (" + window.__tour + ")", v, false, v === choisie)));
    window.__tour = 1;
    window.__suite = Array.from({ length: 40 }, (_, i) => "v" + i);
    window.__remplir(window.__suite, "v0");
    window.__evenements = [];
    return true;
  })()`);
  const texte = () => page.eval(`${ACTIF}?.textContent`);
  const vue = () => page.eval(`(() => { const o = ${ACTIF}.getBoundingClientRect(), l = ${LISTE}.getBoundingClientRect(); return { haut: Math.round(o.top - l.top), visible: o.top >= l.top && o.bottom <= l.bottom + 1, focus: document.activeElement === ${B("essai")}, ouverte: ${B("essai")}.getAttribute("aria-expanded"), marquees: ${LISTE}.querySelectorAll("[data-actif]").length }; })()`);
  await page.jusqua(`${B("essai")}.textContent.startsWith("Option v0")`, "nouvelles options");
  await page.cliquer(B("essai"));
  await ouverte("essai", "longue liste ouverte");
  await page.touche("End");
  for (let i = 0; i < 3; i++) await page.touche("ArrowUp");
  const placeAvant = await vue();
  await page.eval(`(window.__tour = 2, window.__remplir(["neuve", ...window.__suite.filter((v) => v !== "v3" && v !== "v4" && v !== "v5")], "v0"), true)`);
  await page.jusqua(`${ACTIF}?.textContent === "Option v36 (2)"`, "l’option désignée le reste quand les places changent");
  const placeApres = await vue();
  page.verifier(placeApres.visible && placeApres.focus && placeApres.ouverte === "true" && placeApres.marquees === 1 && Math.abs(placeApres.haut - placeAvant.haut) <= 1, "elle reste visible, à la même hauteur, avec le focus", [placeAvant, placeApres]);
  await page.touche("ArrowDown");
  page.verifier((await texte()) === "Option v37 (2)", "les flèches repartent de cette option");
  await page.eval(`(window.__tour = 3, window.__remplir(window.__suite.filter((v) => v !== "v37"), "v0"), true)`);
  await page.jusqua(`${ACTIF}?.textContent === "Option v0 (3)"`, "option désignée disparue : le choix en cours est désigné");
  page.verifier((await vue()).visible && (await vue()).focus, "le choix en cours est montré");
  await page.touche("Enter");
  await fermee("Entrée ferme");
  page.verifier((await valeur("essai")) === "v0" && (await page.eval(`window.__evenements.length`)) === 0, "option disparue : Entrée ne choisit rien d’autre");

  // Le même cas dans la Bibliothèque : une suite arrive et met à jour les
  // nombres pendant que l’utilisateur désigne une année.
  await page.aller(`${base}/x/films/bibliotheque?taille=liste`);
  await page.eval(`(document.querySelector("details").open = true)`);
  const modifie = await page.eval(`(async () => {
    const fiche = document.querySelectorAll("#films a")[10].href.split("?")[0];
    const r = await fetch(fiche + "/modifier", { method: "POST", body: new URLSearchParams({ revision: "0", titre: "Essai 0011", tri: "Essai 0011", annee: "2002" }) });
    const vrai = window.fetch;
    window.fetch = async (...a) => { if (String(a[0]).includes("depuis=")) await new Promise((r) => (window.__liberer = r)); return vrai(...a); };
    window.scrollTo(0, document.documentElement.scrollHeight);
    return r.status;
  })()`);
  page.verifier(modifie === 200, "film modifié : les nombres des années vont changer", modifie);
  await page.jusqua(`!!window.__liberer`, "suite demandée, réponse retenue");
  await page.eval(`(window.scrollTo(0, 0), true)`);
  await page.cliquer(B("annee"));
  await ouverte("annee", "années");
  await page.touche("End");
  await page.touche("ArrowUp");
  const annee = await page.eval(`${ACTIF}.querySelector(".mosaune-deroulant-texte").textContent`);
  await page.eval(`(window.__nombres = ${LISTE}.textContent, window.__liberer(), true)`);
  await page.jusqua(`document.querySelectorAll("#films > li").length === 240 && ${LISTE}.textContent !== window.__nombres`, "suite reçue, nombres mis à jour dans la liste ouverte");
  page.verifier((await page.eval(`${ACTIF}?.querySelector(".mosaune-deroulant-texte").textContent`)) === annee, "l’année désignée le reste", annee);
  await page.touche("Enter");
  await charge("annee", annee, "Entrée filtre sur l’année désignée");

  // 4. Modes d’affichage.
  await ecran(1280, 800);
  await page.aller(`${base}/x/films/bibliotheque`);
  const M = (v) => `document.getElementById("mode-${v}")`;
  const mode = async (v) => {
    await page.cliquer(M(v));
    await page.jusqua(`document.readyState === "complete" && document.getElementById("films")?.dataset.taille === "${v}" && location.search.includes("taille=${v}") && ${M(v)}.getAttribute("aria-current") === "true"`, `mode ${v}`);
  };
  const colonnes = () => page.eval(`getComputedStyle(document.getElementById("films")).gridTemplateColumns.split(" ").length`);
  const nombre = {};
  for (const v of ["petite", "normale", "grande", "liste"]) {
    await mode(v);
    nombre[v] = await colonnes();
    page.verifier((await page.eval(`document.querySelectorAll('.mosaune-modes [aria-current="true"]').length`)) === 1 && (await page.eval(`document.activeElement === ${M(v)}`)), `${v} : seul mode actif, focus gardé`);
    page.verifier(await page.eval(`getComputedStyle(${M(v)}).backgroundColor !== getComputedStyle(document.querySelector(".mosaune-modes > a:not([aria-current])")).backgroundColor`), `${v} : mode actif visible`);
    await page.aller(`${base}/x/films/bibliotheque`);
    page.verifier((await page.eval(`document.getElementById("films").dataset.taille`)) === v, `${v} : gardé à la visite suivante`);
  }
  page.verifier(nombre.petite > nombre.normale && nombre.normale > nombre.grande && nombre.liste === 1, "grille dense, intermédiaire, large, puis une ligne par film", nombre);
  const noms = await page.eval(`[...document.querySelectorAll(".mosaune-modes > a")].map((a) => a.textContent)`);
  page.verifier(noms.join("|") === "Petites affiches|Moyennes affiches|Grandes affiches|Liste", "noms accessibles des modes", noms);
  const bulle = () => page.eval(`getComputedStyle(${M("grande")}, "::after").visibility`);
  await page.cliquer(`document.querySelector("h1")`);
  const [cachee, m] = [await bulle(), await page.eval(`(() => { const b = ${M("grande")}.getBoundingClientRect(); return { x: b.left + b.width / 2, y: b.top + b.height / 2 }; })()`)];
  await page.envoyer("Input.dispatchMouseEvent", { type: "mouseMoved", ...m });
  await page.jusqua(`getComputedStyle(${M("grande")}, "::after").visibility === "visible"`, "infobulle au survol");
  page.verifier(cachee === "hidden", "infobulle au survol seulement");
  await capture("liste");
  page.verifier(await page.eval(`(() => { const c = document.querySelector('#films a:has(.mosaune-carte-note)'); const r = (s) => c.querySelector(s).getBoundingClientRect(); const t = r(".mosaune-carte-titre"); return !!c.querySelector(".mosaune-carte-duree") && !!c.querySelector(".mosaune-carte-genres") && r(".mosaune-jaquette").width < 60 && r(".mosaune-carte-note").left > t.right && Math.abs(r(".mosaune-carte-note").top - t.top) < 12; })()`), "liste : miniature, titre, durée, genres et note sur une ligne");

  // La suite et le retour, en liste comme en grille.
  for (const v of ["liste", "petite", "grande"]) {
    if ((await page.eval(`document.getElementById("films").dataset.taille`)) !== v) await mode(v);
    await page.eval(`(window.scrollTo(0, document.documentElement.scrollHeight), true)`);
    await page.jusqua(`document.querySelectorAll("#films > li").length >= 240`, `${v} : la suite arrive`);
    if (v === "liste") page.verifier(await page.eval(`!!document.querySelectorAll("#films > li")[200].querySelector(".mosaune-carte-duree")`), "liste : détails aussi dans la suite");
    const LOIN = `document.querySelectorAll("#films a")[200]`;
    await page.eval(`(${LOIN}.scrollIntoView({ block: "center" }), true)`);
    await attendre(400);
    const y = await page.eval(`scrollY`);
    await page.cliquer(LOIN);
    await page.jusqua(`location.pathname.includes("/fiche/") && document.readyState === "complete" && !!document.querySelector("[data-fiche-chargee]")`, "fiche ouverte");
    await page.cliquer(`document.querySelector(".mosaune-fil a")`);
    await page.jusqua(`document.querySelectorAll("#films > li").length >= 240 && document.readyState === "complete" && Math.abs(scrollY - ${y}) <= 40`, `${v} : retour à la même place`, 5000, `[scrollY, ${y}]`);
    page.verifier(true, `${v} : suite et retour à la même place`);
  }

  // 5. Téléphone, au doigt.
  await ecran(375, 740, true);
  await page.envoyer("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 1 });
  const toucher = async (element) => {
    const c = await page.eval(`(() => { const e = ${element}; e.scrollIntoView({ block: "nearest" }); const b = e.getBoundingClientRect(); return { x: b.left + b.width / 2, y: b.top + b.height / 2 }; })()`);
    await page.envoyer("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [c] });
    await page.envoyer("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  };
  await page.aller(`${base}/x/films/bibliotheque?taille=liste`);
  await sansDebord("téléphone, liste");
  page.verifier(await page.eval(`(() => { const c = document.querySelector('#films a:has(.mosaune-carte-note)'); const r = (s) => c.querySelector(s).getBoundingClientRect(); return r(".mosaune-carte-note").top > r(".mosaune-carte-titre").top + 8 && r(".mosaune-carte-genres").right <= innerWidth; })()`), "téléphone : détails sous le titre");
  await capture("telephone-liste");
  await toucher(B("tri"));
  await ouverte("tri", "liste ouverte au doigt");
  p = await place("tri");
  page.verifier(p.dedans, "téléphone : liste dans la fenêtre", p);
  page.verifier(await page.eval(`${LISTE}.querySelector("[role=option]").offsetHeight >= 44`), "options assez hautes pour le doigt");
  await capture("telephone-menu");
  await toucher(`document.querySelector("h1")`);
  await fermee("toucher ailleurs ferme");
  await toucher(B("tri"));
  await ouverte("tri", "rouverte au doigt");
  await toucher(`[...${LISTE}.querySelectorAll("[role=option]")].find((o) => o.textContent === "Durée")`);
  await charge("tri", "duree", "option choisie au doigt");
  await sansDebord("téléphone, après un choix");
  await page.envoyer("Emulation.setTouchEmulationEnabled", { enabled: false });

  // 6. Sans script : select du navigateur et liens des modes.
  await ecran(1280, 800);
  await page.envoyer("Emulation.setScriptExecutionDisabled", { value: true });
  await page.envoyer("Page.navigate", { url: `${base}/x/films/bibliotheque?taille=normale&tri=note` });
  await page.jusqua(`location.search === "?taille=normale&tri=note" && document.readyState === "complete"`, "page sans script");
  page.verifier(await page.eval(`(() => { const s = document.querySelector('select[name="tri"]'); return s.offsetWidth > 60 && !document.querySelector(".mosaune-deroulant"); })()`), "sans script : le select du navigateur reste utilisable");
  await page.cliquer(M("liste"));
  await page.jusqua(`document.getElementById("films")?.dataset.taille === "liste" && document.querySelector('select[name="tri"]').value === "note"`, "sans script : les modes fonctionnent");
  await page.envoyer("Emulation.setScriptExecutionDisabled", { value: false });

  if (captures) {
    for (const theme of ["terre", "canard", "sapin", "brique"]) {
      for (const teinte of ["clair", "sombre"]) {
        await page.aller(`${base}/x/films/bibliotheque?taille=${teinte === "clair" ? "liste" : "petite"}&genre=Drame&tri=titre`);
        await page.eval(`(() => { const d = document.documentElement.dataset; d.mosauneTheme = "${theme}"; d.mosauneMode = "${teinte}"; return true; })()`);
        await page.cliquer(B(teinte === "clair" ? "tri" : "genre"));
        await capture(`affichage-${theme}-${teinte}`);
        await page.touche("Escape");
      }
    }
  }
  console.log("Menus déroulants et modes d’affichage vérifiés.");
} finally {
  await fermer();
  await serveurs.arreter();
}
