import { equiperDeroulant } from "/noyau/deroulant.js";

// Comportements communs des pages de Mosaune, appliqués à tout élément
// concerné, y compris ceux ajoutés plus tard (fiche en ligne, page chargée
// sur place) :
//
// - .mosaune-rangee : rangée défilante sans barre de défilement. Au survol
//   de la souris, ou au clavier, une flèche de chaque côté où il reste du
//   contenu la fait défiler d'une largeur. La molette verticale, pointeur
//   sur la rangée, la fait défiler en largeur ; arrivée au bout, elle rend
//   le défilement à la page ; elle agit aussi au-dessus des flèches. Les
//   cartes s'aimantent au doigt seulement. Le glissement au doigt, le pavé
//   tactile et le passage au clavier d'un lien à l'autre restent ceux du
//   navigateur.
// - <html data-mosaune-pointeur="souris|tactile"> : le dernier pointeur
//   utilisé. Les commandes montrées au survol (flèches des rangées, rond de
//   lecture sur l'affiche) suivent ce pointeur réel, pas la déclaration du
//   navigateur (hover: none), fausse sur les appareils hybrides : souris,
//   elles viennent au survol ; doigt, elles ne restent pas affichées.
// - .mosaune-repliable : texte limité à la place que lui donne la page (sa
//   hauteur vient du thème et de la mise en page). S'il dépasse, et
//   seulement alors, un bouton discret « Voir plus » le montre en entier,
//   puis « Voir moins » le replie.
// - .mosaune-onglets : chaque .mosaune-onglet (attribut data-nom-onglet : son
//   nom) devient un onglet. Sans script, les panneaux restent les uns sous
//   les autres, chacun avec son titre.
// - form[data-mosaune-auto] : envoyé dès qu’un choix change. Sans script, un
//   bouton dans <noscript> l’envoie.
// - a[data-mosaune-regle="nom=valeur&…"][data-mosaune-forme="<id>"] : pose ces
//   valeurs dans ce formulaire et l’envoie, au lieu de suivre l’adresse. Des
//   actions rapprochées se cumulent ainsi, même si la page n’a pas encore
//   suivi la première ; une adresse, elle, date de la page affichée. Une
//   valeur sans champ en reçoit un, caché, gardé jusqu’à la page suivante, ou
//   jusqu’à ce que change le champ nommé par data-mosaune-tant-que.
//   data-mosaune-disposition="<id>" avec data-taille : la disposition de cette
//   liste change aussitôt, sans attendre le serveur, qui reçoit le nombre
//   d’éléments à garder (jusqua). Si la page demandée ne vient pas et que
//   celle-ci reste, ces réglages sont annulés.
// - [data-mosaune-ordonner] : liste que l’on range (ordonner.js).
// - form[data-mosaune-brouillon] : la saisie en cours n’est pas perdue en
//   changeant de page (brouillon.js).
// - input[data-mosaune-apercu] : image choisie montrée avant l’envoi, fichier
//   ou image proposée (apercu.js).
// - [data-mosaune-contenu="<adresse>"] : contenu demandé quand l’élément
//   devient visible (onglet ouvert), une seule fois. Un échec propose de
//   réessayer. Son contenu de départ sert d’attente et, sans script, de lien.
//   Une fois en place, il reçoit l’événement « mosaune:contenu ».
// - img[data-mosaune-repli="<adresse>"] : image montrée si celle de src ne
//   vient pas. L’image porte alors data-mosaune-replie.
// - a[data-mosaune-valider="<id d’un bouton>"] : si une case du formulaire de
//   ce bouton est cochée, le lien l’envoie au lieu de l’oublier.
// - select[data-mosaune-deroulant] : menu déroulant de Mosaune (deroulant.js).
// - [data-mosaune-suite="<id>"] : contient un lien vers la même page avec
//   plus d’éléments. Quand il approche de l’écran, les éléments qui manquent
//   à la liste <id> sont ajoutés (paramètre depuis=<nombre affiché>) et
//   l’adresse suit, pour qu’un retour arrière retrouve la même longueur. Sans
//   script, ou après un échec, le lien fonctionne normalement.
//   Si le classement peut changer entre deux chargements, la liste porte
//   data-mosaune-classement (empreinte des éléments envoyés, dans l’ordre) et
//   data-mosaune-avant (la même, de ceux d’avant depuis). Quand elles ne se
//   suivent plus, toute la liste est redemandée : aucun élément n’est répété
//   ni oublié.
//   [data-mosaune-suivi][id] : contenu mis à jour à chaque chargement (nombre
//   de résultats, choix d’un filtre) ; l’élément reste, et garde le focus.

