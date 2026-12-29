// Parcours du lecteur dans un vrai navigateur (Chrome, Chromium ou Brave),
// piloté sans dépendance par son protocole de débogage. Les clics et les
// touches sont de vrais événements d’entrée, comme ceux d’un utilisateur.
//
//   node tests/navigateur/lecteur.mjs <adresse de Mosaune> [navigateur]
//
// Mosaune doit tourner sur un volume vide, avec un dossier médias contenant
// « Film d'essai (2026)/Film d'essai (2026).mp4 » produit par
// scripts/mp4-essai (20 secondes). Node 22 ou plus.

import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdtemp, rm, writeFile, mkdir } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

const base = (process.argv[2] || "").replace(/\/$/, "");
if (!base) {
  console.error("usage : node tests/navigateur/lecteur.mjs <adresse> [navigateur]");
  process.exit(2);
}
const captures = process.env.CAPTURES || "";

function navigateur() {
  const choix = [
    process.argv[3],
    process.env.NAVIGATEUR,
    "/usr/bin/google-chrome",
    "/usr/bin/chromium",
    "C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe",
    "C:\\Program Files\\BraveSoftware\\Brave-Browser\\Application\\brave.exe",
  ];
  const trouve = choix.find((p) => p && existsSync(p));
  if (!trouve) throw new Error("aucun navigateur trouvé (préciser son chemin)");
  return trouve;
}

function echec(message) {
  console.error(`ÉCHEC : ${message}`);
  if (process.env.GITHUB_ACTIONS) console.log(`::error title=Lecteur dans le navigateur::${message}`);
  throw new Error(message);
}

function verifier(condition, message, detail) {
  if (!condition) echec(detail === undefined ? message : `${message} (${JSON.stringify(detail)})`);
  console.log(`ok   ${message}`);
}

const attendre = (ms) => new Promise((r) => setTimeout(r, ms));

// ——— Protocole de débogage ———

class Page {
  constructor(ws) {
    this.ws = ws;
    this.suivant = 0;
    this.attente = new Map();
    this.ecouteurs = new Map();
    ws.addEventListener("message", (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.method && this.ecouteurs.has(msg.method)) {
        Promise.resolve(this.ecouteurs.get(msg.method)(msg.params)).catch((e) => console.error(e));
      }
      if (msg.id && this.attente.has(msg.id)) {
        const { resoudre, rejeter } = this.attente.get(msg.id);
        this.attente.delete(msg.id);
        if (msg.error) rejeter(new Error(`${msg.error.message}`));
        else resoudre(msg.result);
      }
    });
  }

  sur(method, fonction) {
    this.ecouteurs.set(method, fonction);
  }

  envoyer(method, params = {}) {
    const id = ++this.suivant;
    this.ws.send(JSON.stringify({ id, method, params }));
    return new Promise((resoudre, rejeter) => this.attente.set(id, { resoudre, rejeter }));
  }

  async eval(expression) {
    const r = await this.envoyer("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true, userGesture: false });
    if (r.exceptionDetails) throw new Error(`${expression} : ${r.exceptionDetails.exception?.description || r.exceptionDetails.text}`);
    return r.result.value;
  }

  async jusqua(expression, message, delai = 10000, diagnostic = "") {
    const fin = Date.now() + delai;
    let derniere;
    while (Date.now() < fin) {
      try {
        derniere = await this.eval(expression);
        if (derniere) return derniere;
      } catch (e) {
        derniere = String(e);
      }
      await attendre(100);
    }
    if (diagnostic) derniere = await this.eval(diagnostic).catch(String);
    echec(`${message} : délai dépassé (${JSON.stringify(derniere)})`);
  }

  // Clic réel au centre de l’élément (ou à la fraction fx de sa largeur).
  async cliquer(element, fx = 0.5) {
    const r = await this.eval(`(() => { const e = ${element}; if (!e) return null; e.scrollIntoView({block: "nearest"}); const b = e.getBoundingClientRect();
      const x = b.left + b.width * ${fx}, y = b.top + b.height / 2;
      const p = e.getRootNode().elementFromPoint ? e.getRootNode().elementFromPoint(x, y) : document.elementFromPoint(x, y);
      return {x: b.left, y: b.top, w: b.width, h: b.height, cache: p && !e.contains(p) ? p.outerHTML.slice(0, 160) : ""}; })()`);
    if (!r || r.w === 0) echec(`élément introuvable ou invisible : ${element}`);
    if (r.cache) echec(`élément caché par un autre : ${element} sous ${r.cache}`);
    const x = r.x + r.w * fx;
    const y = r.y + r.h / 2;
    await this.envoyer("Input.dispatchMouseEvent", { type: "mouseMoved", x, y });
    await this.envoyer("Input.dispatchMouseEvent", { type: "mousePressed", x, y, button: "left", clickCount: 1 });
    await this.envoyer("Input.dispatchMouseEvent", { type: "mouseReleased", x, y, button: "left", clickCount: 1 });
  }

  async touche(key) {
    const codes = { ArrowRight: 39, ArrowLeft: 37, Escape: 27, " ": 32 };
    const code = codes[key] || key.toUpperCase().charCodeAt(0);
    const texte = key.length === 1 ? key : undefined;
    await this.envoyer("Input.dispatchKeyEvent", { type: "keyDown", key, windowsVirtualKeyCode: code, text: texte });
    await this.envoyer("Input.dispatchKeyEvent", { type: "keyUp", key, windowsVirtualKeyCode: code });
  }

  async capture(nom) {
    if (!captures) return;
    const { data } = await this.envoyer("Page.captureScreenshot", { format: "png" });
    await mkdir(captures, { recursive: true });
    await writeFile(join(captures, `${nom}.png`), Buffer.from(data, "base64"));
  }
}

