// Enchaînement d’une file dans le lecteur : Précédent, Suivant, panneau,
// décompte, erreurs. Chargé avec file.js, au premier besoin ; lecteur.js
// l’appelle par this.file.
//
// Une seule file à la fois, gardée avec le lecteur : naviguer ou passer en
// bandeau ne la change pas, fermer le lecteur ou recharger la page l’efface.
// La file remplacée par une autre lecture est mise de côté (une seule) : la
// rétablir rend son film et sa position, en pause.
//
// Rien n’est demandé d’avance : ni le fichier suivant, ni les affiches du
// panneau avant son ouverture.

const DECOMPTE = 5000;
const ANNONCE = 10000; // ms, une carte qui disparaît seule
const ECHECS = 3; // vidéos de suite sans lecture, puis arrêt
const DEBUT = 5; // s : au-delà, Précédent revient d’abord au début

let feuille = null;
export async function preparer() {
  if (feuille) return;
  const r = await fetch(new URL("enchainement.css", import.meta.url));
  if (!r.ok) throw new Error(String(r.status));
  feuille = await new CSSStyleSheet().replace(await r.text());
}

const icone = (nom, chemin) => `<svg class="icone-${nom}" part="icone icone-${nom}" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d="${chemin}"/></svg>`;
const FERMER = icone("fermer", "M6.4 5 12 10.6 17.6 5 19 6.4 13.4 12 19 17.6 17.6 19 12 13.4 6.4 19 5 17.6 10.6 12 5 6.4z");

function creer(balise, { part, texte, ...attributs } = {}, ...enfants) {
  const el = document.createElement(balise);
  if (part) {
    el.className = part.split(" ").at(-1);
    el.setAttribute("part", part);
  }
  if (balise === "button") el.type = "button";
  for (const [nom, valeur] of Object.entries(attributs)) el.setAttribute(nom, valeur);
  if (texte !== undefined) el.textContent = texte;
  el.append(...enfants);
  return el;
}

function vignette(element) {
  const cadre = creer("span", { part: "vignette-file", "aria-hidden": "true" });
  if (element.image) {
    const img = creer("img", { alt: "", loading: "lazy", decoding: "async" });
    img.addEventListener("error", () => img.remove());
    img.src = element.image;
    cadre.append(img);
  }
  return cadre;
}

export class Enchainement {
  constructor(lecteur) {
    this.lecteur = lecteur;
    this.file = null;
    this.avant = null; // { file, position } mise de côté
    this.echecs = 0;
    this.minuteries = [];
    this.enDecompte = false;

    const racine = lecteur.shadowRoot;
    racine.adoptedStyleSheets = [...racine.adoptedStyleSheets, feuille];
    const bouton = (zone, nom, titre, chemin, action) => {
      const b = creer("button", { part: `bouton ${zone}`, "data-commande": zone, "data-zone": zone, "aria-label": nom, title: titre });
      b.innerHTML = icone(zone, chemin);
      b.addEventListener("click", action);
      return b;
    };
    this.boutons = {
      precedent: bouton("precedent", "Précédent", "Précédent (Maj+P)", "M6 5h2.5v14H6zM19 5v14L9.5 12z", () => this.precedent()),
      suivant: bouton("suivant", "Suivant", "Suivant (Maj+N)", "M15.5 5H18v14h-2.5zM5 5v14l9.5-7z", () => this.suivant()),
      file: bouton("file", "File de lecture", "File de lecture", "M4 6h16v2H4zm0 5h10v2H4zm0 5h10v2H4zm13-5 5 3.5-5 3.5z", () => (this.panneau.hidden ? this.ouvrirPanneau() : this.fermerPanneau())),
    };
    this.boutons.file.setAttribute("aria-expanded", "false");
    lecteur.boutons.lecture.before(this.boutons.precedent);
    lecteur.boutons.lecture.after(this.boutons.suivant);
    lecteur.boutons["plein-ecran"].before(this.boutons.file);
    this.panneau = creer("section", { part: "panneau-file", "aria-label": "File de lecture" });
    this.panneau.hidden = true;
    this.carte = creer("div", { part: "carte-file", role: "status" });
    this.carte.hidden = true;
    // L’un au-dessus de l’autre : la carte ne cache jamais le panneau.
    racine.querySelector(".cadre").append(creer("div", { part: "volets-file" }, this.panneau, this.carte));
  }

