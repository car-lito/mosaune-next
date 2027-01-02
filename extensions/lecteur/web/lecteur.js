// Lecteur vidéo de Mosaune.
//
// Le navigateur décode la vidéo (élément <video> sans l’attribut controls) ;
// toutes les commandes visibles sont dessinées ici et se règlent par le
// thème : jetons CSS, « parts » et dispositions (voir /noyau/theme.css).
//
// Contrat (extension.VideoPlayer) : un clic sur un élément portant
// data-mosaune-lire ouvre la vidéo data-src, titrée data-titre, en grand.
// « Réduire » ou un changement de page la place dans un bandeau en bas ;
// cliquer l’aperçu la rouvre en grand, au même instant : c’est le même
// élément <video> qui continue.
//
// Les éléments de la vidéo ouverte suivent son état réel : ils portent
// data-mosaune-lecture="en-cours" ou "en-pause" (le thème en tire l’icône),
// leur nom (aria-label, et title s’ils en ont un) dit ce que fait un clic, et
// ce clic met en pause ou reprend, sans changer la place du lecteur. Vidéo
// finie, en erreur ou fermée : ils redeviennent tels que la page les a faits.
//
// File de lecture (extension.VideoQueue) : un clic sur un élément portant
// data-mosaune-file demande la liste à cette adresse, une fois, et la lit
// (file.js, enchainement.js, chargés alors). Si elle n’arrive pas ou qu’elle
// est vide, ce qui est en lecture continue. L’élément suit l’état de sa file
// de la même façon ; sans aria-label ni title, c’est son texte qui change.

const base = new URL(".", import.meta.url);
const CLE_VOLUME = "mosaune.lecteur.volume";
const PAS = 5;
const PAS_LONG = 10;
const INACTIVITE = 3000;
const ATTENTE_FILE = 15000;

// Chaque icône est une « part » nommée : un thème peut la masquer et en
// dessiner une autre (::part(icone-lecture), ::part(bouton lecture)::before).
const svg = (nom, chemin) =>
  `<svg class="icone-${nom}" part="icone icone-${nom}" viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d="${chemin}"/></svg>`;
const ICONES = {
  lecture: svg("lecture", "M8 5v14l11-7z"),
  pause: svg("pause", "M6 5h4v14H6zm8 0h4v14h-4z"),
  son: svg("son", "M4 9v6h4l5 5V4L8 9H4zm12.5 3a4.5 4.5 0 0 0-2.5-4v8a4.5 4.5 0 0 0 2.5-4z"),
  muet: svg("muet", "M4 9v6h4l5 5V4L8 9H4zm12.6 3 2.7-2.7-1.4-1.4-2.7 2.7-2.7-2.7-1.4 1.4 2.7 2.7-2.7 2.7 1.4 1.4 2.7-2.7 2.7 2.7 1.4-1.4z"),
  pleinEcran: svg("plein-ecran", "M5 5h5v2H7v3H5zm9 0h5v5h-2V7h-3zM5 14h2v3h3v2H5zm12 0h2v5h-5v-2h3z"),
  quitter: svg("quitter-plein-ecran", "M8 5h2v5H5V8h3zm6 0h2v3h3v2h-5zM5 14h5v5H8v-3H5zm9 0h5v2h-3v3h-2z"),
  reduire: svg("reduire", "M5 17h14v2H5z"),
  agrandir: svg("agrandir", "M4 5h16v14H4zm2 2v10h12V7z"),
  fermer: svg("fermer", "M6.4 5 12 10.6 17.6 5 19 6.4 13.4 12 19 17.6 17.6 19 12 13.4 6.4 19 5 17.6 10.6 12 5 6.4z"),
};

