import { accorder } from "/noyau/accorder.js";

// Navigation continue de Mosaune : liens et formulaires chargent la page
// suivante sur place. La barre latérale, le panneau de recherche, les
// notifications et les éléments marqués data-mosaune-persistant (le lecteur
// vidéo et son bandeau) restent les mêmes éléments ; seul le contenu
// (#contenu) change. Sans script, tout fonctionne en pages entières.
//
// - La page affichée reste jusqu’à ce que la suivante soit prête : reçue, mise
//   en place hors de la vue, ses images visibles chargées (attente bornée).
// - Deux pages de même data-mosaune-vue (sur #contenu) sont une seule vue avec
//   d’autres réglages, comme un tri : elles sont accordées (accorder.js). Un
//   élément data-mosaune-commun="<nom>" présent dans deux pages est gardé.
// - Page à préparer (Shell.Waits) : #contenu porte data-mosaune-preparation,
//   et chaque élément qui attend une source data-mosaune-preparer. L’extension
//   retire cet attribut quand son contenu est en place, réussi ou non. D’ici
//   là, un écran de chargement uni (thème) remplace le contenu, jamais montré
//   à moitié ; il ne paraît pas si la page est prête presque aussitôt.
// - Un clic plus récent annule la visite en cours ; une réponse périmée est
//   ignorée. Un formulaire marqué data-mosaune-script est traité par un script
//   de la page : la navigation le laisse.
//   La page pas encore montrée est retirée, son adresse aussi ; un écran de
//   chargement déjà là reste, sans jamais céder la place à la page quittée.
// - Un lien ou un formulaire utilisé dans la page qui s’en va annule d’abord la
//   visite : l’adresse redevient la sienne, ses liens relatifs restent justes.
//   Après un retour, l’adresse a déjà changé : la page est inerte jusqu’à
//   l’arrivée de l’autre.
// - « mosaune:page » est émis sur document quand le contenu est en place, avant
//   d’être montré : deux contenus coexistent alors, un script cherche donc
//   dans le <main> de son élément, jamais dans tout le document. Le titre
//   trouvé en préparant va dans son data-mosaune-titre.
// - « mosaune:depart » est émis quand un contenu vient d’être retiré, montré ou
//   abandonné : ce qui l’attendait peut s’arrêter. « mosaune:reprise » l’est
//   quand la page montrée reste, sans suite : ce qu’elle annonçait déjà d’une
//   autre page est à annuler.
// - Sans réponse pendant une lecture, la page et le lecteur restent, un avis
//   propose de réessayer ; après un retour, l’historique revient à la page
//   montrée. Sans lecture, le navigateur ouvre la page entière.
// - Une page dont l’adresse ne dit pas tous les réglages montrés les donne dans
//   [data-mosaune-adresse] : gardés dans l’historique, un retour les redemande.
//
// Positions : le défilement de la page et de ses rangées (celles qui ont un
// identifiant) est gardé dans l’historique du navigateur, avec les réglages
// qu’un script donne à un élément identifié (data-mosaune-garde, puis
// l’événement « mosaune:garde »). Revenir en arrière
// depuis une fiche retrouve la liste où on l’avait laissée. Un lien
// [data-mosaune-retour] (« ← Films ») ramène à la dernière page de la rubrique
// visitée dans cet onglet (celles qui portent [data-mosaune-pages]), à la
// même position.

const PERSISTANT = "[data-mosaune-persistant]";
const PREPARER = "[data-mosaune-preparer]";
const ATTENTE_IMAGES = 400; // ms : images visibles de la page suivante
const SURSIS = 180; // ms avant l’écran de chargement
const LIMITE = 10000; // ms : une page à préparer est montrée telle quelle
const LENTE = 300; // ms avant de dire que la page suivante tarde
const APPUI = 600; // ms : un bouton de souris ou un doigt resté appuyé

let numero = 0;
let enCours = null; // demande interrompue par la suivante
let affichee = location.href; // adresse de la page montrée
let arrivee = null; // page en place, pas encore montrée : { neuf, poussee, avant }
let preparation = null; // page montrée par son écran de chargement : { main, etat, pret, focus }
let rang = history.state?.rang ?? 0; // place de la page montrée dans l’historique
let glissement = null; // retour à cette place, sans changer de page : { rang, promesse, finir }