  // ——— Ce que lecteur.js demande ———

  lancer(file) {
    // La même, relancée : elle ne se remplace pas elle-même.
    if (this.file?.adresse === file.adresse) this.file = null;
    this.mettreDeCote();
    this.file = file;
    this.lecteur.mode = "grand";
    // La première vidéo déjà ouverte continue où elle en est.
    this.aller(0, { garder: true });
    this.lecteur.boutons.lecture.focus({ preventScroll: true });
    if (this.avant) this.proposerRetablir();
  }

  // Lire depuis la page : vrai si cette vidéo est dans la file.
  lireDepuisPage(adresse) {
    const place = this.file ? this.file.trouver(adresse) : -1;
    if (place < 0) return false;
    this.aller(place);
    return true;
  }

  // Une autre vidéo prend la place de la file.
  remplacer() {
    this.annulerDecompte();
    this.masquerCarte();
    if (!this.file) return;
    this.mettreDeCote();
    this.proposerRetablir();
  }

  // Comme Lecteur.etatDe, pour le bouton qui a lancé la file.
  etatDe(adresse) {
    if (this.file?.adresse !== adresse) return null;
    const v = this.lecteur.video;
    if (v.error) return "en-pause";
    if (v.ended) return this.file.suivant ? "en-pause" : null;
    return v.paused ? "en-pause" : "en-cours";
  }

  basculer() {
    if (this.lecteur.video.ended && this.file?.suivant) this.suivant();
    else this.lecteur.basculer();
  }

  // Les commandes restent visibles.
  get occupe() {
    return !this.panneau.hidden || this.enDecompte;
  }

  touche(ev) {
    if (ev.key === "Escape" && !this.panneau.hidden) {
      this.fermerPanneau();
      return true;
    }
    if (!this.file || !ev.shiftKey) return false;
    const touche = ev.key.toLowerCase();
    if (touche === "n") this.suivant();
    else if (touche === "p") this.precedent();
    else return false;
    return true;
  }

  // La vidéo arrive à sa fin en lecture. En pause, atteindre la fin par la
  // barre ne déclenche rien.
  fini() {
    if (!this.file?.suivant || !this.lecteur.video.ended) return;
    this.decompter("Film suivant");
  }

  // Lecture ou déplacement : le décompte n’a plus lieu d’être.
  bouge() {
    this.annulerDecompte();
  }

  lit() {
    this.echecs = 0;
    if (this.carteArret) this.masquerCarte();
  }

  // Le navigateur a refusé de lancer la lecture sans un clic.
  refuse() {
    if (!this.file) return;
    this.montrerCarte({ texte: "Lecture automatique refusée par le navigateur", titre: this.file.element.titre, boutons: [["Lire", () => this.lecteur.relancer()]], arret: true });
  }

  // Le navigateur dit seulement « pas lu » : le serveur dit si le fichier
  // existe encore. Une panne arrête la file sans changer sa place.
  async echoue(code) {
    if (!this.file) return;
    const { lecteur, file } = this;
    const { numero } = lecteur;
    const { element } = file;
    let statut = 0;
    if (code !== MediaError.MEDIA_ERR_NETWORK) {
      try {
        statut = (await fetch(element.adresse, { method: "HEAD", credentials: "same-origin", signal: AbortSignal.timeout(10000) })).status;
      } catch {
        /* sans réponse */
      }
      if (this.file !== file || lecteur.numero !== numero || !lecteur.video.error) return;
    }
    if (statut === 0 || statut >= 500) {
      lecteur.dire("Le fichier n’a pas pu être chargé depuis Mosaune.");
      this.montrerCarte({ texte: "La file est arrêtée : Mosaune ne répond pas", titre: element.titre, boutons: [["Réessayer", () => lecteur.relancer()]], arret: true });
      return;
    }
    const absent = statut >= 400;
    if (absent) lecteur.dire("Ce fichier est introuvable.");
    const raison = absent ? "Fichier introuvable" : "Format non lu par ce navigateur";
    // En pause (file rétablie) : rien ne part tout seul.
    if (!lecteur.voulue) {
      this.montrerCarte({ texte: raison, titre: element.titre, arret: true });
      return;
    }
    if (++this.echecs >= ECHECS || !file.suivant) {
      const fin = file.suivant ? "La file est arrêtée : trois vidéos de suite n’ont pas pu être lues" : `${raison}. La file est terminée`;
      this.montrerCarte({ texte: fin, titre: element.titre, arret: true });
    } else if (absent) {
      this.aller(file.place + 1, { suite: true });
      this.montrerCarte({ texte: "Fichier introuvable, passé", titre: element.titre, duree: ANNONCE });
    } else {
      this.decompter(`${raison} : ${element.titre}. Suivant`);
    }
  }

