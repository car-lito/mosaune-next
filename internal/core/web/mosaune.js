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
// - « mosaune:page » est émis sur document quand le contenu est en place, avant
//   d’être montré.
//
// Positions : le défilement de la page et de ses rangées (celles qui ont un
// identifiant) est gardé dans l’historique du navigateur. Revenir en arrière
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

let numero = 0;
let enCours = null; // demande interrompue par la suivante
let affichee = location.href; // adresse de la page montrée

const attendre = (ms) => new Promise((fin) => setTimeout(fin, ms));
// Le contenu montré, jamais celui qui se prépare hors de la vue.
const contenu = () => document.querySelector("main.mosaune-contenu:not([data-mosaune-arrive])");
const arrivants = () => document.querySelectorAll("main[data-mosaune-arrive]");

function lecture() {
  return document.querySelector(PERSISTANT) !== null;
}

// ——— Positions ———

const CLE_RETOUR = "mosaune-retour"; // adresse de la dernière page de la rubrique
const CLE_POSITION = "mosaune-retour-position"; // et sa position
let enVisite = false; // la page affichée n’est plus celle de l’adresse
let minuteriePosition = 0;

function noter() {
  clearTimeout(minuteriePosition);
  minuteriePosition = 0;
  if (enVisite || contenu()?.hasAttribute("data-mosaune-preparation")) return;
  const rangees = {};
  for (const r of document.querySelectorAll(".mosaune-rangee[id]")) if (r.scrollLeft > 0) rangees[r.id] = Math.round(r.scrollLeft);
  const y = Math.round(scrollY);
  history.replaceState({ ...history.state, mosaune: true, y, rangees }, "");
  if (!document.querySelector("[data-mosaune-pages]")) return;
  try {
    sessionStorage.setItem(CLE_POSITION, JSON.stringify({ url: location.href, y, rangees }));
  } catch {} // stockage refusé : le lien ramène en haut de la liste
}

function replacerRangees(etat) {
  for (const [id, x] of Object.entries(etat?.rangees || {})) {
    const r = document.getElementById(id);
    if (r) r.scrollLeft = x;
  }
}

document.addEventListener("scroll", () => (minuteriePosition ||= setTimeout(noter, 250)), { capture: true, passive: true });
// Avant de quitter la page : un clic peut suivre le défilement de près.
document.addEventListener("click", noter, { capture: true });
// Page entière rechargée plus tard : le navigateur la replace lui-même.
window.addEventListener("pagehide", () => (history.scrollRestoration = "auto"));

// main : le contenu qui correspond à l’adresse, montré ou sur le point de l’être.
function retours(main = contenu()) {
  let derniere;
  try {
    if (main?.querySelector("[data-mosaune-pages]")) sessionStorage.setItem(CLE_RETOUR, location.href);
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
    return p?.url === url ? { y: p.y, rangees: p.rangees } : null;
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
  const donnees = new URLSearchParams(new FormData(form, bouton || undefined));
  ev.preventDefault();
  if (methode === "post") {
    visiter(url, { ajouter: true, methode: "POST", corps: donnees });
  } else {
    url.search = donnees.toString();
    visiter(url, { ajouter: true });
  }
});

