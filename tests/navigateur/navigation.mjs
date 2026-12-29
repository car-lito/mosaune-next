// La navigation continue et l’écran de chargement du noyau, image par image,
// dans un vrai navigateur. À chaque image, la page note ce qui est montré :
// ni page blanche, ni contenu incomplet, ni barre latérale refaite. Puis les
// tris, filtres et tailles rapprochés, les réponses dans le désordre, une
// source lente ou en panne, des images lentes ou absentes, le départ pendant
// le chargement, l’historique, le lecteur, le clair et le sombre, le
// téléphone et les mouvements réduits.
//
//   node tests/navigateur/navigation.mjs [navigateur] [dossier de captures]
//
// À lancer depuis la racine du dépôt, avec Go.

import { mkdirSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";
import { preparer } from "./serveur.mjs";

const serveur = preparer();
const base = await serveur.demarrer("-films", "300", "-cinema");
const { page, fermer } = await ouvrir("Navigation continue", process.argv[2]);
const captures = process.argv[3];

try {
  const ecran = (width, height, mobile = false) => page.envoyer("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile });
  const mode = (q) => page.eval(`fetch("/x/faux/mode?${q}", { method: "POST" }).then((r) => r.ok)`);
  const capture = async (nom) => {
    if (!captures) return;
    mkdirSync(captures, { recursive: true });
    const { data } = await page.envoyer("Page.captureScreenshot", { format: "png" });
    writeFileSync(join(captures, `${nom}.png`), Buffer.from(data, "base64"));
  };

  // Le témoin : une entrée par image affichée.
  await page.envoyer("Page.addScriptToEvaluateOnNewDocument", {
    source: `(() => {
      window.__doc = Math.random();
      window.__images = [];
      const voir = () => {
        const m = [...document.querySelectorAll("main.mosaune-contenu")].find((x) => getComputedStyle(x).visibility === "visible");
        const nav = document.querySelector("nav.mosaune-barre");
        const h1 = m?.querySelector("h1");
        const chargement = !!m?.hasAttribute("data-mosaune-preparation");
        window.__images.push({
          t: Math.round(performance.now()),
          chemin: location.pathname,
          vide: !m || (!chargement && !h1?.checkVisibility({ visibilityProperty: true })),
          chargement,
          rond: chargement ? +getComputedStyle(m, "::after").opacity : 0,
          fuite: chargement && [...m.children].some((e) => getComputedStyle(e).visibility !== "hidden"),
          incomplet: !chargement && !!m?.querySelector("[data-mosaune-preparer]"),
          opacite: m ? +getComputedStyle(m).opacity : 0,
          titre: h1?.textContent.trim().slice(0, 40),
          barre: !!nav && nav === window.__barre && nav.checkVisibility({ visibilityProperty: true, opacityProperty: true }) && [...nav.querySelectorAll("a")].every((a, i) => a === window.__liens[i]),
          cassee: m ? [...m.querySelectorAll("img")].filter((i) => !i.complete && i.checkVisibility({ visibilityProperty: true }) && i.getBoundingClientRect().top < innerHeight && i.getBoundingClientRect().bottom > 0).length : 0,
        });
        requestAnimationFrame(voir);
      };
      document.addEventListener("DOMContentLoaded", () => {
        window.__barre = document.querySelector("nav.mosaune-barre");
        window.__liens = [...(window.__barre?.querySelectorAll("a") || [])];
        requestAnimationFrame(voir);
      });
    })()`,
  });
  const debut = () => page.eval(`(window.__images.length = 0, true)`);
  const images = () => page.eval(`window.__images.slice()`);
  const propre = async (nom) => {
    // Un changement peut finir en deux ou trois images : on observe encore.
    await page.jusqua(`window.__images.length > 3`, `${nom} : assez d’images observées`);
    const l = await images();
    const faux = l.filter((i) => i.vide || i.fuite || i.incomplet || !i.barre);
    page.verifier(l.length > 3 && faux.length === 0, `${nom} : ${l.length} images, jamais vide, incomplet ni barre refaite`, faux.slice(0, 2));
    return l;
  };
  const MONTREE = `!document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive], main[data-mosaune-revele]")`;
  const arrive = (chemin, plus = "true", delai = 5000) => page.jusqua(`location.pathname.startsWith(${JSON.stringify(chemin)}) && ${MONTREE} && ${plus}`, `${chemin} montrée`, delai, `[location.href, document.querySelector("main").outerHTML.slice(0, 300)]`);
  const barre = (chemin) => page.cliquer(`document.querySelector('nav.mosaune-barre a[href="${chemin}"]')`);
  const NOMBRE = `document.getElementById("count").textContent`;

  // 1. D’une page à l’autre : même document, mêmes icônes, jamais de vide.
  await ecran(1280, 800);
  await page.aller(`${base}/x/films/`);
  const doc = await page.eval(`window.__doc`);
  await debut();
  await page.cliquer(`document.querySelector('.mosaune-pages a[href="bibliotheque"]')`);
  await arrive("/x/films/bibliotheque", `!!document.querySelector("#films")`);
  await barre("/");
  await arrive("/", `!!document.querySelector("#sections")`);
  await barre("/x/films/");
  await arrive("/x/films/", `!!document.querySelector(".mosaune-rangee")`);
  await attendre(100);
  let l = await propre("Découvrir, Bibliothèque, accueil, Découvrir");
  page.verifier((await page.eval(`window.__doc`)) === doc, "un seul document : rien n’est rechargé");
  page.verifier(!l.some((i) => i.chargement), "pages locales : pas d’écran de chargement");
  page.verifier((await page.eval(`document.querySelector('nav.mosaune-barre a[aria-current]').getAttribute("href")`)) === "/x/films/", "page courante marquée dans la barre");

  // Découvrir ↔ Bibliothèque : l’en-tête commun est le même élément.
  await page.eval(`(window.__entete = document.querySelector("[data-mosaune-commun=films]"), true)`);
  await page.cliquer(`document.querySelector('.mosaune-pages a[href="bibliotheque"]')`);
  await arrive("/x/films/bibliotheque", `!!document.querySelector("#films")`);
  page.verifier(await page.eval(`window.__entete === document.querySelector("[data-mosaune-commun=films]") && document.querySelector('.mosaune-pages a[aria-current]').textContent.includes("Bibliothèque")`), "en-tête Films gardé, onglet à jour");

  // 2. Taille, tri, filtres : commandes, cartes et images restent.
  await page.eval(`(() => {
    window.__form = document.getElementById("filtres");
    window.__boutons = [...document.querySelectorAll(".mosaune-deroulant")];
    window.__cartes = new Map([...document.querySelectorAll("#films > li")].map((li) => [li.querySelector("a").href, li]));
    window.__imgs = [...document.querySelectorAll("#films img")];
    return true;
  })()`);
  const gardes = `window.__form === document.getElementById("filtres") && window.__boutons.length > 3 && window.__boutons.every((b, i) => b === document.querySelectorAll(".mosaune-deroulant")[i])`;
  const memesCartes = `[...document.querySelectorAll("#films > li")].every((li) => !window.__cartes.has(li.querySelector("a").href) || window.__cartes.get(li.querySelector("a").href) === li)`;
  const demandees = () => page.eval(`performance.getEntriesByType("resource").filter((e) => e.name.includes("jaquette.png")).length`);
  const avant = await demandees();
  await debut();
  for (const v of ["petite", "grande", "liste", "normale"]) {
    await page.cliquer(`document.getElementById("mode-${v}")`);
    page.verifier((await page.eval(`document.getElementById("films").dataset.taille`)) === v, `taille ${v} : appliquée au clic`);
    await page.jusqua(`location.search.includes("taille=${v}")`, "adresse à jour");
  }
  l = await propre("tailles");
  page.verifier(await page.eval(`${gardes} && ${memesCartes} && window.__imgs.every((i) => i.isConnected)`), "tailles : mêmes commandes, cartes et images");
  page.verifier(!l.some((i) => i.cassee), "tailles : aucune affiche ne disparaît", l.filter((i) => i.cassee).length);
  page.verifier((await demandees()) - avant <= 60, "tailles : seules des affiches nouvellement visibles sont demandées", (await demandees()) - avant);

  // Quatre réglages à la suite, sans attendre : ils se cumulent.
  await page.eval(`(window.scrollTo(0, 0), document.querySelector("#filtres details").open = true)`);
  await debut();
  await page.eval(`(() => {
    const choisir = (nom, v) => { const s = document.querySelector('select[name="' + nom + '"]'); s.nextElementSibling.focus(); s.value = v; s.dispatchEvent(new Event("change", { bubbles: true })); };
    choisir("tri", "note"); document.getElementById("ordre").click(); choisir("genre", "Drame"); document.getElementById("mode-petite").click();
    document.querySelector('select[name="genre"]').nextElementSibling.focus();
    return true;
  })()`);
  await page.jusqua(`location.search.includes("genre=Drame") && document.querySelectorAll(".mosaune-puce").length === 1`, "réglages rapprochés suivis");
  const regles = await page.eval(`Object.fromEntries(new URLSearchParams(location.search))`);
  page.verifier(regles.tri === "note" && regles.genre === "Drame" && regles.taille === "petite" && regles.ordre === "decroissant", "réglages rapprochés : tous gardés", regles);
  page.verifier(await page.eval(`${gardes} && ${memesCartes} && document.activeElement === document.querySelector('select[name="genre"]').nextElementSibling`), "réglages rapprochés : mêmes éléments, focus gardé", await page.eval(`[${gardes}, ${memesCartes}, document.activeElement.outerHTML.slice(0, 200)]`));
  await propre("réglages rapprochés");
  const filtre = await page.eval(NOMBRE);
  await page.cliquer(`document.querySelector(".mosaune-puce")`);
  await page.jusqua(`!document.querySelector(".mosaune-puce") && ${NOMBRE} !== ${JSON.stringify(filtre)}`, "filtre retiré");
  await page.eval(`history.back()`);
  await page.jusqua(`location.search.includes("genre=Drame") && ${NOMBRE} === ${JSON.stringify(filtre)} && document.querySelector('select[name="genre"]').value === "Drame" && document.querySelector('select[name="genre"]').nextElementSibling.textContent.includes("Drame")`, "retour : filtre, menu et liste d’avant");
  page.verifier(await page.eval(gardes), "retour : commandes gardées");

  // 3. Réponses dans le désordre : seule la dernière demande compte.
  await page.eval(`(() => {
    const vrai = window.fetch; window.__retards = [900, 500, 50]; window.__recues = 0;
    window.fetch = async (a, o = {}) => {
      const ms = o.headers?.Accept === "text/html" ? window.__retards.shift() : undefined;
      if (ms === undefined) return vrai(a, o);
      const r = await vrai(a, { ...o, signal: undefined }); // une réponse qui arrive malgré l’abandon
      await new Promise((f) => setTimeout(f, ms));
      window.__recues++;
      return r;
    };
    return true;
  })()`);
  await debut();
  await page.cliquer(`document.querySelector("#films a")`);
  await barre("/");
  await barre("/x/films/");
  await arrive("/x/films/", `!!document.querySelector(".mosaune-rangee")`);
  await page.jusqua(`window.__recues === 3`, "les trois réponses sont arrivées");
  await attendre(200);
  page.verifier(await page.eval(`location.pathname === "/x/films/" && !!document.querySelector(".mosaune-rangee") && !document.querySelector("#sections, #fiche-en-ligne") && document.querySelectorAll("main").length === 1`), "réponses dans le désordre : la dernière page demandée reste");
  l = await propre("réponses dans le désordre");
  page.verifier(new Set(l.map((i) => i.titre)).size === 1, "réponses dans le désordre : aucune page abandonnée montrée", [...new Set(l.map((i) => i.titre))]);

  // 4. Fiche rapide : jamais d’indicateur. Fiche lente : écran uni, puis tout.
  await mode("lent=0&affiche=ok");
  await barre("/x/films/");
  await page.cliquer(`document.querySelector('.mosaune-pages a[href="bibliotheque"]')`);
  await arrive("/x/films/bibliotheque", `!!document.querySelector("#films")`);
  const ouvrirFiche = (n = 0) => page.cliquer(`document.querySelectorAll("#films a")[${n}]`);
  const FICHE = `!!document.querySelector("[data-fiche-chargee]")`;
  const retour = async () => {
    await page.eval(`history.back()`);
    await arrive("/x/films/bibliotheque", `!!document.querySelector("#films")`);
  };
  await debut();
  await ouvrirFiche();
  await arrive("/x/films/fiche/", FICHE);
  l = await propre("fiche en cache");
  page.verifier(!l.some((i) => i.rond > 0), "fiche en cache : indicateur jamais visible");
  page.verifier(!l.some((i) => i.chargement || i.opacite < 1), "fiche en cache : montrée d’un coup, sans image vide");
  await retour();
  for (const [theme, taille] of [["clair", null], ["sombre", null], ["sombre", [390, 844]], ["clair", [390, 844]]]) {
    const nom = `fiche lente, ${theme}, ${taille ? "téléphone" : "bureau"}`;
    if (taille) await ecran(...taille, true);
    else await ecran(1280, 800);
    await page.eval(`(document.documentElement.dataset.mosauneMode = "${theme}", window.scrollTo(0, 0), true)`);
    await mode("lent=2500&affiche=ok");
    await debut();
    await ouvrirFiche(1);
    await page.jusqua(`document.querySelector("main[data-mosaune-preparation]:not([data-mosaune-arrive])") && +getComputedStyle(document.querySelector("main"), "::after").opacity === 1`, `${nom} : indicateur`, 2000);
    await capture(`chargement-${theme}-${taille ? "telephone" : "bureau"}`);
    const centre = await page.eval(`(() => { const m = document.querySelector("main"), b = m.getBoundingClientRect(), s = getComputedStyle(m, "::after"); return { fond: getComputedStyle(document.body).backgroundColor, haut: b.height, defile: document.documentElement.scrollHeight - innerHeight, large: parseFloat(s.width), h: innerHeight, texte: document.body.innerText.includes("Fiche fictive") }; })()`);
    page.verifier(centre.defile <= 1 && centre.large >= 32 && centre.large <= 64 && !centre.texte, `${nom} : écran uni sans défilement ni texte`, centre);
    await arrive("/x/films/fiche/", FICHE);
    l = await propre(nom);
    const rond = l.filter((i) => i.rond > 0).length;
    const fondu = l.filter((i) => !i.chargement && i.opacite < 1);
    const duree = fondu.length ? fondu.at(-1).t - fondu[0].t : 0;
    page.verifier(rond > 20 && fondu.length >= 3 && duree <= 260, `${nom} : puis page complète en fondu (${duree} ms)`, { rond, fondu: fondu.length, duree });
    page.verifier(!l.some((i) => i.cassee && !i.chargement && i.chemin.includes("/fiche/")), `${nom} : images présentes dès la première image`);
    await capture(`fiche-${theme}-${taille ? "telephone" : "bureau"}`);
    await retour();
  }
  await page.eval(`(delete document.documentElement.dataset.mosauneMode, true)`);
  await ecran(1280, 800);

  // 5. Mouvements réduits : ni rotation ni fondu.
  await page.envoyer("Emulation.setEmulatedMedia", { features: [{ name: "prefers-reduced-motion", value: "reduce" }] });
  await mode("lent=700&affiche=ok");
  await debut();
  await ouvrirFiche(2);
  await page.jusqua(`document.querySelector("main[data-mosaune-preparation]:not([data-mosaune-arrive])")`, "mouvements réduits : écran", 2000);
  page.verifier(!(await page.eval(`getComputedStyle(document.querySelector("main"), "::after").animationName.includes("boucle")`)), "mouvements réduits : pas de rotation");
  await page.jusqua(`${FICHE} && !document.querySelector("main[data-mosaune-preparation]")`, "mouvements réduits : page montrée");
  await attendre(100);
  l = await propre("mouvements réduits");
  page.verifier(!l.some((i) => i.opacite < 1), "mouvements réduits : pas de fondu");
  await page.envoyer("Emulation.setEmulatedMedia", { features: [] });
  await retour();

  // 6. Images lentes, absentes ; source en panne : la page vient toujours.
  await mode("lent=0&affiche=lente&lent-image=1200");
  await debut();
  await ouvrirFiche(3);
  await arrive("/x/films/fiche/", FICHE);
  l = await propre("affiche lente");
  page.verifier(l.some((i) => i.chargement) && (await page.eval(`document.querySelector("[data-mosaune-fiche-affiche] img").naturalWidth`)) === 200, "affiche lente : attendue");
  await retour();
  await mode("lent=0&affiche=lente&lent-image=30000");
  let t = Date.now();
  await debut();
  await ouvrirFiche(4);
  await arrive("/x/films/fiche/", FICHE, 9000);
  await propre("affiche interminable");
  page.verifier(Date.now() - t > 3500 && Date.now() - t < 6000 && (await page.eval(`!!document.querySelector("#lire")?.checkVisibility()`)), `affiche interminable : page montrée quand même (${Date.now() - t} ms)`);
  await retour();
  for (const [q, nom] of [["affiche=absente", "affiche absente"], ["echec=1", "source en panne"]]) {
    await mode(q);
    await debut();
    await ouvrirFiche(5);
    await arrive("/x/films/fiche/", `!!document.querySelector("#lire")?.checkVisibility()`, 3000);
    await propre(nom);
    page.verifier((await page.eval(`[...document.querySelectorAll("main img")].filter((i) => i.complete && !i.naturalWidth).length`)) === 0, `${nom} : page locale, aucune image cassée`);
    await retour();
  }

  // 7. Partir pendant le chargement : l’écran cède, la demande est annulée.
  await mode("lent=4000&affiche=ok");
  await page.eval(`(window.scrollTo(0, 600), true)`);
  await attendre(350);
  const y = await page.eval(`scrollY`);
  await debut();
  await ouvrirFiche(20);
  await page.jusqua(`!!document.querySelector("main[data-mosaune-preparation]:not([data-mosaune-arrive])")`, "chargement en cours", 2000);
  await page.eval(`history.back()`);
  await arrive("/x/films/bibliotheque", `!!document.querySelector("#films") && Math.abs(scrollY - ${y}) <= 2`, 2000);
  await propre("départ pendant le chargement");
  page.verifier(true, "départ pendant le chargement : liste à la même hauteur");
  await attendre(4200);
  page.verifier(await page.eval(`location.pathname === "/x/films/bibliotheque" && !document.querySelector("#fiche-en-ligne")`), "la réponse tardive ne change rien");

  // 8. Le lecteur continue d’une page à l’autre, même vers une fiche lente.
  await mode("lent=0&affiche=ok");
  await ouvrirFiche(20);
  await arrive("/x/films/fiche/", FICHE);
  await page.cliquer(`document.querySelector("#lire")`);
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "grand"`, "lecteur ouvert");
  await page.touche("Escape");
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "bandeau"`, "lecteur en bandeau");
  await page.eval(`(window.__lecteur = document.querySelector("mosaune-lecteur"), true)`);
  await mode("lent=1200&affiche=ok");
  await debut();
  await page.cliquer(`document.querySelector(".mosaune-fil a")`);
  await arrive("/x/films/bibliotheque", `!!document.querySelector("#films")`);
  await ouvrirFiche(21);
  await page.jusqua(`!!document.querySelector("main[data-mosaune-preparation]:not([data-mosaune-arrive])") && window.__lecteur.checkVisibility()`, "lecteur visible pendant le chargement", 2000);
  page.verifier((await page.eval(`document.documentElement.scrollHeight - innerHeight`)) <= 1, "pendant la lecture : écran de chargement sans défilement");
  await capture("chargement-lecteur");
  await arrive("/x/films/fiche/", FICHE);
  await propre("pendant la lecture");
  page.verifier(await page.eval(`window.__lecteur === document.querySelector("mosaune-lecteur")`), "pendant la lecture : même lecteur");
  page.verifier((await page.eval(`window.__doc`)) === doc, "tout le parcours dans un seul document");

  // 9. Adresse ouverte directement ; mise à jour du serveur : page entière.
  await mode("lent=0&affiche=ok");
  const adresse = await page.eval(`location.href`);
  await page.aller(adresse);
  await arrive("/x/films/fiche/", FICHE);
  page.verifier((await page.eval(`window.__doc`)) !== doc, "adresse partagée : ouverte directement");
  await page.eval(`(document.documentElement.dataset.mosauneVersion = "ancienne", window.__ancien = true)`);
  await barre("/x/films/");
  await page.jusqua(`!window.__ancien && location.pathname === "/x/films/" && document.readyState === "complete"`, "autre version du serveur : page entière");
  console.log("Navigation continue : réussi.");
} finally {
  await fermer();
  await serveur.arreter();
}