  // ——— Aller d’une vidéo à l’autre ———

  // suite : sans geste de l’utilisateur. garder : la vidéo déjà ouverte
  // reste où elle en est. Le mode (grand, bandeau, plein écran) ne change pas.
  aller(place, { suite = false, garder = false } = {}) {
    this.annulerDecompte();
    this.masquerCarte();
    if (!suite) {
      this.lecteur.annulerDemande();
      this.echecs = 0;
    }
    const e = this.file.aller(place);
    this.lecteur.charger({ ...e, relire: !garder });
    this.actualiser();
    this.lecteur.jouer();
  }

  suivant() {
    if (this.file?.suivant) this.aller(this.file.place + 1);
  }

  precedent() {
    if (!this.file) return;
    const auDebut = this.lecteur.video.currentTime <= DEBUT;
    this.aller(auDebut && this.file.place > 0 ? this.file.place - 1 : this.file.place);
  }

  mettreDeCote() {
    this.annulerDecompte();
    this.fermerPanneau();
    if (this.file) this.avant = { file: this.file, position: this.lecteur.instant };
    this.file = null;
    this.actualiser();
  }

  retablir() {
    const voulue = this.avant;
    if (!voulue) return;
    this.avant = null;
    this.mettreDeCote();
    this.masquerCarte();
    this.echecs = 0;
    this.file = voulue.file;
    this.lecteur.suspendre();
    this.lecteur.charger({ ...this.file.element, position: voulue.position, relire: true });
    this.actualiser();
    this.lecteur.boutons.lecture.focus({ preventScroll: true });
  }

  // ——— Décompte et cartes ———

  decompter(texte) {
    const fin = performance.now() + DECOMPTE;
    const reste = creer("span", { "aria-hidden": "true" });
    const { suivant, place } = this.file;
    this.montrerCarte({
      texte,
      reste,
      titre: suivant.titre,
      element: suivant,
      boutons: [
        ["Lire maintenant", () => this.suivant()],
        ["Annuler", () => (this.lecteur.annulerDemande(), this.annulerDecompte())],
      ],
    });
    this.enDecompte = true;
    const compter = () => {
      const s = Math.ceil((fin - performance.now()) / 1000);
      if (s <= 0) this.aller(place + 1, { suite: true });
      else reste.textContent = ` dans ${s} s`;
    };
    compter();
    this.minuteries.push(setInterval(compter, 250));
    this.lecteur.activite();
  }

  // La file reste ; rien ne passe plus tout seul.
  annulerDecompte() {
    if (this.enDecompte) this.masquerCarte();
  }

  // arret : la carte dit pourquoi rien ne joue, et disparaît dès que la
  // lecture reprend. Les autres avis restent jusqu’à leur terme.
  montrerCarte({ texte, reste, titre, element, boutons = [], duree, arret = false }) {
    this.masquerCarte();
    this.carteArret = arret;
    const actions = boutons.map(([nom, action], i) => {
      const b = creer("button", { part: i ? "bouton-carte" : "bouton-carte bouton-principal", texte: nom });
      b.addEventListener("click", action);
      return b;
    });
    const corps = creer("div", {}, creer("small", { texte }, ...(reste ? [reste] : [])), creer("strong", { texte: titre }));
    if (actions.length) corps.append(creer("div", { part: "actions-carte" }, ...actions));
    this.carte.toggleAttribute("image", !!element);
    this.carte.replaceChildren(...(element ? [vignette(element)] : []), corps);
    this.carte.hidden = false;
    if (duree) this.minuteries.push(setTimeout(() => this.masquerCarte(), duree));
  }

  masquerCarte() {
    for (const m of this.minuteries.splice(0)) clearInterval(m);
    this.enDecompte = false;
    this.carteArret = false;
    if (this.carte.hidden) return;
    const focus = this.carte.contains(this.lecteur.shadowRoot.activeElement);
    this.carte.hidden = true;
    this.carte.replaceChildren();
    if (focus) this.lecteur.boutons.lecture.focus({ preventScroll: true });
    this.lecteur.activite();
  }