const attendre = (ms) => new Promise((fin) => setTimeout(fin, ms));
// Le contenu montré, jamais celui qui se prépare hors de la vue.
const contenu = () => document.querySelector("main.mosaune-contenu:not([data-mosaune-arrive])");

// Un appui en cours : changer la page entre l’appui et le relâchement perdrait
// le clic, même sur un élément gardé. La page suivante attend donc sa fin.
let appui = null;
const pointeurLibre = async () => {
  while (appui) await appui.promesse;
};
window.addEventListener(
  "pointerdown",
  (ev) => {
    if (!ev.isPrimary || ev.button !== 0) return;
    appui?.finir();
    let resoudre;
    const promesse = new Promise((fin) => (resoudre = fin));
    const celui = {
      promesse,
      finir() {
        if (appui === celui) appui = null;
        resoudre();
      },
    };
    appui = celui;
    setTimeout(celui.finir, APPUI);
  },
  { capture: true, passive: true },
);
// Le clic suit le relâchement, d’un peu plus loin au doigt ; ses écouteurs
// passent tous avant la page suivante.
for (const [type, delai] of [["pointerup", 50], ["pointercancel", 0], ["click", 0]]) {
  window.addEventListener(type, () => appui && setTimeout(appui.finir, delai), { capture: true, passive: true });
}

// L’historique va à l’entrée de la page déjà montrée.
function glisser(vers) {
  const pas = vers - (history.state?.rang ?? vers);
  if (pas === 0) return;
  let finir;
  const promesse = new Promise((fin) => (finir = fin));
  const celui = { rang: vers, promesse, finir };
  glissement = celui;
  // Une entrée disparue ne répondrait jamais.
  setTimeout(() => {
    if (glissement === celui) glissement = null;
    finir();
  }, 1000);
  history.go(pas);
}

function lecture() {
  return document.querySelector(PERSISTANT) !== null;
}

// ——— Positions ———

const CLE_RETOUR = "mosaune-retour"; // adresse de la dernière page de la rubrique
const CLE_POSITION = "mosaune-retour-position"; // et sa position
let enVisite = false; // la page affichée n’est plus celle de l’adresse
let minuteriePosition = 0;

// Les navigateurs ignorent l’historique au-delà d’une centaine d’écritures en
// dix secondes : aucune n’est faite pour rien.
function ecrire(ajout) {
  const etat = history.state || {};
  if (Object.entries(ajout).every(([c, v]) => JSON.stringify(etat[c]) === JSON.stringify(v))) return;
  history.replaceState({ ...etat, mosaune: true, ...ajout }, "");
}

function noter() {
  clearTimeout(minuteriePosition);
  minuteriePosition = 0;
  // Une disposition déjà changée, en attente de sa page : la position de
  // l’adresse actuelle est celle d’avant.
  if (enVisite || contenu()?.hasAttribute("data-mosaune-preparation") || document.querySelector("[data-mosaune-provisoire]")) return;
  const rangees = {};
  for (const r of document.querySelectorAll(".mosaune-rangee[id]")) if (r.scrollLeft > 0) rangees[r.id] = Math.round(r.scrollLeft);
  const y = Math.round(scrollY);
  let gardes; // absent sans réglage
  for (const g of contenu()?.querySelectorAll("[data-mosaune-garde][id]") || []) if (g.dataset.mosauneGarde) (gardes ||= {})[g.id] = g.dataset.mosauneGarde;
  ecrire({ y, rangees, gardes });
  if (!document.querySelector("[data-mosaune-pages]")) return;
  try {
    sessionStorage.setItem(CLE_POSITION, JSON.stringify({ url: location.href, y, rangees, vue: history.state.vue }));
  } catch {} // stockage refusé : le lien ramène en haut de la liste
}

function replacerRangees(etat) {
  for (const [id, x] of Object.entries(etat?.rangees || {})) {
    const r = document.getElementById(id);
    if (r) r.scrollLeft = x;
  }
}

// Avant « mosaune:page » : le script de la page trouve ses réglages en place.
function rendreGardes(main, etat) {
  for (const [id, valeur] of Object.entries(etat?.gardes || {})) {
    const g = main?.querySelector(`#${CSS.escape(id)}`);
    if (g) g.dataset.mosauneGarde = valeur;
  }
}

