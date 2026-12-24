// Panneau de recherche de Mosaune (#mosaune-recherche, posé par la
// coquille). Il s'ouvre avec le bouton « Rechercher » de la barre, la touche
// « / » ou Ctrl+K. Les résultats arrivent pendant la frappe, en une liste :
// la bibliothèque, puis les sources en ligne. Flèches haut et bas pour
// choisir, Entrée pour ouvrir ; Entrée sans choix ouvre la page de
// recherche complète. Le bouton de filtre choisit où chercher.
//
// Sans script, le bouton ouvre quand même le panneau et Entrée mène à la
// page de recherche.

const ATTENTE = 220; // ms après la dernière touche
let numero = 0;
let minuterie = 0;
let enCours = null;

function panneau() {
  return document.getElementById("mosaune-recherche");
}

function champ(p) {
  return p.querySelector('input[name="q"]');
}

function ouvrir() {
  const p = panneau();
  if (!p) return;
  if (!p.matches(":popover-open")) p.showPopover();
  const c = champ(p);
  c.focus();
  c.select();
}

document.addEventListener("keydown", (ev) => {
  const cible = ev.target;
  const saisie = cible instanceof Element && cible.closest("input, textarea, select, [contenteditable]");
  if ((ev.key === "k" || ev.key === "K") && (ev.ctrlKey || ev.metaKey) && !ev.altKey) {
    ev.preventDefault();
    ouvrir();
  } else if (ev.key === "/" && !saisie && !ev.ctrlKey && !ev.metaKey && !ev.altKey) {
    ev.preventDefault();
    ouvrir();
  }
});

// Ouvert par le bouton : le curseur va dans le champ.
document.addEventListener(
  "toggle",
  (ev) => {
    if (ev.target === panneau() && ev.newState === "open") {
      const c = champ(ev.target);
      c.focus();
      c.select();
      if (c.value.trim()) chercher(ev.target, true);
    }
  },
  true,
);

function adresse(form) {
  const url = new URL("/api/recherche", location.href);
  url.search = new URLSearchParams(new FormData(form)).toString();
  return url;
}

// Une nouvelle saisie rend aussitôt la recherche précédente caduque, avant
// même le départ de la suivante : sa réponse, réussie ou non, est ignorée,
// et ses résultats encore affichés deviennent inertes jusqu'à l'arrivée des
// nouveaux : ni clic, ni clavier, ni « Voir tous les résultats » ne mènent
// plus aux anciennes adresses. Entrée dans le champ cherche le texte actuel.
function perimer(liste) {
  liste.dataset.perimee = "";
  liste.inert = true;
  liste.setAttribute("aria-busy", "true");
}

function rafraichir(liste) {
  delete liste.dataset.perimee;
  liste.inert = false;
}

function invalider(p) {
  numero++;
  enCours?.abort();
  enCours = null;
  const liste = p.querySelector(".mosaune-recherche-resultats");
  if (liste.childElementCount) {
    perimer(liste);
  }
  activer(p, null);
}

function planifier(p, tout_de_suite) {
  clearTimeout(minuterie);
  invalider(p);
  minuterie = setTimeout(() => chercher(p), tout_de_suite ? 0 : ATTENTE);
}

async function chercher(p) {
  const form = p.querySelector("form");
  const liste = p.querySelector(".mosaune-recherche-resultats");
  const c = champ(p);
  clearTimeout(minuterie);
  invalider(p);
  const moi = numero;
  if (!c.value.trim()) {
    vider(p, liste);
    return;
  }
  const controle = new AbortController();
  enCours = controle;
  liste.setAttribute("aria-busy", "true");
  // D'abord la bibliothèque, aussitôt ; puis, si des sources en ligne sont
  // cochées, la liste entière. La bibliothèque reste utilisable pendant que
  // la source répond, et si elle ne répond pas.
  let donnees;
  try {
    donnees = await demander(form, controle, "bibliotheque");
  } catch (e) {
    if (moi !== numero || controle.signal.aborted || !p.isConnected) return;
    enCours = null;
    liste.removeAttribute("aria-busy");
    rafraichir(liste);
    liste.replaceChildren(ligne("mosaune-recherche-vide", "La recherche n’a pas abouti."));
    return;
  }
  if (moi !== numero || !p.isConnected) return;
  liste.removeAttribute("aria-busy");
  rafraichir(liste);
  afficher(p, liste, donnees);
  if (!donnees.later) {
    enCours = null;
    return;
  }
  let complet;
  try {
    complet = await demander(form, controle);
  } catch (e) {
    if (moi !== numero || controle.signal.aborted || !p.isConnected) return;
    enCours = null;
    liste.querySelector(".mosaune-recherche-suite")?.replaceWith(ligne("mosaune-recherche-vide", "La recherche en ligne n’a pas abouti."));
    return;
  }
  if (moi !== numero || !p.isConnected) return;
  enCours = null;
  completer(p, liste, complet);
}

