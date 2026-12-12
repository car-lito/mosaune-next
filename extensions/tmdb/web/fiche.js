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
  el.textContent = "Recherche de la fiche TMDB…";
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
  // L’affiche prend la place de la jaquette de la page, quand elle en a une.
  const affiche = el.querySelector("img[data-mosaune-affiche]");
  const place = document.querySelector("[data-mosaune-fiche-affiche]");
  if (affiche && place) place.replaceChildren(affiche);
}

function tout() {
  for (const el of document.querySelectorAll("[data-mosaune-fiche-film]:not([data-mosaune-fiche-chargee])")) remplir(el);
}

tout();
document.addEventListener("mosaune:page", tout);
