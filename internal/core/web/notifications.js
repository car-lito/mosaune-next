// Notifications de Mosaune : petites bulles en haut de l'écran, qui
// disparaissent seules après quelques secondes.
//
// - Survolée ou sélectionnée au clavier, une bulle reste affichée.
// - La croix la ferme tout de suite.
// - Un clic sur le texte le copie dans le presse-papiers.
// - Un texte long est coupé à quelques lignes ; il se déroule au survol et
//   la copie le reprend en entier.
//
// Deux façons d'en afficher une :
// - dans la page, un élément [data-mosaune-notification="info|erreur"] :
//   son texte devient une bulle et l'élément disparaît. Sans script, il
//   reste affiché tel quel. data-mosaune-retirer="etat probleme" retire ces
//   paramètres de l'adresse, pour qu'un rechargement ne remontre rien ;
// - depuis un script : document.dispatchEvent(new CustomEvent(
//   "mosaune:notifier", { detail: { texte, type: "info" | "erreur" } })).

const DUREES = { info: 5000, erreur: 9000 };
const MAX = 4;
let pile = null;

function conteneur() {
  if (!pile || !pile.isConnected) {
    pile = document.createElement("div");
    pile.className = "mosaune-notifications";
    pile.setAttribute("aria-live", "polite");
    document.body.append(pile);
  }
  return pile;
}

async function copier(texte) {
  try {
    await navigator.clipboard.writeText(texte);
    return true;
  } catch {
    // Hors HTTPS, le presse-papiers moderne est refusé : ancienne méthode.
    const zone = document.createElement("textarea");
    zone.value = texte;
    zone.setAttribute("readonly", "");
    zone.className = "mosaune-invisible";
    document.body.append(zone);
    zone.select();
    let ok = false;
    try {
      ok = document.execCommand("copy");
    } catch {
      ok = false;
    }
    zone.remove();
    return ok;
  }
}

function fermer(bulle) {
  if (bulle.dataset.sortie !== undefined) return;
  bulle.dataset.sortie = "";
  const fin = () => bulle.remove();
  bulle.addEventListener("transitionend", fin, { once: true });
  setTimeout(fin, 400); // sans transition (mouvement réduit)
}

export function notifier(texte, type = "info") {
  texte = String(texte ?? "").trim();
  if (!texte) return;
  if (type !== "erreur") type = "info";
  const p = conteneur();
  const bulle = document.createElement("div");
  bulle.className = "mosaune-notification";
  bulle.dataset.type = type;
  bulle.setAttribute("role", type === "erreur" ? "alert" : "status");
  bulle.style.setProperty("--duree", `${DUREES[type]}ms`);

  const message = document.createElement("button");
  message.type = "button";
  message.className = "mosaune-notification-texte";
  message.title = "Copier le texte";
  const contenu = document.createElement("span");
  contenu.className = "mosaune-notification-contenu";
  contenu.textContent = texte;
  const copie = document.createElement("span");
  copie.className = "mosaune-notification-copie";
  copie.setAttribute("aria-live", "polite");
  message.append(contenu, copie);
  message.addEventListener("click", async () => {
    const ok = await copier(texte);
    copie.textContent = ok ? "Copié" : "Copie impossible";
    bulle.dataset.copie = "";
    setTimeout(() => {
      copie.textContent = "";
      delete bulle.dataset.copie;
    }, 1500);
  });

  const croix = document.createElement("button");
  croix.type = "button";
  croix.className = "mosaune-notification-fermer";
  croix.dataset.icone = "fermer";
  croix.setAttribute("aria-label", "Fermer la notification");
  croix.title = "Fermer";
  croix.addEventListener("click", () => fermer(bulle));

  // La barre de durée : sa fin ferme la bulle ; elle s'arrête au survol
  // et quand la bulle a le focus (règles du thème).
  const duree = document.createElement("span");
  duree.className = "mosaune-notification-duree";
  duree.setAttribute("aria-hidden", "true");
  duree.addEventListener("animationend", () => fermer(bulle));

  bulle.append(message, croix, duree);
  p.append(bulle);
  const visibles = [...p.querySelectorAll(".mosaune-notification:not([data-sortie])")];
  for (const vieille of visibles.slice(0, Math.max(0, visibles.length - MAX))) fermer(vieille);
  requestAnimationFrame(() => (bulle.dataset.visible = ""));
}

function depuisLaPage() {
  for (const el of document.querySelectorAll("[data-mosaune-notification]")) {
    const retirer = (el.dataset.mosauneRetirer || "").split(/\s+/).filter(Boolean);
    notifier(el.textContent, el.dataset.mosauneNotification);
    el.remove();
    if (retirer.length) {
      const url = new URL(location.href);
      for (const nom of retirer) url.searchParams.delete(nom);
      if (url.href !== location.href) {
        history.replaceState(history.state, "", url);
        document.dispatchEvent(new CustomEvent("mosaune:adresse"));
      }
    }
  }
}

document.addEventListener("mosaune:notifier", (ev) => {
  const d = ev.detail || {};
  notifier(d.texte, d.type);
});
document.addEventListener("mosaune:page", depuisLaPage);
depuisLaPage();