// La réponse complète d'une recherche dont la bibliothèque est affichée :
// les liens déjà là restent les mêmes éléments, à la même place (un clic
// commencé avant la réponse et relâché après les ouvre encore), et la suite
// s'ajoute dessous. Les erreurs des sources prennent la place de l'attente,
// sous la liste. Si le serveur ne rend plus les mêmes lignes en tête (index
// changé entre les deux demandes), la liste est refaite.
function completer(p, liste, d) {
  const suite = liste.querySelector(".mosaune-recherche-suite");
  const deja = [...liste.querySelectorAll(".mosaune-resultat")];
  const items = d.items || [];
  if (!suite || deja.some((a, i) => items[i]?.href !== a.getAttribute("href"))) {
    afficher(p, liste, d);
    return;
  }
  let g = liste.querySelector(".mosaune-resultats-liste");
  if (!g && items.length > deja.length) {
    g = document.createElement("div");
    g.className = "mosaune-resultats-liste";
    suite.before(g);
  }
  for (const r of items.slice(deja.length)) g.append(option(r));
  const fin = problemes(d);
  if (!items.length) fin.push(ligne("mosaune-recherche-vide", "Aucun résultat."));
  suite.replaceWith(...fin);
  const tout = liste.querySelector(".mosaune-resultats-tout");
  if (tout && d.all) tout.href = d.all;
}

function problemes(d) {
  return (d.problems || []).map((pb) => ligne("mosaune-recherche-vide", `${pb.source} : recherche impossible (${pb.problem}).`));
}

async function demander(form, controle, etape) {
  const url = adresse(form);
  if (etape) url.searchParams.set("etape", etape);
  const r = await fetch(url, { signal: controle.signal, credentials: "same-origin", headers: { Accept: "application/json" } });
  if (!r.ok) throw new Error(String(r.status));
  return r.json();
}

function vider(p, liste) {
  liste.replaceChildren();
  liste.removeAttribute("aria-busy");
  rafraichir(liste);
  champ(p).setAttribute("aria-expanded", "false");
  champ(p).removeAttribute("aria-activedescendant");
}

function ligne(classe, texte) {
  const el = document.createElement("p");
  el.className = classe;
  el.textContent = texte;
  return el;
}

let suivant = 0;

function option(r) {
  const a = document.createElement("a");
  a.className = "mosaune-resultat";
  a.href = r.href;
  a.id = `mosaune-resultat-${++suivant}`;
  a.setAttribute("role", "option");
  a.tabIndex = -1;
  if (r.external) {
    a.target = "_blank";
    a.rel = "noopener noreferrer";
  }
  const vignette = document.createElement("span");
  vignette.className = "mosaune-resultat-vignette mosaune-jaquette";
  vignette.dataset.teinte = String(r.tint ?? 0);
  if (r.image) {
    const img = document.createElement("img");
    img.src = r.image;
    img.alt = "";
    img.loading = "lazy";
    vignette.append(img);
  }
  const texte = document.createElement("span");
  texte.className = "mosaune-resultat-texte";
  const titre = document.createElement("span");
  titre.className = "mosaune-resultat-titre";
  const nom = document.createElement("span");
  nom.className = "mosaune-resultat-nom";
  nom.textContent = r.title;
  titre.append(nom);
  // Un film de la bibliothèque porte une petite coche près du titre.
  if (r.inLibrary) {
    const coche = document.createElement("span");
    coche.className = "mosaune-present";
    coche.dataset.icone = "present";
    coche.setAttribute("role", "img");
    coche.setAttribute("aria-label", "Dans la bibliothèque");
    coche.title = "Dans la bibliothèque";
    titre.append(coche);
    a.dataset.present = "";
  }
  const details = document.createElement("span");
  details.className = "mosaune-resultat-details";
  details.textContent = [r.year || "", r.kindTitle || "", r.source || ""].filter(Boolean).join(" · ");
  texte.append(titre, details);
  a.append(vignette, texte);
  return a;
}

