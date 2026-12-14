// Panneau de recherche de Mosaune (#mosaune-recherche, posé par la
// coquille). Il s'ouvre avec le bouton « Rechercher » de la barre, la touche
// « / » ou Ctrl+K. Les résultats arrivent pendant la frappe : la
// bibliothèque, puis chaque source en ligne. Flèches haut et bas pour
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
  let donnees;
  try {
    const r = await fetch(adresse(form), { signal: controle.signal, credentials: "same-origin", headers: { Accept: "application/json" } });
    if (!r.ok) throw new Error(String(r.status));
    donnees = await r.json();
  } catch (e) {
    if (moi !== numero || controle.signal.aborted || !p.isConnected) return;
    enCours = null;
    liste.removeAttribute("aria-busy");
    rafraichir(liste);
    liste.replaceChildren(ligne("mosaune-recherche-vide", "La recherche n’a pas abouti."));
    return;
  }
  if (moi !== numero || !p.isConnected) return;
  enCours = null;
  liste.removeAttribute("aria-busy");
  rafraichir(liste);
  afficher(p, liste, donnees);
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
  titre.textContent = r.title;
  const details = document.createElement("span");
  details.className = "mosaune-resultat-details";
  details.textContent = [r.year || "", r.kindTitle || ""].filter(Boolean).join(" · ");
  texte.append(titre, details);
  a.append(vignette, texte);
  if (r.inLibrary !== undefined) {
    const etat = document.createElement("span");
    etat.className = "mosaune-resultat-etat";
    if (r.inLibrary) {
      etat.dataset.icone = "present";
      etat.textContent = "Dans la bibliothèque";
      a.dataset.present = "";
    } else {
      etat.textContent = "Pas dans la bibliothèque";
    }
    a.append(etat);
  }
  return a;
}

function groupe(nom, total, items, probleme, source) {
  const g = document.createElement("div");
  g.className = "mosaune-resultats-groupe";
  g.setAttribute("role", "group");
  const t = document.createElement("p");
  t.className = "mosaune-resultats-titre";
  t.textContent = nom;
  if (total > items.length) {
    const n = document.createElement("span");
    n.textContent = ` ${total}`;
    n.className = "mosaune-discret";
    t.append(n);
  }
  g.setAttribute("aria-label", nom);
  g.append(t);
  if (probleme) g.append(ligne("mosaune-recherche-vide", `Recherche impossible : ${probleme}`));
  else if (items.length === 0) g.append(ligne("mosaune-recherche-vide", "Aucun résultat."));
  for (const r of items) {
    // Une source ne dit « dans la bibliothèque » que pour ses propres
    // résultats : ceux de la bibliothèque n'en ont pas besoin.
    if (!source) delete r.inLibrary;
    else r.inLibrary = Boolean(r.inLibrary);
    g.append(option(r));
  }
  return g;
}

function afficher(p, liste, d) {
  const enfants = [];
  // Les valeurs ignorées par le serveur (année invalide…) sont dites.
  for (const n of d.notes || []) {
    const note = ligne("mosaune-recherche-vide mosaune-recherche-note", n);
    note.setAttribute("role", "status");
    enfants.push(note);
  }
  if (d.library) enfants.push(groupe("Bibliothèque", d.library.total, d.library.items || [], "", false));
  for (const s of d.sources || []) enfants.push(groupe(`Sur ${s.name}`, s.total, s.items || [], s.problem, true));
  if (enfants.length === 0) enfants.push(ligne("mosaune-recherche-vide", "Aucun endroit où chercher : cochez au moins une case du filtre."));
  const tout = document.createElement("a");
  tout.className = "mosaune-resultats-tout";
  tout.href = d.all;
  tout.textContent = "Voir tous les résultats";
  enfants.push(tout);
  liste.replaceChildren(...enfants);
  const c = champ(p);
  c.setAttribute("aria-expanded", "true");
  c.removeAttribute("aria-activedescendant");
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