async function ouvrir() {
  const profil = await mkdtemp(join(tmpdir(), "mosaune-navigateur-"));
  const args = [
    "--headless=new",
    "--remote-debugging-port=0",
    `--user-data-dir=${profil}`,
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-extensions",
    "--autoplay-policy=no-user-gesture-required",
    "--window-size=1280,800",
    "about:blank",
  ];
  if (process.platform === "linux" && process.env.CI) args.unshift("--no-sandbox");
  const proc = spawn(navigateur(), args, { stdio: ["ignore", "ignore", "pipe"] });
  const point = await new Promise((resoudre, rejeter) => {
    let texte = "";
    const minuterie = setTimeout(() => rejeter(new Error(`le navigateur ne répond pas : ${texte}`)), 30000);
    proc.stderr.on("data", (d) => {
      texte += d;
      const m = texte.match(/DevTools listening on (ws:\/\/[^\s]+)/);
      if (m) {
        clearTimeout(minuterie);
        resoudre(m[1]);
      }
    });
    proc.on("exit", (c) => rejeter(new Error(`le navigateur s’est arrêté (${c}) : ${texte}`)));
  });
  const port = new URL(point).port;
  const cibles = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  const cible = cibles.find((c) => c.type === "page");
  const ws = new WebSocket(cible.webSocketDebuggerUrl);
  await new Promise((r, e) => {
    ws.addEventListener("open", r, { once: true });
    ws.addEventListener("error", e, { once: true });
  });
  const page = new Page(ws);
  await page.envoyer("Page.enable");
  await page.envoyer("Runtime.enable");
  // Sans fenêtre, le navigateur refuse le plein écran qu’accorde une
  // fenêtre ordinaire après un clic. Le protocole ne sait l’autoriser
  // qu’avec ou sans clic : le parcours, lui, clique vraiment le bouton.
  await page.envoyer("Browser.setPermission", { permission: { name: "fullscreen", allowWithoutGesture: true }, setting: "granted", origin: new URL(base).origin });
  const fermer = async () => {
    ws.close();
    proc.kill();
    await new Promise((r) => (proc.exitCode !== null ? r() : proc.once("exit", r)));
    await rm(profil, { recursive: true, force: true }).catch(() => {});
  };
  return { page, fermer };
}

// ——— Parcours ———

const L = `document.querySelector("mosaune-lecteur")`;
const ombre = (sel) => `${L}.shadowRoot.querySelector(${JSON.stringify(sel)})`;
const V = ombre("video");

async function aller(page, chemin) {
  await page.envoyer("Page.navigate", { url: base + chemin });
  await page.jusqua(`location.pathname === ${JSON.stringify(new URL(base + chemin).pathname)} && document.readyState === "complete"`, `chargement de ${chemin}`);
  // Le navigateur ignore un clic arrivé avant le premier affichage.
  await page.eval(`new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(true))))`);
}