const reduit = matchMedia("(prefers-reduced-motion: reduce)");

function bouton(sens, nom) {
  const b = document.createElement("button");
  b.type = "button";
  b.className = `mosaune-rangee-fleche mosaune-rangee-${sens}`;
  b.dataset.icone = sens === "avant" ? "droite" : "gauche";
  b.setAttribute("aria-label", nom);
  b.title = nom;
  b.tabIndex = -1; // le clavier passe déjà par les liens de la rangée
  return b;
}

function equiperRangee(rangee) {
  rangee.dataset.mosauneEquipee = "";
  const cadre = document.createElement("div");
  cadre.className = "mosaune-rangee-cadre";
  const arriere = bouton("arriere", "Défiler vers la gauche");
  const avant = bouton("avant", "Défiler vers la droite");
  // Déplacer la rangée remettrait son défilement au début.
  const position = rangee.scrollLeft;
  rangee.before(cadre);
  cadre.append(arriere, rangee, avant);
  rangee.scrollLeft = position;
  const etat = () => {
    const max = rangee.scrollWidth - rangee.clientWidth - 2;
    arriere.hidden = rangee.scrollLeft <= 2;
    avant.hidden = rangee.scrollLeft >= max;
  };
  const defiler = (sens) => {
    rangee.scrollBy({ left: sens * rangee.clientWidth * 0.85, behavior: reduit.matches ? "auto" : "smooth" });
  };
  arriere.addEventListener("click", () => defiler(-1));
  avant.addEventListener("click", () => defiler(1));
  rangee.addEventListener("scroll", etat, { passive: true });
  // Sur tout le cadre : la molette au-dessus d'une flèche fait aussi
  // défiler la rangée.
  cadre.addEventListener("wheel", (ev) => molette(rangee, ev), { passive: false });
  new ResizeObserver(etat).observe(rangee);
  // Contenu ajouté ou retiré plus tard (rangée remplie après coup).
  new MutationObserver(etat).observe(rangee, { childList: true });
  etat();
}

// Molette verticale sur une rangée : défilement en largeur, tant qu'il en
// reste dans ce sens ; au bout, la page défile. Ce passage est fait ici : tous
// les navigateurs ne rendent pas d'eux-mêmes la molette à la page au-dessus
// d'une rangée qui ne défile qu'en largeur (Chrome sous Linux le refuse). Un
// geste surtout horizontal (pavé tactile, molette inclinable), Ctrl (zoom)
// ou Maj (le navigateur le fait déjà) sont laissés au navigateur.
function molette(rangee, ev) {
  if (ev.ctrlKey || ev.shiftKey || Math.abs(ev.deltaX) >= Math.abs(ev.deltaY) || ev.deltaY === 0) return;
  // Une molette vient de la souris (ou du pavé tactile), même sans mouvement
  // avant : l'aimantation, propre au doigt, est levée avant de défiler.
  if (document.documentElement.dataset.mosaunePointeur !== "souris") document.documentElement.dataset.mosaunePointeur = "souris";
  const pas = ev.deltaY * (ev.deltaMode === 1 ? 40 : ev.deltaMode === 2 ? innerHeight : 1);
  const max = rangee.scrollWidth - rangee.clientWidth;
  if ((pas < 0 && rangee.scrollLeft > 0.5) || (pas > 0 && rangee.scrollLeft < max - 1)) {
    ev.preventDefault();
    rangee.scrollLeft = Math.max(0, Math.min(max, rangee.scrollLeft + pas));
    return;
  }
  // Au bout : la page, ou le conteneur qui défile en hauteur, s'il peut
  // encore défiler dans ce sens ; sinon le navigateur fait comme d'habitude.
  const page = conteneurVertical(rangee);
  const reste = page.scrollHeight - page.clientHeight;
  if ((pas < 0 && page.scrollTop <= 0) || (pas > 0 && page.scrollTop >= reste - 1)) return;
  ev.preventDefault();
  page.scrollBy({ top: pas, behavior: "auto" });
}

