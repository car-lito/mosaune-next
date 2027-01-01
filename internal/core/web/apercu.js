// Aperçu d’une image choisie, avant tout envoi :
// input[type="file"][data-mosaune-apercu="<id>"]. Chargé par interface.js.
//
// L’élément nommé, caché sans script, contient un <canvas> et un
// [data-mosaune-apercu-texte]. L’image est dessinée depuis le fichier, sur
// l’appareil : rien n’est envoyé, et la page n’a besoin d’aucune adresse
// d’image de plus. data-mosaune-octets : taille maximale acceptée.
// Le serveur vérifie toujours le fichier à l’envoi.
//
// form[data-mosaune-choix-image="<valeur>"][data-mosaune-revision="<n>"] :
// l’image vient d’un fichier ou d’un bouton radio « image »
// (.mosaune-image-choix), jamais des deux : choisir l’un oublie l’autre.
// <valeur> est le bouton de l’image en place, « » si aucun. L’élément nommé
// contient aussi un <img data-mosaune-apercu-image>.
//
// Un choix qui attend forme un tout : l’image, son aperçu, ce que la page en
// dit et la révision que l’utilisateur avait sous les yeux (champ caché
// « revision »). Rien de cela ne suit la page quand elle revient après un
// autre enregistrement : cette révision ne permet d’écrire que sur l’image
// vue. Le choix prend fin :
// - enregistré : data-mosaune-enregistre sur le formulaire, après son envoi ;
// - abandonné : button[data-mosaune-abandonner], ou retour à l’image en place.
// Refusé parce que l’image a changé entre-temps, le formulaire revient avec
// data-mosaune-conflit : [data-mosaune-si-conflit] le dit, le bouton d’envoi
// prend le nom de son data-mosaune-remplacer, et cliquer dessus est alors une
// confirmation, valable pour la seule image montrée par ce refus.
//
// Ce bouton est celui qui vient d’être activé, au même endroit et avec le
// focus : la confirmation demande donc un geste nouveau. Après chaque refus,
// il attend REPIT (aria-disabled). Sont ignorés, et relancent cette attente :
// un geste commencé avant la fin de celle-ci, même relâché après, la suite
// d’un double clic et la répétition d’une touche tenue.

const REPIT = 600; // ms ; plus long qu’un double clic ou un double toucher

// Début de l’appui en cours, null entre deux : touche qui active un bouton, et
// bouton principal de la souris ou doigt. Séparés, car relâcher l’un n’est pas
// relâcher l’autre. Un lecteur d’écran peut activer un bouton sans appui.
const appuis = { touche: null, pointeur: null };
const sorteAppui = (ev) => {
  if (ev.type.startsWith("pointer")) return ev.button > 0 ? null : "pointeur";
  return ev.key === "Enter" || ev.key === " " ? "touche" : null;
};
const appuyer = (ev) => {
  const sorte = sorteAppui(ev);
  if (!sorte) return;
  if (!ev.repeat) appuis[sorte] = performance.now();
  else appuis[sorte] ??= 0; // déjà tenue avant ce script
};
const relacher = (ev) => {
  const sorte = sorteAppui(ev);
  if (!sorte) return;
  const debut = appuis[sorte];
  // Après le clic que le relâchement déclenche, sauf si un autre appui a suivi.
  setTimeout(() => appuis[sorte] === debut && (appuis[sorte] = null));
};
for (const type of ["pointerdown", "keydown"]) document.addEventListener(type, appuyer, true);
for (const type of ["pointerup", "pointercancel", "keyup"]) document.addEventListener(type, relacher, true);
// Relâché dans une autre fenêtre : rien ne le dirait ici.
window.addEventListener("blur", () => (appuis.touche = appuis.pointeur = null));

const suivis = new WeakMap(); // par formulaire
document.addEventListener("mosaune:page", () => {
  for (const f of document.querySelectorAll("form[data-mosaune-choix-image]")) suivis.get(f)?.();
});

const COTE = 960; // points, côté le plus long de l’aperçu