// Une seule liste : la bibliothèque d'abord, puis les résultats des sources
// qui n'y sont pas. Le serveur a déjà fondu un résultat d'une source dans le
// film de la bibliothèque qui lui correspond. Une source en panne est dite
// sous la liste : son message ne déplace pas les résultats. Si la liste est
// refaite (completer), le choix fait au clavier est gardé.
function afficher(p, liste, d) {
  const choisi = liste.querySelector('.mosaune-resultat[aria-selected="true"]')?.getAttribute("href");
  const enfants = [];
  // Les valeurs ignorées par le serveur (année invalide…) sont dites.
  for (const n of d.notes || []) {
    const note = ligne("mosaune-recherche-vide mosaune-recherche-note", n);
    note.setAttribute("role", "status");
    enfants.push(note);
  }
  const items = d.items || [];
  if (items.length) {
    const g = document.createElement("div");
    g.className = "mosaune-resultats-liste";
    for (const r of items) g.append(option(r));
    enfants.push(g);
  }
  enfants.push(...problemes(d));
  if (d.later) {
    // Les sources en ligne restent à venir : l'indicateur d'attente du noyau.
    const suite = document.createElement("p");
    suite.className = "mosaune-recherche-vide mosaune-recherche-suite";
    const attente = document.createElement("span");
    attente.className = "mosaune-attente";
    attente.dataset.mosauneAttente = "";
    attente.setAttribute("role", "status");
    const texte = document.createElement("span");
    texte.className = "mosaune-invisible";
    texte.textContent = "Recherche en ligne…";
    attente.append(texte);
    suite.append(attente);
    enfants.push(suite);
  } else if (!items.length) {
    const vide = d.nowhere ? "Aucun endroit où chercher : cochez au moins une case du filtre." : "Aucun résultat.";
    enfants.push(ligne("mosaune-recherche-vide", vide));
  }
  const tout = document.createElement("a");
  tout.className = "mosaune-resultats-tout";
  tout.href = d.all;
  tout.textContent = "Voir tous les résultats";
  enfants.push(tout);
  liste.replaceChildren(...enfants);
  const c = champ(p);
  c.setAttribute("aria-expanded", "true");
  c.removeAttribute("aria-activedescendant");
  if (choisi) {
    const meme = [...liste.querySelectorAll(".mosaune-resultat")].find((o) => o.getAttribute("href") === choisi);
    if (meme) activer(p, meme);
  }
}

// Les choix du clavier : aucun tant que les résultats affichés sont périmés.
function options(p) {
  if (p.querySelector(".mosaune-recherche-resultats[data-perimee]")) return [];
  return [...p.querySelectorAll(".mosaune-resultat")];
}

function activer(p, el) {
  const c = champ(p);
  for (const o of p.querySelectorAll(".mosaune-resultat")) o.removeAttribute("aria-selected");
  if (el) {
    el.setAttribute("aria-selected", "true");
    c.setAttribute("aria-activedescendant", el.id);
    el.scrollIntoView({ block: "nearest" });
  } else {
    c.removeAttribute("aria-activedescendant");
  }
}

// Autre page : le panneau, resté en place, repart de sa portée, sans les
// résultats de la recherche précédente.
panneau()?.addEventListener("mosaune:accorde", (ev) => {
  if (ev.target !== ev.currentTarget) return;
  clearTimeout(minuterie);
  invalider(ev.target);
  vider(ev.target, ev.target.querySelector(".mosaune-recherche-resultats"));
});

// La page de recherche s’ouvre sur place : le panneau se ferme.
document.addEventListener("submit", (ev) => {
  if (ev.target.closest?.("#mosaune-recherche")) panneau().hidePopover();
});

document.addEventListener("input", (ev) => {
  const p = ev.target instanceof Element ? ev.target.closest("#mosaune-recherche") : null;
  if (p) planifier(p, ev.target.type === "checkbox");
});

document.addEventListener("keydown", (ev) => {
  const p = ev.target instanceof Element ? ev.target.closest("#mosaune-recherche") : null;
  if (!p || ev.target !== champ(p)) return;
  const liste = options(p);
  const actif = liste.find((o) => o.getAttribute("aria-selected") === "true") || null;
  const i = liste.indexOf(actif);
  if (ev.key === "ArrowDown" || ev.key === "ArrowUp") {
    if (liste.length === 0) return;
    ev.preventDefault();
    const pas = ev.key === "ArrowDown" ? 1 : -1;
    const j = i < 0 ? (pas > 0 ? 0 : liste.length - 1) : (i + pas + liste.length) % liste.length;
    activer(p, liste[j]);
  } else if (ev.key === "Enter" && actif) {
    ev.preventDefault();
    actif.click();
  }
});

// Un lien suivi ferme le panneau (la page change, ou un onglet s'ouvre).
document.addEventListener("click", (ev) => {
  const lien = ev.target instanceof Element ? ev.target.closest("#mosaune-recherche a[href]") : null;
  if (lien) panneau()?.hidePopover();
});