async function parcours(page) {
  await aller(page, "/parametres/extensions");
  verifier(await page.eval(`document.body.textContent.includes("Aucune extension installée")`), "noyau vide");
  await page.cliquer(`document.querySelector('form[action="/extensions/films/install"] button')`);
  await page.jusqua(`document.querySelector("#extension-films .state")?.textContent === "installée"`, "installation de Films", 10000, `location.href + " " + document.body.innerText.slice(0, 400)`);
  verifier(await page.eval(`document.querySelector("#extension-lecteur").textContent.includes("Utilisée par Films")`), "le lecteur est installé avec Films");

  await aller(page, "/x/films/bibliotheque");
  await page.cliquer(`document.querySelector('#films a')`);
  await page.jusqua(`document.querySelector("#lire") && customElements.get("mosaune-lecteur")`, "fiche avec le bouton Lire");
  await page.eval(`window.__marque = "même document"`);

  await page.cliquer(`document.querySelector("#lire")`);
  await page.jusqua(`${L}?.getAttribute("mode") === "grand"`, "ouverture en grand");
  await page.jusqua(`${V}.currentTime > 0.5`, "la vidéo avance");
  verifier(await page.eval(`!${V}.controls && !document.querySelector("video[controls]") && !${L}.shadowRoot.querySelector("video[controls]")`), "aucune barre native du navigateur");
  verifier((await page.eval(`${V}.duration`)) === 20, "durée lue : 20 s");
  verifier(await page.eval(`${ombre('[data-zone="duree"]')}.textContent`) === "0:20", "durée affichée 0:20");
  await page.capture("1-grand");

  // Pause et reprise.
  await page.cliquer(ombre('[data-commande="lecture"]'));
  await page.jusqua(`${V}.paused`, "pause");
  const t1 = await page.eval(`${V}.currentTime`);
  await attendre(600);
  verifier((await page.eval(`${V}.currentTime`)) === t1, "la position reste fixe en pause");
  verifier(await page.eval(`${ombre('[data-commande="lecture"]')}.getAttribute("aria-label")`) === "Lecture", "le bouton propose Lecture");
  await page.cliquer(ombre('[data-commande="lecture"]'));
  await page.jusqua(`!${V}.paused && ${V}.currentTime > ${t1}`, "reprise");

  // Avance dans la vidéo : clic à 50 % de la barre, puis flèche droite.
  await page.cliquer(ombre(".barre:not(.volume) .piste"), 0.5);
  const t2 = await page.eval(`${V}.currentTime`);
  verifier(t2 > 9 && t2 < 12, "clic au milieu de la barre : vers 10 s", t2);
  await page.eval(`${ombre(".barre:not(.volume)")}.focus()`);
  await page.touche("ArrowRight");
  const t3 = await page.eval(`${V}.currentTime`);
  verifier(t3 >= t2 + 4.5 && t3 < t2 + 7, "flèche droite : +5 s", { t2, t3 });
  verifier(Number(await page.eval(`${ombre(".barre:not(.volume)")}.getAttribute("aria-valuenow")`)) >= 14, "position annoncée au clavier");

  // Volume et son coupé.
  await page.cliquer(ombre(".volume .piste"), 0.25);
  const vol = await page.eval(`${V}.volume`);
  verifier(vol > 0.18 && vol < 0.32, "volume à 25 %", vol);
  await page.cliquer(ombre('[data-commande="muet"]'));
  verifier(await page.eval(`${V}.muted`), "son coupé");
  await page.cliquer(ombre('[data-commande="muet"]'));
  verifier(!(await page.eval(`${V}.muted`)), "son rétabli");

  // Plein écran, puis retour : lecture et position conservées.
  await page.eval(`${V}.currentTime = 2`);
  // Le résultat de la demande est noté pour expliquer un refus.
  await page.eval(`(() => { const l = ${L}; const o = HTMLElement.prototype.requestFullscreen; window.__pe = "jamais demandé"; l.requestFullscreen = function () { window.__pe = "demandé, sans réponse"; return o.call(this).then(() => { window.__pe = "accordé"; }, (e) => { window.__pe = String(e); throw e; }); }; })()`);
  await page.cliquer(ombre('[data-commande="plein-ecran"]'));
  await page.jusqua(`document.fullscreenElement === ${L}`, "plein écran", 10000, `(async () => { const actif = navigator.userActivation && navigator.userActivation.isActive; let direct; try { await document.documentElement.requestFullscreen(); direct = "accordé"; await document.exitFullscreen(); } catch (e) { direct = String(e); } return { demande: window.__pe, activation: actif, pageEntiere: direct }; })()`);
  await page.capture("2-plein-ecran");
  const t4 = await page.eval(`${V}.currentTime`);
  await page.cliquer(ombre('[data-commande="plein-ecran"]'));
  await page.jusqua(`document.fullscreenElement === null`, "sortie du plein écran");
  verifier(await page.eval(`!${V}.paused && ${V}.currentTime >= ${t4}`), "la lecture continue après le plein écran");

  // Bandeau pendant la navigation, sans recharger la page.
  await page.cliquer(ombre('[data-commande="reduire"]'));
  await page.jusqua(`${L}.getAttribute("mode") === "bandeau"`, "bandeau");
  await page.cliquer(`document.querySelector(".mosaune-fil a")`);
  await page.jusqua(`location.pathname === "/x/films/bibliotheque" && document.querySelector("h1")?.textContent === "Films"`, "page Films chargée sur place");
  verifier((await page.eval(`window.__marque`)) === "même document", "la page n’a pas été rechargée");
  const t5 = await page.eval(`${V}.currentTime`);
  await page.jusqua(`!${V}.paused && ${V}.currentTime > ${t5} + 0.3`, "la vidéo continue dans le bandeau");
  await page.capture("3-bandeau");

  // Par les paramètres, puis de nouveau la Bibliothèque.
  await page.cliquer(`document.querySelector('.mosaune-barre a[href="/parametres"]')`);
  await page.jusqua(`location.pathname === "/parametres" && document.getElementById("zone")`, "paramètres chargés sur place");
  await page.cliquer(`document.querySelector('.mosaune-parametres-menu a[href="/parametres/extensions"]')`);
  await page.jusqua(`location.pathname === "/parametres/extensions" && document.getElementById("extension-films")`, "extensions chargées sur place");
  verifier(await page.eval(`!${V}.paused && window.__marque === "même document"`), "la vidéo continue dans les paramètres");
  await page.cliquer(`document.querySelector('.mosaune-barre a[href="/x/films/"]')`);
  await page.jusqua(`location.pathname === "/x/films/" && document.querySelector('.mosaune-pages')`, "Films, depuis les paramètres");
  await page.cliquer(`document.querySelector('.mosaune-pages a[href="bibliotheque"]')`);
  await page.jusqua(`location.pathname === "/x/films/bibliotheque" && document.querySelector("h1")?.textContent === "Films"`, "Bibliothèque, depuis les paramètres");
  await page.cliquer(`document.querySelector('.mosaune-barre a[href="/"][data-icone="accueil"]')`);
  await page.jusqua(`location.pathname === "/" && document.getElementById("version")`, "accueil chargé sur place");
  verifier(await page.eval(`!${V}.paused && window.__marque === "même document"`), "la vidéo continue sur l’accueil");

  // L’aperçu rouvre la vidéo en grand au même instant.
  const t6 = await page.eval(`${V}.currentTime`);
  await page.cliquer(ombre(".zone"));
  await page.jusqua(`${L}.getAttribute("mode") === "grand"`, "retour en grand par l’aperçu");
  const t7 = await page.eval(`${V}.currentTime`);
  verifier(t7 >= t6 && t7 < t6 + 1.5, "même instant après l’aperçu", { t6, t7 });

  // Clavier : k pour la pause, Échap pour le bandeau, retour arrière.
  await page.touche("k");
  await page.jusqua(`${V}.paused`, "touche k : pause");
  await page.touche("k");
  await page.jusqua(`!${V}.paused`, "touche k : lecture");
  await page.touche("Escape");
  await page.jusqua(`${L}.getAttribute("mode") === "bandeau"`, "Échap : bandeau");
  await page.eval(`history.back()`);
  await page.jusqua(`location.pathname === "/x/films/bibliotheque" && document.querySelector("h1")?.textContent === "Films"`, "retour arrière sur place");
  verifier(await page.eval(`!${V}.paused && window.__marque === "même document"`), "la vidéo continue après le retour arrière");

  // Un thème peut changer la disposition des commandes.
  await page.cliquer(ombre(".zone"));
  await page.jusqua(`${L}.getAttribute("mode") === "grand"`, "grand");
  const ordre = `(() => { const x = (s) => ${L}.shadowRoot.querySelector(s).getBoundingClientRect().left; return x('[data-commande="fermer"]') < x('[data-commande="lecture"]'); })()`;
  verifier(!(await page.eval(ordre)), "disposition sobre : Lecture à gauche");
  await page.eval(`${L}.style.setProperty("--lecteur-zones-grand", '"fermer reduire plein-ecran volume muet duree barre position lecture"')`);
  verifier(await page.eval(ordre), "un jeton du thème inverse la disposition");
  await page.eval(`${L}.style.removeProperty("--lecteur-zones-grand")`);

  await formulaireIncertain(page);

  // Fermer : la navigation redevient ordinaire.
  await page.cliquer(ombre('[data-commande="fermer"]'));
  await page.jusqua(`!document.querySelector("mosaune-lecteur") && !document.documentElement.dataset.mosauneLecteur`, "fermeture du lecteur");
}