export function equiperApercu(champ) {
  champ.dataset.mosauneEquipee = "";
  const page = champ.closest("main") || document;
  const boite = page.querySelector(`#${CSS.escape(champ.dataset.mosauneApercu)}`);
  const toile = boite?.querySelector("canvas");
  const texte = boite?.querySelector("[data-mosaune-apercu-texte]");
  if (!toile || !texte) return;
  const image2 = boite.querySelector("[data-mosaune-apercu-image]");
  const form = champ.form?.hasAttribute("data-mosaune-choix-image") && image2 ? champ.form : null;
  let numero = 0;

  const montrer = async () => {
    const moi = ++numero;
    const fichier = champ.files[0];
    toile.hidden = true;
    texte.textContent = "";
    boite.hidden = !fichier;
    if (image2) image2.hidden = true;
    if (!fichier) return;
    const max = Number(champ.dataset.mosauneOctets) || Infinity;
    if (fichier.size > max) {
      texte.textContent = `${fichier.name} dépasse ${Math.round(max / 2 ** 20)} Mio : choisissez une image plus légère.`;
      return;
    }
    texte.textContent = "Préparation de l’aperçu…";
    let image;
    try {
      if (!/^image\/(jpeg|png)$/.test(fichier.type)) throw new Error(fichier.type);
      image = await createImageBitmap(fichier);
    } catch {
      if (moi === numero) texte.textContent = `${fichier.name} : aperçu impossible. Choisissez une image JPEG ou PNG.`;
      return;
    }
    if (moi === numero) {
      const part = Math.min(1, COTE / Math.max(image.width, image.height));
      toile.width = Math.max(1, Math.round(image.width * part));
      toile.height = Math.max(1, Math.round(image.height * part));
      toile.getContext("2d").drawImage(image, 0, 0, toile.width, toile.height);
      toile.hidden = false;
      texte.textContent = `Aperçu de ${fichier.name}. Pas encore envoyée.`;
    }
    image.close();
  };
  if (!form) {
    champ.addEventListener("change", montrer);
    if (champ.files.length) montrer();
    return;
  }

  // Le choix qui attend : sa valeur (« » : un fichier) et s’il a été refusé.
  // La révision qui l’accompagne est dans son champ.
  let attente = null;
  let envoi = null; // ce qui est parti, jusqu’à la page suivante
  let refus = null; // heure du dernier refus, ou du dernier geste ignoré depuis
  let repit = 0;
  const revision = form.elements.namedItem("revision");
  const envoyer = form.querySelector('button[type="submit"]');
  const nom = envoyer.textContent;
  const abandonner = form.querySelector("[data-mosaune-abandonner]");
  const radios = () => [...form.querySelectorAll('input[type="radio"][name="image"]')];
  // Laissés tels quels par accorder.js : l’aperçu, qui n’appartient qu’à ce
  // script, et la révision tant qu’un choix attend.
  boite.setAttribute("data-mosaune-garder", "");
  const tenir = (oui) => revision.toggleAttribute("data-mosaune-garder", oui);
  const enRepit = () => !!attente?.conflit && performance.now() - refus < REPIT;
  const montrerRepit = () => {
    clearTimeout(repit);
    if (!enRepit()) return envoyer.removeAttribute("aria-disabled");
    envoyer.setAttribute("aria-disabled", "true");
    repit = setTimeout(montrerRepit, refus + REPIT - performance.now() + 1);
  };
  const reposer = () => {
    refus = performance.now();
    montrerRepit();
  };
  const montrerEtat = () => {
    const place = form.dataset.mosauneChoixImage;
    for (const r of radios()) r.checked = r.value === (attente ? attente.valeur : place);
    if (!attente) revision.value = form.dataset.mosauneRevision;
    tenir(!!attente);
    for (const e of form.querySelectorAll("[data-mosaune-si-conflit]")) e.hidden = !attente?.conflit;
    envoyer.textContent = (attente?.conflit && envoyer.dataset.mosauneRemplacer) || nom;
    if (abandonner) abandonner.hidden = !attente;
    montrerRepit();
  };
  const oublier = () => {
    attente = null;
    champ.value = "";
    montrer();
    montrerEtat();
  };
  // Un second choix garde la révision du premier : ce qui a changé depuis
  // n’a pas encore été dit.
  const choisir = (valeur) => {
    attente = { valeur, conflit: !!attente?.conflit };
    montrerEtat();
  };
  const prendre = (r) => {
    if (r.value === form.dataset.mosauneChoixImage) return oublier(); // déjà en place
    numero++;
    champ.value = "";
    choisir(r.value);
    toile.hidden = true;
    boite.hidden = false;
    const etiquette = r.closest(".mosaune-image-choix");
    const src = etiquette?.querySelector("img")?.src;
    image2.hidden = !src;
    if (src) image2.src = src;
    texte.textContent = `${etiquette?.textContent.trim() || "Votre choix"} : pas encore enregistré`;
  };
  const prendreFichier = () => {
    if (!champ.files.length) return oublier();
    choisir("");
    montrer();
  };

  champ.addEventListener("change", prendreFichier);
  form.addEventListener("change", (ev) => ev.target.type === "radio" && ev.target.name === "image" && prendre(ev.target));
  form.addEventListener("mosaune:contenu", montrerEtat); // les images à choisir viennent d’arriver
  abandonner?.addEventListener("click", () => {
    oublier();
    envoyer.focus({ preventScroll: true }); // ce bouton vient de disparaître
  });
  // Entrée dans un champ passe aussi par un clic sur ce bouton.
  envoyer.addEventListener("click", (ev) => {
    if (!attente?.conflit) return;
    const appui = appuis[ev.detail ? "pointeur" : "touche"]; // un clic du clavier a un detail nul
    if (!enRepit() && ev.detail < 2 && (appui === null || appui >= refus + REPIT)) return;
    ev.preventDefault();
    reposer();
  });
  form.addEventListener("submit", () => {
    envoi = { numero, revision: revision.value };
  });
  suivis.set(form, () => {
    const parti = envoi;
    envoi = null;
    if (parti && attente) {
      if (form.hasAttribute("data-mosaune-enregistre")) {
        if (parti.numero === numero) return oublier();
        // Autre choix fait pendant l’envoi : il suit cet enregistrement-là, pas
        // ce qu’un autre aurait changé depuis.
        if (form.dataset.mosauneRevision !== parti.revision) revision.value = String(Number(parti.revision) + 1);
        attente.conflit = false;
      } else if (form.hasAttribute("data-mosaune-conflit")) {
        attente.conflit = true;
        refus = performance.now();
        revision.value = form.dataset.mosauneRevision;
      }
    }
    montrerEtat();
  });

  // Choisi avant l’arrivée de ce script.
  const coche = radios().find((r) => r.checked && r.value !== form.dataset.mosauneChoixImage);
  if (champ.files.length) prendreFichier();
  else if (coche) prendre(coche);
}