window.addEventListener("popstate", (ev) => {
  if (sansAncre(location.href) === sansAncre(affichee)) {
    // Même page (ancre), ou retour à la page encore montrée : la visite en
    // cours est abandonnée.
    numero++;
    enCours?.abort();
    lente(false);
    enVisite = false;
    affichee = location.href;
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
  // Retour arrière : l’adresse a déjà changé, pas encore la page.
  if (etat && !ajouter) enVisite = true;
  else noter();
  const action = methode !== "GET";
  enCours?.abort();
  const controle = new AbortController();
  enCours = action ? null : controle; // une action envoyée va à son terme
  lente(true);
  let finale, texte;
  try {
    const reponse = await fetch(url, { method: methode, body: corps, credentials: "same-origin", headers: { Accept: "text/html" }, signal: controle.signal });
    if (moi !== numero) return;
    finale = new URL(reponse.url || url.href);
    if (!finale.hash) finale.hash = url.hash;
    const type = reponse.headers.get("Content-Type") || "";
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
      return;
    }
  } catch {
    // Un clic plus récent a pris la main : cette visite est abandonnée.
    if (moi !== numero) return;
    lente(false);
    if (action) avis("La réponse n’est pas arrivée : la demande a peut-être été traitée. Vérifiez la page avant de la renvoyer.", url, corps);
    else location.assign(url);
    return;
  }
  const doc = new DOMParser().parseFromString(texte, "text/html");
  // Mosaune a été mis à jour depuis : ses scripts et son thème sont à relire.
  // Pendant une lecture, rien n’est coupé ; ce sera pour une autre visite.
  const version = doc.documentElement.dataset.mosauneVersion;
  if (version && version !== document.documentElement.dataset.mosauneVersion && !lecture()) {
    if (finale.href === location.href) location.reload();
    else location.assign(finale);
    return;
  }
  const neuf = contenuDe(doc);
  const vue = neuf.dataset.mosauneVue;
  const memeVue = vue && vue === contenu()?.dataset.mosauneVue;
  if (memeVue) {
    await imagesAVenir(neuf, finale);
    if (moi !== numero) return;
  }
  lente(false);
  // L’adresse change avant l’insertion : les adresses relatives de la
  // nouvelle page se résolvent alors par rapport à elle.
  history.scrollRestoration = "manual";
  if (ajouter && finale.href !== location.href) history.pushState({ mosaune: true }, "", finale);
  else if (ajouter || finale.href !== location.href) history.replaceState({ ...(ajouter ? null : history.state), mosaune: true }, "", finale);
  affichee = location.href;
  coquille(doc);
  if (memeVue) {
    accorderVue(neuf, etat);
    return;
  }
  await installer(neuf, etat);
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

// Titre, feuilles, scripts, barre latérale et panneau de recherche.
function coquille(doc) {
  document.title = doc.title;
  if (doc.documentElement.lang) document.documentElement.lang = doc.documentElement.lang;
  for (const el of doc.head.querySelectorAll('link[rel="stylesheet"][href], script[src]')) {
    const attribut = el.tagName === "LINK" ? "href" : "src";
    const adresse = new URL(el.getAttribute(attribut), location.href).href;
    const present = [...document.head.querySelectorAll(el.tagName === "LINK" ? 'link[rel="stylesheet"][href]' : "script[src]")].some((x) => x[attribut] === adresse);
    if (!present) document.head.append(recreer(el));
  }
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
  for (const m of arrivants()) m.remove();
  main.inert = false;
  scripts(neuf);
  accorder(main, neuf);
  document.querySelector(".mosaune-avis")?.remove();
  enVisite = false;
  if (etat) {
    replacerRangees(etat);
    window.scrollTo(0, etat.y || 0);
  }
  if (focus && focus !== document.body && !focus.isConnected) titreActif(main);
  retours();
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
// reste affichée, inerte, le temps que l’autre soit prête.
async function installer(neuf, etat) {
  enVisite = true;
  const ancien = contenu();
  const place = ancien.getBoundingClientRect();
  for (const m of arrivants()) m.remove(); // une visite dépassée
  scripts(neuf);
  neuf = document.adoptNode(neuf);
  const attend = neuf.hasAttribute("data-mosaune-preparation");
  neuf.dataset.mosauneArrive = "";
  neuf.style.left = `${place.left}px`;
  neuf.style.width = `${place.width}px`;
  ancien.inert = true;
  ancien.before(neuf); // d’abord dans la page : ses identifiants priment
  retours(neuf);
  document.dispatchEvent(new CustomEvent("mosaune:page"));
  replacerRangees(etat);
  const pret = attend ? prete(neuf, etat) : null;
  // Prête presque aussitôt : elle prend la place de l’autre sans écran ni fondu.
  const attendue = attend && !(await Promise.race([pret.then(() => true), attendre(SURSIS)]));
  if (!attend) await chargees(imagesVisibles(neuf, etat?.y || 0), ATTENTE_IMAGES);
  if (!neuf.isConnected) return; // une autre page l’a remplacée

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
  document.querySelector(".mosaune-avis")?.remove();
  enVisite = false;
  if (attend && !attendue) {
    neuf.removeAttribute("data-mosaune-preparation");
    neuf.removeAttribute("aria-busy");
    replacerRangees(etat);
  }
  if (attendue) {
    window.scrollTo(0, 0);
    await pret;
    if (!neuf.isConnected) return;
    reveler(neuf, etat);
    titreActif(neuf);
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
  if (main?.hasAttribute("data-mosaune-preparation")) {
    prete(main, etat).then(() => main.isConnected && main.hasAttribute("data-mosaune-preparation") && reveler(main, etat));
  } else {
    replacerRangees(etat);
    if (etat && history.scrollRestoration === "manual") window.scrollTo(0, etat.y || 0);
  }
  history.replaceState({ ...etat, mosaune: true }, "");
}
retours();
// Une liste prolongée, une notification lue : l’adresse a changé.
document.addEventListener("mosaune:adresse", () => {
  affichee = location.href;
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

// Un script inséré tel quel ne s’exécute pas : il faut en créer un nouveau.
function recreer(ancien) {
  const el = document.createElement(ancien.tagName.toLowerCase());
  for (const a of ancien.attributes) el.setAttribute(a.name, a.value);
  el.textContent = ancien.textContent;
  return el;
}