// Le plus proche ancêtre qui défile en hauteur, sinon la page.
function conteneurVertical(el) {
  for (let p = el.parentElement; p && p !== document.body && p !== document.documentElement; p = p.parentElement) {
    const y = getComputedStyle(p).overflowY;
    if ((y === "auto" || y === "scroll") && p.scrollHeight > p.clientHeight + 1) return p;
  }
  return document.scrollingElement || document.documentElement;
}

// Le dernier pointeur utilisé. pointerdown précède le survol simulé d'un
// toucher : le rond de lecture ne s'allume pas sous le doigt.
function pointeur(ev) {
  const type = ev.pointerType === "mouse" ? "souris" : ev.pointerType === "touch" || ev.pointerType === "pen" ? "tactile" : "";
  if (type && document.documentElement.dataset.mosaunePointeur !== type) document.documentElement.dataset.mosaunePointeur = type;
}
document.addEventListener("pointerdown", pointeur, { capture: true, passive: true });
document.addEventListener("pointermove", pointeur, { capture: true, passive: true });

let suivant = 0;

// Texte repliable : le bouton suit le texte et n'apparaît que si le texte,
// replié, dépasse sa place. Il est recalculé quand la place change (taille
// de la fenêtre, contenu chargé ensuite).
function equiperRepliable(texte) {
  texte.dataset.mosauneEquipee = "";
  if (!texte.id) texte.id = `mosaune-repliable-${++suivant}`;
  const b = document.createElement("button");
  b.type = "button";
  b.className = "mosaune-repliable-bouton";
  b.setAttribute("aria-controls", texte.id);
  b.hidden = true;
  texte.after(b);
  const etat = () => {
    const deplie = texte.hasAttribute("data-deplie");
    b.textContent = deplie ? "Voir moins" : "Voir plus";
    b.setAttribute("aria-expanded", String(deplie));
    // Replié, le texte déborde-t-il de sa place ?
    if (!deplie) b.hidden = texte.scrollHeight <= texte.clientHeight + 1;
    // Le texte coupé s'efface vers le bas (thème : mosaune-repliable).
    texte.toggleAttribute("data-deborde", !deplie && !b.hidden);
  };
  b.addEventListener("click", () => {
    texte.toggleAttribute("data-deplie");
    etat();
    if (!texte.hasAttribute("data-deplie")) texte.scrollIntoView({ block: "nearest" });
  });
  new ResizeObserver(etat).observe(texte);
  new MutationObserver(etat).observe(texte, { childList: true, subtree: true, characterData: true });
  etat();
}

function equiperOnglets(boite) {
  const panneaux = [...boite.querySelectorAll(".mosaune-onglet")].filter((p) => p.closest(".mosaune-onglets") === boite);
  let liste = boite.querySelector(":scope > .mosaune-onglets-liste");
  if (panneaux.length === 0) return;
  const actif = boite.querySelector(":scope > .mosaune-onglets-liste [aria-selected='true']")?.getAttribute("aria-controls");
  if (!liste) {
    liste = document.createElement("div");
    liste.className = "mosaune-onglets-liste";
    liste.dataset.mosauneGenere = "";
    liste.setAttribute("role", "tablist");
    liste.setAttribute("aria-orientation", "vertical");
    boite.prepend(liste);
    liste.addEventListener("click", (ev) => {
      const b = ev.target instanceof Element ? ev.target.closest("[role='tab']") : null;
      if (b) choisir(boite, b.getAttribute("aria-controls"), true);
    });
    liste.addEventListener("keydown", (ev) => {
      const onglets = [...liste.querySelectorAll("[role='tab']")];
      const i = onglets.indexOf(document.activeElement);
      if (i < 0) return;
      const pas = { ArrowDown: 1, ArrowRight: 1, ArrowUp: -1, ArrowLeft: -1 }[ev.key];
      let j = null;
      if (pas) j = (i + pas + onglets.length) % onglets.length;
      else if (ev.key === "Home") j = 0;
      else if (ev.key === "End") j = onglets.length - 1;
      if (j === null) return;
      ev.preventDefault();
      choisir(boite, onglets[j].getAttribute("aria-controls"), true);
    });
  }
  liste.replaceChildren(
    ...panneaux.map((p) => {
      if (!p.id) p.id = `mosaune-onglet-${++suivant}`;
      p.setAttribute("role", "tabpanel");
      const b = document.createElement("button");
      b.type = "button";
      b.setAttribute("role", "tab");
      b.id = `${p.id}-onglet`;
      b.setAttribute("aria-controls", p.id);
      b.textContent = p.dataset.nomOnglet || p.id;
      p.setAttribute("aria-labelledby", b.id);
      return b;
    }),
  );
  boite.dataset.mosauneEquipee = "";
  choisir(boite, panneaux.some((p) => p.id === actif) ? actif : panneaux[0].id, false);
}