const MODELE = `
<link rel="stylesheet" href="${new URL("lecteur.css", base)}">
<div class="cadre" part="cadre">
  <video part="video" playsinline preload="metadata" disablepictureinpicture disableremoteplayback></video>
  <button type="button" class="zone" part="zone" data-zone="video"></button>
  <p class="titre" part="titre" data-zone="titre"></p>
  <p class="message" part="message" role="alert" hidden></p>
  <div class="commandes" part="commandes" role="group" aria-label="Commandes de lecture">
    <button type="button" data-commande="lecture" data-zone="lecture" part="bouton lecture">${ICONES.lecture}${ICONES.pause}</button>
    <span class="temps" part="temps position" data-zone="position">0:00</span>
    <div class="barre" part="barre" data-zone="barre" role="slider" tabindex="0" aria-label="Position dans la vidéo" aria-valuemin="0" aria-valuemax="0" aria-valuenow="0">
      <div class="piste" part="piste"><div class="chargee" part="chargee"></div><div class="lue" part="lue"></div></div>
      <div class="curseur" part="curseur"></div>
    </div>
    <span class="temps" part="temps duree" data-zone="duree">0:00</span>
    <button type="button" data-commande="muet" data-zone="muet" part="bouton muet" aria-pressed="false">${ICONES.son}${ICONES.muet}</button>
    <div class="barre volume" part="volume" data-zone="volume" role="slider" tabindex="0" aria-label="Volume" aria-valuemin="0" aria-valuemax="100" aria-valuenow="100">
      <div class="piste" part="piste-volume"><div class="lue" part="volume-niveau"></div></div>
      <div class="curseur" part="curseur-volume"></div>
    </div>
    <button type="button" data-commande="plein-ecran" data-zone="plein-ecran" part="bouton plein-ecran">${ICONES.pleinEcran}${ICONES.quitter}</button>
    <button type="button" data-commande="reduire" data-zone="reduire" part="bouton reduire" aria-label="Réduire dans le bandeau">${ICONES.reduire}</button>
    <button type="button" data-commande="agrandir" data-zone="agrandir" part="bouton agrandir" aria-label="Agrandir la vidéo">${ICONES.agrandir}</button>
    <button type="button" data-commande="fermer" data-zone="fermer" part="bouton fermer" aria-label="Fermer le lecteur">${ICONES.fermer}</button>
  </div>
</div>`;

export function duree(s) {
  if (!Number.isFinite(s) || s < 0) return "--:--";
  s = Math.floor(s);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const sec = String(s % 60).padStart(2, "0");
  return h > 0 ? `${h}:${String(m).padStart(2, "0")}:${sec}` : `${m}:${sec}`;
}

class Lecteur extends HTMLElement {
  constructor() {
    super();
    const racine = this.attachShadow({ mode: "open" });
    racine.innerHTML = MODELE;
    const $ = (sel) => racine.querySelector(sel);
    this.video = $("video");
    this.zone = $(".zone");
    this.titre = $(".titre");
    this.message = $(".message");
    this.commandes = $(".commandes");
    this.barre = $(".barre:not(.volume)");
    this.volume = $(".volume");
    this.boutons = Object.fromEntries([...racine.querySelectorAll("[data-commande]")].map((b) => [b.dataset.commande, b]));
    this.position = $('[data-zone="position"]');
    this.total = $('[data-zone="duree"]');
    this.minuteur = 0;
    this.file = null; // Enchainement, dès la première file
    this.numero = 0; // de la vidéo chargée
    this.aPlacer = 0; // position voulue, avant que la vidéo n’en ait une
    this.perdue = 0; // position au moment d’une panne
    this.voulue = false; // lecture demandée ; une erreur met seule la vidéo en pause

    if (!document.fullscreenEnabled) this.boutons["plein-ecran"].hidden = true;
    this.restaurerVolume();

    const v = this.video;
    // Le menu contextuel du navigateur proposerait ses propres commandes.
    v.addEventListener("contextmenu", (ev) => ev.preventDefault());
    for (const type of ["play", "pause", "ended", "emptied"]) v.addEventListener(type, () => this.etatLecture());
    for (const type of ["timeupdate", "durationchange", "loadedmetadata", "seeked", "progress"]) v.addEventListener(type, () => this.etatPosition());
    v.addEventListener("volumechange", () => this.etatVolume());
    v.addEventListener("waiting", () => this.toggleAttribute("attente", true));
    for (const type of ["playing", "canplay", "pause", "error"]) v.addEventListener(type, () => this.toggleAttribute("attente", false));
    v.addEventListener("error", () => this.erreur());
    // Un déplacement peut quitter la fin ou l’atteindre, même en pause.
    v.addEventListener("seeked", () => this.etatLecture());
    v.addEventListener("loadedmetadata", () => {
      if (this.aPlacer) this.aller(this.aPlacer);
      this.aPlacer = 0;
    });
    v.addEventListener("ended", () => this.file?.fini());
    for (const type of ["play", "seeking"]) v.addEventListener(type, () => this.file?.bouge());
    v.addEventListener("playing", () => this.file?.lit());

    this.zone.addEventListener("click", () => (this.mode === "bandeau" ? this.agrandir() : this.basculer()));
    this.zone.addEventListener("dblclick", () => this.mode === "grand" && this.pleinEcran());
    this.boutons.lecture.addEventListener("click", () => this.basculer());
    this.boutons.muet.addEventListener("click", () => (v.muted = !v.muted));
    this.boutons["plein-ecran"].addEventListener("click", () => this.pleinEcran());
    this.boutons.reduire.addEventListener("click", () => this.reduire());
    this.boutons.agrandir.addEventListener("click", () => this.agrandir());
    this.boutons.fermer.addEventListener("click", () => this.fermer());

    this.curseur(this.barre, (r) => this.deplacer(r * this.video.duration), (ev) => this.toucheBarre(ev));
    this.curseur(this.volume, (r) => this.regler(r), (ev) => this.toucheVolume(ev));

    for (const type of ["pointermove", "pointerdown", "keydown", "focusin"]) this.addEventListener(type, () => this.activite());
    this.surPage = () => {
      this.file?.fermerPanneau();
      if (this.mode === "grand" && !document.fullscreenElement) this.reduire();
    };
    this.surPleinEcran = () => this.etatPleinEcran();
    this.surTouche = (ev) => this.touche(ev);
  }

