// Choix du thème et du mode clair ou sombre, propre à ce navigateur.
//
// Script classique chargé dans <head> : il pose data-mosaune-theme et
// data-mosaune-mode sur <html> avant l'affichage, sans clignotement. Un nom
// de thème inconnu laisse s'appliquer le thème par défaut. La zone #apparence
// de l'accueil n'est montrée que si ce script fonctionne.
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
      };
    } catch {
      return { theme: "", mode: "" };
    }
  }

  function appliquer(c) {
    if (c.theme) racine.dataset.mosauneTheme = c.theme;
    else delete racine.dataset.mosauneTheme;
    if (c.mode) racine.dataset.mosauneMode = c.mode;
    else delete racine.dataset.mosauneMode;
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
    const b = ev.target instanceof Element ? ev.target.closest("#apparence button") : null;
    if (!b) return;
    const c = lire();
    if (b.dataset.mosauneThemeChoix !== undefined) c.theme = b.dataset.mosauneThemeChoix;
    else if (b.dataset.mosauneModeChoix !== undefined) c.mode = b.dataset.mosauneModeChoix;
    else return;
    try {
      localStorage.setItem(CLE, JSON.stringify(c));
    } catch {
      // Stockage refusé : le choix vaut pour cette page seulement.
    }
    appliquer(c);
    zone();
  });

  appliquer(lire());
  if (document.readyState === "loading") document.addEventListener("DOMContentLoaded", zone);
  else zone();
  document.addEventListener("mosaune:page", zone);
})();