document.addEventListener("mosaune:garde", noter);
document.addEventListener("scroll", () => (minuteriePosition ||= setTimeout(noter, 250)), { capture: true, passive: true });
// Avant de quitter la page : un clic peut suivre le défilement de près.
document.addEventListener("click", noter, { capture: true });
// Page entière rechargée plus tard : le navigateur la replace lui-même.
window.addEventListener("pagehide", () => (history.scrollRestoration = "auto"));

// main : le contenu qui correspond à l’adresse, montré ou sur le point de l’être.
function retours(main = contenu()) {
  let derniere;
  try {
    if (main && !main.hasAttribute("data-mosaune-arrive") && main.querySelector("[data-mosaune-pages]")) sessionStorage.setItem(CLE_RETOUR, location.href);
    derniere = sessionStorage.getItem(CLE_RETOUR);
  } catch {
    return; // stockage refusé : le lien garde son adresse
  }
  if (!derniere) return;
  for (const a of main?.querySelectorAll("a[data-mosaune-retour]") || []) if (derniere.startsWith(a.href)) a.href = derniere;
}

// Position gardée pour cette adresse, null sans elle.
function positionDe(url) {
  try {
    const p = JSON.parse(sessionStorage.getItem(CLE_POSITION));
    return p?.url === url ? { y: p.y, rangees: p.rangees, vue: p.vue } : null;
  } catch {
    return null;
  }
}