  // Un élément personnalisé ne reçoit ses attributs qu’une fois inséré.
  connectedCallback() {
    lecteurOuvert = this;
    this.etatLecture();
    this.etatPosition();
    this.etatVolume();
    this.etatPleinEcran();
    document.addEventListener("mosaune:page", this.surPage);
    document.addEventListener("mosaune:panne", this.surPage); // l’avis serait dessous
    document.addEventListener("fullscreenchange", this.surPleinEcran);
    document.addEventListener("keydown", this.surTouche);
    this.touchesMultimedias(() => this.relancer(), () => this.suspendre());
  }

  disconnectedCallback() {
    document.removeEventListener("mosaune:page", this.surPage);
    document.removeEventListener("mosaune:panne", this.surPage);
    document.removeEventListener("fullscreenchange", this.surPleinEcran);
    document.removeEventListener("keydown", this.surTouche);
    this.touchesMultimedias(null, null);
    delete document.documentElement.dataset.mosauneLecteur;
    lecteurOuvert = null;
    this.annulerDemande();
    this.file?.oublier();
    accorderBoutons();
  }

  get mode() {
    return this.getAttribute("mode");
  }

  set mode(m) {
    this.setAttribute("mode", m);
    document.documentElement.dataset.mosauneLecteur = m;
    this.zone.setAttribute("aria-label", m === "bandeau" ? "Agrandir la vidéo" : "Lecture ou pause");
    // En grand, le bouton Lecture suffit au clavier.
    this.zone.tabIndex = m === "bandeau" ? 0 : -1;
    this.activite();
  }

  // L’état d’une adresse, tel que les boutons de la page le montrent :
  // "en-cours", "en-pause", ou null quand un clic doit (re)lancer la vidéo.
  etatDe(adresse) {
    const v = this.video;
    if (v.getAttribute("src") !== adresse || v.error || v.ended) return null;
    return v.paused ? "en-pause" : "en-cours";
  }

  lire(video) {
    this.annulerDemande();
    this.mode = "grand";
    if (!this.file?.lireDepuisPage(video.adresse)) {
      this.file?.remplacer();
      this.charger(video);
      this.jouer();
    }
    this.boutons.lecture.focus({ preventScroll: true });
  }

  // Ouvre une vidéo sans la lancer ni changer la place du lecteur. Celle qui
  // est déjà ouverte reste où elle en est, sauf relire. Après une erreur, la
  // même adresse est redemandée.
  charger({ adresse, titre, type, position = 0, relire = false }) {
    const v = this.video;
    const meme = v.getAttribute("src") === adresse;
    if (!meme || v.error) {
      this.message.hidden = true;
      this.removeAttribute("erreur");
      this.numero++;
      this.aPlacer = position || (meme ? this.perdue : 0);
      this.perdue = 0;
      v.src = adresse;
      this.dataset.type = type || "";
    } else if (relire) {
      if (v.readyState) v.currentTime = position;
      else this.aPlacer = position;
    }
    this.ouverte = { adresse, titre, type };
    this.titre.textContent = titre || "";
    v.setAttribute("aria-label", titre || "Vidéo");
  }

