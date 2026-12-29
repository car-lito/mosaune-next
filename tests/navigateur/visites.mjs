// Visites qui se croisent, dans un vrai navigateur : une page quittée pendant
// sa préparation n’est jamais montrée et ne laisse rien (adresse, titre,
// historique) ; deux fiches ne se mélangent pas ; un réseau en panne ; une
// bibliothèque prolongée qui change de disposition ; des réglages rapprochés.
//
//   node tests/navigateur/visites.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { attendre, ouvrir } from "./cdp.mjs";
import { preparer } from "./serveur.mjs";

const serveur = preparer();
const base = await serveur.demarrer("-films", "300", "-cinema");
const { page, fermer } = await ouvrir("Visites croisées", process.argv[2]);

try {
  await page.envoyer("Emulation.setDeviceMetricsOverride", { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
  // Dans chaque document : les fiches montrées, et des réponses de pages à
  // retarder ou à perdre par adresse (window.__reseau).
  await page.envoyer("Page.addScriptToEvaluateOnNewDocument", {
    source: `(() => {
      window.__vues = new Set(); window.__reseau = {}; window.__demandes = [];
      const vrai = window.fetch;
      window.fetch = async (a, o = {}) => {
        const u = new URL(a, location.href);
        const regle = o.headers?.Accept === "text/html" && !u.pathname.startsWith("/x/faux/") ? window.__reseau[u.pathname] : undefined;
        if (o.headers?.Accept === "text/html") window.__demandes.push(u.href);
        if (!regle) return vrai(a, o);
        const r = regle.panne ? null : await vrai(a, { ...o, signal: undefined });
        await new Promise((f) => setTimeout(f, regle.ms || 0));
        if (!r) throw new TypeError("panne");
        return r;
      };
      (function voir() {
        const m = document.querySelector("main.mosaune-contenu:not([data-mosaune-arrive]):not([data-mosaune-preparation])");
        if (m?.querySelector("#fiche-en-ligne")) window.__vues.add(m.querySelector("h1").textContent.trim() || m.querySelector("h1 img")?.alt);
        requestAnimationFrame(voir);
      })();
    })()`,
  });
  const mode = (q) => page.eval(`fetch("/x/faux/mode?${q}", { method: "POST" }).then((r) => r.ok)`);
  const MONTREE = `!document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`;
  const ARRIVE = `!!document.querySelector("main[data-mosaune-arrive]")`;
  const ECRAN = `!!document.querySelector("main[data-mosaune-preparation]:not([data-mosaune-arrive])")`;
  const ACCUEIL = `location.pathname === "/" && !!document.querySelector("#sections") && ${MONTREE}`;
  const LISTE = `location.pathname === "/x/films/bibliotheque" && !!document.querySelector("#films") && ${MONTREE}`;
  const vues = () => page.eval(`[...window.__vues]`);
  const lib = `${base}/x/films/bibliotheque?tri=titre&ordre=croissant&taille=normale`;
  // Clic dans la page dès que la suivante se prépare.
  const pendant = (premier, second, ms = 30) =>
    page.eval(`(() => { window.__second = false;
      document.addEventListener("mosaune:page", () => setTimeout(() => { window.__second = true; ${second}; }, ${ms}), { once: true });
      ${premier}; return true; })()`);
  const accueil = `document.querySelector('nav.mosaune-barre a[href="/"]').click()`;
  const film = (n) => `document.querySelectorAll("#films a")[${n}].click()`;

  // 1. Second clic pendant le sursis de la première fiche.
  await page.aller(lib);
  await mode("lent=350&affiche=ok");
  await page.eval(`(window.__reseau["/"] = { ms: 1300 }, window.__longueur = history.length, window.__titre = document.title, true)`);
  await pendant(film(0), accueil);
  await page.jusqua(`window.__second`, "second clic");
  const etat = await page.eval(`[location.pathname, document.title === window.__titre, ${ARRIVE}, document.querySelectorAll("main").length, document.querySelector("main").inert]`);
  page.verifier(JSON.stringify(etat) === `["/x/films/bibliotheque",true,false,1,false]`, "fiche abandonnée retirée : adresse, titre et page d’avant, utilisables", etat);
  await page.jusqua(ACCUEIL, "Accueil montré");
  page.verifier((await vues()).length === 0, "fiche abandonnée jamais montrée", await vues());
  page.verifier((await page.eval(`history.length - window.__longueur`)) === 1, "aucune entrée d’historique pour la fiche abandonnée");
  await page.eval(`history.back()`);
  await page.jusqua(LISTE, "retour : la bibliothèque, directement");

  // 2. Même chose, l’écran de chargement déjà là : la fiche prête entre-temps
  // ne se montre pas.
  await mode("lent=700&affiche=ok");
  await page.eval(`(window.__reseau["/"] = { ms: 1500 }, true)`);
  await page.eval(`(${film(1)}, true)`);
  await page.jusqua(ECRAN, "écran de chargement");
  await page.eval(`(${accueil}, true)`);
  await page.jusqua(ACCUEIL, "Accueil montré");
  page.verifier((await vues()).length === 0, "fiche prête après le second clic : jamais montrée", await vues());
  // Retour sur cette fiche, elle s’ouvre normalement.
  await mode("lent=0&affiche=ok");
  await page.eval(`history.back()`);
  await page.jusqua(`location.pathname.includes("/fiche/") && !!document.querySelector("[data-fiche-chargee]") && ${MONTREE}`, "retour sur la fiche : complète");
  await page.eval(`history.back()`);
  await page.jusqua(LISTE, "bibliothèque");

  // 3. Retour puis avance pendant l’écran : la fiche encore là se montre.
  await mode("lent=1200&affiche=ok");
  await page.eval(`(window.__reseau["/x/films/bibliotheque"] = { ms: 600 }, ${film(2)}, true)`);
  await page.jusqua(ECRAN, "écran de chargement");
  await page.eval(`history.back()`);
  await attendre(100);
  await page.eval(`history.forward()`);
  await page.jusqua(`location.pathname.includes("/fiche/") && !!document.querySelector("[data-fiche-chargee]") && ${MONTREE} && !document.querySelector("main").inert`, "retour puis avance : la fiche se montre", 5000);
  await page.eval(`(window.__reseau = {}, history.back(), true)`);
  await page.jusqua(LISTE, "bibliothèque");

  // 4. Retour pendant le sursis : la liste redevient utilisable aussitôt.
  await pendant(film(3), `history.back()`);
  await page.jusqua(`window.__second && ${LISTE} && !document.querySelector("main").inert && document.querySelectorAll("main").length === 1`, "retour pendant le sursis", 2000);
  await attendre(1500);
  page.verifier(await page.eval(LISTE), "retour pendant le sursis : la fiche tardive ne vient pas");

  // 5. Panne réseau de la seconde visite : page entière, jamais la première.
  await page.eval(`(window.__vues.clear(), window.__reseau["/"] = { ms: 500, panne: true }, window.__ancien = true)`);
  await mode("lent=300&affiche=ok");
  await pendant(film(4), accueil);
  await page.jusqua(`window.__second`, "second clic");
  await attendre(400);
  page.verifier((await vues()).length === 0 && (await page.eval(`location.pathname`)) === "/x/films/bibliotheque", "panne : la fiche abandonnée ne prend pas la place", await vues());
  await page.jusqua(`!window.__ancien && ${ACCUEIL}`, "panne : la page demandée est ouverte entière");

  // 6. D’une fiche à l’autre, rapidement : seule la dernière reste, avec son
  // propre contenu.
  await mode("lent=0&affiche=ok");
  await page.aller(lib);
  const locale = await page.eval(`document.querySelector("#films a").href`);
  await page.eval(`(${film(0)}, true)`);
  await page.jusqua(`!!document.querySelector("#suggestions a") && ${MONTREE}`, "film local");
  await mode("affiche=lente&lent-image=20&long=1");
  await page.eval(`(() => {
    const vrai = HTMLImageElement.prototype.decode; window.__liberer = [];
    HTMLImageElement.prototype.decode = function () { const lu = vrai.call(this); return this.src.includes("lente.png") ? lu.then(() => new Promise((r) => window.__liberer.push(r))) : lu; };
    document.querySelector("#suggestions a").click(); return true;
  })()`);
  await page.jusqua(`window.__liberer.length >= 2 && location.pathname.includes("/externe/") && !${ARRIVE}`, "fiche externe : images en attente");
  await mode("echec=1&lent=360");
  await page.eval(`(() => { document.addEventListener("mosaune:page", () => { window.__mains = document.querySelectorAll("main").length; window.__liberer.forEach((f) => f()); }, { once: true }); history.back(); return true; })()`);
  await page.jusqua(`window.__mains === 2 && location.href === ${JSON.stringify(locale)} && ${MONTREE}`, "retour au film local, source en panne");
  await attendre(300);
  const apres = await page.eval(`({ titre: document.querySelector("main h1").textContent.trim(), onglet: document.title, affiche: document.querySelector("[data-mosaune-fiche-affiche] img")?.src || "", suggestions: !!document.querySelector("#suggestions"), message: document.querySelector("#fiche-en-ligne").textContent, sous: document.querySelector("[data-mosaune-fiche-sous-titre]").textContent })`);
  page.verifier(apres.titre === "Essai 0000" && apres.onglet.includes("Essai 0000") && !apres.affiche && !apres.suggestions && !apres.sous && apres.message.includes("n’a pas pu être chargée"), "deux fiches : rien de l’externe sur la locale", apres);
  // Une réponse tardive de l’externe, pendant la préparation d’une autre page.
  await mode("lent=450&affiche=ok&long=1");
  await pendant(`(() => { const a = document.createElement("a"); a.href = "/x/films/externe/901"; document.querySelector("main").append(a); a.click(); })()`, `document.querySelector('nav.mosaune-barre a[href="/x/films/"]').click()`, 230);
  await page.jusqua(`window.__second && location.pathname === "/x/films/" && !!document.querySelector(".mosaune-rangee") && ${MONTREE}`, "Découvrir après une fiche externe");
  await attendre(500);
  page.verifier(!(await page.eval(`document.title`)).includes("Seigneur"), "titre de l’onglet : celui de la page montrée", await page.eval(`document.title`));
  // Une fiche externe montrée d’un coup garde le titre trouvé.
  await mode("lent=0&affiche=ok&long=1");
  await page.eval(`(() => { const a = document.createElement("a"); a.href = "/x/films/externe/902"; document.querySelector("main").append(a); a.click(); return true; })()`);
  await page.jusqua(`location.pathname.includes("/externe/902") && ${MONTREE}`, "fiche externe");
  page.verifier((await page.eval(`document.title`)).includes("Seigneur"), "fiche externe immédiate : son titre", await page.eval(`document.title`));
  // Deux homonymes : chacun son film et son rôle.
  await mode("");
  for (const [a, b, role] of [["501", "502", "Le pilote"], ["502", "501", "Le juge"]]) {
    await pendant(`(() => { for (const n of ["${a}", "${b}"]) { const l = document.createElement("a"); l.href = "/x/films/personne/" + n; l.id = "p" + n; document.querySelector("main").append(l); } document.getElementById("p${a}").click(); })()`, `document.getElementById("p${b}").click()`, 0);
    await page.jusqua(`location.pathname.endsWith("/personne/${b}") && !!document.querySelector("#tmdb-filmographie") && ${MONTREE}`, `personne ${b}`);
    page.verifier((await page.eval(`document.querySelector(".mosaune-carte-personnage").textContent + document.querySelector("#personne-biographie").textContent`)).match(new RegExp(`^${role}.*${b}`)), `personne ${b} après ${a} : son rôle et sa biographie`);
  }

  // 7. Bibliothèque prolongée : changer de disposition garde tout.
  await page.aller(`${lib}&jusqua=240`);
  await page.jusqua(`document.querySelectorAll("#films > li").length >= 240`, "240 films");
  await page.eval(`(() => { window.__tous = [...document.querySelectorAll("#films > li")]; window.__tous[150].scrollIntoView({ block: "start" }); return true; })()`);
  await attendre(400);
  const y = await page.eval(`scrollY`);
  const REPERE = `(() => { const n = [...document.querySelectorAll("#films > li")].findIndex((x) => x.getBoundingClientRect().bottom > 0); return n; })()`;
  const vu = await page.eval(REPERE);
  await page.eval(`(document.getElementById("mode-liste").click(), true)`);
  await page.jusqua(`location.search.includes("taille=liste") && !document.querySelector("[data-mosaune-provisoire]")`, "disposition en liste");
  await attendre(400);
  page.verifier(await page.eval(`window.__tous.every((li) => li.isConnected) && location.search.includes("jusqua=")`), "disposition : les 240 films et leurs éléments restent", await page.eval(`[location.search, document.querySelectorAll("#films > li").length]`));
  page.verifier(Math.abs((await page.eval(REPERE)) - vu) <= 1, "disposition : le film regardé reste en place", [vu, await page.eval(REPERE)]);
  await page.eval(`history.back()`);
  await page.jusqua(`location.search.includes("taille=normale") && document.getElementById("films").dataset.taille === "normale" && Math.abs(scrollY - ${y}) <= 2`, "retour : disposition et position d’avant", 5000, `[location.search, scrollY, ${y}]`);
  page.verifier(await page.eval(`window.__tous.every((li) => li.isConnected)`), "retour : mêmes éléments");
  // La suite continue après une fiche abandonnée.
  await mode("lent=2000");
  await pendant(film(150), `history.back()`);
  await page.jusqua(`window.__second && ${LISTE}`, "retour pendant le sursis");
  await page.eval(`(window.scrollTo(0, document.documentElement.scrollHeight), true)`);
  await page.jusqua(`document.querySelectorAll("#films > li").length === 301`, "la suite arrive toujours");

  // 8. Ordre choisi, gardé jusqu’à la page suivante.
  const regler = (...actions) => page.eval(`(() => {
    const tri = (v) => { const s = document.querySelector('select[name="tri"]'); s.value = v; s.dispatchEvent(new Event("change", { bubbles: true })); };
    const genre = (v) => { const s = document.querySelector('select[name="genre"]'); s.value = v; s.dispatchEvent(new Event("change", { bubbles: true })); };
    const clic = (id) => document.getElementById(id).click();
    ${actions.join(";")}; return true; })()`);
  const adresse = () => page.eval(`Object.fromEntries(new URLSearchParams(location.search))`);
  const descend = lib.replace("croissant", "decroissant");
  for (const [nom, actions, attendu] of [
    ["note, croissant, grandes affiches", [`tri("note")`, `clic("ordre")`, `clic("mode-grande")`], { tri: "note", ordre: "croissant", taille: "grande" }],
    ["note, croissant, drame, liste", [`tri("note")`, `clic("ordre")`, `genre("Drame")`, `clic("mode-liste")`], { tri: "note", ordre: "croissant", taille: "liste", genre: "Drame" }],
    ["note, croissant, puis durée : ordre naturel", [`tri("note")`, `clic("ordre")`, `tri("duree")`], { tri: "duree" }],
  ]) {
    await page.aller(descend);
    await regler(...actions);
    await page.jusqua(`location.search.includes("tri=${attendu.tri}") && !document.querySelector("#filtres input[name=ordre-choisi]")`, nom);
    const a = await adresse();
    if (!attendu.ordre) {
      await page.aller(`${base}/x/films/bibliotheque?tri=duree`);
      attendu.ordre = await page.eval(`document.querySelector('#filtres input[name="ordre"]').value`);
    }
    page.verifier(Object.entries(attendu).every(([c, v]) => a[c] === v), `réglages rapprochés : ${nom}`, a);
  }
  console.log("Visites croisées : réussi.");
} finally {
  await fermer();
  await serveur.arreter();
}
