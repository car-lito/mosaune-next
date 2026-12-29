// Ce qui doit revenir comme avant, dans un vrai navigateur : la lecture après
// une panne réseau, les réglages d’une page au retour, l’historique après une
// visite sans suite, une disposition annoncée puis abandonnée.
//
//   node tests/navigateur/reprises.mjs [navigateur]
//
// À lancer depuis la racine du dépôt, avec Go.

import { attendre, ouvrir } from "./cdp.mjs";
import { preparer } from "./serveur.mjs";

const serveur = preparer();
const base = await serveur.demarrer("-films", "300", "-cinema");
const { page, fermer } = await ouvrir("Reprises", process.argv[2]);

try {
  await page.envoyer("Emulation.setDeviceMetricsOverride", { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false });
  // Dans chaque document : pannes et retards des pages par chemin
  // (window.__reseau), demandes comptées, boutons de suite observés.
  await page.envoyer("Page.addScriptToEvaluateOnNewDocument", {
    source: `(() => {
      window.__reseau = {}; window.__demandes = []; window.__observes = new Map();
      const vrai = window.fetch;
      window.fetch = async (a, o = {}) => {
        const u = new URL(a, location.href);
        if (o.headers?.Accept !== "text/html" || u.pathname.startsWith("/x/faux/")) return vrai(a, o);
        window.__demandes.push((o.method || "GET") + " " + u.pathname + u.search);
        const regle = window.__reseau[u.pathname];
        if (regle?.ms) await new Promise((f) => setTimeout(f, regle.ms));
        if (regle?.panne) throw new TypeError("panne");
        if (regle?.html) return new Response(regle.html, { status: regle.statut || 502, headers: { "Content-Type": "text/html; charset=utf-8" } });
        if (regle?.texte) return new Response("indisponible", { status: 502, headers: { "Content-Type": "text/plain" } });
        return vrai(a, o);
      };
      const p = IntersectionObserver.prototype, { observe, unobserve, disconnect } = p;
      p.observe = function (n) { if (n.matches("[data-mosaune-suite]")) window.__observes.set(n, this); return observe.call(this, n); };
      p.unobserve = function (n) { window.__observes.delete(n); return unobserve.call(this, n); };
      p.disconnect = function () { for (const [n, o] of window.__observes) if (o === this) window.__observes.delete(n); return disconnect.call(this); };
    })()`,
  });
  const mode = (q) => page.eval(`fetch("/x/faux/mode?${q}", { method: "POST" }).then((r) => r.ok)`);
  const PRETE = `!document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive], main[inert], [data-mosaune-provisoire], [data-mosaune-envoye]")`;
  const LISTE = `location.pathname === "/x/films/bibliotheque" && !!document.querySelector("#films") && ${PRETE}`;
  const DECOUVRIR = `location.pathname === "/x/films/" && !!document.querySelector(".mosaune-rangee") && ${PRETE}`;
  const FICHE = `location.pathname.includes("/fiche/") && !!document.querySelector("#lire") && ${PRETE}`;
  const vue = () => page.eval(`({ adresse: location.pathname + location.search, tri: document.querySelector('select[name="tri"]').value, ordre: document.querySelector('input[name="ordre"]').value, champ: document.querySelector('input[name="taille"]').value, taille: document.querySelector("#films").dataset.taille, choisi: document.querySelector(".mosaune-modes [aria-current]").id, premier: document.querySelector("#films a").textContent.trim() })`);
  const memes = (a, b) => JSON.stringify(a) === JSON.stringify(b);
  const onglet = `document.querySelector('.mosaune-pages a[href="bibliotheque"]')`;
  const depuisOnglet = async () => {
    await page.aller(`${base}/x/films/`);
    await page.cliquer(onglet);
    await page.jusqua(LISTE, "Bibliothèque par son onglet");
  };
  const lib = `${base}/x/films/bibliotheque?tri=titre&ordre=croissant&taille=normale`;
  // Second geste, juste après la mise en place de la page suivante.
  const pendant = (premier, second) => page.eval(`(() => { window.__second = false;
    document.addEventListener("mosaune:page", () => setTimeout(() => { window.__second = true; ${second}; }, 30), { once: true });
    ${premier}; return true; })()`);
  const film = `document.querySelector("#films a").click()`;

  // 1. Adresse sans réglages : un retour montre ceux d’alors.
  await depuisOnglet();
  const debut = await vue();
  page.verifier(debut.adresse === "/x/films/bibliotheque" && debut.taille === "normale", "onglet : adresse simple", debut);
  await page.cliquer(`document.getElementById("mode-liste")`);
  await page.jusqua(`location.search.includes("taille=liste") && ${LISTE}`, "en liste");
  await page.cliquer(`document.getElementById("ordre")`);
  await page.jusqua(`location.search.includes("ordre=decroissant") && ${LISTE}`, "décroissant");
  await page.eval(`(() => { const s = document.querySelector('select[name="tri"]'); s.value = "duree"; s.dispatchEvent(new Event("change", { bubbles: true })); return true; })()`);
  await page.jusqua(`location.search.includes("tri=duree") && ${LISTE}`, "par durée");
  const fin = await vue();
  await page.eval(`(history.go(-3), true)`);
  await page.jusqua(`location.search === "" && ${LISTE}`, "retour à l’onglet");
  page.verifier(memes(await vue(), debut), "retour : disposition, tri et sens d’alors", [debut, await vue()]);
  await page.envoyer("Page.reload");
  await attendre(300);
  await page.jusqua(`document.readyState === "complete" && ${LISTE} && document.querySelector("#films").dataset.taille === "normale"`, "rechargée : mêmes réglages");
  page.verifier(memes(await vue(), debut), "page rechargée : mêmes réglages", await vue());
  await page.cliquer(`document.querySelector('.mosaune-pages a[href="./"], .mosaune-pages a[href="/x/films/"], .mosaune-pages a')`);
  await page.jusqua(DECOUVRIR, "Découvrir");
  await page.cliquer(onglet);
  await page.jusqua(LISTE, "Bibliothèque de nouveau");
  const neuve = await vue();
  page.verifier(neuve.adresse === "/x/films/bibliotheque" && ["tri", "ordre", "taille"].every((c) => neuve[c] === fin[c]), "nouvelle visite : les derniers réglages choisis", [neuve, fin]);

  // Deux visites par l’onglet, même adresse, autres réglages : chacune garde
  // les siens, dans les deux sens.
  await page.aller(`${base}/x/films/`);
  await page.cliquer(onglet);
  await page.jusqua(LISTE, "première visite");
  const un = await vue();
  const rangUn = await page.eval(`history.state.rang`);
  await page.cliquer(`document.getElementById("mode-petite")`);
  await page.jusqua(`location.search.includes("taille=petite") && ${LISTE}`, "petites affiches");
  await page.cliquer(`document.getElementById("ordre")`);
  await page.jusqua(`!location.search.includes("ordre=${un.ordre}") && ${LISTE}`, "autre sens");
  await page.cliquer(`document.querySelector('nav.mosaune-barre a[href="/x/films/"]')`);
  await page.jusqua(DECOUVRIR, "Découvrir");
  await page.cliquer(onglet);
  await page.jusqua(LISTE, "seconde visite");
  const deux = await vue();
  const ecart = (await page.eval(`history.state.rang`)) - rangUn;
  page.verifier(deux.adresse === un.adresse && deux.taille === "petite" && deux.ordre !== un.ordre && ecart === 4, "deux visites, même adresse, autres réglages", [un, deux, ecart]);
  for (const [pas, attendue, nom] of [[-ecart, un, "première"], [ecart, deux, "seconde"], [-ecart, un, "première, encore"]]) {
    await page.eval(`(history.go(${pas}), true)`);
    await page.jusqua(`document.querySelector("#films")?.dataset.taille === "${attendue.taille}" && ${LISTE}`, `même adresse : la ${nom}`);
    page.verifier(memes(await vue(), attendue), `même adresse : la ${nom}, avec ses réglages`, [attendue, await vue()]);
  }

  // 2. Aucun bouton de suite retiré n’est encore observé.
  for (const m of ["grande", "petite", "liste", "normale", "petite", "grande"]) {
    await page.cliquer(`document.getElementById("mode-${m}")`);
    await page.jusqua(`location.search.includes("taille=${m}") && ${LISTE}`, `taille ${m}`);
  }
  const obs = await page.eval(`[window.__observes.size, [...window.__observes.keys()].filter((n) => !n.isConnected).length]`);
  page.verifier(obs[0] === 1 && obs[1] === 0, "un seul bouton de suite observé, celui de la page", obs);

  // 3. Fiche annulée par un geste sans suite : l’historique est intact.
  await depuisOnglet();
  await mode("lent=700&affiche=ok");
  await pendant(film, `document.querySelector("main:not([data-mosaune-arrive]) .mosaune-deroulant").click()`);
  await page.jusqua(`window.__second && ${LISTE}`, "fiche annulée par le menu");
  await attendre(100);
  page.verifier(await page.eval(`!!document.querySelector('.mosaune-deroulant[aria-expanded="true"]')`), "le menu s’ouvre");
  await page.touche("Escape");
  await page.eval(`(history.back(), true)`);
  await page.jusqua(DECOUVRIR, "un seul « Précédent » ramène à Découvrir");
  await page.eval(`(history.forward(), true)`);
  await page.jusqua(LISTE, "« Suivant » : la bibliothèque");
  await mode("lent=0&affiche=ok");
  await page.eval(`(history.forward(), true)`);
  await page.jusqua(FICHE, "« Suivant » : la fiche abandonnée s’ouvre");
  await page.eval(`(history.back(), true)`);
  await page.jusqua(LISTE, "bibliothèque");

  // 4. Disposition et tri annoncés, puis fiche, puis retour pendant sa
  // préparation : tout redevient celui de l’adresse.
  await page.aller(lib);
  const avant = await vue();
  await mode("lent=900");
  await page.eval(`(window.__reseau["/x/films/bibliotheque"] = { ms: 1200 }, true)`);
  await pendant(`document.getElementById("mode-liste").click(); document.getElementById("ordre").click(); (() => { const s = document.querySelector('select[name="tri"]'); s.value = "note"; s.dispatchEvent(new Event("change", { bubbles: true })); })(); ${film}`, `history.back()`);
  await page.jusqua(`window.__second && ${LISTE}`, "retour pendant la préparation");
  page.verifier(memes(await vue(), avant) && !(await page.eval(`!!document.querySelector("#filtres [name=ordre-choisi]")`)), "réglages abandonnés : commandes et disposition d’avant", [avant, await vue()]);
  await attendre(1300);
  await page.eval(`(window.scrollTo(0, 1150), true)`);
  await page.jusqua(`history.state.y === Math.round(scrollY) && scrollY > 1000`, "position de nouveau notée", 3000, `[scrollY, history.state]`);
  await page.eval(`(window.__reseau = {}, document.getElementById("mode-grande").click(), true)`);
  await page.jusqua(`location.search.includes("taille=grande") && location.search.includes("tri=titre") && ${LISTE}`, "le réglage suivant ne reprend pas les abandonnés");

  // Une page prête entre l’appui et le relâchement de la souris : elle attend,
  // le clic n’est pas perdu. Un appui qui dure ne la retient pas.
  await page.aller(`${base}/x/films/`);
  const souris = (type, [x, y]) => page.envoyer("Input.dispatchMouseEvent", { type, x, y, button: "left", clickCount: 1 });
  const milieu = (el) => page.eval(`(() => { const r = ${el}.getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
  const surOnglet = await milieu(onglet);
  const films = `document.querySelector('nav.mosaune-barre a[href="/x/films/"]').click()`;
  await page.eval(`(window.__reseau["/x/films/"] = { ms: 150 }, window.__main = document.querySelector("main"), ${films}, true)`);
  await souris("mousePressed", surOnglet);
  await attendre(350);
  page.verifier(await page.eval(`window.__main.isConnected`), "souris appuyée : la page prête attend");
  await souris("mouseReleased", surOnglet);
  await page.jusqua(LISTE, "le clic est suivi");
  await page.aller(`${base}/x/films/`);
  await page.eval(`(window.__main = document.querySelector("main"), ${films}, true)`);
  await souris("mousePressed", surOnglet);
  await page.jusqua(`!window.__main.isConnected && ${DECOUVRIR}`, "appui qui dure : la page vient quand même", 5000);
  await souris("mouseReleased", surOnglet);

  // 5. Pannes pendant une lecture.
  await page.aller(lib);
  await mode("lent=0&affiche=ok");
  await page.cliquer(`document.querySelector("#films a")`);
  await page.jusqua(FICHE, "fiche");
  const fiche = await page.eval(`location.href`);
  await page.cliquer(`document.querySelector("#lire")`);
  await page.jusqua(`document.querySelector("mosaune-lecteur")?.getAttribute("mode") === "grand"`, "lecture");
  await page.eval(`(window.__lecteur = document.querySelector("mosaune-lecteur"), true)`);
  const LECTURE = `!!window.__lecteur?.isConnected`;
  const AVIS = `!!document.querySelector(".mosaune-avis-discret")`;
  // Retour, lecteur en grand : l’adresse avait déjà changé.
  await page.eval(`(window.__reseau["/x/films/bibliotheque"] = { panne: true }, history.back(), true)`);
  await page.jusqua(`${AVIS} && location.href === ${JSON.stringify(fiche)} && ${FICHE}`, "panne au retour : la fiche reste, à son adresse");
  page.verifier(await page.eval(`${LECTURE} && window.__lecteur.getAttribute("mode") === "bandeau"`), "panne au retour : lecteur gardé, avis visible");
  await page.cliquer(`document.querySelector('[data-mosaune-avis="reessayer"]')`);
  await page.jusqua(`${AVIS} && location.href === ${JSON.stringify(fiche)} && ${FICHE}`, "nouvel essai en panne : même état");
  await page.eval(`(window.__reseau = {}, true)`);
  await page.cliquer(`document.querySelector('[data-mosaune-avis="reessayer"]')`);
  await page.jusqua(`location.href === ${JSON.stringify(lib)} && ${LISTE} && !${AVIS}`, "nouvel essai réussi : la bibliothèque");
  await page.eval(`(history.forward(), true)`);
  await page.jusqua(`location.href === ${JSON.stringify(fiche)} && ${FICHE}`, "l’historique est resté entier");
  // Lien ; erreur du serveur mandataire ; ancienne page toujours utilisable.
  const accueil = `document.querySelector('nav.mosaune-barre a[href="/"]')`;
  for (const [nom, regle] of [["réseau coupé", { panne: true }], ["serveur indisponible", { texte: true }], ["serveur indisponible, page HTML", { html: "<title>502 Bad Gateway</title><h1>502 Bad Gateway</h1>" }], ["délai du serveur, page HTML", { html: "<h1>504</h1>", statut: 504 }]]) {
    await page.eval(`(window.__reseau["/"] = ${JSON.stringify(regle)}, window.__longueur = history.length, true)`);
    await page.cliquer(accueil);
    await page.jusqua(`${AVIS} && location.href === ${JSON.stringify(fiche)} && ${FICHE}`, `${nom} : la page reste`);
    page.verifier(await page.eval(`${LECTURE} && history.length === window.__longueur && !document.documentElement.dataset.mosauneNavigation`), `${nom} : lecteur et historique intacts`);
    await page.cliquer(`document.querySelector('[data-mosaune-avis="fermer"]')`);
    page.verifier(!(await page.eval(AVIS)), "avis fermé");
  }
  await page.eval(`(window.__reseau = {}, true)`);
  await page.cliquer(accueil);
  await page.jusqua(`location.pathname === "/" && !!document.querySelector("#sections") && ${PRETE}`, "la navigation reprend");
  // Réglage en panne : annulé, « Réessayer » le reprend.
  await page.eval(`(history.go(-2), true)`);
  await page.jusqua(LISTE, "bibliothèque");
  const calme = await vue();
  await page.eval(`(window.__reseau["/x/films/bibliotheque"] = { panne: true, ms: 200 }, true)`);
  await page.cliquer(`document.getElementById("mode-liste")`);
  await page.jusqua(`${AVIS} && ${LISTE}`, "réglage en panne");
  page.verifier(memes(await vue(), calme), "réglage en panne : la vue d’avant", await vue());
  await page.eval(`(window.__reseau = {}, true)`);
  await page.cliquer(`document.querySelector('[data-mosaune-avis="reessayer"]')`);
  await page.jusqua(`location.search.includes("taille=liste") && ${LISTE} && !${AVIS}`, "nouvel essai du réglage");
  // Une action (POST) sans réponse n’est jamais renvoyée seule.
  await page.eval(`(window.__demandes = [], window.__reseau["/x/films/reindex"] = { panne: true }, document.querySelector('form[action="reindex"] button').click(), true)`);
  await page.jusqua(`!!document.querySelector('.mosaune-avis [data-mosaune-avis="renvoyer"]')`, "action sans réponse : avis");
  await attendre(500);
  page.verifier(memes(await page.eval(`window.__demandes`), ["POST /x/films/reindex"]) && (await page.eval(LECTURE)), "action sans réponse : une seule demande, lecteur gardé", await page.eval(`window.__demandes`));
  // Même chose quand un serveur placé devant Mosaune répond à sa place.
  await page.eval(`(document.querySelector(".mosaune-avis")?.remove(), window.__demandes = [], window.__reseau["/x/films/reindex"] = { html: "<h1>502 Bad Gateway</h1>" }, document.querySelector('form[action="reindex"] button').click(), true)`);
  await page.jusqua(`!!document.querySelector('.mosaune-avis [data-mosaune-avis="renvoyer"]')`, "action, réponse d’un autre serveur : avis");
  await attendre(300);
  page.verifier(memes(await page.eval(`window.__demandes`), ["POST /x/films/reindex"]) && (await page.eval(`${LECTURE} && ${LISTE}`)), "action, réponse d’un autre serveur : une seule demande, page gardée");
  // Une erreur de Mosaune, avec sa page, est montrée comme telle.
  const refus = `document.documentElement.outerHTML.replace(/<main[^]*<\\/main>/, '<main id="contenu" class="mosaune-contenu"><h1>Refus</h1><p id="refus">Pas enregistré.</p></main>')`;
  await page.eval(`(document.querySelector(".mosaune-avis")?.remove(), window.__reseau["/x/films/reindex"] = { html: ${refus}, statut: 500 }, document.querySelector('form[action="reindex"] button').click(), true)`);
  await page.jusqua(`!!document.querySelector("main:not([data-mosaune-arrive]) #refus") && !document.querySelector(".mosaune-avis")`, "erreur 500 de Mosaune montrée");
  page.verifier(await page.eval(LECTURE), "erreur 500 de Mosaune : sa page, lecteur gardé");
  console.log("Reprises : réussi.");
} finally {
  await fermer();
  await serveur.arreter();
}
