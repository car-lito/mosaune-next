// Aperçu d’une image choisie, avant tout envoi :
// input[type="file"][data-mosaune-apercu="<id>"]. Chargé par interface.js.
//
// L’élément nommé, caché sans script, contient un <canvas> et un
// [data-mosaune-apercu-texte]. L’image est dessinée depuis le fichier, sur
// l’appareil : rien n’est envoyé, et la page n’a besoin d’aucune adresse
// d’image de plus. data-mosaune-octets : taille maximale acceptée.
// Le serveur vérifie toujours le fichier à l’envoi.

const COTE = 960; // points, côté le plus long de l’aperçu

export function equiperApercu(champ) {
  champ.dataset.mosauneEquipee = "";
  const page = champ.closest("main") || document;
  const boite = page.querySelector(`#${CSS.escape(champ.dataset.mosauneApercu)}`);
  const toile = boite?.querySelector("canvas");
  const texte = boite?.querySelector("[data-mosaune-apercu-texte]");
  if (!toile || !texte) return;
  let numero = 0;

  const montrer = async () => {
    const moi = ++numero;
    const fichier = champ.files[0];
    toile.hidden = true;
    texte.textContent = "";
    boite.hidden = !fichier;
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
  champ.addEventListener("change", montrer);
  if (champ.files.length) montrer();
}
