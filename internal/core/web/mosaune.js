// Navigation de Mosaune qui garde en vie, d’une page à l’autre, les éléments
// marqués data-mosaune-persistant (le lecteur vidéo et son bandeau).
//
// Sans élément persistant, liens et formulaires fonctionnent normalement.
// Un formulaire marqué data-mosaune-script est traité par un script de la
// page : la navigation le laisse.
// Avec un élément persistant, les pages de Mosaune sont chargées sur place :
// le corps de la page est remplacé, l’élément persistant reste, et
// l’événement « mosaune:page » est émis sur document.
//
// Positions : le défilement de la page et de ses rangées (celles qui ont un
// identifiant) est gardé dans l’historique du navigateur. Revenir en arrière
// depuis une fiche retrouve la liste où on l’avait laissée. Un lien
// [data-mosaune-retour] (« ← Films ») ramène à la dernière page de la rubrique
// visitée dans cet onglet (celles qui portent [data-mosaune-pages]), à la
// même position.

const PERSISTANT = "[data-mosaune-persistant]";
let numero = 0;

function actif() {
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
  if (enVisite) return;
  const rangees = {};
  for (const r of document.querySelectorAll(".mosaune-rangee[id]")) if (r.scrollLeft > 0) rangees[r.id] = Math.round(r.scrollLeft);
  const y = Math.round(scrollY);
  history.replaceState({ ...history.state, y, rangees }, "");
  if (!document.querySelector("[data-mosaune-pages]")) return;
  try {
    sessionStorage.setItem(CLE_POSITION, JSON.stringify({ url: location.href, y, rangees }));
  } catch {} // stockage refusé : le lien ramène en haut de la liste
}

// Les rangées d’abord ; en hauteur, le navigateur le fait lui-même quand il
// charge une page entière.
function replacer(etat, hauteur) {
  for (const [id, x] of Object.entries(etat?.rangees || {})) {
    const r = document.getElementById(id);
    if (r) r.scrollLeft = x;
  }
  if (hauteur) window.scrollTo(0, etat?.y || 0);
}

document.addEventListener("scroll", () => (minuteriePosition ||= setTimeout(noter, 250)), { capture: true, passive: true });
// Avant de quitter la page : un clic peut suivre le défilement de près.
document.addEventListener("click", noter, { capture: true });