  get instant() {
    return this.aPlacer || this.video.currentTime || this.perdue;
  }

  // Une file demandée et pas encore arrivée ne remplace pas ce que
  // l’utilisateur a choisi depuis : chacune de ses commandes de lecture
  // (lecture, pause, déplacement, autre vidéo) passe par ici. Ce qui arrive
  // tout seul, comme la fin d’un décompte, n’y passe pas.
  annulerDemande() {
    demande?.controle.abort();
    demande = null;
  }

  jouer() {
    const { numero } = this;
    this.voulue = true;
    const p = this.video.play();
    if (!p) return;
    p.catch((e) => {
      this.etatLecture();
      if (e.name === "NotAllowedError" && numero === this.numero) this.file?.refuse();
    });
  }

  basculer() {
    const v = this.video;
    if (v.error || v.paused || v.ended) this.relancer();
    else this.suspendre();
  }

  // Demander la lecture. Recommencer pendant qu’elle se prépare ne change rien.
  relancer() {
    this.annulerDemande();
    if (this.video.error) {
      this.video.removeAttribute("src"); // redemandée, à la position perdue
      const { perdue } = this;
      this.charger({ ...this.ouverte, position: perdue });
      this.file?.actualiser();
    }
    this.jouer();
  }

  suspendre() {
    this.annulerDemande();
    this.voulue = false;
    this.video.pause();
  }

  // Lecture et Pause du clavier ou du casque : sans cela, le navigateur agit
  // seul sur la vidéo, et rien ne dit que c’est une commande.
  touchesMultimedias(play, pause) {
    try {
      navigator.mediaSession?.setActionHandler("play", play);
      navigator.mediaSession?.setActionHandler("pause", pause);
    } catch {
      /* touche inconnue de ce navigateur */
    }
  }

  // Déplacement voulu par l’utilisateur.
  deplacer(t) {
    this.annulerDemande();
    this.aller(t);
  }

  aller(t) {
    const d = this.video.duration;
    if (!Number.isFinite(d)) return;
    this.video.currentTime = Math.min(Math.max(t, 0), d);
    this.etatPosition();
  }

  regler(r) {
    this.video.volume = Math.min(Math.max(r, 0), 1);
    if (this.video.volume > 0) this.video.muted = false;
  }

  reduire() {
    if (document.fullscreenElement === this) document.exitFullscreen().catch(() => {});
    this.mode = "bandeau";
    this.zone.focus({ preventScroll: true });
  }

  agrandir() {
    this.mode = "grand";
    this.boutons.lecture.focus({ preventScroll: true });
  }

  pleinEcran() {
    if (document.fullscreenElement) {
      document.exitFullscreen().catch(() => {});
      return;
    }
    this.mode = "grand";
    this.requestFullscreen().catch(() => {});
  }

  fermer() {
    if (document.fullscreenElement === this) document.exitFullscreen().catch(() => {});
    this.video.pause();
    this.video.removeAttribute("src");
    this.video.load();
    this.remove();
  }

  // Une barre réglable au pointeur : la position relative est transmise à
  // regle pendant le glissement ; le clavier passe par touche.
  curseur(barre, regle, touche) {
    const ratio = (ev) => {
      const r = barre.querySelector(".piste").getBoundingClientRect();
      return r.width > 0 ? Math.min(Math.max((ev.clientX - r.left) / r.width, 0), 1) : 0;
    };
    barre.addEventListener("pointerdown", (ev) => {
      if (ev.button !== 0) return;
      barre.setPointerCapture(ev.pointerId);
      barre.toggleAttribute("glisse", true);
      regle(ratio(ev));
    });
    barre.addEventListener("pointermove", (ev) => {
      if (barre.hasPointerCapture(ev.pointerId)) regle(ratio(ev));
    });
    const fin = (ev) => {
      if (barre.hasPointerCapture(ev.pointerId)) barre.releasePointerCapture(ev.pointerId);
      barre.removeAttribute("glisse");
    };
    barre.addEventListener("pointerup", fin);
    barre.addEventListener("pointercancel", fin);
    barre.addEventListener("keydown", (ev) => {
      if (touche(ev)) {
        ev.preventDefault();
        ev.stopPropagation();
      }
    });
  }

