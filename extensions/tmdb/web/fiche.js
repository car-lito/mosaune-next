// Fiche TMDB dans la page d’un film. Chaque élément
// [data-mosaune-fiche-film] (attributs data-titre et data-annee) reçoit la
// fiche trouvée, ou un message. La page locale reste utilisable sans elle.
//
// Le module ne s’exécute qu’une fois par document : les pages chargées sur
// place par /noyau/mosaune.js sont traitées à l’événement « mosaune:page ».

const base = new URL(".", import.meta.url);

async function remplir(el) {
  el.dataset.mosauneFicheChargee = "";
  el.setAttribute("aria-busy", "true");
  const attente = document.createElement("p");
  attente.className = "mosaune-discret";
  attente.textContent = "Recherche de la fiche TMDB…";
  el.replaceChildren(attente);
  const adresse = new URL("films/fiche", base);
  adresse.searchParams.set("titre", el.dataset.titre || "");
  if (el.dataset.annee && el.dataset.annee !== "0") adresse.searchParams.set("annee", el.dataset.annee);
  let texte;
  try {
    const reponse = await fetch(adresse, { credentials: "same-origin", headers: { Accept: "text/html" } });
    if (!(reponse.headers.get("Content-Type") || "").startsWith("text/html")) throw new Error("type");
    texte = await reponse.text();
  } catch {
    texte = null;
  }
  // La page a pu changer pendant la recherche.
  if (!el.isConnected) return;
  el.removeAttribute("aria-busy");
  if (texte === null) {
    el.textContent = "La fiche TMDB n’a pas pu être chargée.";
    return;
  }
  // Le fragment vient de Mosaune, déjà échappé ; DOMParser n’exécute rien.
  const doc = new DOMParser().parseFromString(texte, "text/html");
  el.replaceChildren(...[...doc.body.childNodes].map((n) => document.adoptNode(n)));
  // Les éléments data-mosaune-place donnent leur contenu aux emplacements de
  // la page (affiche, titre…). Sans emplacement, ils sont simplement retirés.
  for (const morceau of el.querySelectorAll("[data-mosaune-place]")) {
    const nom = morceau.dataset.mosaunePlace;
    const place = PLACES.has(nom) ? document.querySelector(`[data-mosaune-fiche-${nom}]`) : null;
    if (place) place.replaceChildren(...morceau.childNodes);
    morceau.remove();
  }
}

const PLACES = new Set(["fond", "affiche", "titre", "sous-titre", "meta"]);

function tout() {
  for (const el of document.querySelectorAll("[data-mosaune-fiche-film]:not([data-mosaune-fiche-chargee])")) remplir(el);
}

tout();
document.addEventListener("mosaune:page", tout);
