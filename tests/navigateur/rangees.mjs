// Commandes montrées au survol, dans un vrai navigateur, sur le vrai noyau
// avec Films et une source de fiches fictive :
//
// - rangées horizontales (distribution, suggestions, filmographie) : flèches
//   au survol de la souris, seulement vers où il reste du contenu ; molette
//   verticale qui fait défiler la rangée survolée, puis rend la main à la
//   page au bout ; petits pas de molette tous comptés ; molette au-dessus
//   des flèches ; page qui défile normalement hors de la rangée ; flèches
//   au clavier ; rien d'affiché au doigt, où les cartes s'aimantent ;
// - rond de lecture sur l'affiche : au survol et au clavier seulement, sur
//   ordinateur comme sur un appareil hybride qui se dit sans survol ; au
//   doigt, jamais affiché, et toucher l'affiche lance quand même la lecture ;
// - fiche d'une personne : biographie à droite du portrait, dans sa hauteur,
//   « Voir plus » seulement si elle dépasse ; courte, longue, absente ; sur
//   ordinateur et téléphone ; bouton Modifier au survol, au clavier, au doigt.
//
//   node tests/navigateur/rangees.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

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

// Un appareil hybride (PC tactile) : le navigateur se dit sans survol, même
// quand une souris est utilisée.
const TITRE = `document.querySelector("[data-mosaune-fiche-titre]")`;

const HYBRIDE = [
  { name: "hover", value: "none" },
  { name: "any-hover", value: "none" },
  { name: "pointer", value: "coarse" },
];