  toucheBarre(ev) {
    const t = this.video.currentTime;
    const sauts = { ArrowLeft: -PAS, ArrowRight: PAS, ArrowDown: -PAS, ArrowUp: PAS, PageDown: -60, PageUp: 60 };
    if (ev.key in sauts) this.deplacer(t + sauts[ev.key]);
    else if (ev.key === "Home") this.deplacer(0);
    else if (ev.key === "End") this.deplacer(this.video.duration);
    else return false;
    return true;
  }

  toucheVolume(ev) {
    const v = this.video.muted ? 0 : this.video.volume;
    const sauts = { ArrowLeft: -0.05, ArrowDown: -0.05, ArrowRight: 0.05, ArrowUp: 0.05, PageDown: -0.2, PageUp: 0.2 };
    if (ev.key in sauts) this.regler(v + sauts[ev.key]);
    else if (ev.key === "Home") this.regler(0);
    else if (ev.key === "End") this.regler(1);
    else return false;
    return true;
  }

  // Raccourcis : actifs quand le lecteur est en grand ou a le focus.
  touche(ev) {
    if (ev.defaultPrevented || ev.ctrlKey || ev.metaKey || ev.altKey) return;
    const dedans = this.matches(":focus-within");
    if (this.mode !== "grand" && !dedans) return;
    const origine = ev.composedPath()[0];
    if (origine instanceof HTMLElement && (origine.isContentEditable || /^(INPUT|TEXTAREA|SELECT)$/.test(origine.tagName))) return;
    if (this.file?.touche(ev)) {
      ev.preventDefault();
      this.activite();
      return;
    }
    const surBouton = origine instanceof HTMLButtonElement;
    const v = this.video;
    switch (ev.key) {
      case " ":
        // Sur un bouton, l’espace l’active déjà.
        if (surBouton) return;
        this.basculer();
        break;
      case "k":
      case "K":
        this.basculer();
        break;
      case "ArrowLeft":
        this.deplacer(v.currentTime - PAS);
        break;
      case "ArrowRight":
        this.deplacer(v.currentTime + PAS);
        break;
      case "j":
      case "J":
        this.deplacer(v.currentTime - PAS_LONG);
        break;
      case "l":
      case "L":
        this.deplacer(v.currentTime + PAS_LONG);
        break;
      case "ArrowUp":
        if (this.mode !== "grand") return;
        this.regler((v.muted ? 0 : v.volume) + 0.05);
        break;
      case "ArrowDown":
        if (this.mode !== "grand") return;
        this.regler((v.muted ? 0 : v.volume) - 0.05);
        break;
      case "m":
      case "M":
        v.muted = !v.muted;
        break;
      case "f":
      case "F":
        if (this.boutons["plein-ecran"].hidden) return;
        this.pleinEcran();
        break;
      case "Escape":
        // En plein écran, le navigateur en sort lui-même.
        if (document.fullscreenElement || this.mode !== "grand") return;
        this.reduire();
        break;
      default:
        return;
    }
    ev.preventDefault();
    this.activite();
  }

  // En grand, les commandes s’effacent pendant la lecture sans activité.
  activite() {
    this.removeAttribute("inactif");
    clearTimeout(this.minuteur);
    this.minuteur = setTimeout(() => {
      if (this.mode === "grand" && !this.video.paused && !this.file?.occupe && !this.commandes.matches(":focus-within, :hover")) this.toggleAttribute("inactif", true);
    }, INACTIVITE);
  }

  etatLecture() {
    const enCours = !this.video.paused && !this.video.ended;
    this.toggleAttribute("en-lecture", enCours);
    this.boutons.lecture.setAttribute("aria-label", enCours ? "Pause" : "Lecture");
    accorderBoutons();
    this.activite();
  }

