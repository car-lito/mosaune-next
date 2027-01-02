// File de lecture : une liste, une place. Rien ici ne connaît la page ni la
// vidéo. Chargé au premier clic sur un élément data-mosaune-file.
//
// L’extension qui possède les vidéos donne la liste une fois, en JSON
// (extension.WriteQueue) :
//   { titre, elements: [{ src, type, titre, image }] }
// dans l’ordre de lecture. Adresses de ce serveur seulement.

const MAX = 1000; // extension.MaxQueue

// Une erreur dont le texte est fait pour l’utilisateur.
export class Refus extends Error {}

function interne(adresse, base) {
  if (typeof adresse !== "string" || !adresse) return "";
  try {
    const u = new URL(adresse, base);
    return u.origin === location.origin ? u.href : "";
  } catch {
    return "";
  }
}

export class File {
  constructor(adresse, { titre, elements }) {
    if (!Array.isArray(elements) || elements.length > MAX) throw new Refus("Cette file de lecture n’est pas lisible.");
    if (!elements.length) throw new Refus("Rien à lire ici : aucune vidéo n’est disponible.");
    this.adresse = adresse;
    this.titre = typeof titre === "string" ? titre : "";
    this.elements = elements.map((e) => {
      const src = interne(e?.src, adresse);
      if (!src) throw new Refus("Cette file de lecture n’est pas lisible.");
      return { adresse: src, type: String(e.type || ""), titre: String(e.titre || "Vidéo"), image: interne(e.image, adresse) };
    });
    this.place = 0;
  }

  get element() {
    return this.elements[this.place];
  }

  get suivant() {
    return this.elements[this.place + 1] || null;
  }

  aller(place) {
    this.place = Math.min(Math.max(place, 0), this.elements.length - 1);
    return this.element;
  }

  // La place d’une vidéo, d’abord celle en cours ; -1 si elle n’y est pas.
  trouver(adresse) {
    return this.element.adresse === adresse ? this.place : this.elements.findIndex((e) => e.adresse === adresse);
  }
}

export async function demander(adresse, signal) {
  if (!interne(adresse, location.href)) throw new Refus("Cette file de lecture n’est pas lisible.");
  const r = await fetch(adresse, { signal, credentials: "same-origin", headers: { Accept: "application/json" } });
  // La collection, par exemple, a été supprimée depuis l’affichage de la page.
  if (r.status === 404) throw new Refus("Cette liste n’est plus disponible. Rechargez la page.");
  if (!r.ok || !(r.headers.get("Content-Type") || "").startsWith("application/json")) throw new Error(String(r.status));
  return new File(adresse, (await r.json()) || {});
}