const { page, fermer } = await ouvrir("Rangées et survol", process.argv[2]);
try {
  const mode = (q) => page.eval(`fetch("/x/faux/mode?${q}", {method: "POST"}).then((r) => r.ok)`);
  const souris = (x, y) => page.envoyer("Input.dispatchMouseEvent", { type: "mouseMoved", x, y });
  const molette = (x, y, dy) => page.envoyer("Input.dispatchMouseEvent", { type: "mouseWheel", x, y, deltaX: 0, deltaY: dy });
  async function toucher(x, y) {
    await page.envoyer("Input.dispatchTouchEvent", { type: "touchStart", touchPoints: [{ x, y }] });
    await page.envoyer("Input.dispatchTouchEvent", { type: "touchEnd", touchPoints: [] });
  }
  const opacite = (el) => page.eval(`+getComputedStyle(${el}).opacity`);
  // Les transitions d'opacité durent 0,15 à 0,18 s.
  const apres = () => attendre(300);
  const boite = (el) => page.eval(`(() => { const b = ${el}.getBoundingClientRect(); return { x: b.left + b.width / 2, y: b.top + b.height / 2, haut: b.top, bas: b.bottom, gauche: b.left }; })()`);
  const auCentre = (el) => page.eval(`(${el}.scrollIntoView({ block: "center" }), true)`);

  const DISTRIB = `document.querySelector("[data-mosaune-fiche-suite] .mosaune-rangee")`;
  const SUGGESTIONS = `document.querySelector("#suggestions")`;
  const fleche = (rangee, sens) => `${rangee}.parentElement.querySelector(".mosaune-rangee-${sens}")`;
  // Visible : affichée, avec une taille, opaque (une flèche en display: none
  // garde son opacité calculée).
  const visible = async (el) => (await page.eval(`(() => { const e = ${el}, s = getComputedStyle(e), b = e.getBoundingClientRect(); return !e.hidden && s.display !== "none" && s.visibility !== "hidden" && b.width > 0 && +s.opacity > 0.99; })()`));
  const AFFICHE = `document.querySelector(".mosaune-fiche-affiche")`;
  const LECTURE = `document.querySelector(".mosaune-affiche-lecture")`;

  await page.aller(`${base}/x/films/bibliotheque`);
  const film = await page.eval(`document.querySelector("#films a").href`);
  async function ouvrirFilm() {
    await page.aller(film);
    await page.jusqua(`document.readyState === "complete" && !!document.querySelector("#fiche-en-ligne [data-fiche-chargee]") && !!${DISTRIB}?.hasAttribute("data-mosaune-equipee")`, "fiche chargée");
    // De la place sous la page : elle peut toujours défiler, quelle que soit
    // la hauteur du texte (polices du système).
    await page.eval(`(document.body.style.paddingBottom = "150vh", true)`);
  }

  // 1. Rangées, avec la souris, sur ordinateur puis sur un appareil hybride.
  await mode("rangees=longues&affiche=ok");
  for (const [nom, media] of [["appareil hybride", HYBRIDE], ["ordinateur", []]]) {
    await page.envoyer("Emulation.setEmulatedMedia", { features: media });
    await ouvrirFilm();
    await auCentre(DISTRIB);
    await souris(2, 2);
    await apres();
    page.verifier((await opacite(fleche(DISTRIB, "avant"))) === 0, `${nom} : flèches cachées hors survol`);
    let r = await boite(DISTRIB);
    await souris(r.x, r.y);
    await apres();
    page.verifier((await visible(fleche(DISTRIB, "avant"))) && (await page.eval(`${fleche(DISTRIB, "arriere")}.hidden`)), `${nom} : au survol, une flèche vers la suite seulement`);

    // La molette sur la rangée la fait défiler, pas la page.
    const y0 = await page.eval(`scrollY`);
    await molette(r.x, r.y, 120);
    await page.jusqua(`${DISTRIB}.scrollLeft > 0`, `${nom} : la molette fait défiler la rangée`);
    page.verifier((await page.eval(`scrollY`)) === y0, `${nom} : la page n’a pas défilé`, [y0, await page.eval(`scrollY`)]);
    await apres();
    page.verifier(await visible(fleche(DISTRIB, "arriere")), `${nom} : flèche arrière une fois la rangée avancée`);
    page.verifier((await page.eval(`document.documentElement.dataset.mosaunePointeur`)) === "souris", `${nom} : pointeur souris reconnu`);

    // La flèche fait défiler d'une largeur.
    const avantClic = await page.eval(`${DISTRIB}.scrollLeft`);
    const f = await boite(fleche(DISTRIB, "avant"));
    await souris(f.x, f.y);
    await page.envoyer("Input.dispatchMouseEvent", { type: "mousePressed", x: f.x, y: f.y, button: "left", clickCount: 1 });
    await page.envoyer("Input.dispatchMouseEvent", { type: "mouseReleased", x: f.x, y: f.y, button: "left", clickCount: 1 });
    await page.jusqua(`${DISTRIB}.scrollLeft > ${avantClic} + 200`, `${nom} : la flèche fait défiler la rangée`);

    // Au bout, la molette rend la main à la page.
    await page.eval(`(${DISTRIB}.scrollLeft = ${DISTRIB}.scrollWidth, true)`);
    await apres();
    r = await boite(DISTRIB);
    await souris(r.x, r.y);
    await apres();
    page.verifier((await page.eval(`${fleche(DISTRIB, "avant")}.hidden`)) && (await visible(fleche(DISTRIB, "arriere"))), `${nom} : au bout, plus de flèche vers la suite`);
    const y1 = await page.eval(`scrollY`);
    const fin = await page.eval(`${DISTRIB}.scrollLeft`);
    await molette(r.x, r.y, 120);
    await page.jusqua(`scrollY > ${y1}`, `${nom} : au bout de la rangée, la page défile`, 10000, `[scrollY, document.documentElement.scrollHeight - innerHeight, ${DISTRIB}.scrollLeft, ${DISTRIB}.scrollWidth - ${DISTRIB}.clientWidth]`);
    page.verifier((await page.eval(`${DISTRIB}.scrollLeft`)) === fin, `${nom} : la rangée est restée au bout`);

    // Au-dessus de la rangée, la page défile normalement.
    await page.eval(`(${DISTRIB}.scrollLeft = 0, true)`);
    await auCentre(DISTRIB);
    r = await boite(DISTRIB);
    const titre = await boite(`${DISTRIB}.closest("section").querySelector("h2")`);
    const y2 = await page.eval(`scrollY`);
    await molette(r.x, titre.y, 120);
    await page.jusqua(`scrollY > ${y2}`, `${nom} : hors de la rangée, la page défile`);
    page.verifier((await page.eval(`${DISTRIB}.scrollLeft`)) === 0, `${nom} : hors de la rangée, la rangée ne bouge pas`);

    // Petits pas de molette : chacun compte, l'aimantation des cartes (au
    // doigt seulement) ne ramène pas la rangée en arrière. Et la molette
    // au-dessus d'une flèche fait défiler la rangée, pas la page.
    for (const [rangee, nomRangee] of [[DISTRIB, "distribution"], [SUGGESTIONS, "suggestions"]]) {
      for (const pas of [15, 40, 60]) {
        await page.eval(`(${rangee}.scrollLeft = 0, true)`);
        await auCentre(rangee);
        const b = await boite(rangee);
        await souris(b.x, b.y);
        await apres();
        const y = await page.eval(`scrollY`);
        for (let i = 0; i < 8; i++) {
          await molette(b.x, b.y, pas);
          await attendre(50);
        }
        await apres();
        const x = await page.eval(`${rangee}.scrollLeft`);
        const dy = (await page.eval(`scrollY`)) - y;
        page.verifier(Math.abs(x - 8 * pas) <= 2 && dy === 0, `${nom}, ${nomRangee} : huit pas de ${pas} font avancer la rangée de ${8 * pas} px`, [x, dy, await page.eval(`getComputedStyle(${rangee}).scrollSnapType`)]);
      }
      await page.eval(`(${rangee}.scrollLeft = 0, true)`);
      await apres();
      const f = await boite(fleche(rangee, "avant"));
      await souris(f.x, f.y);
      await apres();
      const surFleche = await page.eval(`document.elementFromPoint(${f.x}, ${f.y})?.closest(".mosaune-rangee-fleche") === ${fleche(rangee, "avant")}`);
      const y = await page.eval(`scrollY`);
      await molette(f.x, f.y, 120);
      await apres();
      const x = await page.eval(`${rangee}.scrollLeft`);
      const dy = (await page.eval(`scrollY`)) - y;
      page.verifier(surFleche && Math.abs(x - 120) <= 2 && dy === 0, `${nom}, ${nomRangee} : la molette sur la flèche fait défiler la rangée`, [surFleche, x, dy]);
    }
  }
  await page.envoyer("Emulation.setEmulatedMedia", { features: [] });

  // Rangée courte : aucune flèche.
  await mode("affiche=ok");
  await ouvrirFilm();
  await auCentre(SUGGESTIONS);
  let r = await boite(SUGGESTIONS);
  await souris(r.x, r.y);
  await apres();
  page.verifier((await page.eval(`${fleche(SUGGESTIONS, "avant")}.hidden && ${fleche(SUGGESTIONS, "arriere")}.hidden`)), "rangée courte : aucune flèche");
  const y3 = await page.eval(`scrollY`);
  await molette(r.x, r.y, 120);
  await page.jusqua(`scrollY > ${y3}`, "rangée courte : la molette fait défiler la page");

  // 2. Clavier : passer d'un lien à l'autre de la rangée montre les flèches.
  await mode("rangees=longues&affiche=ok");
  await ouvrirFilm();
  await souris(2, 2);
  let tab = 0;
  while (!(await page.eval(`!!document.activeElement?.closest(".mosaune-rangee")`)) && tab++ < 40) await page.touche("Tab");
  await apres();
  page.verifier(await visible(fleche(DISTRIB, "avant")), "clavier : les flèches se montrent quand un lien de la rangée a le focus");

  // 3. Rond de lecture : au survol, sur ordinateur et appareil hybride.
  for (const [nom, media] of [["appareil hybride", HYBRIDE], ["ordinateur", []]]) {
    await page.envoyer("Emulation.setEmulatedMedia", { features: media });
    await ouvrirFilm();
    await page.eval(`(scrollTo(0, 0), true)`);
    await souris(2, 2);
    await apres();
    page.verifier((await opacite(LECTURE)) === 0, `${nom} : rond de lecture caché hors survol`, await opacite(LECTURE));
    const a = await boite(AFFICHE);
    await souris(a.x, a.y);
    await apres();
    page.verifier((await opacite(LECTURE)) === 1, `${nom} : rond de lecture au survol de l’affiche`, await opacite(LECTURE));
    await souris(a.x, a.bas + 200);
    await apres();
    page.verifier((await opacite(LECTURE)) === 0, `${nom} : rond retiré quand la souris quitte l’affiche`, await opacite(LECTURE));
  }
  await page.envoyer("Emulation.setEmulatedMedia", { features: [] });
  // Au clavier.
  await ouvrirFilm();
  await souris(2, 2);
  tab = 0;
  while (!(await page.eval(`document.activeElement?.classList.contains("mosaune-fiche-affiche")`)) && tab++ < 40) await page.touche("Tab");
  await apres();
  page.verifier((await opacite(LECTURE)) === 1, "clavier : rond de lecture quand l’affiche a le focus");

  // 4. Au doigt, sur téléphone : ni rond permanent, ni flèches ; toucher
  // l'affiche lance la lecture ; les boutons sont alignés sur l'affiche.
  await page.envoyer("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });
  await page.envoyer("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 5 });
  await page.envoyer("Emulation.setEmulatedMedia", { features: HYBRIDE });
  await ouvrirFilm();
  await apres();
  page.verifier((await opacite(LECTURE)) === 0, "téléphone : pas de rond de lecture permanent sur l’affiche", await opacite(LECTURE));
  const lire = await boite(`document.querySelector("#lire")`);
  const affiche = await boite(AFFICHE);
  page.verifier(Math.abs(lire.gauche - affiche.gauche) < 1, "téléphone : Lire aligné sur le bord gauche de l’affiche", [lire.gauche, affiche.gauche]);
  // Une personne sans lien : le toucher ne change pas de page.
  const SANS_LIEN = `${DISTRIB}.children[4]`;
  await page.eval(`(${SANS_LIEN}.scrollIntoView({ block: "center", inline: "center" }), true)`);
  r = await boite(SANS_LIEN);
  await toucher(r.x, r.y);
  await apres();
  page.verifier((await page.eval(`document.documentElement.dataset.mosaunePointeur`)) === "tactile" && (await opacite(fleche(DISTRIB, "avant"))) === 0, "doigt : pas de flèche sur la rangée touchée", [await page.eval(`document.documentElement.dataset.mosaunePointeur`), await opacite(fleche(DISTRIB, "avant")), await page.eval(`location.pathname`)]);
  // Au doigt, les cartes s'aimantent toujours.
  page.verifier((await page.eval(`getComputedStyle(${DISTRIB}).scrollSnapType`)).startsWith("x"), "doigt : les cartes de la rangée s’aimantent", await page.eval(`getComputedStyle(${DISTRIB}).scrollSnapType`));
  await page.eval(`(scrollTo(0, 0), true)`);
  const p = await boite(AFFICHE);
  await toucher(p.x, p.y);
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "grand"`, "doigt : toucher l’affiche lance la lecture");
  await page.envoyer("Emulation.setTouchEmulationEnabled", { enabled: false });
  await page.envoyer("Emulation.setEmulatedMedia", { features: [] });
  await page.envoyer("Emulation.clearDeviceMetricsOverride");

  // Ordinateur : Lire et Modifier alignés sur le bord gauche de l'affiche.
  await ouvrirFilm();
  const lireOrdi = await boite(`document.querySelector("#lire")`);
  const afficheOrdi = await boite(AFFICHE);
  page.verifier(Math.abs(lireOrdi.gauche - afficheOrdi.gauche) < 1, "ordinateur : Lire aligné sur le bord gauche de l’affiche", [lireOrdi.gauche, afficheOrdi.gauche]);
  console.log("Rangées et rond de lecture : réussi.");

  // 5. Fiche d'une personne : biographie à droite du portrait.
  const BIO = `document.querySelector("#personne-biographie")`;
  const PLUS = `document.querySelector(".mosaune-repliable-bouton")`;
  const PORTRAIT = `document.querySelector(".mosaune-fiche-personne > .mosaune-fiche-affiche")`;
  const MODIFIER = `document.querySelector("[data-mosaune-fiche-modifier]")`;
  const FILMO = `document.querySelector("#filmographie")`;
  async function ouvrirPersonne() {
    await page.aller(`${base}/x/films/personne/502`);
    await page.jusqua(`!!${FILMO} && !document.querySelector("[data-mosaune-attente]")`, "personne : fiche chargée");
    await apres();
  }
  for (const [ecran, taille] of [["ordinateur", null], ["téléphone", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true }]]) {
    if (taille) await page.envoyer("Emulation.setDeviceMetricsOverride", taille);
    for (const bio of ["courte", "longue", "absente"]) {
      await mode(`affiche=ok&rangees=longues&bio=${bio}`);
      await ouvrirPersonne();
      const b = await page.eval(`(() => { const t = ${BIO}.getBoundingClientRect(), p = ${PORTRAIT}.getBoundingClientRect(), h = ${TITRE}.getBoundingClientRect();
        return { affichee: getComputedStyle(${BIO}).display !== "none", bas: t.bottom, gauche: t.left, haut: t.top, portraitBas: p.bottom, portraitDroite: p.right, titreBas: h.bottom, plus: !${PLUS}.hidden, texte: ${BIO}.textContent }; })()`);
      const nom = `${ecran}, biographie ${bio}`;
      if (bio === "absente") {
        page.verifier(!b.affichee && !b.plus, `${nom} : aucune place réservée, pas de « Voir plus »`, b);
        continue;
      }
      page.verifier(b.affichee && b.texte.includes("Biographie fictive de 502") && b.haut >= b.titreBas, `${nom} : sous le nom`, b);
      if (!taille) {
        page.verifier(b.gauche > b.portraitDroite, `${nom} : à droite du portrait`, b);
        page.verifier(b.bas <= b.portraitBas + 1, `${nom} : ne dépasse pas le bas du portrait`, b);
      }
      page.verifier(b.plus === (bio === "longue"), `${nom} : « Voir plus » ${bio === "longue" ? "présent" : "absent"}`, b);
      if (bio === "longue") {
        const h0 = await page.eval(`${BIO}.getBoundingClientRect().height`);
        await page.cliquer(PLUS);
        await apres();
        page.verifier((await page.eval(`${PLUS}.textContent`)) === "Voir moins" && (await page.eval(`${PLUS}.getAttribute("aria-expanded")`)) === "true" && (await page.eval(`${BIO}.getBoundingClientRect().height`)) > h0 * 2, `${nom} : « Voir plus » montre tout`);
        page.verifier(await page.eval(`(() => { const t = ${BIO}; return t.scrollHeight <= t.clientHeight + 1; })()`), `${nom} : texte entier visible`);
        await page.cliquer(PLUS);
        await apres();
        page.verifier((await page.eval(`${PLUS}.textContent`)) === "Voir plus" && Math.abs((await page.eval(`${BIO}.getBoundingClientRect().height`)) - h0) < 1, `${nom} : « Voir moins » replie`);
      }
    }
    if (taille) await page.envoyer("Emulation.clearDeviceMetricsOverride");
  }

  // Filmographie chargée après la page : ses flèches suivent son contenu.
  await mode("affiche=ok&rangees=longues");
  await ouvrirPersonne();
  await auCentre(FILMO);
  r = await boite(FILMO);
  await souris(r.x, r.y);
  await apres();
  page.verifier(await visible(fleche(FILMO, "avant")), "filmographie chargée ensuite : flèche vers la suite");
  await mode("affiche=ok");
  await ouvrirPersonne();
  await auCentre(FILMO);
  r = await boite(FILMO);
  await souris(r.x, r.y);
  await apres();
  page.verifier(await page.eval(`${fleche(FILMO, "avant")}.hidden`), "filmographie courte : pas de flèche");

  // Bouton Modifier du portrait : au survol, au clavier, au doigt.
  await page.eval(`(scrollTo(0, 0), true)`);
  await souris(2, 2);
  await apres();
  page.verifier(!(await page.eval(`${MODIFIER}.hidden`)) && (await opacite(MODIFIER)) === 0, "Modifier : présent, discret hors survol");
  const portrait = await boite(PORTRAIT);
  await souris(portrait.x, portrait.y);
  await apres();
  page.verifier((await opacite(MODIFIER)) === 1, "Modifier : visible au survol du portrait");
  await souris(2, 2);
  tab = 0;
  while (!(await page.eval(`document.activeElement === ${MODIFIER}`)) && tab++ < 40) await page.touche("Tab");
  await apres();
  page.verifier((await opacite(MODIFIER)) === 1, "Modifier : visible au clavier");
  await page.touche("Enter");
  await page.jusqua(`document.getElementById("modifier").matches(":popover-open") && !!document.querySelector("#modifier [role='tab']")`, "Modifier : la fenêtre s’ouvre avec ses onglets");
  await page.touche("Escape");
  await page.envoyer("Emulation.setTouchEmulationEnabled", { enabled: true, maxTouchPoints: 5 });
  await ouvrirPersonne();
  const titrePersonne = await boite(TITRE);
  await toucher(titrePersonne.x, titrePersonne.y);
  await apres();
  page.verifier((await opacite(MODIFIER)) === 1, "Modifier : visible au doigt");
  await page.envoyer("Emulation.setTouchEmulationEnabled", { enabled: false });
  await mode("");
  console.log("Fiche d’une personne, biographie et Modifier : réussi.");
} finally {
  await fermer();
  serveur.stdin.end();
  await new Promise((r) => (serveur.exitCode !== null ? r() : serveur.once("exit", r)));
}