// La liste est juste avant dans l’historique : y revenir garde sa position.
// Sinon, ou si cela rechargeait une page entière, elle est ouverte sur place,
// à la position gardée.
document.addEventListener("click", (ev) => {
  if (ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
  const lien = ev.target instanceof Element ? ev.target.closest("a[data-mosaune-retour]") : null;
  if (!lien) return;
  const nav = window.navigation;
  const avant = nav?.entries?.()[(nav.currentEntry?.index ?? 0) - 1];
  if (avant?.url === lien.href && avant.sameDocument) {
    ev.preventDefault();
    history.back();
    return;
  }
  const position = positionDe(lien.href);
  if (!position) return;
  ev.preventDefault();
  visiter(new URL(lien.href), { ajouter: true, etat: position });
});

// ——— Demandes ———

function interne(url) {
  return url.origin === location.origin && (url.protocol === "http:" || url.protocol === "https:");
}

const sansAncre = (href) => href.split("#", 1)[0];

document.addEventListener("click", (ev) => {
  if (ev.defaultPrevented || ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
  const lien = ev.target instanceof Element ? ev.target.closest("a[href]") : null;
  if (!lien || lien.hasAttribute("download") || (lien.target && lien.target !== "_self")) return;
  const url = new URL(lien.href, location.href);
  if (!interne(url) || (url.hash !== "" && sansAncre(url.href) === sansAncre(location.href))) return;
  ev.preventDefault();
  visiter(url, { ajouter: true });
});

document.addEventListener("submit", (ev) => {
  const form = ev.target;
  if (ev.defaultPrevented || !(form instanceof HTMLFormElement) || form.hasAttribute("data-mosaune-script")) return;
  const bouton = ev.submitter;
  const cible = (bouton && bouton.getAttribute("formtarget")) || form.target;
  if (cible && cible !== "_self") return;
  const url = new URL((bouton && bouton.getAttribute("formaction")) || form.action, location.href);
  if (!interne(url)) return;
  const methode = ((bouton && bouton.getAttribute("formmethod")) || form.method || "get").toLowerCase();
  if (methode === "dialog") return;
  const champs = new FormData(form, bouton || undefined);
  // Un fichier ne passe que dans ce format, que fetch écrit lui-même.
  const donnees = methode === "post" && form.enctype === "multipart/form-data" ? champs : new URLSearchParams(champs);
  ev.preventDefault();
  if (methode === "post") {
    visiter(url, { ajouter: true, methode: "POST", corps: donnees });
  } else {
    url.search = donnees.toString();
    visiter(url, { ajouter: true });
  }
});

// La page en place mais pas encore montrée est retirée. Si elle avait ajouté
// son entrée, l’adresse redevient aussitôt celle de la page montrée, puis
// l’historique revient à l’entrée de celle-ci. « Suivant » ouvre alors la page
// abandonnée. deja : l’historique a changé l’adresse lui-même. part : le
// navigateur quitte Mosaune, l’historique est laissé tel quel.
function abandonner(deja = false, part = false) {
  if (!arrivee) return;
  const { neuf, poussee, avant } = arrivee;
  arrivee = null;
  neuf.remove();
  if (!deja && poussee) {
    const ici = history.state.rang;
    // L’entrée de la page montrée a été remplacée par celle-ci après un retour.
    const perdue = rang >= ici;
    history.replaceState({ mosaune: true, rang: ici, ...(perdue ? { vue: vueDe(contenu()) } : { abandonnee: location.href }) }, "", affichee);
    if (perdue) rang = ici;
    else if (!part) glisser(rang);
  } else if (!deja) {
    history.replaceState(avant.etat, "", avant.adresse);
  }
  if (sansAncre(location.href) === sansAncre(affichee)) reprendre();
  document.dispatchEvent(new CustomEvent("mosaune:depart"));
}

// Sur window : avant tout autre écouteur de la page.
function depuisLaPageMontree(ev) {
  if (!arrivee?.poussee || !(ev.target instanceof Element) || !contenu()?.contains(ev.target)) return;
  const lien = ev.type === "click" ? ev.target.closest("a[href], button") : null;
  if (ev.type === "click" && !lien) return;
  numero++;
  lente(false);
  abandonner(false, lien instanceof HTMLAnchorElement && !lien.target && !interne(new URL(lien.href)));
}
window.addEventListener("click", depuisLaPageMontree, { capture: true });
window.addEventListener("submit", depuisLaPageMontree, { capture: true });

// La page montrée redevient la page actuelle.
function reprendre() {
  enVisite = false;
  const main = contenu();
  if (main) main.inert = false;
  document.dispatchEvent(new CustomEvent("mosaune:reprise"));
}

// Une visite n’a rien donné : la page montrée reste, à sa place dans
// l’historique, avec son adresse.
async function rester(moi) {
  glisser(rang);
  await glissement?.promesse;
  if (moi !== numero) return;
  reprendre();
  montrerPrete();
}

// Adresse complète des réglages montrés par une page, si la sienne ne les dit
// pas tous.
function vueDe(main) {
  const adresse = main?.querySelector("[data-mosaune-adresse]")?.dataset.mosauneAdresse;
  return adresse ? new URL(adresse, location.href).href : undefined;
}

// L’entrée actuelle a la même adresse que la page montrée, mais d’autres
// réglages : l’onglet Bibliothèque ouvert deux fois, par exemple.
function autresReglages() {
  const voulue = history.state?.vue;
  const montree = vueDe(contenu());
  return Boolean(voulue && montree && sansAncre(voulue) !== sansAncre(montree));
}

window.addEventListener("popstate", (ev) => {
  // Une ancre suivie par le navigateur ajoute une entrée sans état.
  if (history.state?.rang === undefined) history.replaceState({ ...history.state, rang: rang + 1 }, "");
  if (glissement) {
    const { rang: vise, finir } = glissement;
    glissement = null;
    finir();
    if (history.state.rang === vise) {
      noter(); // la page a pu défiler entre-temps
      return;
    }
  }
  const abandonnee = ev.state?.abandonnee;
  if (abandonnee) {
    history.replaceState({ mosaune: true, rang: ev.state.rang }, "", abandonnee);
    visiter(new URL(abandonnee), { ajouter: false, etat: {} });
    return;
  }
  if (sansAncre(location.href) === sansAncre(affichee) && !autresReglages()) {
    // Même page (ancre), ou retour à la page encore montrée : la visite en
    // cours est abandonnée.
    numero++;
    enCours?.abort();
    lente(false);
    abandonner(true);
    reprendre();
    affichee = location.href;
    rang = history.state.rang;
    if (preparation) {
      preparation.etat = ev.state;
      montrerPrete();
      return;
    }
    const cible = location.hash && document.getElementById(decodeURIComponent(location.hash.slice(1)));
    if (ev.state) window.scrollTo(0, ev.state.y || 0);
    else cible?.scrollIntoView();
    return;
  }
  visiter(new URL(location.href), { ajouter: false, etat: ev.state || {} });
});

let minuterieLente = 0;
function lente(oui) {
  clearTimeout(minuterieLente);
  if (oui) minuterieLente = setTimeout(() => (document.documentElement.dataset.mosauneNavigation = "lente"), LENTE);
  else delete document.documentElement.dataset.mosauneNavigation;
}

// Une demande d’action (POST) n’est jamais renvoyée sans un clic : si sa
// réponse se perd, le serveur l’a peut-être déjà traitée.
async function visiter(url, { ajouter, methode = "GET", corps, etat = null }) {
  const moi = ++numero;
  const historique = etat && !ajouter;
  abandonner(historique);
  // Retour arrière : l’adresse a déjà changé, pas encore la page.
  if (historique) {
    enVisite = true;
    contenu().inert = true;
  } else {
    noter();
  }
  const action = methode !== "GET";
  enCours?.abort();
  const controle = new AbortController();
  enCours = action ? null : controle; // une action envoyée va à son terme
  lente(true);
  const vue = etat?.vue && interne(new URL(etat.vue)) ? etat.vue : null;
  let finale, texte, doc;
  try {
    const reponse = await fetch(vue || url, { method: methode, body: corps, credentials: "same-origin", headers: { Accept: "text/html" }, signal: controle.signal });
    if (moi !== numero) return;
    finale = new URL(vue && !reponse.redirected ? url : reponse.url || url);
    if (!finale.hash) finale.hash = url.hash;
    const type = reponse.headers.get("Content-Type") || "";
    if (!reponse.ok && !action && !type.startsWith("text/html") && lecture()) throw new Error(String(reponse.status));
    if (!interne(finale) || (!type.startsWith("text/html") && !action)) {
      location.assign(finale);
      return;
    }
    texte = await reponse.text();
    if (moi !== numero) return;
    if (!type.startsWith("text/html")) {
      // Refus ou erreur en texte brut : le montrer sans rien relancer.
      lente(false);
      avis(`Réponse du serveur (${reponse.status}) : ${texte.trim().slice(0, 300)}`, url, corps);
      rester(moi);
      return;
    }
    doc = new DOMParser().parseFromString(texte, "text/html");
    // Erreur d’un serveur placé devant Mosaune : comme une absence de réponse.
    // Les pages d’erreur de Mosaune, un enregistrement refusé, sont montrées.
    if (reponse.status >= 500 && !doc.documentElement.hasAttribute("data-mosaune-version") && (action || lecture())) throw new Error(String(reponse.status));
  } catch {
    // Un clic plus récent a pris la main : cette visite est abandonnée.
    if (moi !== numero) return;
    lente(false);
    if (action) {
      avis("La réponse n’est pas arrivée : la demande a peut-être été traitée. Vérifiez la page avant de la renvoyer.", url, corps);
      rester(moi);
    } else if (lecture()) {
      // Ouvrir la page entière couperait la lecture.
      const pas = (history.state?.rang ?? rang) - rang;
      avisPanne(() => (historique && pas ? history.go(pas) : visiter(url, { ajouter, etat })));
      rester(moi);
    } else {
      location.assign(url);
    }
    return;
  }
  // Mosaune a été mis à jour depuis : ses scripts et son thème sont à relire.
  // Pendant une lecture, rien n’est coupé ; ce sera pour une autre visite.
  const version = doc.documentElement.dataset.mosauneVersion;
  if (version && version !== document.documentElement.dataset.mosauneVersion && !lecture()) {
    if (finale.href === location.href) location.reload();
    else location.assign(finale);
    return;
  }
  const neuf = contenuDe(doc);
  const nom = neuf.dataset.mosauneVue;
  const memeVue = nom && nom === contenu()?.dataset.mosauneVue;
  if (memeVue) {
    await imagesAVenir(neuf, finale);
    if (moi !== numero) return;
  }
  await pointeurLibre();
  while (glissement) await glissement.promesse;
  if (moi !== numero) return;
  lente(false);
  // L’adresse change avant l’insertion : les adresses relatives de la
  // nouvelle page se résolvent alors par rapport à elle.
  history.scrollRestoration = "manual";
  const poussee = ajouter && finale.href !== location.href;
  const avant = { etat: history.state, adresse: location.href };
  const ici = history.state?.rang ?? rang;
  if (poussee) history.pushState({ mosaune: true, rang: ici + 1 }, "", finale);
  else if (ajouter || finale.href !== location.href) history.replaceState({ ...(ajouter ? null : history.state), mosaune: true, rang: ici }, "", finale);
  tete(doc);
  if (memeVue) {
    coquille(doc, neuf);
    accorderVue(neuf, etat);
    return;
  }
  await installer(doc, neuf, etat, { poussee, avant }, moi);
}

// Le contenu d’une page ; celui d’une page sans la coquille (erreur simple)
// prend place dans la coquille affichée.
function contenuDe(doc) {
  const main = doc.getElementById("contenu");
  if (main) return main;
  const seul = doc.createElement("main");
  seul.id = "contenu";
  seul.className = "mosaune-contenu";
  seul.append(...doc.body.childNodes);
  return seul;
}

// ——— Mise en place ———

// Feuilles et scripts, avant le contenu qui s’en sert.
function tete(doc) {
  for (const el of doc.head.querySelectorAll('link[rel="stylesheet"][href], script[src]')) {
    const attribut = el.tagName === "LINK" ? "href" : "src";
    const adresse = new URL(el.getAttribute(attribut), location.href).href;
    const present = [...document.head.querySelectorAll(el.tagName === "LINK" ? 'link[rel="stylesheet"][href]' : "script[src]")].some((x) => x[attribut] === adresse);
    if (!present) document.head.append(recreer(el));
  }
}

// Titre, barre latérale et panneau de recherche, au moment où la page est
// montrée. Un titre a pu être trouvé pendant sa préparation.
function coquille(doc, main) {
  affichee = location.href;
  rang = history.state.rang;
  ecrire({ vue: vueDe(main) });
  document.title = main.dataset.mosauneTitre || doc.title;
  if (doc.documentElement.lang) document.documentElement.lang = doc.documentElement.lang;
  const barre = document.querySelector("nav.mosaune-barre");
  const barreNeuve = doc.querySelector("nav.mosaune-barre");
  if (barre && barreNeuve) accorder(barre, barreNeuve);
  // Ouvert, le panneau garde ce que l’on y fait ; il suivra à sa fermeture.
  const panneau = document.getElementById("mosaune-recherche");
  const panneauNeuf = doc.getElementById("mosaune-recherche");
  if (!panneau || !panneauNeuf) return;
  const suivre = () => {
    accorder(panneau, panneauNeuf);
    panneau.dispatchEvent(new CustomEvent("mosaune:accorde"));
  };
  panneauEnAttente = null;
  if (panneau.matches(":popover-open")) panneauEnAttente = suivre;
  else suivre();
}

let panneauEnAttente = null;
document.addEventListener(
  "toggle",
  (ev) => {
    if (ev.target.id !== "mosaune-recherche" || ev.newState === "open" || !panneauEnAttente) return;
    panneauEnAttente();
    panneauEnAttente = null;
  },
  true,
);

// Le contenu retiré est gardé un moment : ses images restent en mémoire, un
// retour les montre aussitôt.
const retires = [];
function garderImages(ancien) {
  retires.push(ancien);
  if (retires.length > 2) retires.shift();
}

function scripts(main) {
  for (const s of main.querySelectorAll("script")) s.replaceWith(recreer(s));
}

// La même vue avec d’autres réglages : les commandes restent, les éléments
// communs aux deux listes aussi, et la page ne bouge pas.
function accorderVue(neuf, etat) {
  const main = contenu();
  const focus = document.activeElement;
  scripts(neuf);
  accorder(main, neuf);
  document.querySelector(".mosaune-avis")?.remove();
  reprendre();
  if (etat) {
    replacerRangees(etat);
    window.scrollTo(0, etat.y || 0);
  }
  if (focus && focus !== document.body && !focus.isConnected) {
    // Remplacé par le même : le clavier reste où il était.
    const meme = focus.id && main.querySelector(`#${CSS.escape(focus.id)}`);
    if (meme) meme.focus({ preventScroll: true });
    else titreActif(main);
  }
  retours();
  document.dispatchEvent(new CustomEvent("mosaune:depart"));
  document.dispatchEvent(new CustomEvent("mosaune:page", { detail: { vue: true } }));
}

// Les images que la vue accordée va montrer d’abord, chargées avant elle.
let imagesTenues = [];
async function imagesAVenir(neuf, page) {
  const main = contenu();
  const vues = [...main.querySelectorAll("img")].filter((i) => visible(i, 0)).length;
  const connues = new Set([...document.images].filter((i) => i.complete).map((i) => i.src));
  const tenues = [];
  for (const img of [...neuf.querySelectorAll("img[src]")].slice(0, Math.max(vues, 12) + 8)) {
    const src = new URL(img.getAttribute("src"), page).href;
    img.decoding = "sync";
    if (connues.has(src)) continue;
    const image = new Image();
    image.src = src;
    tenues.push(image);
  }
  await chargees(tenues, ATTENTE_IMAGES);
  imagesTenues = tenues;
}

function chargees(images, delai) {
  return images.length ? Promise.race([Promise.all(images.map((i) => i.decode().catch(() => {}))), attendre(delai)]) : null;
}

// Dans la fenêtre, une fois la page défilée de y.
function visible(el, y) {
  const b = el.getBoundingClientRect();
  return b.width > 0 && b.bottom > y && b.top < y + innerHeight && b.right > 0 && b.left < innerWidth;
}

function imagesVisibles(main, y) {
  const images = [...main.querySelectorAll("img")].filter((i) => visible(i, y));
  for (const i of images) {
    i.loading = "eager";
    i.decoding = "sync";
  }
  return images;
}

// Une autre page : posée hors de la vue à la place exacte de l’actuelle, qui
// reste affichée, utilisable, le temps que l’autre soit prête. Une visite plus
// récente (numero) a déjà tout remis en place : celle-ci s’arrête.
async function installer(doc, neuf, etat, entree, moi) {
  enVisite = true;
  const ancien = contenu();
  const place = ancien.getBoundingClientRect();
  scripts(neuf);
  neuf = document.adoptNode(neuf);
  arrivee = { neuf, ...entree };
  const attend = neuf.hasAttribute("data-mosaune-preparation");
  neuf.dataset.mosauneArrive = "";
  neuf.style.left = `${place.left}px`;
  neuf.style.width = `${place.width}px`;
  ancien.before(neuf); // d’abord dans la page : ses identifiants priment
  retours(neuf);
  rendreGardes(neuf, etat);
  document.dispatchEvent(new CustomEvent("mosaune:page"));
  replacerRangees(etat);
  const pret = attend ? prete(neuf, etat) : null;
  // Prête presque aussitôt : elle prend la place de l’autre sans écran ni fondu.
  const attendue = attend && !(await Promise.race([pret.then(() => true), attendre(SURSIS)]));
  if (!attend) await chargees(imagesVisibles(neuf, etat?.y || 0), ATTENTE_IMAGES);
  await pointeurLibre();
  if (moi !== numero) return;

  // Tout ce qui suit est fait avant la prochaine image à l’écran.
  for (const el of neuf.querySelectorAll("[data-mosaune-commun]")) {
    const deja = ancien.querySelector(`[data-mosaune-commun="${CSS.escape(el.dataset.mosauneCommun)}"]`);
    if (!deja) continue;
    accorder(deja, el);
    el.replaceWith(deja);
  }
  garderImages(ancien);
  ancien.remove();
  neuf.style.removeProperty("left");
  neuf.style.removeProperty("width");
  delete neuf.dataset.mosauneArrive;
  arrivee = null;
  preparation = attendue ? { main: neuf, etat, pret, focus: true } : null;
  coquille(doc, neuf);
  document.querySelector(".mosaune-avis")?.remove();
  enVisite = false;
  retours(neuf);
  document.dispatchEvent(new CustomEvent("mosaune:depart"));
  if (attend && !attendue) {
    neuf.removeAttribute("data-mosaune-preparation");
    neuf.removeAttribute("aria-busy");
    replacerRangees(etat);
  }
  if (attendue) {
    window.scrollTo(0, 0);
    await montrerPrete();
    return;
  }
  placer(etat);
  titreActif(neuf);
}

function placer(etat) {
  const cible = !etat && location.hash.length > 1 && document.getElementById(decodeURIComponent(location.hash.slice(1)));
  if (cible) cible.scrollIntoView();
  else window.scrollTo(0, etat?.y || 0);
}

function titreActif(main) {
  const titre = main.querySelector("h1");
  if (!titre) return;
  titre.tabIndex = -1;
  titre.focus({ preventScroll: true });
}

// ——— Pages à préparer ———

// Résolue quand plus rien ne se prépare, ou à la limite.
async function prete(main, etat) {
  main.setAttribute("aria-busy", "true");
  await Promise.race([
    attendre(LIMITE),
    new Promise((fin) => {
      const voir = () => !main.querySelector(PREPARER) && (veille.disconnect(), fin());
      const veille = new MutationObserver(voir);
      veille.observe(main, { subtree: true, childList: true, attributes: true, attributeFilter: ["data-mosaune-preparer"] });
      voir();
    }),
  ]);
  if (main.isConnected) await chargees(imagesVisibles(main, etat?.y || 0), ATTENTE_IMAGES);
}

// Montre la page de l’écran de chargement une fois prête, si aucune visite n’a
// commencé depuis. Rappelée quand celle qui l’avait remplacée est abandonnée.
async function montrerPrete() {
  const p = preparation;
  const moi = numero;
  if (!p) return;
  await p.pret;
  if (moi !== numero || p !== preparation) return;
  preparation = null;
  reveler(p.main, p.etat);
  if (p.focus) titreActif(p.main);
}

function reveler(main, etat) {
  main.removeAttribute("data-mosaune-preparation");
  main.removeAttribute("aria-busy");
  main.dataset.mosauneRevele = ""; // fondu du thème
  Promise.allSettled(main.getAnimations().map((a) => a.finished)).then(() => delete main.dataset.mosauneRevele);
  replacerRangees(etat);
  if (etat || location.hash) placer(etat);
}

// ——— Page entière, au chargement ———

{
  const main = contenu();
  const etat = history.state;
  const vue = vueDe(main);
  rendreGardes(main, etat);
  history.replaceState({ ...etat, mosaune: true, rang, vue, abandonnee: undefined }, "");
  if (main?.hasAttribute("data-mosaune-preparation")) {
    preparation = { main, etat, pret: prete(main, etat), focus: false };
    montrerPrete();
  } else {
    replacerRangees(etat);
    if (etat && history.scrollRestoration === "manual") window.scrollTo(0, etat.y || 0);
    // Entrée rouverte en page entière : ses réglages, pas les derniers choisis.
    if (etat?.vue && vue && etat.vue !== vue) visiter(new URL(location.href), { ajouter: false, etat });
  }
}
retours();
// Une liste prolongée, une notification lue : l’adresse a changé.
document.addEventListener("mosaune:adresse", () => {
  if (arrivee || enVisite) return; // celle d’une page pas encore montrée
  affichee = location.href;
  ecrire({ vue: vueDe(contenu()) });
  retours();
});

// Avis en haut de la page après une demande d’action au résultat incertain.
// « Vérifier » recharge la page actuelle ; « Renvoyer » refait la demande,
// une fois par clic.
function avis(message, url, corps) {
  document.querySelector(".mosaune-avis")?.remove();
  const boite = document.createElement("div");
  boite.className = "mosaune-avis";
  boite.setAttribute("role", "alert");
  const texte = document.createElement("p");
  texte.textContent = message;
  const verifier = document.createElement("button");
  verifier.type = "button";
  verifier.textContent = "Vérifier la page";
  verifier.dataset.mosauneAvis = "verifier";
  verifier.addEventListener("click", () => {
    boite.remove();
    visiter(new URL(location.href), { ajouter: false });
  });
  const renvoyer = document.createElement("button");
  renvoyer.type = "button";
  renvoyer.textContent = "Renvoyer la demande";
  renvoyer.dataset.mosauneAvis = "renvoyer";
  renvoyer.addEventListener("click", () => {
    boite.remove();
    visiter(url, { ajouter: true, methode: "POST", corps });
  });
  boite.append(texte, verifier, " ", renvoyer);
  boite.setAttribute("data-mosaune-genere", "");
  document.body.prepend(boite);
  verifier.focus();
}

// Page sans réponse pendant une lecture : discret, le focus reste où il est.
function avisPanne(reessayer) {
  document.querySelector(".mosaune-avis")?.remove();
  const boite = document.createElement("div");
  boite.className = "mosaune-avis mosaune-avis-discret";
  boite.setAttribute("role", "alert");
  boite.setAttribute("data-mosaune-genere", "");
  const texte = document.createElement("p");
  texte.textContent = "La page n’a pas pu être ouverte. La lecture continue.";
  boite.append(texte);
  for (const [nom, action, faire] of [["Réessayer", "reessayer", reessayer], ["Fermer", "fermer", () => {}]]) {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = nom;
    b.dataset.mosauneAvis = action;
    b.addEventListener("click", () => {
      boite.remove();
      faire();
    });
    boite.append(b);
  }
  document.body.prepend(boite);
  document.dispatchEvent(new CustomEvent("mosaune:panne"));
}

// Un script inséré tel quel ne s’exécute pas : il faut en créer un nouveau.
function recreer(ancien) {
  const el = document.createElement(ancien.tagName.toLowerCase());
  for (const a of ancien.attributes) el.setAttribute(a.name, a.value);
  el.textContent = ancien.textContent;
  return el;
}