function choisir(boite, id, focus) {
  for (const b of boite.querySelectorAll(":scope > .mosaune-onglets-liste [role='tab']")) {
    const oui = b.getAttribute("aria-controls") === id;
    b.setAttribute("aria-selected", String(oui));
    b.tabIndex = oui ? 0 : -1;
    if (oui && focus) b.focus();
  }
  for (const p of boite.querySelectorAll(".mosaune-onglet")) {
    if (p.closest(".mosaune-onglets") === boite) p.hidden = p.id !== id;
  }
}

function equiperAuto(form) {
  form.dataset.mosauneEquipee = "";
  form.addEventListener("change", (ev) => {
    for (const c of form.querySelectorAll("input[data-mosaune-tant-que]")) if (c.dataset.mosauneTantQue === ev.target.name) c.remove();
    form.requestSubmit();
  });
  // Réglages envoyés, pas encore montrés : la page suivante retire la marque.
  form.addEventListener("submit", () => (form.dataset.mosauneEnvoye = ""));
}

// La page demandée n’est pas venue et celle-ci reste : ses commandes et sa
// disposition redeviennent celles de son adresse.
function annulerReglages() {
  for (const form of document.querySelectorAll("form[data-mosaune-envoye]")) {
    delete form.dataset.mosauneEnvoye;
    form.reset();
    for (const c of form.querySelectorAll("input[data-mosaune-tant-que]")) c.remove();
    for (const c of form.querySelectorAll("input[data-mosaune-serveur]")) {
      c.value = c.dataset.mosauneServeur;
      delete c.dataset.mosauneServeur;
    }
    for (const s of form.querySelectorAll("select")) s.dispatchEvent(new CustomEvent("mosaune:accorde"));
  }
  for (const liste of document.querySelectorAll("[data-mosaune-provisoire]")) {
    disposer(liste, liste.dataset.mosauneProvisoire);
    delete liste.dataset.mosauneProvisoire;
  }
}
document.addEventListener("mosaune:reprise", annulerReglages);

// Change la disposition d’une liste. Ce que l’on regarde ne bouge pas, si la
// liste a défilé.
function disposer(liste, taille) {
  const repere = liste.getBoundingClientRect().top < 0 ? [...liste.children].find((n) => n.getBoundingClientRect().bottom > 0) : null;
  const haut = repere?.getBoundingClientRect().top;
  liste.dataset.taille = taille;
  if (repere) window.scrollBy({ top: repere.getBoundingClientRect().top - haut, behavior: "instant" });
  for (const lien of document.querySelectorAll(`a[data-mosaune-disposition="${CSS.escape(liste.id)}"]`)) {
    if (lien.dataset.taille === taille) lien.setAttribute("aria-current", "true");
    else lien.removeAttribute("aria-current");
  }
}

