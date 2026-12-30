// Saisie en cours d’un formulaire : form[data-mosaune-brouillon="<clé>"].
// Chargé par interface.js quand une page en a un.
//
// Un texte saisi et pas encore enregistré survit à toute navigation dans cet
// onglet du navigateur (sessionStorage) : il revient avec la page. Rien n’est
// envoyé tant que l’utilisateur n’enregistre pas.
//
// Chaque champ suivi « x » a un champ caché « x-vu » : la valeur enregistrée
// que l’utilisateur a sous les yeux. Il revient avec la saisie, et le serveur
// doit refuser d’écrire si la valeur enregistrée n’est plus celle-là : une
// saisie retrouvée ne remplace pas en silence un changement fait entre-temps.
//
// La saisie est oubliée quand la page revient avec data-mosaune-enregistre sur
// le formulaire, après son envoi. Après un refus, le serveur renvoie les
// valeurs saisies dans les champs : elles comptent alors comme la saisie.
//
// Dans le formulaire :
// - [data-mosaune-si="propre|modifie|rendu"], cachés sans script : montrés
//   selon qu’il n’y a rien à enregistrer, qu’une saisie attend, ou qu’elle
//   vient d’être annulée ;
// - button[data-mosaune-annuler] : revient aux valeurs enregistrées ;
// - button[data-mosaune-retablir] : reprend la saisie annulée.

const PREFIXE = "mosaune-brouillon:";
const memes = (a, b) => a.replaceAll("\r\n", "\n").trim() === b.replaceAll("\r\n", "\n").trim();

function lire(cle) {
  try {
    const b = JSON.parse(sessionStorage.getItem(PREFIXE + cle));
    return b && typeof b.champs === "object" && b.champs ? b : null;
  } catch {
    return null;
  }
}

function ecrire(cle, brouillon) {
  try {
    if (brouillon) sessionStorage.setItem(PREFIXE + cle, JSON.stringify(brouillon));
    else sessionStorage.removeItem(PREFIXE + cle);
  } catch {
    // Stockage refusé ou plein : la page marche comme sans script.
  }
}

export function equiperBrouillon(form) {
  form.dataset.mosauneEquipee = "";
  const cle = form.dataset.mosauneBrouillon;
  const page = form.closest("main") || document;
  const champs = new Map();
  for (const vu of form.querySelectorAll('input[type="hidden"][name$="-vu"]')) {
    const champ = form.elements.namedItem(vu.name.slice(0, -3));
    if (champ instanceof HTMLInputElement || champ instanceof HTMLTextAreaElement) champs.set(champ.name, { champ, vu, serveur: vu.value });
  }
  let annulee = null;
  let envoye = false;

  const montrer = (modifie) => {
    const etat = modifie ? "modifie" : annulee ? "rendu" : "propre";
    for (const e of form.querySelectorAll("[data-mosaune-si]")) e.hidden = e.dataset.mosauneSi !== etat;
  };
  const noter = () => {
    const saisie = {};
    for (const [nom, { champ, vu }] of champs) if (!memes(champ.value, vu.value)) saisie[nom] = { valeur: champ.value, vu: vu.value };
    const modifie = Object.keys(saisie).length > 0;
    ecrire(cle, modifie ? { champs: saisie, envoye } : null);
    montrer(modifie);
  };
  const poser = (saisie) => {
    for (const [nom, { champ, vu }] of champs) {
      const s = saisie[nom];
      if (typeof s?.valeur !== "string" || typeof s.vu !== "string") continue;
      // Déjà enregistré ainsi, ou déjà ressaisi : rien à reprendre.
      if (memes(s.valeur, vu.value) || champ.value !== champ.defaultValue) continue;
      champ.value = s.valeur;
      vu.value = s.vu;
    }
  };

  const garde = lire(cle);
  const refus = [...champs.values()].some(({ champ, vu }) => !memes(champ.defaultValue, vu.value));
  const enregistre = garde?.envoye && form.hasAttribute("data-mosaune-enregistre");
  if (garde && !refus && !enregistre) poser(garde.champs);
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
      annulee = {};
      for (const [nom, c] of champs) {
        if (!memes(c.champ.value, c.vu.value)) annulee[nom] = { valeur: c.champ.value, vu: c.vu.value };
        c.champ.value = c.vu.value = c.serveur;
      }
    } else if (b?.hasAttribute("data-mosaune-retablir") && annulee) {
      for (const [nom, s] of Object.entries(annulee)) {
        const c = champs.get(nom);
        c.champ.value = s.valeur;
        c.vu.value = s.vu;
      }
      annulee = null;
    } else return;
    envoye = false;
    noter();
    // Le bouton utilisé vient de disparaître : le clavier reste au même endroit.
    (form.querySelector("[data-mosaune-si]:not([hidden]) button") || form.querySelector('button[type="submit"]'))?.focus({ preventScroll: true });
  });
}
