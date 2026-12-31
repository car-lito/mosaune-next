// Accorde une partie de la page affichée avec celle que le serveur vient
// d’envoyer, sans la reconstruire : ce qui n’a pas changé reste le même
// élément, avec son image, son focus et ses écouteurs. Seules les différences
// sont appliquées.
//
// Deux éléments se correspondent par leur identifiant ; dans une liste, par
// l’adresse de leur premier lien ; sinon par leur balise et leur classe, dans
// l’ordre. Attributs particuliers :
// - data-mosaune-genere : ajouté par un script, absent du serveur : gardé ;
// - data-mosaune-garder : contenu et attributs laissés tels quels ;
// - data-mosaune-suite : toujours remplacé (interface.js) ;
// - form[data-mosaune-brouillon] : de même ; sa saisie y revient
//   (brouillon.js) ;
// Un onglet garde son état (interface.js), un champ de fichier son fichier.
// Un <details> ouvert le reste. Après l’accord, un <select> reçoit
// l’événement « mosaune:accorde ».

// Posés par les scripts, le serveur ne les envoie pas toujours.
const LAISSES = new Set(["id", "tabindex", "aria-hidden", "aria-busy", "open", "style", "data-mosaune-equipee", "data-mosaune-onglets"]);

const ONGLET = new Set(["role", "hidden", "aria-labelledby"]);

const genere = (n) => n.nodeType === Node.ELEMENT_NODE && n.hasAttribute("data-mosaune-genere");

function cle(n) {
  if (n.nodeType !== Node.ELEMENT_NODE) return `#${n.nodeType}`;
  if (n.dataset?.mosauneSuite !== undefined || (n.tagName === "FORM" && n.dataset.mosauneBrouillon !== undefined)) return n; // jamais la même
  if (n.id) return `${n.tagName}#${n.id}`;
  if (n.tagName === "LI") {
    const lien = n.querySelector("a[href]");
    if (lien) return `LI>${lien.id || lien.getAttribute("href")}`;
  }
  if (n.tagName === "OPTION") return `OPTION=${n.value}`;
  if (n.tagName === "IMG") return `IMG=${n.getAttribute("src")}`;
  if (n.name) return `${n.tagName}@${n.name}`;
  return `${n.tagName}.${n.classList?.[0] || ""}`;
}

function retirer(n) {
  if (n.nodeType === Node.ELEMENT_NODE) {
    // Une liste ouverte par un bouton retiré peut être ailleurs dans la page.
    for (const b of n.querySelectorAll("[data-mosaune-genere][aria-controls]")) {
      const liste = document.getElementById(b.getAttribute("aria-controls"));
      if (liste && genere(liste)) liste.remove();
    }
  }
  n.remove();
}

export function accorder(ancien, neuf) {
  if (ancien.hasAttribute("data-mosaune-garder")) return;
  for (const { name, value } of neuf.attributes) if (ancien.getAttribute(name) !== value) ancien.setAttribute(name, value);
  const onglet = ancien.getAttribute("role") === "tabpanel" && !neuf.hasAttribute("role");
  for (const { name } of [...ancien.attributes]) if (!neuf.hasAttribute(name) && !LAISSES.has(name) && !(onglet && ONGLET.has(name))) ancien.removeAttribute(name);
  enfants(ancien, neuf);
  if (ancien instanceof HTMLSelectElement) {
    const choix = [...ancien.options].findIndex((o) => o.hasAttribute("selected"));
    if (ancien.selectedIndex !== Math.max(choix, 0)) ancien.selectedIndex = Math.max(choix, 0);
    ancien.dispatchEvent(new CustomEvent("mosaune:accorde"));
  } else if (ancien instanceof HTMLInputElement) {
    if (ancien.type === "checkbox" || ancien.type === "radio") ancien.checked = neuf.hasAttribute("checked");
    else if (ancien.type !== "file" && ancien !== document.activeElement) ancien.value = neuf.getAttribute("value") || "";
  }
}

function enfants(ancien, neuf) {
  const connus = new Map();
  for (const n of ancien.childNodes) {
    if (genere(n)) continue;
    const k = cle(n);
    if (!connus.has(k)) connus.set(k, []);
    connus.get(k).push(n);
  }
  const suite = [];
  for (const n of [...neuf.childNodes]) {
    const deja = connus.get(cle(n))?.shift();
    if (!deja) {
      suite.push(document.adoptNode(n));
    } else {
      if (n.nodeType === Node.ELEMENT_NODE) accorder(deja, n);
      else if (deja.nodeValue !== n.nodeValue) deja.nodeValue = n.nodeValue;
      suite.push(deja);
    }
  }
  for (const reste of connus.values()) for (const n of reste) retirer(n);
  // Seuls les éléments déplacés ou nouveaux sont insérés.
  const suivant = (n) => {
    while (n && genere(n)) n = n.nextSibling;
    return n;
  };
  let ici = suivant(ancien.firstChild);
  for (const n of suite) {
    if (n === ici) ici = suivant(ici.nextSibling);
    else ancien.insertBefore(n, ici);
  }
}
