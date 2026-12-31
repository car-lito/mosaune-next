// Fiche TMDB dans la page d’un film ou d’une personne
// ([data-mosaune-fiche-personne], data-reference : son identifiant TMDB).
// Chaque élément [data-mosaune-fiche-film]
// reçoit la fiche, ou un message : data-element désigne un film de la
// bibliothèque (sa référence dans l’index du noyau), data-reference un film
// TMDB quelconque ; data-externe est l’adresse des pages des films absents
// de la bibliothèque. La page locale reste utilisable sans fiche.
//
// Le module ne s’exécute qu’une fois par document : les pages chargées sur
// place par /noyau/mosaune.js sont traitées à l’événement « mosaune:page ».

// Deux pages coexistent pendant une navigation : tout ce qui est cherché ou
// rempli l’est dans la page de l’élément, jamais dans tout le document.

const base = new URL(".", import.meta.url);

const pageDe = (el) => el.closest("main") || document.body;

async function texteHTML(adresse, signal) {
  const reponse = await fetch(adresse, { signal, credentials: "same-origin", headers: { Accept: "text/html" } });
  if (!(reponse.headers.get("Content-Type") || "").startsWith("text/html")) throw new Error("type");
  return reponse.text();
}

// Les demandes en cours, chacune avec l’élément qui l’attend : quitter la
// page les annule.
const demandes = new Set();

// Le texte, ou null : échec, délai passé ou page quittée.
async function demander(el, adresse, fin) {
  const demande = { el, controle: new AbortController() };
  const minuterie = setTimeout(() => demande.controle.abort(), Math.max(0, fin - performance.now()));
  demandes.add(demande);
  try {
    return await texteHTML(adresse, demande.controle.signal);
  } catch {
    return null;
  } finally {
    clearTimeout(minuterie);
    demandes.delete(demande);
  }
}

// Le fragment vient de Mosaune, déjà échappé ; DOMParser n’exécute rien.
function noeuds(texte) {
  const doc = new DOMParser().parseFromString(texte, "text/html");
  return [...doc.body.childNodes].map((n) => document.adoptNode(n));
}

// Au-delà de ces délais, comptés depuis l’ouverture, l’attente se termine :
// sans fiche (message), ou avec les images qui finiront d’arriver à leur
// place. Le noyau montre la page à dix secondes quoi qu’il arrive.
const DELAI_FICHE = 8000;
const DELAI_IMAGES = 4000;
const DELAI_TOTAL = 9000;

// Une page sans écran de chargement a pu placer l’indicateur d’attente du noyau là où la fiche
// viendra ([data-mosaune-attente]) : il est retiré quand la fiche arrive ou
// que la recherche s’arrête, quel qu’en soit le résultat.
function finAttente(el) {
  const zones = [el, ...[...PLACES].map((nom) => pageDe(el).querySelector(`[data-mosaune-fiche-${nom}]`))];
  for (const zone of zones) for (const marque of zone?.querySelectorAll("[data-mosaune-attente]") || []) marque.remove();
}

// Charge une image de la fiche avant de la montrer : « pret », « absent »
// (erreur) ou « lent » (pas encore là au bout du délai).
function attendreImage(src, delai) {
  return new Promise((fin) => {
    const image = new Image();
    const minuterie = setTimeout(() => fin("lent"), delai);
    image.src = src;
    image.decode().then(
      () => (clearTimeout(minuterie), fin("pret")),
      () => (clearTimeout(minuterie), fin(image.complete && image.naturalWidth > 0 ? "pret" : "absent")),
    );
  });
}

// Une image qui manque, tout de suite ou plus tard, laisse la page locale :
// la jaquette et son titre, ou le titre en texte à la place d’un logo.
function sansImage(img) {
  if (img.classList.contains("mosaune-fiche-logo")) img.replaceWith(img.alt);
  else img.remove();
}

// La page à préparer (Shell.Waits) est montrée quand cet attribut part.
async function preparer(el) {
  el.dataset.mosauneFicheChargee = "";
  try {
    await remplir(el, performance.now());
  } finally {
    el.removeAttribute("data-mosaune-preparer");
  }
}

