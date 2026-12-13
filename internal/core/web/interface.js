// Comportements communs des pages de Mosaune, appliqués à tout élément
// concerné, y compris ceux ajoutés plus tard (fiche en ligne, page chargée
// sur place) :
//
// - .mosaune-rangee : rangée défilante sans barre de défilement ; deux
//   flèches la font défiler d'une largeur. Le glissement au doigt et le
//   passage au clavier d'un lien à l'autre restent possibles.
// - .mosaune-onglets : chaque .mosaune-onglet (attribut data-nom-onglet : son
//   nom) devient un onglet. Sans script, les panneaux restent les uns sous
//   les autres, chacun avec son titre.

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
  rangee.before(cadre);
  cadre.append(arriere, rangee, avant);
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
  new ResizeObserver(etat).observe(rangee);
  etat();
}

let suivant = 0;

function equiperOnglets(boite) {
  const panneaux = [...boite.querySelectorAll(".mosaune-onglet")].filter((p) => p.closest(".mosaune-onglets") === boite);
  let liste = boite.querySelector(":scope > .mosaune-onglets-liste");
  if (panneaux.length === 0) return;
  const actif = boite.querySelector(":scope > .mosaune-onglets-liste [aria-selected='true']")?.getAttribute("aria-controls");
  if (!liste) {
    liste = document.createElement("div");
    liste.className = "mosaune-onglets-liste";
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

function tout() {
  for (const r of document.querySelectorAll(".mosaune-rangee:not([data-mosaune-equipee])")) equiperRangee(r);
  for (const o of document.querySelectorAll(".mosaune-onglets")) {
    const nombre = [...o.querySelectorAll(".mosaune-onglet")].filter((p) => p.closest(".mosaune-onglets") === o).length;
    if (Number(o.dataset.mosauneOnglets || -1) !== nombre) {
      o.dataset.mosauneOnglets = String(nombre);
      equiperOnglets(o);
    }
  }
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
