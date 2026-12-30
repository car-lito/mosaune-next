// Liste que l’utilisateur range : [data-mosaune-ordonner="<id du formulaire>"].
// Chargé par interface.js quand une page en a une.
//
// Chaque élément porte data-mosaune-cle, et data-mosaune-nom pour être annoncé.
// Dans un élément :
// - [data-mosaune-poignee], caché sans script : se fait glisser à la souris ou
//   au doigt (Échap annule) ; au clavier, flèches, Page haut et bas (dix
//   places), Début et Fin ;
// - button[data-mosaune-pas="-1|1"] : une place plus haut ou plus bas ;
// - button[data-mosaune-oter] : retire l’élément de la liste.
// Sans script, ces deux boutons envoient le formulaire.
//
// La liste change aussitôt, puis chaque changement est envoyé à l’adresse du
// bouton (formaction) ou du formulaire, avec ses champs et un champ de plus,
// « <nom du bouton>=<clé>:<place comptée de 0> » ou « <nom>=<clé> ». Ils partent
// l’un après l’autre, avec Accept: application/json. Réponse : { revision },
// recopiée dans les champs [data-mosaune-revision="<id du formulaire>"], ou un
// refus { probleme }. Après un refus ou une panne, la liste du serveur est
// relue ; elle ne se manipule plus jusque-là. Un autre formulaire ne reçoit la
// nouvelle révision que si le serveur l’écrirait encore tel qu’il a été reçu :
// sinon il garde l’ancienne pour de bon, et le serveur verra le conflit.
// Un autre formulaire de la page attend que tout soit envoyé.

const reglages = new WeakMap();

export function equiperOrdre(liste) {
  liste.dataset.mosauneEquipee = "";
  const page = liste.closest("main") || document;
  const form = page.querySelector(`#${CSS.escape(liste.dataset.mosauneOrdonner)}`);
  if (!(form instanceof HTMLFormElement)) return;
  const annonce = document.createElement("p");
  annonce.className = "mosaune-invisible";
  annonce.setAttribute("role", "status");
  liste.after(annonce);
  const moi = { liste, page, form, annonce, file: [], actif: false, glisse: null, relit: false };
  reglages.set(liste, moi);
  preparer(moi);
  liste.addEventListener("click", (ev) => clic(moi, ev));
  liste.addEventListener("keydown", (ev) => clavier(moi, ev));
  liste.addEventListener("pointerdown", (ev) => saisir(moi, ev));
  page.addEventListener("submit", (ev) => {
    if (!moi.actif && moi.file.length === 0) return;
    ev.preventDefault();
    ev.stopImmediatePropagation();
    moi.ensuite = { form: ev.target, bouton: ev.submitter };
  }, { capture: true });
}

const elements = (moi) => [...moi.liste.children];
const nomDe = (el) => el.dataset.mosauneNom || "";
const boutonDePas = (moi) => moi.liste.querySelector("button[data-mosaune-pas]");

function preparer(moi) {
  for (const p of moi.liste.querySelectorAll("[data-mosaune-poignee]")) p.hidden = false;
  bouts(moi);
}

// Le premier ne monte plus, le dernier ne descend plus.
function bouts(moi) {
  for (const b of moi.liste.querySelectorAll("button[data-mosaune-pas]:disabled")) b.disabled = false;
  const [premier, dernier] = [moi.liste.firstElementChild, moi.liste.lastElementChild];
  const eteindre = (el, pas) => {
    const b = el?.querySelector(`button[data-mosaune-pas="${pas}"]`);
    if (b) b.disabled = true;
  };
  eteindre(premier, "-1");
  eteindre(dernier, "1");
}

function clic(moi, ev) {
  const b = ev.target instanceof Element ? ev.target.closest("button") : null;
  const el = b?.closest("[data-mosaune-cle]");
  if (!el || moi.glisse) return;
  if (moi.relit) return ev.preventDefault();
  if (b.dataset.mosaunePas) {
    ev.preventDefault();
    const place = elements(moi).indexOf(el);
    placer(moi, el, place + Number(b.dataset.mosaunePas));
    // Au bout, ce bouton s’éteint : l’autre garde le clavier dans la ligne.
    (b.disabled ? el.querySelector("button[data-mosaune-pas]:not(:disabled)") : b)?.focus({ preventScroll: true });
  } else if (b.hasAttribute("data-mosaune-oter")) {
    ev.preventDefault();
    const voisin = el.nextElementSibling || el.previousElementSibling;
    el.remove();
    bouts(moi);
    voisin?.querySelector("[data-mosaune-oter]")?.focus({ preventScroll: true });
    moi.annonce.textContent = `${nomDe(el)} : retiré`;
    envoyer(moi, new URL(b.getAttribute("formaction") || moi.form.action, location.href), b.name, el.dataset.mosauneCle);
  }
}