  etatPosition() {
    const v = this.video;
    const d = Number.isFinite(v.duration) ? v.duration : 0;
    const t = v.currentTime || 0;
    let chargee = 0;
    for (let i = 0; i < v.buffered.length; i++) {
      if (v.buffered.start(i) <= t && t <= v.buffered.end(i)) chargee = v.buffered.end(i);
    }
    this.barre.style.setProperty("--lue", d > 0 ? String(t / d) : "0");
    this.barre.style.setProperty("--chargee", d > 0 ? String(chargee / d) : "0");
    this.position.textContent = duree(t);
    this.total.textContent = d > 0 ? duree(d) : "--:--";
    this.barre.setAttribute("aria-valuemax", String(Math.floor(d)));
    this.barre.setAttribute("aria-valuenow", String(Math.floor(t)));
    this.barre.setAttribute("aria-valuetext", `${duree(t)} sur ${d > 0 ? duree(d) : "durée inconnue"}`);
  }

  etatVolume() {
    const v = this.video;
    const niveau = v.muted ? 0 : v.volume;
    this.volume.style.setProperty("--lue", String(niveau));
    this.volume.setAttribute("aria-valuenow", String(Math.round(niveau * 100)));
    this.volume.setAttribute("aria-valuetext", v.muted ? "son coupé" : `${Math.round(niveau * 100)} %`);
    this.toggleAttribute("muet", v.muted || v.volume === 0);
    this.boutons.muet.setAttribute("aria-pressed", String(v.muted));
    this.boutons.muet.setAttribute("aria-label", v.muted ? "Rétablir le son" : "Couper le son");
    try {
      localStorage.setItem(CLE_VOLUME, JSON.stringify({ volume: v.volume, muet: v.muted }));
    } catch {
      /* stockage indisponible : le réglage vaut pour cette page */
    }
  }

  restaurerVolume() {
    try {
      const r = JSON.parse(localStorage.getItem(CLE_VOLUME) || "null");
      if (r && typeof r.volume === "number") this.video.volume = Math.min(Math.max(r.volume, 0), 1);
      if (r && typeof r.muet === "boolean") this.video.muted = r.muet;
    } catch {
      /* valeur absente ou illisible : réglages par défaut */
    }
  }

  etatPleinEcran() {
    const plein = document.fullscreenElement === this;
    this.toggleAttribute("plein-ecran", plein);
    this.boutons["plein-ecran"].setAttribute("aria-label", plein ? "Quitter le plein écran" : "Plein écran");
  }

  erreur() {
    const e = this.video.error;
    if (!e || e.code === e.MEDIA_ERR_ABORTED) return;
    const textes = {
      [e.MEDIA_ERR_NETWORK]: "Le fichier n’a pas pu être chargé depuis Mosaune.",
      [e.MEDIA_ERR_DECODE]: "Ce navigateur n’a pas pu décoder cette vidéo.",
      [e.MEDIA_ERR_SRC_NOT_SUPPORTED]: "Ce navigateur ne sait pas lire ce fichier : format ou codec non pris en charge. La conversion sur le serveur n’existe pas encore.",
    };
    this.perdue = e.code === e.MEDIA_ERR_NETWORK ? this.video.currentTime : 0;
    this.dire(textes[e.code] || "La lecture a échoué.");
    this.toggleAttribute("erreur", true);
    this.etatLecture();
    this.file?.echoue(e.code);
  }

  dire(texte) {
    this.message.textContent = texte;
    this.message.hidden = false;
  }
}

// ——— Boutons de la page ———

let lecteurOuvert = null;
let demande = null; // de file, en attente de réponse : { adresse, controle }

// Par élément : l’adresse de sa vidéo, lue quand sa page arrive (l’adresse du
// document peut changer avant qu’elle ne parte), et les noms donnés par la
// page. Un nom changé depuis par la page remplace celui qui est retenu.
const connus = new WeakMap();
const DE_FILE = "[data-mosaune-file]";

function connu(el) {
  const src = el.matches(DE_FILE) ? el.dataset.mosauneFile : el.dataset.src;
  let c = connus.get(el);
  if (!c || c.src !== src) {
    c = { src, adresse: new URL(src, location.href).href, noms: c?.noms || {} };
    connus.set(el, c);
  }
  return c;
}

const etatDe = (el, { adresse }) => (el.matches(DE_FILE) ? lecteurOuvert?.file : lecteurOuvert)?.etatDe(adresse) || null;