// Formulaire envoyé pendant que le bandeau est actif, quand la réponse se
// perd. Chaque envoi du navigateur vers « Réindexer » est arrêté au passage :
//   perdue   : le test transmet lui-même la demande au serveur, qui la
//              traite, puis le navigateur reçoit une coupure réseau ;
//   retenue  : la demande reste en suspens, puis échoue après une autre
//              navigation ;
//   normale  : la demande passe.
async function formulaireIncertain(page) {
  await page.touche("Escape");
  await page.jusqua(`${L}.getAttribute("mode") === "bandeau"`, "bandeau pour les formulaires");
  let mode = "normale";
  let envois = 0;
  let traitees = 0;
  let retenue = null;
  page.sur("Fetch.requestPaused", async ({ requestId, request }) => {
    envois++;
    if (mode === "perdue") {
      const r = await fetch(request.url, {
        method: "POST",
        body: request.postData,
        redirect: "manual",
        headers: { Origin: request.headers.Origin || new URL(base).origin, "Content-Type": request.headers["Content-Type"] },
      });
      if (r.status === 303) traitees++;
      await page.envoyer("Fetch.failRequest", { requestId, errorReason: "ConnectionReset" });
    } else if (mode === "retenue") {
      retenue = requestId;
    } else {
      await page.envoyer("Fetch.continueRequest", { requestId });
    }
  });
  await page.envoyer("Fetch.enable", { patterns: [{ urlPattern: "*/x/films/reindex", requestStage: "Request" }] });
  const reindexer = `document.querySelector('form[action="reindex"] button')`;
  const intact = `!${V}.paused && window.__marque === "même document"`;

  // Réponse perdue après traitement : un avis, aucun second envoi.
  mode = "perdue";
  await page.cliquer(reindexer);
  await page.jusqua(`document.querySelector(".mosaune-avis")`, "avis après une réponse perdue");
  await attendre(800);
  verifier(envois === 1 && traitees === 1, "la demande a été traitée une seule fois", { envois, traitees });
  verifier(await page.eval(`location.pathname === "/x/films/bibliotheque" && ${intact}`), "la page et la vidéo restent en place");
  await page.capture("4-avis");
  // Vérifier recharge la page sans rien renvoyer.
  await page.cliquer(`document.querySelector('[data-mosaune-avis="verifier"]')`);
  await page.jusqua(`!document.querySelector(".mosaune-avis") && document.querySelector("h1")?.textContent === "Films"`, "Vérifier recharge la page");
  await attendre(500);
  verifier(envois === 1 && (await page.eval(intact)), "Vérifier ne renvoie rien", envois);
  // Renvoyer, sur un clic explicite, refait la demande une fois.
  await page.cliquer(reindexer);
  await page.jusqua(`document.querySelector(".mosaune-avis")`, "second avis");
  mode = "normale";
  await page.cliquer(`document.querySelector('[data-mosaune-avis="renvoyer"]')`);
  await page.jusqua(`!document.querySelector(".mosaune-avis") && document.querySelector("h1")?.textContent === "Films"`, "Renvoyer refait la demande");
  await attendre(500);
  verifier(envois === 3 && traitees === 2, "un seul envoi par clic sur Renvoyer", { envois, traitees });
  verifier(await page.eval(intact), "la vidéo continue après le renvoi");

  // Échec tardif après une navigation plus récente : rien ne reprend.
  mode = "retenue";
  await page.cliquer(reindexer);
  const fin = Date.now() + 5000;
  while (!retenue && Date.now() < fin) await attendre(50);
  verifier(retenue !== null, "demande en suspens");
  await page.cliquer(`document.querySelector('.mosaune-barre a[href="/"][data-icone="accueil"]')`);
  await page.jusqua(`location.pathname === "/" && document.getElementById("version")`, "accueil pendant la demande en suspens");
  await page.envoyer("Fetch.failRequest", { requestId: retenue, errorReason: "ConnectionReset" });
  await attendre(800);
  verifier(envois === 4, "aucun renvoi après l’échec tardif", envois);
  verifier(await page.eval(`location.pathname === "/" && !document.querySelector(".mosaune-avis") && ${intact}`), "l’accueil reste affiché, sans avis, vidéo en cours");
  await page.envoyer("Fetch.disable");
}

const { page, fermer } = await ouvrir();
let code = 0;
try {
  const version = await page.envoyer("Browser.getVersion").catch(() => ({ product: "?" }));
  console.log(`Navigateur : ${version.product}`);
  await parcours(page);
  console.log("Parcours du lecteur réussi.");
} catch (e) {
  code = 1;
  console.error(e.stack || String(e));
  await page.capture("echec").catch(() => {});
} finally {
  await fermer();
}
process.exit(code);