function retours() {
  let derniere;
  try {
    if (document.querySelector("[data-mosaune-pages]")) sessionStorage.setItem(CLE_RETOUR, location.href);
    derniere = sessionStorage.getItem(CLE_RETOUR);
  } catch {
    return; // stockage refusé : le lien garde son adresse
  }
  if (!derniere) return;
  for (const a of document.querySelectorAll("a[data-mosaune-retour]")) if (derniere.startsWith(a.href)) a.href = derniere;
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
// Pendant une lecture, seulement si aucune page entière n’est rechargée, ce
// qui couperait le lecteur ; sinon la liste est ouverte sur place, à la
// position gardée.
document.addEventListener("click", (ev) => {
  if (ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
  const lien = ev.target instanceof Element ? ev.target.closest("a[data-mosaune-retour]") : null;
  if (!lien) return;
  const nav = window.navigation;
  const avant = nav?.entries?.()[(nav.currentEntry?.index ?? 0) - 1];
  if (avant?.url === lien.href && (!actif() || avant.sameDocument)) {
    ev.preventDefault();
    history.back();
    return;
  }
  const position = actif() ? positionDe(lien.href) : null;
  if (!position) return;
  ev.preventDefault();
  visiter(new URL(lien.href), { ajouter: true, etat: position });
});

replacer(history.state, false);
retours();
// Une liste prolongée change d’adresse (interface.js).
document.addEventListener("mosaune:suite", retours);

function interne(url) {
  return url.origin === location.origin && (url.protocol === "http:" || url.protocol === "https:");
}

function memeDocument(url) {
  return url.pathname === location.pathname && url.search === location.search && url.hash !== "";
}

document.addEventListener("click", (ev) => {
  if (!actif() || ev.defaultPrevented || ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
  const lien = ev.target instanceof Element ? ev.target.closest("a[href]") : null;
  if (!lien || lien.hasAttribute("download") || (lien.target && lien.target !== "_self")) return;
  const url = new URL(lien.href, location.href);
  if (!interne(url) || memeDocument(url)) return;
  ev.preventDefault();
  visiter(url, { ajouter: true });
});

document.addEventListener("submit", (ev) => {
  const form = ev.target;
  if (!actif() || ev.defaultPrevented || !(form instanceof HTMLFormElement) || form.hasAttribute("data-mosaune-script")) return;
  const bouton = ev.submitter;
  const cible = (bouton && bouton.getAttribute("formtarget")) || form.target;
  if (cible && cible !== "_self") return;
  const url = new URL((bouton && bouton.getAttribute("formaction")) || form.action, location.href);
  if (!interne(url)) return;
  const methode = ((bouton && bouton.getAttribute("formmethod")) || form.method || "get").toLowerCase();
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
  if (ev.state && ev.state.mosaune) visiter(new URL(location.href), { ajouter: false, etat: ev.state });
});

// Une demande d’action (POST) n’est jamais renvoyée sans un clic : si sa
// réponse se perd, le serveur l’a peut-être déjà traitée.
async function visiter(url, { ajouter, methode = "GET", corps, etat = null }) {
  const moi = ++numero;
  // Retour arrière : l’adresse a déjà changé, pas encore la page.
  if (etat && !ajouter) enVisite = true;
  else noter();
  const action = methode !== "GET";
  let reponse, finale, texte;
  try {
    reponse = await fetch(url, { method: methode, body: corps, credentials: "same-origin", headers: { Accept: "text/html" } });
    if (moi !== numero) return;
    finale = new URL(reponse.url || url.href);
    const type = reponse.headers.get("Content-Type") || "";
    if (!interne(finale) || (!type.startsWith("text/html") && !action)) {
      location.assign(finale);
      return;
    }
    texte = await reponse.text();
    if (moi !== numero) return;
    if (!type.startsWith("text/html")) {
      // Refus ou erreur en texte brut : le montrer sans rien relancer.
      avis(`Réponse du serveur (${reponse.status}) : ${texte.trim().slice(0, 300)}`, url, corps);
      return;
    }
  } catch {
    // Un clic plus récent a pris la main : cette visite est abandonnée.
    if (moi !== numero) return;
    if (action) avis("La réponse n’est pas arrivée : la demande a peut-être été traitée. Vérifiez la page avant de la renvoyer.", url, corps);
    else location.assign(url);
    return;
  }
  // L’adresse change avant l’insertion : les adresses relatives de la
  // nouvelle page se résolvent alors par rapport à elle.
  if (ajouter) {
    if (!(history.state && history.state.mosaune)) history.replaceState({ ...history.state, mosaune: true }, "");
    history.pushState({ mosaune: true }, "", finale);
  } else if (finale.href !== location.href) {
    history.replaceState({ mosaune: true }, "", finale);
  }
  remplacer(new DOMParser().parseFromString(texte, "text/html"));
  enVisite = false;
  replacer(etat, etat !== null);
  retours();
}

function remplacer(doc) {
  document.title = doc.title;
  if (doc.documentElement.lang) document.documentElement.lang = doc.documentElement.lang;

  // Feuilles de style et scripts de la nouvelle page qui manquent encore.
  for (const el of doc.head.querySelectorAll('link[rel="stylesheet"][href], script[src]')) {
    const attribut = el.tagName === "LINK" ? "href" : "src";
    const adresse = new URL(el.getAttribute(attribut), location.href).href;
    const present = [...document.head.querySelectorAll(el.tagName === "LINK" ? 'link[rel="stylesheet"][href]' : "script[src]")].some((x) => x[attribut] === adresse);
    if (!present) document.head.append(recreer(el));
  }

  const gardes = [...document.body.children].filter((el) => el.matches(PERSISTANT));
  for (const n of [...document.body.childNodes]) {
    if (!gardes.includes(n)) n.remove();
  }
  const avant = gardes[0] || null;
  for (const n of [...doc.body.childNodes]) {
    if (n.nodeType === Node.ELEMENT_NODE && n.matches(PERSISTANT)) continue;
    const insere = n.nodeType === Node.ELEMENT_NODE && n.tagName === "SCRIPT" ? recreer(n) : document.adoptNode(n);
    document.body.insertBefore(insere, avant);
    if (insere.nodeType === Node.ELEMENT_NODE) {
      for (const s of insere.querySelectorAll("script")) s.replaceWith(recreer(s));
    }
  }

  window.scrollTo(0, 0);
  const titre = document.querySelector("h1");
  if (titre) {
    titre.tabIndex = -1;
    titre.focus({ preventScroll: true });
  }
  document.dispatchEvent(new CustomEvent("mosaune:page"));
}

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
