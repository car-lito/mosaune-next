// Menu déroulant de Mosaune : select[data-mosaune-deroulant].
//
// Le <select> reste dans la page et garde la valeur : sans script, il
// fonctionne seul, et les formulaires l’envoient comme avant. Avec script, un
// bouton de même taille le remplace à l’écran et ouvre une liste aux couleurs
// du thème. Le choix d’une option émet « input » et « change » sur le select.
//
// - Les options peuvent changer (data-mosaune-suivi) : le bouton suit. Liste
//   ouverte, l’option désignée le reste, reconnue par sa valeur ; si elle n’est
//   plus possible, le choix en cours est désigné : Entrée ne change alors rien.
// - <optgroup label> : titre de groupe. <option data-nombre="12"> : le nombre,
//   écrit « (12) » à la fin du texte, est montré à droite.
// - Clavier : flèches, Début, Fin, Page, premières lettres, Entrée ou Espace
//   pour choisir, Échap pour fermer sans changer. Le focus reste sur le
//   bouton (aria-activedescendant désigne l’option).
// - La liste s’ouvre du côté où il y a de la place, dans la fenêtre.

const ECART = 6; // entre le bouton et la liste
const BORD = 8; // entre la liste et le bord de la fenêtre
let numero = 0;

const simple = (s) => s.normalize("NFD").replace(/\p{M}/gu, "").toLowerCase().trim();

function el(balise, classe, attributs = {}) {
  const e = document.createElement(balise);
  e.className = classe;
  for (const [nom, valeur] of Object.entries(attributs)) e.setAttribute(nom, valeur);
  return e;
}

// Texte d’une option, sans son nombre, et ce nombre.
function contenu(option) {
  const nombre = option.dataset.nombre;
  const texte = option.label.trim();
  const fin = ` (${nombre})`;
  return nombre && texte.endsWith(fin) ? [texte.slice(0, -fin.length), nombre] : [texte, ""];
}

