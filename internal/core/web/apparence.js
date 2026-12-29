// Choix du thème et du mode clair ou sombre, propre à ce navigateur.
//
// Script classique chargé dans <head> : il pose data-mosaune-theme et
// data-mosaune-mode sur <html> avant l'affichage, sans clignotement. Un nom
// de thème inconnu laisse s'appliquer le thème par défaut. La zone #apparence
// des paramètres n'est montrée que si ce script fonctionne.
(() => {
  const CLE = "mosaune-apparence";
  const racine = document.documentElement;
  const NOM = /^[a-z][a-z0-9-]{0,31}$/;

  function lire() {
    try {
      const c = JSON.parse(localStorage.getItem(CLE) || "{}");
      return {
        theme: typeof c.theme === "string" && NOM.test(c.theme) ? c.theme : "",
        mode: c.mode === "clair" || c.mode === "sombre" ? c.mode : "",
        barre: c.barre === "reduite" ? "reduite" : "",
      };
    } catch {
      return { theme: "", mode: "", barre: "" };
    }
  }

  function enregistrer(c) {
    try {
      localStorage.setItem(CLE, JSON.stringify(c));
    } catch {
      // Stockage refusé : le choix vaut pour cette page seulement.
    }
  }

  function appliquer(c) {
    if (c.theme) racine.dataset.mosauneTheme = c.theme;
    else delete racine.dataset.mosauneTheme;
    if (c.mode) racine.dataset.mosauneMode = c.mode;
    else delete racine.dataset.mosauneMode;
    if (c.barre) racine.dataset.mosauneBarre = c.barre;
    else delete racine.dataset.mosauneBarre;
  }

  // Bouton de la barre latérale : montré seulement si ce script tourne.
  // Barre réduite, chaque lien reçoit son intitulé en bulle d'aide.
  function barre() {
    const reduite = racine.dataset.mosauneBarre === "reduite";
    const b = document.querySelector("[data-mosaune-barre-bascule]");
    if (b) {
      const texte = reduite ? "Agrandir la barre latérale" : "Réduire la barre latérale";
      b.setAttribute("aria-label", texte);
      b.title = texte;
      b.setAttribute("aria-expanded", String(!reduite));
      b.dataset.icone = reduite ? "barre-ouvrir" : "barre-reduire";
      b.hidden = false;
    }
    for (const a of document.querySelectorAll(".mosaune-barre-liens a, .mosaune-logo")) {
      if (reduite) a.title = a.textContent.trim();
      else a.removeAttribute("title");
    }
  }

  function zone() {
    const z = document.getElementById("apparence");
    if (!z) return;
    const c = lire();
    const theme = c.theme || z.dataset.defaut || "";
    for (const b of z.querySelectorAll("[data-mosaune-theme-choix]")) {
      b.setAttribute("aria-pressed", String(b.dataset.mosauneThemeChoix === theme));
    }
    for (const b of z.querySelectorAll("[data-mosaune-mode-choix]")) {
      b.setAttribute("aria-pressed", String(b.dataset.mosauneModeChoix === c.mode));
    }
    z.hidden = false;
  }

  document.addEventListener("click", (ev) => {
    const cible = ev.target instanceof Element ? ev.target : null;
    if (cible && cible.closest("[data-mosaune-barre-bascule]")) {
      // Lu sur la page : sans stockage, le choix vaut pour cette page.
      const c = lire();
      c.barre = racine.dataset.mosauneBarre === "reduite" ? "" : "reduite";
      enregistrer(c);
      appliquer(c);
      barre();
      return;
    }
    const b = cible ? cible.closest("#apparence button") : null;
    if (!b) return;
    const c = lire();
    c.barre = racine.dataset.mosauneBarre === "reduite" ? "reduite" : "";
    if (b.dataset.mosauneThemeChoix !== undefined) c.theme = b.dataset.mosauneThemeChoix;
    else if (b.dataset.mosauneModeChoix !== undefined) c.mode = b.dataset.mosauneModeChoix;
    else return;
    enregistrer(c);
    appliquer(c);
    zone();
  });

  function pret() {
    zone();
    barre();
  }

  // Les pages à préparer ne sont cachées que si les scripts tournent.
  racine.dataset.mosauneScript = "";
  appliquer(lire());
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", pret);
  else pret();
  document.addEventListener("mosaune:page", pret);
})();