function clavier(moi, ev) {
  const p = ev.target instanceof Element ? ev.target.closest("[data-mosaune-poignee]") : null;
  if (!p || moi.glisse || moi.relit || ev.ctrlKey || ev.metaKey || ev.altKey) return;
  const el = p.closest("[data-mosaune-cle]");
  const place = elements(moi).indexOf(el);
  const but = { ArrowUp: place - 1, ArrowDown: place + 1, PageUp: place - 10, PageDown: place + 10, Home: 0, End: Infinity }[ev.key];
  if (but === undefined) return;
  ev.preventDefault();
  placer(moi, el, but);
  p.focus();
  el.scrollIntoView({ block: "nearest" });
}

function placer(moi, el, but) {
  const tous = elements(moi);
  const avant = tous.indexOf(el);
  const apres = Math.max(0, Math.min(tous.length - 1, but));
  if (apres === avant) return;
  if (apres > avant) tous[apres].after(el);
  else tous[apres].before(el);
  range(moi, el, apres);
}

function range(moi, el, place) {
  bouts(moi);
  moi.annonce.textContent = `${nomDe(el)} : place ${place + 1} sur ${moi.liste.children.length}`;
  envoyer(moi, new URL(moi.form.action), boutonDePas(moi).name, `${el.dataset.mosauneCle}:${place}`);
}

// ——— Glisser ———

// La ligne reste dans la page : ce sont ses voisines qui passent de l’autre
// côté. Le doigt ou la souris ne la perd donc jamais.
function saisir(moi, ev) {
  const p = ev.target instanceof Element ? ev.target.closest("[data-mosaune-poignee]") : null;
  if (!p || ev.button !== 0 || moi.glisse || moi.relit) return;
  ev.preventDefault();
  p.focus({ preventScroll: true });
  const el = p.closest("[data-mosaune-cle]");
  const g = { el, id: ev.pointerId, y: ev.clientY, suivant: el.nextElementSibling, place: elements(moi).indexOf(el), image: 0, fin: new AbortController() };
  moi.glisse = g;
  el.dataset.mosauneGlisse = "";
  const ecoute = { signal: g.fin.signal };
  document.addEventListener("pointermove", (e) => {
    if (e.pointerId === g.id) g.y = e.clientY;
  }, { ...ecoute, passive: true });
  document.addEventListener("pointerup", (e) => e.pointerId === g.id && lacher(moi, true), ecoute);
  document.addEventListener("pointercancel", (e) => e.pointerId === g.id && lacher(moi, false), ecoute);
  document.addEventListener("mosaune:depart", () => !moi.liste.isConnected && lacher(moi, false), ecoute);
  document.addEventListener("keydown", (e) => {
    if (e.key !== "Escape") return;
    e.preventDefault();
    e.stopPropagation();
    lacher(moi, false);
  }, { ...ecoute, capture: true });
  const suivre = () => {
    // Près d’un bord, la page défile.
    const bord = 70;
    const pas = g.y < bord ? g.y - bord : g.y > innerHeight - bord ? g.y - innerHeight + bord : 0;
    if (pas) window.scrollBy({ top: Math.max(-18, Math.min(18, pas / 3)), behavior: "instant" });
    const milieu = (n) => {
      const r = n.getBoundingClientRect();
      return r.top + r.height / 2;
    };
    for (let v; (v = el.nextElementSibling) && milieu(v) < g.y; ) el.before(v);
    for (let v; (v = el.previousElementSibling) && milieu(v) > g.y; ) el.after(v);
    g.image = requestAnimationFrame(suivre);
  };
  g.image = requestAnimationFrame(suivre);
}

function lacher(moi, garder) {
  const g = moi.glisse;
  if (!g) return;
  moi.glisse = null;
  g.fin.abort();
  cancelAnimationFrame(g.image);
  delete g.el.dataset.mosauneGlisse;
  if (!garder) {
    if (g.suivant?.isConnected) g.suivant.before(g.el);
    else moi.liste.append(g.el);
    return;
  }
  const place = elements(moi).indexOf(g.el);
  if (place !== g.place) range(moi, g.el, place);
}