export function equiperDeroulant(select) {
  select.dataset.mosauneEquipee = "";
  if (select.multiple || select.size > 1 || !("popover" in HTMLElement.prototype)) return;
  const id = `mosaune-deroulant-${++numero}`;
  const etiquette = select.labels?.[0];
  const nom = etiquette?.querySelector("span") || etiquette;
  const nommer = (e) => {
    if (select.hasAttribute("aria-label")) e.setAttribute("aria-label", select.getAttribute("aria-label"));
    else if (nom) e.setAttribute("aria-labelledby", (nom.id ||= `${id}-nom`));
  };

  const bouton = el("button", "mosaune-deroulant", { type: "button", role: "combobox", "aria-haspopup": "listbox", "aria-expanded": "false", "aria-controls": id });
  const valeur = bouton.appendChild(el("span", "mosaune-deroulant-valeur"));
  const liste = el("div", "mosaune-deroulant-liste", { id, role: "listbox", popover: "auto" });
  nommer(bouton);
  nommer(liste);
  // Absents de la page du serveur : gardés quand elle est accordée.
  bouton.dataset.mosauneGenere = liste.dataset.mosauneGenere = "";
  bouton.popoverTargetElement = liste;
  select.after(bouton);
  // Hors de l’étiquette : un clic y serait renvoyé au select.
  (etiquette?.contains(select) ? etiquette : bouton).after(liste);
  select.tabIndex = -1;
  select.setAttribute("aria-hidden", "true");
  const avaitFocus = document.activeElement === select;
  select.addEventListener("focus", () => bouton.focus({ preventScroll: true }));
  if (avaitFocus) bouton.focus({ preventScroll: true });

  let actif = -1; // place, dans select.options, de l’option désignée
  let designee = null; // cette option et sa valeur, si les places changent
  const ouvert = () => liste.matches(":popover-open");
  const ligne = (i) => document.getElementById(`${id}-${i}`);
  const possible = (i) => {
    const o = select.options[i];
    return o && !o.disabled && !o.parentElement.disabled && !o.hidden;
  };

  function afficher() {
    const o = select.selectedOptions[0];
    valeur.textContent = o ? o.label.trim() : "";
    bouton.disabled = select.disabled;
  }

  // La liste n’est faite qu’à l’ouverture : une page a plusieurs menus, dont
  // certains de plus de cent options.
  function remplir() {
    const option = (o) => {
      const [texte, nombre] = contenu(o);
      const l = el("div", "mosaune-deroulant-option", { role: "option", id: `${id}-${o.index}`, "aria-selected": String(o.index === select.selectedIndex) });
      if (!possible(o.index)) l.setAttribute("aria-disabled", "true");
      l.dataset.place = o.index;
      l.appendChild(el("span", "mosaune-deroulant-texte")).textContent = texte;
      if (nombre) l.appendChild(el("span", "mosaune-deroulant-nombre")).textContent = nombre;
      return l;
    };
    const lignes = [];
    for (const n of select.children) {
      if (n.hidden) continue;
      if (n.tagName === "OPTION") lignes.push(option(n));
      else if (n.tagName === "OPTGROUP") {
        const g = el("div", "mosaune-deroulant-groupe", { role: "group", "aria-label": n.label });
        g.appendChild(el("div", "mosaune-deroulant-titre", { "aria-hidden": "true" })).textContent = n.label;
        g.append(...[...n.children].filter((o) => !o.hidden).map(option));
        lignes.push(g);
      }
    }
    liste.replaceChildren(...lignes);
  }

  function designer(i, montrer = true) {
    liste.querySelector("[data-actif]")?.removeAttribute("data-actif");
    const l = ligne(i);
    actif = l ? i : -1;
    designee = l ? { option: select.options[i], valeur: select.options[i].value } : null;
    if (!l) return bouton.removeAttribute("aria-activedescendant");
    l.dataset.actif = "";
    bouton.setAttribute("aria-activedescendant", l.id);
    if (montrer) l.scrollIntoView({ block: "nearest" });
  }

  // Première option possible à partir de i, dans le sens donné.
  function chercher(i, sens) {
    for (; i >= 0 && i < select.options.length; i += sens) if (possible(i)) return i;
    return actif;
  }

  // Refait la liste ouverte après un changement des options, sans changer
  // l’option désignée ni la faire bouger à l’écran.
  function refaire() {
    const hauteur = (i) => ligne(i).getBoundingClientRect().top - liste.getBoundingClientRect().top;
    const visible = (i) => hauteur(i) >= 0 && hauteur(i) + ligne(i).offsetHeight <= liste.offsetHeight;
    const avant = designee;
    const vue = actif >= 0 && ligne(actif) ? { haut: hauteur(actif), visible: visible(actif) } : null;
    const tourne = liste.scrollTop;
    remplir();
    const places = [...select.options].filter((o) => avant && o.value === avant.valeur && possible(o.index));
    const gardee = places.find((o) => o === avant.option) || places[0];
    designer(gardee ? gardee.index : select.selectedIndex, false);
    liste.scrollTop = tourne;
    placer();
    if (!ouvert() || actif < 0) return;
    if (gardee && vue) liste.scrollTop += hauteur(actif) - vue.haut;
    if (!gardee || vue?.visible) ligne(actif).scrollIntoView({ block: "nearest" });
  }

  function placer() {
    const b = bouton.getBoundingClientRect();
    const [largeur, hauteur] = [document.documentElement.clientWidth, window.innerHeight];
    if (b.bottom < 0 || b.top > hauteur) return liste.hidePopover();
    const tourne = liste.scrollTop;
    liste.style.minWidth = `${Math.min(b.width, largeur - 2 * BORD)}px`;
    liste.style.maxWidth = `${largeur - 2 * BORD}px`;
    liste.style.maxHeight = "";
    const voulue = liste.offsetHeight; // limitée par la feuille de style
    const dessous = hauteur - b.bottom - ECART - BORD;
    const dessus = b.top - ECART - BORD;
    const enBas = voulue <= dessous || dessous >= dessus;
    const haute = Math.min(voulue, Math.max(enBas ? dessous : dessus, 0));
    liste.style.maxHeight = `${haute}px`;
    liste.style.top = `${enBas ? b.bottom + ECART : b.top - ECART - haute}px`;
    liste.style.left = `${Math.max(BORD, Math.min(b.left, largeur - BORD - liste.offsetWidth))}px`;
    liste.scrollTop = tourne;
  }

  function choisir(i) {
    if (!possible(i)) return;
    liste.hidePopover();
    bouton.focus({ preventScroll: true });
    if (i === select.selectedIndex) return;
    select.selectedIndex = i;
    afficher();
    select.dispatchEvent(new Event("input", { bubbles: true }));
    select.dispatchEvent(new Event("change", { bubbles: true }));
  }

  const suivre = (ev) => {
    if (!liste.isConnected) return arreter(); // page remplacée, liste ouverte
    if (ev.target !== liste) requestAnimationFrame(() => ouvert() && placer());
  };
  function arreter() {
    window.removeEventListener("scroll", suivre, { capture: true });
    window.removeEventListener("resize", suivre);
  }
  liste.addEventListener("beforetoggle", (ev) => {
    if (ev.newState !== "open") return;
    remplir();
    // Affichée juste après cet événement, et placée avant d’être peinte.
    requestAnimationFrame(() => {
      if (!ouvert()) return;
      placer();
      ligne(actif)?.scrollIntoView({ block: "nearest" });
    });
    designer(select.selectedIndex, false);
    window.addEventListener("scroll", suivre, { capture: true, passive: true });
    window.addEventListener("resize", suivre);
  });
  liste.addEventListener("toggle", (ev) => {
    bouton.setAttribute("aria-expanded", String(ev.newState === "open"));
    if (ev.newState === "open") return;
    arreter();
    designer(-1);
    liste.replaceChildren();
  });

  // Le focus reste sur le bouton.
  liste.addEventListener("mousedown", (ev) => ev.preventDefault());
  liste.addEventListener("pointermove", (ev) => {
    const l = ev.pointerType === "mouse" && ev.target.closest("[role=option]");
    if (l && Number(l.dataset.place) !== actif && possible(Number(l.dataset.place))) designer(Number(l.dataset.place), false);
  });
  liste.addEventListener("click", (ev) => {
    const l = ev.target.closest("[role=option]");
    if (l) choisir(Number(l.dataset.place));
  });

  let lettres = "";
  let oubli = 0;
  function taper(lettre) {
    clearTimeout(oubli);
    oubli = setTimeout(() => (lettres = ""), 700);
    lettres += simple(lettre) || " ";
    // Une même lettre répétée passe d’une option à la suivante.
    const repete = [...lettres].every((c) => c === lettres[0]);
    const debut = repete ? lettres[0] : lettres;
    const n = select.options.length;
    const depart = (actif < 0 ? select.selectedIndex : actif) + (repete ? 1 : 0);
    for (let k = 0; k < n; k++) {
      const i = (Math.max(depart, 0) + k) % n;
      if (possible(i) && simple(select.options[i].label).startsWith(debut)) return designer(i);
    }
  }

  let espace = false; // la touche Espace a servi à choisir : pas de clic
  bouton.addEventListener("keydown", (ev) => {
    if (ev.ctrlKey || ev.metaKey) return;
    const lettre = ev.key.length === 1 && !ev.altKey && (ev.key !== " " || lettres !== "");
    const fin = select.options.length - 1;
    if (!ouvert()) {
      if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(ev.key) && !lettre) return;
      liste.showPopover();
      if (ev.key === "Home") designer(chercher(0, 1));
      else if (ev.key === "End") designer(chercher(fin, -1));
      else if (lettre) taper(ev.key);
    } else if (ev.key === "Tab") {
      liste.hidePopover();
      return;
    } else if (ev.key === "Escape" || (ev.altKey && ev.key === "ArrowUp")) liste.hidePopover();
    else if (ev.key === "Enter") choisir(actif);
    else if (lettre) taper(ev.key);
    else if (ev.key === " ") choisir(actif);
    else if (ev.key === "ArrowDown") designer(chercher(actif + 1, 1));
    else if (ev.key === "ArrowUp") designer(chercher(actif - 1, -1));
    else if (ev.key === "Home") designer(chercher(0, 1));
    else if (ev.key === "End") designer(chercher(fin, -1));
    else if (ev.key === "PageDown") designer(chercher(Math.min(actif + 8, fin), -1));
    else if (ev.key === "PageUp") designer(chercher(Math.max(actif - 8, 0), 1));
    else return;
    espace = ev.key === " ";
    ev.preventDefault();
    ev.stopPropagation(); // ni le lecteur ni la recherche ne réagissent
  });
  bouton.addEventListener("keyup", (ev) => {
    if (ev.key === " " && espace) ev.preventDefault();
    espace = false;
  });

  select.addEventListener("change", afficher);
  select.addEventListener("mosaune:accorde", afficher);
  select.form?.addEventListener("reset", () => setTimeout(afficher));
  new MutationObserver(() => {
    afficher();
    if (ouvert()) refaire();
  }).observe(select, { childList: true, subtree: true, characterData: true, attributes: true, attributeFilter: ["disabled", "label"] });
  afficher();
}