function nommer(el, noms, etat) {
  const attributs = ["aria-label", "title"].filter((a) => el.hasAttribute(a));
  const court = el.hasAttribute("title") || !attributs.length;
  if (!attributs.length && !el.childElementCount) attributs.push("");
  const titre = el.dataset.titre || "la vidéo";
  const voulu = etat === "en-cours" ? (court ? "Pause" : `Mettre en pause ${titre}`) : court ? "Reprendre" : `Reprendre ${titre}`;
  for (const a of attributs) {
    const vu = a ? el.getAttribute(a) : el.textContent;
    if (!noms[a] || vu !== noms[a].pose) noms[a] = { page: vu };
    const nom = (noms[a].pose = etat ? voulu : noms[a].page);
    if (nom === vu) continue;
    if (a) el.setAttribute(a, nom);
    else el.textContent = nom;
  }
}

function accorderBoutons() {
  for (const el of document.querySelectorAll(`[data-mosaune-lire], ${DE_FILE}`)) {
    const c = connu(el);
    const etat = etatDe(el, c);
    if (etat) el.dataset.mosauneLecture = etat;
    else delete el.dataset.mosauneLecture;
    nommer(el, c.noms, etat);
  }
}
// La page est en place, mais pas encore montrée.
document.addEventListener("mosaune:page", accorderBoutons);
accorderBoutons();

if (!customElements.get("mosaune-lecteur")) customElements.define("mosaune-lecteur", Lecteur);

function lecteur() {
  let el = document.getElementById("mosaune-lecteur");
  if (!el) {
    el = document.createElement("mosaune-lecteur");
    el.id = "mosaune-lecteur";
    el.setAttribute("data-mosaune-persistant", "");
    document.body.append(el);
  }
  return el;
}

// Une seule demande à la fois : la plus récente. Une commande de lecture ou la
// fermeture du lecteur abandonne celle qui attend (annulerDemande). Le délai
// couvre tout : scripts, feuille de style et liste ; ce qui arrive après
// l’abandon ne lance rien.
async function lancerFile(cible, adresse) {
  if (demande?.adresse === adresse) return; // double clic
  demande?.controle.abort();
  const moi = (demande = { adresse, controle: new AbortController() });
  const { signal } = moi.controle;
  const abandon = new Promise((_, rejeter) => signal.addEventListener("abort", () => rejeter(signal.reason), { once: true }));
  const delai = setTimeout(() => moi.controle.abort(), ATTENTE_FILE);
  const preparation = async () => {
    const [{ demander }, { Enchainement, preparer }] = await Promise.all([import("./file.js"), import("./enchainement.js")]);
    const [file] = await Promise.all([demander(adresse, signal), preparer()]);
    return { file, Enchainement };
  };
  cible.setAttribute("aria-busy", "true");
  try {
    const { file, Enchainement } = await Promise.race([preparation(), abandon]);
    if (demande !== moi) return;
    demande = null; // arrivée
    const l = lecteur();
    l.file ??= new Enchainement(l);
    l.file.lancer(file);
  } catch (e) {
    if (demande !== moi) return;
    // Un Refus (file.js) porte un texte fait pour être montré.
    const texte = e?.constructor?.name === "Refus" ? e.message : "La file de lecture n’a pas pu être chargée.";
    document.dispatchEvent(new CustomEvent("mosaune:notifier", { detail: { texte, type: "erreur" } }));
  } finally {
    clearTimeout(delai);
    if (demande === moi) demande = null;
    if (demande?.adresse !== adresse) cible.removeAttribute("aria-busy");
  }
}

document.addEventListener("click", (ev) => {
  const cible = ev.target instanceof Element ? ev.target.closest(`[data-mosaune-lire], ${DE_FILE}`) : null;
  if (!cible || ev.defaultPrevented) return;
  ev.preventDefault();
  const c = connu(cible);
  const { adresse } = c;
  const etat = etatDe(cible, c);
  if (cible.matches(DE_FILE)) {
    if (etat) lecteurOuvert.file.basculer();
    else lancerFile(cible, adresse);
  } else if (etat) lecteurOuvert.basculer();
  else lecteur().lire({ adresse, titre: cible.dataset.titre, type: cible.dataset.type });
});