async function remplir(el, debut) {
  el.setAttribute("aria-busy", "true");
  const personne = el.hasAttribute("data-mosaune-fiche-personne");
  const adresse = new URL(personne ? "personnes/fiche" : "films/fiche", base);
  if (el.dataset.element) adresse.searchParams.set("element", el.dataset.element);
  else adresse.searchParams.set("reference", el.dataset.reference || "");
  if (el.dataset.externe) {
    const externe = new URL(el.dataset.externe, location.href);
    if (externe.origin === location.origin) adresse.searchParams.set("externe", externe.pathname);
  }
  const texte = await demander(el, adresse, debut + DELAI_FICHE);
  // La page a pu être quittée pendant la recherche.
  if (!el.isConnected) return;
  const page = pageDe(el);
  if (texte === null) {
    finAttente(el);
    el.removeAttribute("aria-busy");
    el.textContent = "La fiche TMDB n’a pas pu être chargée.";
    return;
  }
  // La fiche et ses images (affiche, fond, logo) sont montrées ensemble, une
  // fois les images chargées : la page ne change qu’une fois. Une image en
  // erreur est laissée de côté.
  const recu = document.createElement("div");
  recu.replaceChildren(...noeuds(texte));
  const images = [...recu.querySelectorAll('[data-mosaune-place="affiche"] img, [data-mosaune-place="fond"] img, [data-mosaune-place="titre"] img')];
  const etats = await Promise.all(images.map((img) => attendreImage(img.src, Math.min(DELAI_IMAGES, debut + DELAI_TOTAL - performance.now()))));
  if (!el.isConnected) return;
  images.forEach((img, i) => {
    if (etats[i] === "absent") sansImage(img);
    else img.addEventListener("error", () => sansImage(img), { once: true });
  });
  finAttente(el);
  el.removeAttribute("aria-busy");
  el.replaceChildren(...recu.childNodes);
  // Les éléments data-mosaune-place donnent leur contenu aux emplacements de
  // la page (affiche, titre, onglets…). Sans emplacement, ils sont retirés.
  // Ce que l’utilisateur a choisi dans la page (data-mosaune-personnalise)
  // passe avant TMDB : le titre, et chaque fait (data-mosaune-fait) choisi.
  // Un logo choisi dans TMDB reste montré à la place du titre, avec le
  // titre choisi pour texte. Le titre de TMDB, s’il diffère, est rappelé
  // sous le titre comme venant de TMDB. L’affiche se pose sur la jaquette
  // locale, qui reste dessous si l’image vient à manquer.
  let titreTMDB = "";
  for (const morceau of el.querySelectorAll("[data-mosaune-place]")) {
    const nom = morceau.dataset.mosaunePlace;
    const place = PLACES.has(nom) ? page.querySelector(`[data-mosaune-fiche-${nom}]`) : null;
    // Les commandes de la page sont sous l’affiche (#21) : un logo garde sa
    // taille, la hauteur du titre ne les déplace pas.
    const logo = nom === "titre" && place ? morceau.querySelector("img.mosaune-fiche-logo") : null;
    if (place && nom === "affiche") {
      place.querySelectorAll("img").forEach((img) => img.remove());
      place.append(...morceau.childNodes);
    } else if (place && nom === "fond" && !morceau.querySelector("img")) {
      // Image absente : pas de fond.
    } else if (place && nom === "titre" && place.hasAttribute("data-mosaune-personnalise")) {
      if (logo) {
        logo.alt = place.textContent.trim();
        titreTMDB = "";
        place.replaceChildren(logo);
      } else {
        titreTMDB = morceau.textContent.trim();
      }
    } else if (place && nom === "meta") {
      for (const choisi of place.querySelectorAll("[data-mosaune-fait][data-mosaune-personnalise]")) {
        const fait = choisi.dataset.mosauneFait;
        const venu = [...morceau.children].find((li) => li.dataset.mosauneFait === fait);
        if (venu) venu.replaceWith(choisi);
        else morceau.prepend(choisi);
      }
      place.replaceChildren(...morceau.childNodes);
    } else if (place) {
      place.replaceChildren(...morceau.childNodes);
    }
    morceau.remove();
  }
  // Page d'une personne : son bouton Modifier n'apparaît qu'avec les onglets
  // que la fiche propose.
  if (page.querySelector("[data-mosaune-fiche-onglets] .mosaune-onglet")) {
    for (const b of page.querySelectorAll("[data-mosaune-fiche-modifier]")) b.hidden = false;
  }
  const titre = page.querySelector("[data-mosaune-fiche-titre]");
  const sousTitre = page.querySelector("[data-mosaune-fiche-sous-titre]");
  if (titreTMDB && titre && sousTitre && titreTMDB !== titre.textContent.trim()) {
    const rappel = document.createElement("span");
    rappel.className = "mosaune-fiche-provenance";
    rappel.textContent = `Sur TMDB : ${titreTMDB}`;
    if (sousTitre.textContent.trim()) sousTitre.append(" · ");
    sousTitre.append(rappel);
  }
  // Page d’un film hors bibliothèque ou d’une personne : son titre vient de
  // la fiche. Pas encore montrée, elle le donne au noyau (mosaune.js).
  if (el.dataset.reference && titre && titre.textContent.trim()) {
    if (page.hasAttribute("data-mosaune-arrive")) page.dataset.mosauneTitre = titre.textContent.trim();
    else document.title = titre.textContent.trim();
  }
  // Films connus : une affiche introuvable, ou hors ligne, laisse le titre sur
  // la jaquette du thème.
  page.querySelector('[data-tmdb-personne-cible="bibliotheque"]')?.addEventListener("error", (ev) => {
    if (!(ev.target instanceof HTMLImageElement)) return;
    const titre = document.createElement("span");
    titre.setAttribute("aria-hidden", "true");
    titre.textContent = ev.target.closest("a")?.querySelector(".mosaune-carte-titre")?.textContent.trim() || "";
    ev.target.replaceWith(titre);
  }, true);
  await Promise.all([...page.querySelectorAll("[data-tmdb-personne-suite]")].map((suite) => completer(suite, debut + DELAI_FICHE)));
  if (el.isConnected) for (const section of page.querySelectorAll("[data-tmdb-filmographie]")) filmographie(section, el);
}

