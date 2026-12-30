// Saisie en cours d’un formulaire : form[data-mosaune-brouillon="<clé>"].
// Chargé par interface.js quand une page en a un.
//
// Un texte saisi et pas encore enregistré survit à toute navigation dans cet
// onglet du navigateur : il revient avec la page. Rien n’est envoyé tant que
// l’utilisateur n’enregistre pas.
//
// Trois valeurs par champ suivi « x », à ne pas confondre :
// - celle du champ ;
// - la dernière enregistrée, écrite par le serveur dans le champ caché
//   « x-vu » de la page : elle seule dit s’il reste quelque chose à
//   enregistrer ;
// - celle que l’utilisateur avait sous les yeux en commençant sa saisie. Elle
//   revient avec la saisie et remplace « x-vu » : si une autre valeur a été
//   enregistrée entre-temps, « x-repris » (facultatif) vaut « 1 » et le serveur
//   doit refuser d’écrire, même quand la saisie est revenue à cette valeur.
//
// La saisie est gardée en mémoire, et dans sessionStorage pour survivre à un
// rechargement. Si le navigateur refuse ce stockage, elle suit encore d’une
// page à l’autre ; [data-mosaune-fragile] le dit, et le navigateur demande
// confirmation avant de quitter Mosaune.
//
// Elle est oubliée quand la page revient avec data-mosaune-enregistre sur le
// formulaire, après son envoi. Après un refus, le serveur renvoie les valeurs
// saisies dans les champs : elles comptent alors comme la saisie.
//
// Dans le formulaire :
// - [data-mosaune-si="propre|modifie|rendu"], cachés sans script : montrés
//   selon qu’il n’y a rien à enregistrer, qu’une saisie attend, ou qu’elle
//   vient d’être annulée ;
// - [data-mosaune-fragile], caché : montré si la saisie ne survivrait pas à un
//   rechargement ;
// - button[data-mosaune-annuler] : revient aux valeurs enregistrées ;
// - button[data-mosaune-retablir] : reprend la saisie annulée.

const PREFIXE = "mosaune-brouillon:";
const memes = (a, b) => a.replaceAll("\r\n", "\n").trim() === b.replaceAll("\r\n", "\n").trim();

// Ce module vit aussi longtemps que la navigation continue.
const memoire = new Map();
const fragiles = new Set(); // clés que sessionStorage n’a pas pu garder

function lire(cle) {
  if (memoire.has(cle)) return memoire.get(cle);
  try {
    const b = JSON.parse(sessionStorage.getItem(PREFIXE + cle));
    return b && typeof b.champs === "object" && b.champs ? b : null;
  } catch {
    return null;
  }
}

function ecrire(cle, brouillon) {
  fragiles.delete(cle);
  if (brouillon) memoire.set(cle, brouillon);
  else memoire.delete(cle);
  try {
    if (brouillon) {
      sessionStorage.setItem(PREFIXE + cle, JSON.stringify(brouillon));
      return;
    }
  } catch {
    fragiles.add(cle);
  }
  try {
    // Une copie plus ancienne reviendrait à la place de celle-ci.
    sessionStorage.removeItem(PREFIXE + cle);
  } catch {
    // Stockage interdit : il ne contient rien.
  }
}

window.addEventListener("beforeunload", (ev) => {
  if (fragiles.size > 0) ev.preventDefault();
});

export function equiperBrouillon(form) {
  form.dataset.mosauneEquipee = "";
  const cle = form.dataset.mosauneBrouillon;
  const page = form.closest("main") || document;
  const champs = new Map();
  for (const vu of form.querySelectorAll('input[type="hidden"][name$="-vu"]')) {
    const nom = vu.name.slice(0, -3);
    const champ = form.elements.namedItem(nom);
    const repris = form.elements.namedItem(`${nom}-repris`);
    if (champ instanceof HTMLInputElement || champ instanceof HTMLTextAreaElement) champs.set(nom, { champ, vu, repris, serveur: vu.value });
  }
  let annulee = null;
  let envoye = false;

  const montrer = (modifie) => {
    const etat = modifie ? "modifie" : annulee ? "rendu" : "propre";
    for (const e of form.querySelectorAll("[data-mosaune-si]")) e.hidden = e.dataset.mosauneSi !== etat;
    for (const e of form.querySelectorAll("[data-mosaune-fragile]")) e.hidden = !fragiles.has(cle);
  };
  const enAttente = () => {
    const saisie = {};
    for (const [nom, { champ, vu, serveur }] of champs) if (!memes(champ.value, serveur)) saisie[nom] = { valeur: champ.value, vu: vu.value };
    return saisie;
  };
  const noter = () => {
    const saisie = enAttente();
    const modifie = Object.keys(saisie).length > 0;
    ecrire(cle, modifie ? { champs: saisie, envoye } : null);
    montrer(modifie);
  };
  const voir = (c, vu) => {
    if (c.vu.value !== vu) c.vu.value = vu;
    const repris = memes(vu, c.serveur) ? "" : "1";
    if (c.repris && c.repris.value !== repris) c.repris.value = repris;
  };
  const poser = (saisie, partout) => {
    for (const [nom, c] of champs) {
      const s = saisie[nom];
      if (typeof s?.valeur !== "string" || typeof s.vu !== "string") continue;
      // Déjà enregistré ainsi, ou déjà ressaisi : rien à reprendre.
      if (!partout && (memes(s.valeur, c.serveur) || c.champ.value !== c.champ.defaultValue)) continue;
      c.champ.value = s.valeur;
      voir(c, s.vu);
    }
  };

  const garde = lire(cle);
  const refus = [...champs.values()].some(({ champ, serveur }) => !memes(champ.defaultValue, serveur));
  const enregistre = garde?.envoye && form.hasAttribute("data-mosaune-enregistre");
  if (garde && !refus && !enregistre) poser(garde.champs, false);
  noter();

  form.addEventListener("input", () => {
    annulee = null;
    envoye = false;
    noter();
  });
  form.addEventListener("submit", () => {
    envoye = true;
    noter();
  });
  // Une valeur posée sans événement (gestionnaire de saisie, extension du
  // navigateur) est notée avant que la page ne soit quittée.
  page.addEventListener("click", () => form.isConnected && noter(), { capture: true });
  form.addEventListener("click", (ev) => {
    const b = ev.target instanceof Element ? ev.target.closest("button") : null;
    if (b?.hasAttribute("data-mosaune-annuler")) {
      annulee = enAttente();
      for (const c of champs.values()) {
        c.champ.value = c.serveur;
        voir(c, c.serveur);
      }
    } else if (b?.hasAttribute("data-mosaune-retablir") && annulee) {
      poser(annulee, true);
      annulee = null;
    } else return;
    envoye = false;
    noter();
    // Le bouton utilisé vient de disparaître : le clavier reste au même endroit.
    (form.querySelector("[data-mosaune-si]:not([hidden]) button") || form.querySelector('button[type="submit"]'))?.focus({ preventScroll: true });
  });
}
