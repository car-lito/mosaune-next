// Pilotage d’un vrai navigateur (Chrome, Chromium ou Brave) sans dépendance,
// par son protocole de débogage. Les clics et les touches sont de vrais
// événements d’entrée, comme ceux d’un utilisateur. Node 22 ou plus.

import { spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

export const attendre = (ms) => new Promise((r) => setTimeout(r, ms));

export function echec(titre, message) {
  console.error(`ÉCHEC : ${message}`);
  if (process.env.GITHUB_ACTIONS) console.log(`::error title=${titre}::${message}`);
  throw new Error(message);
}

export function navigateur(prefere) {
  const choix = [
    prefere,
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

const CODES = { Backspace: 8, Enter: 13, Escape: 27, ArrowDown: 40, ArrowUp: 38, ArrowRight: 39, ArrowLeft: 37, Home: 36, End: 35, " ": 32 };

export class Page {
  constructor(ws, titre) {
    this.ws = ws;
    this.titre = titre;
    this.suivant = 0;
    this.attente = new Map();
    ws.addEventListener("message", (ev) => {
      const msg = JSON.parse(ev.data);
      if (msg.id && this.attente.has(msg.id)) {
        const { resoudre, rejeter } = this.attente.get(msg.id);
        this.attente.delete(msg.id);
        if (msg.error) rejeter(new Error(`${msg.error.message}`));
        else resoudre(msg.result);
      }
    });
  }

  envoyer(method, params = {}) {
    const id = ++this.suivant;
    this.ws.send(JSON.stringify({ id, method, params }));
    return new Promise((resoudre, rejeter) => this.attente.set(id, { resoudre, rejeter }));
  }

  async eval(expression) {
    const r = await this.envoyer("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true });
    if (r.exceptionDetails) throw new Error(`${expression} : ${r.exceptionDetails.exception?.description || r.exceptionDetails.text}`);
    return r.result.value;
  }

  verifier(condition, message, detail) {
    if (!condition) echec(this.titre, detail === undefined ? message : `${message} (${JSON.stringify(detail)})`);
    console.log(`ok   ${message}`);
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
      await attendre(50);
    }
    if (diagnostic) derniere = await this.eval(diagnostic).catch(String);
    echec(this.titre, `${message} : délai dépassé (${JSON.stringify(derniere)})`);
  }

  async aller(url) {
    await this.envoyer("Page.navigate", { url });
    await this.jusqua(`location.href === ${JSON.stringify(url)} && document.readyState === "complete"`, `chargement de ${url}`);
    await this.eval(`new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(() => r(true))))`);
  }

  // Saisie réelle : remplace la sélection du champ qui a le focus.
  async saisir(texte) {
    await this.envoyer("Input.insertText", { text: texte });
  }

  async touche(key) {
    const code = CODES[key] || key.toUpperCase().charCodeAt(0);
    const text = key === "Enter" ? "\r" : key.length === 1 ? key : undefined;
    await this.envoyer("Input.dispatchKeyEvent", { type: "keyDown", key, code: key, windowsVirtualKeyCode: code, text });
    await this.envoyer("Input.dispatchKeyEvent", { type: "keyUp", key, code: key, windowsVirtualKeyCode: code });
  }

  // Clic réel au centre de l’élément. Avec { cache: true }, le clic a lieu
  // même si l’élément ne reçoit pas les clics (inerte) : on vérifie alors
  // qu’il ne se passe rien.
  async cliquer(element, { cache = false } = {}) {
    const r = await this.eval(`(() => { const e = ${element}; if (!e) return null; e.scrollIntoView({block: "nearest"}); const b = e.getBoundingClientRect();
      const x = b.left + b.width / 2, y = b.top + b.height / 2, p = document.elementFromPoint(x, y);
      return {x, y, w: b.width, cache: p && !e.contains(p) ? p.outerHTML.slice(0, 160) : ""}; })()`);
    if (!r || r.w === 0) echec(this.titre, `élément introuvable ou invisible : ${element}`);
    if (r.cache && !cache) echec(this.titre, `élément caché par un autre : ${element} sous ${r.cache}`);
    await this.envoyer("Input.dispatchMouseEvent", { type: "mouseMoved", x: r.x, y: r.y });
    await this.envoyer("Input.dispatchMouseEvent", { type: "mousePressed", x: r.x, y: r.y, button: "left", clickCount: 1 });
    await this.envoyer("Input.dispatchMouseEvent", { type: "mouseReleased", x: r.x, y: r.y, button: "left", clickCount: 1 });
  }
}

// premierePage attend la page du navigateur : il répond parfois avant de
// l’avoir créée.
export async function premierePage(port, limite = 10000) {
  for (const fin = Date.now() + limite; ; await attendre(50)) {
    const cibles = await fetch(`http://127.0.0.1:${port}/json/list`, { signal: AbortSignal.timeout(2000) }).then((r) => r.json(), () => []);
    const page = cibles.find((c) => c.type === "page" && c.webSocketDebuggerUrl);
    if (page) return page.webSocketDebuggerUrl;
    if (Date.now() > fin) throw new Error("le navigateur n’a ouvert aucune page");
  }
}

// ouvrir lance le navigateur sans fenêtre sur un profil vide.
export async function ouvrir(titre, prefere) {
  const profil = await mkdtemp(join(tmpdir(), "mosaune-navigateur-"));
  const args = [
    "--headless=new",
    "--remote-debugging-port=0",
    `--user-data-dir=${profil}`,
    "--no-first-run",
    "--no-default-browser-check",
    "--disable-extensions",
    "--window-size=1280,800",
    "about:blank",
  ];
  if (process.platform === "linux" && process.env.CI) args.unshift("--no-sandbox");
  const proc = spawn(navigateur(prefere), args, { stdio: ["ignore", "ignore", "pipe"] });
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
  const adresse = await premierePage(port).catch((e) => {
    proc.kill();
    throw e;
  });
  const ws = new WebSocket(adresse);
  await new Promise((r, e) => {
    ws.addEventListener("open", r, { once: true });
    ws.addEventListener("error", e, { once: true });
  });
  const page = new Page(ws, titre);
  await page.envoyer("Page.enable");
  await page.envoyer("Runtime.enable");
  const fermer = async () => {
    ws.close();
    proc.kill();
    await new Promise((r) => (proc.exitCode !== null ? r() : proc.once("exit", r)));
    await rm(profil, { recursive: true, force: true }).catch(() => {});
  };
  return { page, fermer };
}