// Filmographie d’une personne, par année : ordre, filtres et longueur
// changent sur place, sans rien demander. Toutes les lignes sont dans la
// page. Les réglages sont gardés
// par le noyau avec la position de la page (data-mosaune-garde).
const PREMIERS = 30;

function filmographie(section, el) {
  const liste = section.querySelector(".mosaune-chronologie");
  const lignes = [...liste.querySelectorAll("li[data-date]")]; // les plus récentes d’abord
  const fonction = section.querySelector("[data-tmdb-fonction]");
  const tri = section.querySelector("[data-tmdb-tri]");
  const presents = section.querySelector("[data-tmdb-presents]");
  const filtrer = section.querySelector("[data-tmdb-filtrer]");
  const filtres = section.querySelector("#tmdb-filtres");
  const compte = section.querySelector("[data-tmdb-compte]");
  const plus = section.querySelector("[data-tmdb-plus]");
  const aucun = section.querySelector("[data-tmdb-aucun]");
  // Les dates inconnues restent à la fin dans les deux sens ; à date égale,
  // l’ordre des titres reste.
  const anciens = [...lignes].sort((a, b) => {
    const [x, y] = [a.dataset.date, b.dataset.date];
    return x === y ? 0 : !x ? 1 : !y ? -1 : x < y ? -1 : 1;
  });
  // Les lignes de chaque année, dans l’ordre donné.
  const parAnnee = (ordre) => {
    const annees = new Map();
    for (const l of ordre) annees.set(l.parentElement, [...(annees.get(l.parentElement) || []), l]);
    return annees;
  };
  const ranger = (parent, ordre) => {
    if (ordre.some((l, i) => parent.children[i] !== l)) parent.replaceChildren(...ordre);
  };
  const gardes = new URLSearchParams(el.dataset.mosauneGarde || "");
  let montres = Math.min(Math.max(Number.parseInt(gardes.get("montres"), 10) || PREMIERS, PREMIERS), lignes.length);
  let inverse = Boolean(tri) && gardes.get("tri") === "anciens";
  let seuls = Boolean(presents) && gardes.has("presents");
  if (fonction) {
    const voulue = gardes.get("fonction") || "";
    if ([...fonction.options].some((o) => o.value === voulue)) fonction.value = voulue;
    fonction.dispatchEvent(new CustomEvent("mosaune:accorde"));
  }
  const films = (n) => `${n} film${n > 1 ? "s" : ""}`;

  function montrer() {
    const voulue = fonction?.value || "";
    const ordre = inverse ? anciens : lignes;
    const retenues = ordre.filter((l) => (!seuls || l.hasAttribute("data-present")) && (!voulue || l.dataset.fonctions.split("|").includes(voulue)));
    const vues = new Set(retenues.slice(0, montres));
    for (const l of ordre) l.hidden = !vues.has(l);
    const annees = parAnnee(ordre);
    ranger(liste, [...annees.keys()].map((films) => films.parentElement));
    for (const [films, siennes] of annees) {
      ranger(films, siennes);
      films.parentElement.hidden = siennes.every((l) => l.hidden);
    }
    compte.textContent = retenues.length === lignes.length ? films(lignes.length) : `${retenues.length} sur ${films(lignes.length)}`;
    aucun.hidden = retenues.length > 0;
    const reste = retenues.length - vues.size;
    plus.hidden = reste === 0;
    plus.firstElementChild.textContent = `Afficher davantage (${reste})`;
    if (tri) {
      tri.firstElementChild.textContent = inverse ? "↑" : "↓";
      tri.lastElementChild.textContent = inverse ? "Plus anciens" : "Plus récents";
    }
    presents?.setAttribute("aria-pressed", String(seuls));
    if (filtrer) {
      const actifs = Number(seuls) + Number(Boolean(voulue));
      filtrer.textContent = actifs ? `Filtrer (${actifs})` : "Filtrer";
    }
    return retenues;
  }

  function changer() {
    const retenues = montrer();
    const g = new URLSearchParams();
    if (montres > PREMIERS) g.set("montres", String(montres));
    if (inverse) g.set("tri", "anciens");
    if (seuls) g.set("presents", "");
    if (fonction?.value) g.set("fonction", fonction.value);
    el.dataset.mosauneGarde = g.toString();
    document.dispatchEvent(new CustomEvent("mosaune:garde"));
    return retenues;
  }

  const ouvrir = (oui) => {
    filtres.hidden = !oui;
    filtrer.setAttribute("aria-expanded", String(oui));
  };
  filtrer?.addEventListener("click", () => ouvrir(filtres.hidden));
  tri?.addEventListener("click", () => ((inverse = !inverse), changer()));
  presents?.addEventListener("click", () => ((seuls = !seuls), changer()));
  fonction?.addEventListener("change", changer);
  // De plus en plus de lignes à la fois : une longue carrière se parcourt en
  // quelques clics.
  plus.firstElementChild.addEventListener("click", () => {
    const avant = montres;
    montres *= 2;
    changer()[avant]?.querySelector("a").focus({ preventScroll: true });
  });
  montrer();
  // Un filtre retrouvé au retour se voit.
  if (filtrer) ouvrir(seuls || Boolean(fonction?.value));
}