// Avant la navigation (mosaune.js), qui laisse un clic déjà traité.
document.addEventListener(
  "click",
  (ev) => {
    if (ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
    const lien = ev.target instanceof Element ? ev.target.closest("a[data-mosaune-regle]") : null;
    const form = lien && document.getElementById(lien.dataset.mosauneForme);
    if (!(form instanceof HTMLFormElement)) return;
    ev.preventDefault();
    const cacher = (nom, valeur) => {
      const champ = document.createElement("input");
      champ.type = "hidden";
      champ.name = nom;
      champ.value = valeur;
      form.append(champ);
      return champ;
    };
    for (const [nom, valeur] of new URLSearchParams(lien.dataset.mosauneRegle)) {
      let champ = form.elements.namedItem(nom);
      if (!champ) {
        champ = cacher(nom, valeur);
        champ.dataset.mosauneTantQue = lien.dataset.mosauneTantQue || "";
      } else if (champ.type === "hidden") {
        champ.dataset.mosauneServeur ??= champ.value;
      }
      champ.value = valeur;
      if (champ instanceof HTMLSelectElement) champ.dispatchEvent(new CustomEvent("mosaune:accorde"));
    }
    const dispose = document.getElementById(lien.dataset.mosauneDisposition || "");
    const jusqua = dispose && cacher("jusqua", String(dispose.children.length));
    form.requestSubmit(); // données lues et position notée pendant cet appel
    jusqua?.remove();
    if (dispose && lien.dataset.taille) {
      dispose.dataset.mosauneProvisoire ??= dispose.dataset.taille;
      disposer(dispose, lien.dataset.taille);
    }
  },
  { capture: true },
);

// Page gardée telle quelle par le navigateur : le choix qui l’a fait quitter
// n’est pas celui de la liste qu’elle montre.
window.addEventListener("pageshow", (ev) => {
  if (ev.persisted) for (const f of document.querySelectorAll("form[data-mosaune-auto]")) f.reset();
});

// Remplace la liste par celle du serveur, sans bouger ce que l’on regarde.
function reprendreListe(liste, neuve) {
  const repere = [...liste.children].find((n) => n.getBoundingClientRect().bottom > 0);
  const cle = (n) => n?.querySelector("a[href]")?.getAttribute("href");
  const memeQue = (href) => href && [...liste.children].find((n) => cle(n) === href);
  const [vu, haut] = [cle(repere), repere?.getBoundingClientRect().top];
  const choisi = liste.contains(document.activeElement) ? document.activeElement.getAttribute("href") : null;
  liste.replaceChildren(...[...(neuve?.children || [])].map((n) => document.adoptNode(n)));
  const place = memeQue(vu);
  if (place) window.scrollBy({ top: place.getBoundingClientRect().top - haut, behavior: "instant" });
  memeQue(choisi)?.querySelector("a[href]").focus({ preventScroll: true });
}

// Une page qui s’en va, ou pas encore montrée, ne se prolonge pas : l’adresse
// n’est pas la sienne.
const enAttente = (el) => el.closest("[inert]") !== null || document.querySelector("main[data-mosaune-arrive]") !== null;

// Une page vient d’être montrée, accordée, ou reprend sa place : ses listes
// regardent de nouveau si la suite est proche, celles retirées sont oubliées.
const suites = new Map();
document.addEventListener("mosaune:depart", () => {
  for (const [bloc, veille] of suites) {
    veille.disconnect();
    if (bloc.isConnected) veille.observe(bloc);
    else suites.delete(bloc);
  }
});

function equiperSuite(bloc) {
  bloc.dataset.mosauneEquipee = "";
  let encours = false;
  const veille = new IntersectionObserver((vus) => vus.some((v) => v.isIntersecting) && charger(), { rootMargin: "800px 0px" });
  async function charger() {
    const lien = bloc.querySelector("a[href]");
    const page = bloc.closest("main") || document;
    const liste = page.querySelector(`#${CSS.escape(bloc.dataset.mosauneSuite)}`);
    if (encours || !lien || !liste || enAttente(bloc)) return;
    encours = true;
    bloc.setAttribute("aria-busy", "true");
    const cible = new URL(lien.href);
    const demande = new URL(cible);
    demande.searchParams.set("depuis", String(liste.children.length));
    const lire = async (adresse) => {
      const reponse = await fetch(adresse, { credentials: "same-origin", headers: { Accept: "text/html" } });
      if (!reponse.ok) throw new Error(String(reponse.status));
      return new DOMParser().parseFromString(await reponse.text(), "text/html");
    };
    let doc, neuve, change;
    try {
      doc = await lire(demande);
      neuve = doc.getElementById(liste.id);
      change = neuve?.dataset.mosauneAvant !== liste.dataset.mosauneClassement;
      if (change) {
        doc = await lire(cible);
        neuve = doc.getElementById(liste.id);
      }
    } catch {
      veille.disconnect(); // le lien reste, à cliquer
      suites.delete(bloc);
      bloc.removeAttribute("aria-busy");
      return;
    }
    // La page a pu changer pendant la demande.
    if (!bloc.isConnected || !liste.isConnected || enAttente(bloc)) {
      encours = false;
      bloc.removeAttribute("aria-busy");
      return;
    }
    const recus = [...(neuve?.children || [])];
    if (change) reprendreListe(liste, neuve);
    else liste.append(...recus.map((n) => document.adoptNode(n)));
    // Un élément a pu entrer ou sortir plus loin que ceux déjà affichés. Sans
    // changement, rien n’est touché : un nombre identique n’est pas relu.
    // Copiés, pas déplacés un à un : une liste de choix y perdrait le sien.
    for (const s of page.querySelectorAll("[data-mosaune-suivi][id]")) {
      const suivi = doc.getElementById(s.id);
      if (suivi && suivi.innerHTML !== s.innerHTML) s.replaceChildren(...[...suivi.childNodes].map((n) => document.importNode(n, true)));
    }
    if (neuve?.dataset.mosauneClassement) liste.dataset.mosauneClassement = neuve.dataset.mosauneClassement;
    const vue = page.querySelector("[data-mosaune-adresse]");
    if (vue) vue.dataset.mosauneAdresse = cible.href;
    history.replaceState(history.state, "", cible);
    document.dispatchEvent(new CustomEvent("mosaune:adresse"));
    const suivante = doc.querySelector(`[data-mosaune-suite="${CSS.escape(liste.id)}"] a[href]`);
    bloc.removeAttribute("aria-busy");
    encours = false;
    if (!suivante || recus.length === 0) {
      veille.disconnect();
      suites.delete(bloc);
      bloc.remove();
      return;
    }
    lien.href = new URL(suivante.getAttribute("href"), cible).href;
    // Toujours en vue après l’ajout : l’observateur le dit à nouveau.
    veille.unobserve(bloc);
    veille.observe(bloc);
  }
  suites.set(bloc, veille);
  veille.observe(bloc);
}

// Un choix coché puis abandonné (Annuler, croix, Échap, clic à côté) ne doit
// pas attendre la fois suivante. Les cases d'un tel formulaire sont inactives
// dans la page du serveur : sans ce script, aucun choix destructif.
function remettreANeuf(fenetre) {
  for (const f of fenetre.querySelectorAll("form[data-mosaune-vierge]")) {
    f.reset();
    for (const c of f.querySelectorAll('input[type="checkbox"]')) c.disabled = false;
  }
}
// À l'ouverture ; beforetoggle ne remonte pas, d'où la capture.
document.addEventListener("beforetoggle", (ev) => {
  if (ev.newState === "open" && ev.target instanceof Element) remettreANeuf(ev.target);
}, { capture: true });
// Une fenêtre ouverte avant l'arrivée de ce script.
for (const fenetre of document.querySelectorAll("[popover]:popover-open")) remettreANeuf(fenetre);

// Sur un écran étroit, la page en cours d’une rubrique est amenée en vue dans
// la rangée des onglets : une fois par page, sans contrarier un défilement.
const pagesVues = new WeakMap();
function montrerPage(rang) {
  const lien = rang.querySelector('a[aria-current="page"]');
  if (!lien || !rang.clientWidth || pagesVues.get(rang) === lien.href) return;
  pagesVues.set(rang, lien.href);
  const [l, r] = [lien.getBoundingClientRect(), rang.getBoundingClientRect()];
  if (l.left < r.left) rang.scrollLeft += l.left - r.left - 24;
  else if (l.right > r.right) rang.scrollLeft += l.right - r.right + 24;
}

function tout() {
  for (const p of document.querySelectorAll("[data-mosaune-pages] > ul")) montrerPage(p);
  for (const s of document.querySelectorAll("select[data-mosaune-deroulant]:not([data-mosaune-equipee])")) equiperDeroulant(s);
  for (const f of document.querySelectorAll("form[data-mosaune-auto]:not([data-mosaune-equipee])")) equiperAuto(f);
  const ordres = document.querySelectorAll("[data-mosaune-ordonner]:not([data-mosaune-equipee])");
  if (ordres.length) import("/noyau/ordonner.js").then(({ equiperOrdre }) => ordres.forEach((o) => "mosauneEquipee" in o.dataset || equiperOrdre(o)), () => {});
  const brouillons = document.querySelectorAll("form[data-mosaune-brouillon]:not([data-mosaune-equipee])");
  if (brouillons.length) import("/noyau/brouillon.js").then(({ equiperBrouillon }) => brouillons.forEach((f) => "mosauneEquipee" in f.dataset || equiperBrouillon(f)), () => {});
  const apercus = document.querySelectorAll("input[data-mosaune-apercu]:not([data-mosaune-equipee])");
  if (apercus.length) import("/noyau/apercu.js").then(({ equiperApercu }) => apercus.forEach((c) => "mosauneEquipee" in c.dataset || equiperApercu(c)), () => {});
  for (const c of document.querySelectorAll("[data-mosaune-contenu]:not([data-mosaune-equipee])")) equiperContenu(c);
  // En erreur avant que ce script n’écoute.
  for (const i of document.querySelectorAll("img[data-mosaune-repli]")) if (i.complete && i.src && i.naturalWidth === 0) replier(i);
  for (const s of document.querySelectorAll("[data-mosaune-suite]:not([data-mosaune-equipee])")) equiperSuite(s);
  for (const r of document.querySelectorAll(".mosaune-rangee:not([data-mosaune-equipee])")) equiperRangee(r);
  for (const t of document.querySelectorAll(".mosaune-repliable:not([data-mosaune-equipee])")) equiperRepliable(t);
  for (const o of document.querySelectorAll(".mosaune-onglets")) {
    const nombre = [...o.querySelectorAll(".mosaune-onglet")].filter((p) => p.closest(".mosaune-onglets") === o).length;
    if (Number(o.dataset.mosauneOnglets || -1) !== nombre) {
      o.dataset.mosauneOnglets = String(nombre);
      equiperOnglets(o);
    }
  }
}

// Sur window : avant que le lien ne soit suivi.
window.addEventListener("click", (ev) => {
  if (ev.button !== 0 || ev.metaKey || ev.ctrlKey || ev.shiftKey || ev.altKey) return;
  const lien = ev.target instanceof Element ? ev.target.closest("a[data-mosaune-valider]") : null;
  const bouton = lien?.closest("main")?.querySelector(`#${CSS.escape(lien.dataset.mosauneValider)}`);
  if (!bouton?.form?.querySelector('input[type="checkbox"]:checked:not(:disabled)')) return;
  ev.preventDefault();
  bouton.form.requestSubmit(bouton);
}, { capture: true });

// L’image choisie manque : l’autre prend sa place, une seule fois.
function replier(img) {
  const autre = img.dataset.mosauneRepli;
  delete img.dataset.mosauneRepli;
  img.dataset.mosauneReplie = "";
  img.src = autre;
}
document.addEventListener("error", (ev) => ev.target instanceof HTMLImageElement && ev.target.dataset.mosauneRepli && replier(ev.target), { capture: true });

function equiperContenu(el) {
  el.dataset.mosauneEquipee = "";
  const attente = [...el.childNodes];
  let encours = false;
  const veille = new IntersectionObserver((vus) => vus.some((v) => v.isIntersecting) && charger());
  async function charger() {
    if (encours) return;
    encours = true;
    veille.disconnect();
    el.replaceChildren(...attente);
    el.setAttribute("aria-busy", "true");
    let recu = null;
    try {
      const reponse = await fetch(new URL(el.dataset.mosauneContenu, location.href), { credentials: "same-origin", headers: { Accept: "text/html" } });
      if (reponse.ok) recu = new DOMParser().parseFromString(await reponse.text(), "text/html").body;
    } catch {
      // Dit plus bas.
    }
    encours = false;
    el.removeAttribute("aria-busy");
    if (recu) {
      el.dataset.mosauneGarder = ""; // un réglage de la page ne le redemande pas
      el.replaceChildren(...[...recu.childNodes].map((n) => document.adoptNode(n)));
      el.dispatchEvent(new CustomEvent("mosaune:contenu", { bubbles: true }));
      return;
    }
    const texte = document.createElement("p");
    texte.className = "mosaune-discret";
    texte.setAttribute("role", "status");
    texte.textContent = "Le contenu n’a pas pu être chargé. ";
    const encore = document.createElement("button");
    encore.type = "button";
    encore.className = "mosaune-bouton";
    encore.textContent = "Réessayer";
    encore.addEventListener("click", charger);
    texte.append(encore);
    el.replaceChildren(texte);
  }
  veille.observe(el);
}

let prevu = false;
new MutationObserver(() => {
  if (prevu) return;
  prevu = true;
  queueMicrotask(() => {
    prevu = false;
    tout();
  });
}).observe(document.documentElement, { childList: true, subtree: true });
tout();