  proposerRetablir() {
    if (!this.avant) return;
    this.montrerCarte({ texte: "File remplacée", titre: this.avant.file.titre, boutons: [["Rétablir la file", () => this.retablir()]], duree: ANNONCE });
  }

  // ——— Affichage ———

  get rang() {
    return `${this.file.place + 1} sur ${this.file.elements.length}`;
  }

  actualiser() {
    const { file, lecteur } = this;
    if (file || this.avant) lecteur.setAttribute("file", file ? "en-cours" : "de-cote");
    else lecteur.removeAttribute("file");
    this.boutons.precedent.hidden = this.boutons.suivant.hidden = !file;
    this.boutons.suivant.disabled = !file?.suivant;
    if (file) lecteur.titre.append(creer("small", { part: "rang-file", texte: [this.rang, file.titre].filter(Boolean).join(" · ") }));
    if (!this.panneau.hidden) this.marquer();
    this.touchesMultimedias();
    lecteur.etatLecture();
  }

  touchesMultimedias() {
    const session = navigator.mediaSession;
    if (!session) return;
    const { file } = this;
    session.metadata = file ? new MediaMetadata({ title: file.element.titre, album: file.titre }) : null;
    for (const [nom, action] of [["previoustrack", file && (() => this.precedent())], ["nexttrack", file?.suivant && (() => this.suivant())]]) {
      try {
        session.setActionHandler(nom, action || null);
      } catch {
        /* touche inconnue de ce navigateur */
      }
    }
  }

  ouvrirPanneau() {
    const { file, avant } = this;
    const croix = creer("button", { part: "bouton fermer-file", "aria-label": "Fermer la file" });
    croix.innerHTML = FERMER;
    croix.addEventListener("click", () => this.fermerPanneau());
    this.rangPanneau = creer("p", {});
    this.panneau.replaceChildren(creer("header", {}, creer("div", {}, creer("h2", { texte: "File de lecture" }), this.rangPanneau), croix));
    this.lignes = [];
    if (file) {
      const liste = creer("ol", {});
      this.lignes = file.elements.map((e, i) => {
        const b = creer("button", { part: "element-file" }, creer("span", { part: "numero-file", "aria-hidden": "true", texte: i + 1 }), vignette(e), creer("span", { texte: e.titre }));
        b.addEventListener("click", () => this.aller(i, { garder: i === this.file.place && !this.lecteur.video.ended }));
        liste.append(creer("li", {}, b));
        return b;
      });
      this.panneau.append(liste);
    }
    if (avant) {
      const b = creer("button", { part: "bouton-carte", texte: "Rétablir la file" });
      b.addEventListener("click", () => this.retablir());
      this.panneau.append(creer("div", { part: "file-avant" }, creer("span", {}, creer("small", { texte: "File précédente" }), creer("strong", { texte: avant.file.titre })), b));
    }
    this.panneau.hidden = false;
    this.boutons.file.setAttribute("aria-expanded", "true");
    this.marquer();
    const cible = this.lignes[file?.place] || croix;
    cible.scrollIntoView({ block: "nearest" });
    cible.focus({ preventScroll: true });
    this.lecteur.activite();
  }

  marquer() {
    const { file } = this;
    this.rangPanneau.textContent = file ? [file.titre, this.rang].filter(Boolean).join(" · ") : "Aucune file en cours";
    this.lignes.forEach((b, i) => {
      if (i === file.place) b.setAttribute("aria-current", "true");
      else b.removeAttribute("aria-current");
      b.toggleAttribute("passe", i < file.place);
    });
  }

  fermerPanneau() {
    if (this.panneau.hidden) return;
    const focus = this.panneau.contains(this.lecteur.shadowRoot.activeElement);
    this.panneau.hidden = true;
    this.panneau.replaceChildren();
    this.lignes = [];
    this.boutons.file.setAttribute("aria-expanded", "false");
    if (focus) this.boutons.file.focus({ preventScroll: true });
    this.lecteur.activite();
  }

  oublier() {
    this.masquerCarte();
    this.fermerPanneau();
    this.file = this.avant = null;
    this.touchesMultimedias();
  }
}