// Page d’une personne : après les films de la bibliothèque, ce que TMDB sait
// d’autre (biographie, filmographie). Si TMDB ne répond pas, un message prend
// sa place et le reste de la page demeure.
async function completer(suite, fin) {
  suite.removeAttribute("data-tmdb-personne-suite");
  const adresse = new URL(suite.dataset.adresse || "", location.href);
  let texte = null;
  if (adresse.origin === location.origin) texte = await demander(suite, adresse, fin);
  if (!suite.isConnected) return;
  if (texte === null) {
    const message = document.createElement("p");
    message.className = "mosaune-discret tmdb-message";
    message.textContent = "Les informations TMDB n’ont pas pu être chargées.";
    suite.replaceChildren(message);
    return;
  }
  // Les morceaux marqués data-tmdb-personne-place vont à leur place dans la
  // page (la biographie à droite du portrait, les portraits dans la fenêtre
  // Modifier) ; le reste vient en dernier bloc.
  const recu = document.createElement("div");
  recu.replaceChildren(...noeuds(texte));
  for (const morceau of recu.querySelectorAll("[data-tmdb-personne-place]")) {
    const cible = pageDe(suite).querySelector(`[data-tmdb-personne-cible="${CSS.escape(morceau.dataset.tmdbPersonnePlace)}"]`);
    if (cible) {
      cible.replaceChildren(...morceau.childNodes);
      if (cible.textContent.trim()) cible.hidden = false;
    }
    morceau.remove();
  }
  suite.replaceChildren(...recu.childNodes);
}

// Onglet Correspondance : la recherche affiche ses résultats sur place,
// chacun avec son formulaire de choix. Seule la dernière recherche lancée
// dans une zone l’affiche : une nouvelle recherche retire aussitôt les
// choix précédents et annule la précédente, dont la réponse, réussie ou
// non, est ignorée même si elle arrive après.
const recherches = new WeakMap(); // zone de résultats → sa dernière demande

document.addEventListener("submit", async (ev) => {
  const form = ev.target;
  if (!(form instanceof HTMLFormElement) || !form.hasAttribute("data-tmdb-recherche")) return;
  ev.preventDefault();
  const cible = form.parentElement?.querySelector("[data-tmdb-resultats]");
  if (!cible) return;
  const adresse = new URL(form.action, location.href);
  if (adresse.origin !== location.origin) return;
  adresse.search = new URLSearchParams(new FormData(form)).toString();
  recherches.get(cible)?.abort();
  const demande = new AbortController();
  recherches.set(cible, demande);
  cible.setAttribute("aria-busy", "true");
  cible.textContent = "Recherche sur TMDB…";
  let texte;
  try {
    texte = await texteHTML(adresse, demande.signal);
  } catch {
    texte = null;
  }
  if (recherches.get(cible) !== demande || demande.signal.aborted || !cible.isConnected) return;
  recherches.delete(cible);
  cible.removeAttribute("aria-busy");
  if (texte === null) cible.textContent = "La recherche n’a pas abouti.";
  else cible.replaceChildren(...noeuds(texte));
});

const PLACES = new Set(["fond", "affiche", "titre", "sous-titre", "meta", "onglets", "suite"]);

function tout() {
  for (const el of document.querySelectorAll("[data-mosaune-fiche-film]:not([data-mosaune-fiche-chargee]), [data-mosaune-fiche-personne]:not([data-mosaune-fiche-chargee])")) preparer(el);
}

document.addEventListener("mosaune:depart", () => {
  for (const d of demandes) if (!d.el.isConnected) d.controle.abort();
});

tout();
document.addEventListener("mosaune:page", tout);
