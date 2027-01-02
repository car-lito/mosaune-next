// Pages Découvrir et Bibliothèque de Films, dans un vrai navigateur, sur le
// vrai noyau : petite bibliothèque sans source, grande bibliothèque avec une
// source fictive (Informer), ordinateur et téléphone.
//
//   node tests/navigateur/accueil.mjs [navigateur] [dossier des captures]
//
// À lancer depuis la racine du dépôt, avec Go.

import { writeFileSync } from "node:fs";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";
import { preparer } from "./serveur.mjs";

const serveurs = preparer();
const [petite, grande, deux, cinema] = await Promise.all([
  serveurs.demarrer("-films", "2", "-sans-faits"),
  serveurs.demarrer("-films", "1000"),
  serveurs.demarrer("-films", "1", "-cinema"),
  serveurs.demarrer("-films", "1000", "-cinema"),
]);
const { page, fermer } = await ouvrir("Accueil Films", process.argv[2]);
const captures = process.argv[3];

try {
  const capture = async (nom) => {
    if (!captures) return;
    const { data } = await page.envoyer("Page.captureScreenshot", { format: "png" });
    writeFileSync(join(captures, `${nom}.png`), Buffer.from(data, "base64"));
  };
  const ecran = (width, height, mobile = false) => page.envoyer("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile });
  const RANGEES = `[...document.querySelectorAll(".mosaune-rangee")].map((r) => r.id.replace("rangee-", "")).join(" ")`;
  const cartes = () => page.eval(`document.querySelectorAll("#films > li").length`);
  const sansDebord = async (nom) => page.verifier(await page.eval(`document.documentElement.scrollWidth <= innerWidth`), `${nom} : rien ne dépasse en largeur`, await page.eval(`[document.documentElement.scrollWidth, innerWidth]`));
  const proche = (a, b) => Math.abs(a - b) <= 40;
  const choisir = async (nom, valeur) => {
    await page.eval(`(() => { window.__suivie = false; document.addEventListener("mosaune:page", () => (window.__suivie = true), { once: true }); const s = document.querySelector('select[name="${nom}"]'); s.nextElementSibling?.focus({ preventScroll: true }); s.value = ${JSON.stringify(valeur)}; s.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`);
    await page.jusqua(`window.__suivie && document.querySelector('select[name="${nom}"]')?.value === ${JSON.stringify(valeur)}`, `${nom} : ${valeur || "tous"}`);
  };

  // 1. Trois films, aucune information d’une source : une seule rangée.
  await ecran(1280, 800);
  await page.aller(`${petite}/x/films/`);
  page.verifier((await page.eval(RANGEES)) === "ajouts", "trois films : une seule rangée", await page.eval(RANGEES));
  page.verifier((await page.eval(`document.querySelectorAll(".mosaune-carte").length`)) === 3, "trois films : trois affiches");
  await capture("petite");
  await page.cliquer(`document.querySelector('.mosaune-pages a[href="bibliotheque"]')`);
  await page.jusqua(`location.pathname === "/x/films/bibliotheque" && document.querySelector('.mosaune-pages [aria-current]')?.textContent === "Bibliothèque"`, "onglet Bibliothèque à sa propre adresse");
  page.verifier((await cartes()) === 3 && !(await page.eval(`!!document.querySelector('select[name="genre"]')`)), "sans source : tous les films, pas de filtre vide");

  // 2. Découvrir, grande bibliothèque.
  const base = grande;
  await page.aller(`${base}/x/films/`);
  const rangees = await page.eval(RANGEES);
  page.verifier(/^ajouts sorties notes( (genre|acteur|decennie|realisateur|courte|classiques)){4} hasard suggestions$/.test(rangees), "grande bibliothèque : les rangées prévues", rangees);
  page.verifier(await page.eval(`[...document.querySelectorAll("#rangee-suggestions > li")].every((l) => l.hasAttribute("data-absent")) && !document.querySelector("#rangee-ajouts [data-absent]")`), "les films hors bibliothèque sont distingués");
  page.verifier(await page.eval(`[...document.querySelectorAll(".mosaune-rangee img")].every((i) => i.loading === "lazy")`), "images chargées à la demande");
  await capture("decouvrir");

  // Retour d’une fiche : page et rangée où on les avait laissées.
  const GENRE = `document.getElementById("rangee-hasard")`;
  await page.eval(`(() => { ${GENRE}.scrollIntoView({ block: "center" }); ${GENRE}.scrollLeft = 500; return true; })()`);
  await attendre(400);
  const avant = await page.eval(`({ y: scrollY, x: ${GENRE}.scrollLeft })`);
  page.verifier(avant.y > 300 && avant.x > 300, "page et rangée défilées", avant);
  const premiere = `[...${GENRE}.querySelectorAll("a")].find((a) => a.getBoundingClientRect().left > ${GENRE}.getBoundingClientRect().left + 60)`;
  const ouvrirFiche = async (lien) => {
    await page.cliquer(lien);
    await page.jusqua(`location.pathname.includes("/fiche/") && document.readyState === "complete" && !!document.querySelector("[data-fiche-chargee]")`, "fiche ouverte");
  };
  const revenu = async (nom) => {
    await page.jusqua(`location.pathname === "/x/films/" && document.readyState === "complete" && Math.abs(scrollY - ${avant.y}) <= 40 && Math.abs((${GENRE}?.scrollLeft ?? -1) - ${avant.x}) <= 2`, `${nom} : page et rangée à leur place`, 5000, `[location.href, scrollY, ${GENRE}?.scrollLeft, ${JSON.stringify(avant)}]`);
    page.verifier(true, `${nom} : page et rangée à leur place`);
  };
  await ouvrirFiche(premiere);
  await page.eval(`history.back()`);
  await revenu("retour du navigateur");
  await ouvrirFiche(premiere);
  await page.cliquer(`document.querySelector(".mosaune-fil a")`);
  await revenu("lien « Films »");

  // Avec les listes de cinéma : deux films, puis une grande bibliothèque.
  await page.aller(`${deux}/x/films/`);
  page.verifier((await page.eval(RANGEES)) === "ajouts cinema prochainement suggestions", "deux films : une page intéressante", await page.eval(RANGEES));
  page.verifier(await page.eval(`(() => { const c = [...document.querySelectorAll("#rangee-prochainement .mosaune-carte-annee")].map((e) => e.textContent); return c.length === 20 && c.every((t) => /^(1er|\\d+) \\p{L}+$/u.test(t)); })()`), "à venir : date de sortie sous l’affiche", await page.eval(`document.querySelector("#rangee-prochainement .mosaune-carte-annee").textContent`));
  await capture("decouvrir-deux-films");
  await page.aller(`${cinema}/x/films/`);
  const enrichie = await page.eval(RANGEES);
  page.verifier(enrichie.split(" ").length <= 10 && /^ajouts( saison-\S+){0,2} cinema /.test(enrichie), "grande bibliothèque enrichie : dix rangées au plus", enrichie);
  page.verifier((await page.eval(`[...document.querySelectorAll(".mosaune-rangee")].filter((r) => r.querySelector("[data-absent]")).length`)) === 3, "trois rangées avec des films extérieurs");
  page.verifier(await page.eval(`(() => { const l = [...document.querySelectorAll("#rangee-cinema > li")]; const a = l.findIndex((x) => x.hasAttribute("data-absent")); return a > 0 && l.slice(a).every((x) => x.hasAttribute("data-absent") && x.textContent.includes("hors de la bibliothèque")) && l.slice(0, a).every((x) => x.querySelector("a").pathname.includes("/fiche/") && !x.textContent.includes("hors de")); })()`), "au cinéma : films du serveur d’abord, les autres annoncés");
  page.verifier(await page.eval(`(() => { const h = [...document.querySelectorAll("[data-absent] a")].map((a) => a.href); return new Set(h).size === h.length; })()`), "un film extérieur une seule fois");
  await capture("decouvrir-enrichi");
  const contenu = `[...document.querySelectorAll(".mosaune-rangee a")].map((a) => a.href).join()`;
  const memes = await page.eval(contenu);
  await page.aller(`${cinema}/x/films/`);
  page.verifier((await page.eval(contenu)) === memes, "même page à la visite suivante");
  await page.eval(`fetch("/x/faux/listes", { method: "POST" }).then((r) => r.ok)`);
  await page.aller(`${cinema}/x/films/`);
  page.verifier(await page.eval(`document.querySelector("#rangee-cinema [data-absent] a").pathname.includes("/externe/3")`), "région ou clé changée : nouvelles listes aussitôt");
  await ecran(375, 740, true);
  await page.aller(`${cinema}/x/films/`);
  await sansDebord("téléphone, Découvrir enrichi");
  await capture("telephone-enrichi");
  await ecran(1280, 800);

  // 3. Bibliothèque : tri, filtres, préférences.
  page.verifier(!(await page.eval(`document.querySelector("main").textContent.includes("Tout voir")`)), "Découvrir : pas de lien Tout voir");
  await page.aller(`${base}/x/films/bibliotheque?tri=note`);
  await page.aller(`${base}/x/films/bibliotheque`);
  page.verifier((await page.eval(`document.querySelector('select[name="tri"]').value`)) === "titre", "suivre un lien trié ne change pas la préférence");
  await capture("bibliotheque");
  await choisir("tri", "sortie");
  page.verifier((await page.eval(`document.activeElement?.closest("label")?.querySelector("select")?.name`)) === "tri", "le choix garde le clavier");
  page.verifier((await page.eval(`document.querySelector("#films .mosaune-carte-annee").textContent`)) === "2026", "date de sortie : les plus récents d’abord");
  await page.eval(`(document.querySelector("details").open = true)`);
  await choisir("genre", "Drame");
  const drames = await page.eval(`document.getElementById("count").textContent`);
  await choisir("decennie", "1990");
  page.verifier((await page.eval(`document.querySelectorAll(".mosaune-puce").length`)) === 2 && (await page.eval(`document.getElementById("count").textContent`)) !== drames, "deux filtres combinés", drames);
  page.verifier(await page.eval(`[...document.querySelectorAll("#films .mosaune-carte-annee")].every((a) => a.textContent.startsWith("199"))`), "seulement la décennie choisie");
  await capture("filtres");
  await page.cliquer(`document.querySelector("#reinitialiser")`);
  await page.jusqua(`!document.querySelector(".mosaune-puce") && document.getElementById("count").textContent.startsWith("1001")`, "filtres réinitialisés");
  await page.aller(`${base}/x/films/bibliotheque`);
  page.verifier((await page.eval(`document.querySelector('select[name="tri"]').value`)) === "sortie", "tri gardé à la visite suivante");

  // Chargement progressif, puis retour à la même hauteur.
  page.verifier((await cartes()) === 120, "120 films d’abord", await cartes());
  await page.eval(`(window.scrollTo(0, document.documentElement.scrollHeight), true)`);
  await page.jusqua(`document.querySelectorAll("#films > li").length === 240`, "la suite arrive en défilant");
  page.verifier((await page.eval(`new Set([...document.querySelectorAll("#films a")].map((a) => a.href)).size`)) === 240, "aucun film répété");
  const LOIN = `document.querySelectorAll("#films a")[200]`;
  await page.eval(`(${LOIN}.scrollIntoView({ block: "center" }), true)`);
  await attendre(500);
  const y = await page.eval(`scrollY`);
  await ouvrirFiche(LOIN);
  await page.eval(`history.back()`);
  await page.jusqua(`document.querySelectorAll("#films > li").length >= 240 && document.readyState === "complete" && Math.abs(scrollY - ${y}) <= 40`, "retour à la même hauteur", 5000, `[location.href, scrollY, ${y}, document.querySelectorAll("#films > li").length]`);
  page.verifier(true, "retour au 200e film, à la même hauteur");

  // 4. Pendant une lecture, les pages changent sur place : même retour.
  await ouvrirFiche(LOIN);
  await page.cliquer(`document.querySelector("#lire")`);
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "grand"`, "lecteur ouvert");
  await page.touche("Escape");
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "bandeau"`, "lecteur en bandeau");
  await page.eval(`window.__meme = true`);
  await page.cliquer(`document.querySelector(".mosaune-fil a")`);
  const lecteurGarde = `window.__meme && !!document.querySelector("mosaune-lecteur")`;
  await page.jusqua(`${lecteurGarde} && location.pathname === "/x/films/bibliotheque" && document.querySelectorAll("#films > li").length === 240 && Math.abs(scrollY - ${y}) <= 40`, "lien « Films » pendant la lecture : 200e film à la même hauteur", 5000, `[location.href, scrollY, ${y}]`);
  page.verifier(true, "lien « Films » pendant la lecture : 200e film à la même hauteur, lecteur gardé");
  await page.eval(`(document.querySelectorAll("#films a")[60].scrollIntoView({ block: "center" }), true)`);
  await attendre(500);
  const y2 = await page.eval(`scrollY`);
  await page.cliquer(`document.querySelectorAll("#films a")[60]`);
  await page.jusqua(`window.__meme && location.pathname.includes("/fiche/") && !!document.querySelector("[data-fiche-chargee]")`, "fiche ouverte sur place");
  await page.eval(`history.back()`);
  await page.jusqua(`window.__meme && location.pathname === "/x/films/bibliotheque" && Math.abs(scrollY - ${y2}) <= 40`, "retour sur place à la même hauteur", 5000, `[scrollY, ${y2}]`);
  page.verifier(await page.eval(`!!document.querySelector("mosaune-lecteur")`), "retour sur place à la même hauteur, lecteur gardé");
  await page.cliquer(`document.querySelectorAll("#films a")[60]`);
  await page.jusqua(`window.__meme && location.pathname.includes("/fiche/") && !!document.querySelector("[data-fiche-chargee]")`, "fiche ouverte sur place");
  await page.cliquer(`document.querySelector(".mosaune-fil a")`);
  await page.jusqua(`${lecteurGarde} && location.pathname === "/x/films/bibliotheque" && Math.abs(scrollY - ${y2}) <= 40`, "lien « Films » vers la liste ouverte sur place", 5000, `[scrollY, ${y2}]`);
  page.verifier(true, "lien « Films » vers la liste ouverte sur place : même hauteur, lecteur gardé");

  // Menu déroulant et mode d’affichage, page changée sur place.
  const TRI = `document.querySelector('select[name="tri"] + .mosaune-deroulant')`;
  await page.eval(`(window.scrollTo(0, 0), true)`);
  await page.cliquer(TRI);
  await page.jusqua(`!!document.querySelector(".mosaune-deroulant-liste:popover-open [role=option]")`, "menu ouvert pendant la lecture");
  // La liste est placée à l’image suivante : pas de clic à l’ancienne place.
  await page.eval(`new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(true))))`);
  await page.cliquer(`[...document.querySelectorAll(".mosaune-deroulant-liste:popover-open [role=option]")].find((o) => o.textContent === "Durée")`);
  await page.jusqua(`${lecteurGarde} && document.querySelector('select[name="tri"]')?.value === "duree" && ${TRI}?.textContent === "Durée" && document.activeElement === ${TRI}`, "tri choisi pendant la lecture, lecteur et focus gardés", 5000, `[location.href, document.activeElement?.outerHTML.slice(0, 120)]`);
  await page.cliquer(`document.getElementById("mode-liste")`);
  await page.jusqua(`${lecteurGarde} && document.getElementById("films")?.dataset.taille === "liste" && document.activeElement?.id === "mode-liste"`, "mode choisi pendant la lecture, lecteur et focus gardés", 5000, `[location.href, document.activeElement?.outerHTML.slice(0, 120)]`);
  await page.cliquer(`document.getElementById("mode-normale")`);
  await page.jusqua(`document.getElementById("films")?.dataset.taille === "normale"`, "retour aux affiches moyennes");
  await page.cliquer(TRI);
  await page.touche("ArrowUp");
  for (let i = 0; i < 6; i++) await page.touche("ArrowUp");
  await page.touche("Enter");
  await page.jusqua(`${lecteurGarde} && document.querySelector('select[name="tri"]')?.value === "titre"`, "tri au clavier pendant la lecture");
  page.verifier(true, "menus et modes pendant la lecture : lecteur et focus gardés");

  // Découvrir, toujours pendant la lecture : la page et ses rangées.
  await page.cliquer(`(window.scrollTo(0, 0), document.querySelector('.mosaune-pages a[href="./"]'))`);
  await page.jusqua(`${lecteurGarde} && location.pathname === "/x/films/" && !!${GENRE}`, "Découvrir sur place");
  await page.eval(`(() => { ${GENRE}.scrollIntoView({ block: "center" }); ${GENRE}.scrollLeft = 500; return true; })()`);
  await attendre(400);
  const surPlace = await page.eval(`({ y: scrollY, x: ${GENRE}.scrollLeft })`);
  page.verifier(surPlace.y > 300 && surPlace.x > 300, "Découvrir défilée pendant la lecture", surPlace);
  // Par une personne ou une autre fiche, la liste n’est plus juste avant dans
  // l’historique : la position gardée sert alors.
  for (const detour of [false, true]) {
    await page.cliquer(premiere);
    await page.jusqua(`window.__meme && location.pathname.includes("/fiche/") && !!document.querySelector("[data-fiche-chargee]")`, "fiche ouverte sur place");
    if (detour) {
      await page.eval(`(() => { window.__fiche = document.querySelector("main"); const a = document.createElement("a"); a.href = location.pathname + "?detour=1"; a.id = "detour"; a.textContent = "détour"; document.querySelector("h1").after(a); return true; })()`);
      await page.cliquer(`document.getElementById("detour")`);
      await page.jusqua(`window.__meme && location.search === "?detour=1" && document.querySelector("main") !== window.__fiche && !document.querySelector("main[data-mosaune-arrive], main[data-mosaune-preparation]") && !!document.querySelector(".mosaune-fil a")`, "autre fiche ouverte sur place");
    }
    await page.cliquer(`document.querySelector(".mosaune-fil a")`);
    const nom = detour ? "lien « Films » après un détour" : "lien « Films » vers Découvrir";
    await page.jusqua(`${lecteurGarde} && location.pathname === "/x/films/" && Math.abs(scrollY - ${surPlace.y}) <= 40 && Math.abs((${GENRE}?.scrollLeft ?? -1) - ${surPlace.x}) <= 2`, nom, 5000, `[location.href, scrollY, ${GENRE}?.scrollLeft, ${JSON.stringify(surPlace)}]`);
    page.verifier(true, `${nom} : page et rangée à leur place, lecteur gardé`);
  }

  // 5. Le classement change entre deux chargements : la liste est reprise.
  await page.aller(`${base}/x/films/bibliotheque?tri=titre&ordre=croissant`);
  page.verifier((await cartes()) === 120, "120 films avant le changement");
  await page.eval(`(async () => {
    const autre = location.href + "&jusqua=240";
    const lire = async () => [...new DOMParser().parseFromString(await (await fetch(autre)).text(), "text/html").querySelectorAll("#films a")].map((a) => a.getAttribute("href"));
    const fiche = (await lire())[180];
    await fetch("/x/films/" + fiche + "/modifier", { method: "POST", body: new URLSearchParams({ revision: "0", titre: "Aaa", tri: "Aaa", annee: "2002" }) });
    window.__attendu = await lire();
    return window.__attendu[0] === fiche;
  })()`);
  await page.eval(`(() => {
    window.scrollTo(0, document.documentElement.scrollHeight);
    const a = [...document.querySelectorAll("#films a")].find((x) => x.closest("li").getBoundingClientRect().bottom > 0);
    window.__repere = [a.getAttribute("href"), a.getBoundingClientRect().top];
    return true;
  })()`);
  const LISTE = `[...document.querySelectorAll("#films a")].map((a) => a.getAttribute("href"))`;
  await page.jusqua(`JSON.stringify(${LISTE}) === JSON.stringify(window.__attendu)`, "classement changé : liste reprise dans l’ordre", 5000, `[${LISTE}.length, new Set(${LISTE}).size]`);
  page.verifier(true, "classement changé : ni doublon, ni film manquant, dans l’ordre");
  const ecart = await page.eval(`(() => { const a = [...document.querySelectorAll("#films a")].find((x) => x.getAttribute("href") === window.__repere[0]); return Math.abs(a.getBoundingClientRect().top - window.__repere[1]); })()`);
  page.verifier(ecart <= 2, "les films regardés ne bougent pas", ecart);
  await page.eval(`(window.scrollTo(0, document.documentElement.scrollHeight), true)`);
  await page.jusqua(`document.querySelectorAll("#films > li").length === 360`, "la suite continue après la reprise");
  page.verifier((await page.eval(`new Set(${LISTE}).size`)) === 360, "aucun film répété après la reprise");

  // 6. Un film sort de la sélection plus loin que ceux affichés : le début de
  // la liste est le même, mais les nombres suivent ; le filtre utilisé garde
  // le clavier et sa valeur.
  await page.aller(`${base}/x/films/bibliotheque?tri=titre&ordre=croissant&decennie=1990`);
  const nombres = () => page.eval(`[document.getElementById("count").textContent, document.querySelector('select[name="decennie"]').selectedOptions[0].textContent, document.querySelectorAll("#films > li").length]`);
  const [avantCompte, avantChoix, avantCartes] = await nombres();
  const total = parseInt(avantCompte);
  page.verifier(total > 121 && avantCartes === 120 && avantChoix === `Années 1990 (${total})`, "sélection en deux chargements", [avantCompte, avantChoix, avantCartes]);
  await page.eval(`(async () => {
    window.__liste = document.querySelector("#films > li");
    document.querySelector('select[name="decennie"] + button').focus({ preventScroll: true });
    const doc = new DOMParser().parseFromString(await (await fetch(location.href + "&jusqua=240")).text(), "text/html");
    const fiche = doc.querySelectorAll("#films a")[125].getAttribute("href");
    const r = await fetch("/x/films/" + fiche + "/modifier", { method: "POST", body: new URLSearchParams({ revision: "0", titre: "Sorti", tri: "", annee: "2002" }) });
    window.scrollTo(0, document.documentElement.scrollHeight);
    return r.ok;
  })()`);
  await page.jusqua(`document.querySelectorAll("#films > li").length === ${total - 1}`, "suite chargée sans le film sorti", 5000, `document.querySelectorAll("#films > li").length`);
  const apres = await nombres();
  page.verifier(parseInt(apres[0]) === total - 1 && apres[1] === `Années 1990 (${total - 1})`, "nombre de films et nombres des filtres à jour", apres);
  page.verifier(await page.eval(`document.activeElement === document.querySelector('select[name="decennie"] + button') && document.activeElement.textContent.startsWith("Années 1990") && document.querySelector('select[name="decennie"]').value === "1990" && window.__liste === document.querySelector("#films > li")`), "le filtre garde le clavier et sa valeur, les films affichés restent");

  // 7. Téléphone.
  await ecran(375, 812, true);
  await page.aller(`${base}/x/films/`);
  await sansDebord("téléphone, Découvrir");
  await capture("telephone-decouvrir");
  for (const [taille, colonnes] of [["petite", 3], ["normale", 2], ["grande", 2]]) {
    await page.aller(`${base}/x/films/bibliotheque?taille=${taille}`);
    await sansDebord(`téléphone, affiches ${taille}`);
    const n = await page.eval(`getComputedStyle(document.getElementById("films")).gridTemplateColumns.split(" ").length`);
    page.verifier(n === colonnes, `téléphone, affiches ${taille} : ${colonnes} colonnes`, n);
  }
  await page.aller(`${base}/x/films/bibliotheque?genre=Drame`);
  await sansDebord("téléphone, filtres ouverts");
  await capture("telephone-filtres");
  if (captures) {
    await ecran(1280, 800);
    for (const theme of ["terre", "canard", "sapin", "brique"]) {
      for (const mode of ["clair", "sombre"]) {
        await page.aller(`${base}/x/films/bibliotheque?genre=Drame`);
        await page.eval(`(() => { const d = document.documentElement.dataset; d.mosauneTheme = "${theme}"; d.mosauneMode = "${mode}"; return true; })()`);
        await attendre(200);
        await capture(`theme-${theme}-${mode}`);
      }
    }
  }
  console.log("Pages Découvrir et Bibliothèque vérifiées.");
} finally {
  await fermer();
  await serveurs.arreter();
}