// ——— Envoyer ———

const revisions = (moi) => moi.page.querySelectorAll(`[data-mosaune-revision="${CSS.escape(moi.form.id)}"]`);

function envoyer(moi, url, nom, valeur) {
  moi.file.push({ url, nom, valeur });
  if (!moi.actif) vider(moi);
}

async function vider(moi) {
  moi.actif = true;
  // Un changement déjà fait à l’écran part même si l’on quitte la page.
  while (moi.file.length) {
    const { url, nom, valeur } = moi.file.shift();
    const corps = new URLSearchParams(new FormData(moi.form));
    corps.set(nom, valeur);
    let probleme = "La réponse n’est pas arrivée : la liste a été relue.";
    try {
      const reponse = await fetch(url, { method: "POST", body: corps, credentials: "same-origin", keepalive: true, headers: { Accept: "application/json" } });
      const recu = await reponse.json();
      if (reponse.ok && recu.revision) {
        for (const c of revisions(moi)) c.value = recu.revision;
        continue;
      }
      if (recu.probleme) probleme = recu.probleme;
    } catch {
      // Panne : la liste du serveur dit ce qui a été fait.
    }
    moi.file.length = 0;
    moi.ensuite = null;
    lacher(moi, false);
    document.dispatchEvent(new CustomEvent("mosaune:notifier", { detail: { texte: probleme, type: "erreur" } }));
    await relire(moi);
  }
  moi.actif = false;
  const { form, bouton } = moi.ensuite || {};
  moi.ensuite = null;
  if (form?.isConnected) form.requestSubmit(bouton?.isConnected ? bouton : undefined);
}

// Un formulaire comme le serveur l’a écrit, sans sa révision. La saisie n’y
// change rien : elle est dans les champs, pas dans leurs attributs. Ce que
// brouillon.js y montre n’est pas compté.
function telQueRecu(form) {
  const f = form.cloneNode(true);
  for (const c of f.querySelectorAll('input[name="revision"]')) {
    c.removeAttribute("value");
    c.removeAttribute("data-mosaune-revision");
  }
  f.removeAttribute("data-mosaune-equipee");
  f.removeAttribute("data-mosaune-enregistre");
  for (const e of f.querySelectorAll("[data-mosaune-si], [data-mosaune-fragile]")) e.remove();
  return f;
}

// Le texte en cours de saisie, dans les autres formulaires, reste.
async function relire(moi) {
  if (!moi.liste.isConnected) return;
  const tenu = moi.liste.contains(document.activeElement) ? document.activeElement.closest("[data-mosaune-cle]")?.dataset.mosauneCle : null;
  moi.relit = moi.liste.inert = true;
  try {
    const reponse = await fetch(location.href, { credentials: "same-origin", headers: { Accept: "text/html" }, signal: AbortSignal.timeout(15000) });
    const doc = new DOMParser().parseFromString(await reponse.text(), "text/html");
    const neuve = doc.getElementById(moi.liste.id);
    if (!reponse.ok || !neuve) throw new Error(String(reponse.status));
    moi.liste.replaceChildren(...[...neuve.children].map((n) => document.adoptNode(n)));
    const revision = doc.querySelector(`#${CSS.escape(moi.form.id)} [data-mosaune-revision]`)?.value;
    const actuels = [...doc.querySelectorAll("form")].map(telQueRecu);
    for (const c of revisions(moi)) {
      if (c.form === moi.form || actuels.some((f) => f.isEqualNode(telQueRecu(c.form)))) c.value = revision;
      else c.removeAttribute("data-mosaune-revision");
    }
    preparer(moi);
    moi.relit = moi.liste.inert = false;
    if (tenu && document.activeElement === document.body) moi.liste.querySelector(`[data-mosaune-cle="${CSS.escape(tenu)}"] [data-mosaune-poignee]`)?.focus({ preventScroll: true });
  } catch {
    // Rien ne dit plus ce que le serveur a gardé : la page est à recharger.
    moi.annonce.textContent = "La liste n’a pas pu être relue. Rechargez la page.";
    document.dispatchEvent(new CustomEvent("mosaune:notifier", { detail: { texte: moi.annonce.textContent, type: "erreur" } }));
  }
}
