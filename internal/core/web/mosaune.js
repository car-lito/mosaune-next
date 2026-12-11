// Navigation de Mosaune qui garde en vie, d’une page à l’autre, les éléments
// marqués data-mosaune-persistant (le lecteur vidéo et son bandeau).
//
// Sans élément persistant, liens et formulaires fonctionnent normalement.
// Avec un élément persistant, les pages de Mosaune sont chargées sur place :
// le corps de la page est remplacé, l’élément persistant reste, et
// l’événement « mosaune:page » est émis sur document.

const PERSISTANT = "[data-mosaune-persistant]";
let numero = 0;

function actif() {
  return document.querySelector(PERSISTANT) !== null;
}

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
  if (!actif() || ev.defaultPrevented || !(form instanceof HTMLFormElement)) return;
  const bouton = ev.submitter;
  const cible = (bouton && bouton.getAttribute("formtarget")) || form.target;
  if (cible && cible !== "_self") return;
  const url = new URL((bouton && bouton.getAttribute("formaction")) || form.action, location.href);
  if (!interne(url)) return;
  const methode = ((bouton && bouton.getAttribute("formmethod")) || form.method || "get").toLowerCase();
  const donnees = new URLSearchParams(new FormData(form, bouton || undefined));
  ev.preventDefault();
  if (methode === "post") {
    visiter(url, { ajouter: true, methode: "POST", corps: donnees, repli: () => form.submit() });
  } else {
    url.search = donnees.toString();
    visiter(url, { ajouter: true });
  }
});

window.addEventListener("popstate", (ev) => {
  if (ev.state && ev.state.mosaune) visiter(new URL(location.href), { ajouter: false });
});

async function visiter(url, { ajouter, methode = "GET", corps, repli }) {
  const moi = ++numero;
  let reponse;
  try {
    reponse = await fetch(url, { method: methode, body: corps, credentials: "same-origin", headers: { Accept: "text/html" } });
  } catch {
    if (repli) repli();
    else location.assign(url);
    return;
  }
  if (moi !== numero) return;
  const type = reponse.headers.get("Content-Type") || "";
  const finale = new URL(reponse.url || url.href);
  if (!type.startsWith("text/html") || !interne(finale)) {
    location.assign(finale);
    return;
  }
  const texte = await reponse.text();
  if (moi !== numero) return;
  // L’adresse change avant l’insertion : les adresses relatives de la
  // nouvelle page se résolvent alors par rapport à elle.
  if (ajouter) {
    if (!(history.state && history.state.mosaune)) history.replaceState({ mosaune: true }, "");
    history.pushState({ mosaune: true }, "", finale);
  } else if (finale.href !== location.href) {
    history.replaceState({ mosaune: true }, "", finale);
  }
  remplacer(new DOMParser().parseFromString(texte, "text/html"));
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

// Un script inséré tel quel ne s’exécute pas : il faut en créer un nouveau.
function recreer(ancien) {
  const el = document.createElement(ancien.tagName.toLowerCase());
  for (const a of ancien.attributes) el.setAttribute(a.name, a.value);
  el.textContent = ancien.textContent;
  return el;
}
