// File de lecture, dans un vrai navigateur : enchaînement, décompte,
// commandes, panneau, navigation, file mise de côté, erreurs, réponses
// tardives, lecture refusée, petit écran. Le vrai noyau, Films et le lecteur ;
// une famille fictive donne les files (serveur-file). Vidéos synthétiques.
//
//   node tests/navigateur/file.mjs [navigateur] [partie]
//
// Partie 1 : enchaînement et commandes ; 2 : réponses tardives, erreurs,
// petit écran ; 3 : commandes pendant une demande, délai, pause gardée. Sans
// numéro, les trois à la suite.
//
// À lancer depuis la racine du dépôt, avec Go.

import { spawn, spawnSync } from "node:child_process";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { attendre, ouvrir } from "./cdp.mjs";

const dossier = mkdtempSync(join(tmpdir(), "mosaune-file-"));
const [media, donnees] = [join(dossier, "media"), join(dossier, "donnees")];
const binaire = join(dossier, process.platform === "win32" ? "serveur.exe" : "serveur");
const go = (...args) => spawnSync("go", args, { stdio: "inherit", env: { ...process.env, CGO_ENABLED: "0" } }).status === 0 || process.exit(1);
go("build", "-o", binaire, "./tests/navigateur/serveur-file");
const video = join(dossier, "essai.mp4");
go("run", "./scripts/mp4-essai", video, "60");
// D’autres pour les erreurs : Perdu perd son fichier, Brut n’est pas une vidéo.
const BONS = ["Alpha", "Bravo", "Charlie", "Delta", "Echo"];
const BRUTS = ["Brut un", "Brut deux", "Brut trois"];
const chemin = (nom) => join(media, `${nom} (2020)`, `${nom} (2020).mp4`);
for (const nom of [...BONS, ...BRUTS, "Perdu"]) {
  mkdirSync(join(media, `${nom} (2020)`), { recursive: true });
  writeFileSync(chemin(nom), BRUTS.includes(nom) ? "pas une vidéo" : readFileSync(video));
}
mkdirSync(donnees);
const serveur = spawn(binaire, ["-media", media, "-data", donnees], { stdio: ["pipe", "pipe", "inherit"] });
const base = await new Promise((resoudre, rejeter) => {
  let texte = "";
  serveur.stdout.on("data", (d) => {
    const m = (texte += d).match(/PRET (http:\/\/\S+)/);
    if (m) resoudre(m[1]);
  });
  serveur.on("exit", (c) => rejeter(new Error(`le serveur d’essai s’est arrêté (${c})`)));
});

let fermer = async () => {};
try {
  let films = [];
  for (let i = 0; i < 200 && films.length < 9; i++) {
    await attendre(50);
    try {
      films = JSON.parse(readFileSync(join(donnees, "extensions", "films", "index.json"))).films;
    } catch {}
  }
  rmSync(chemin("Perdu"));
  const id = (nom) => films.find((f) => f.title === nom).id;
  const fiche = (nom) => `/x/films/fiche/${id(nom)}`;
  const adresseFile = (titre, noms, lent = 0) => `/x/famille/file?titre=${titre}&lent=${lent}${noms.map((n) => `&film=${id(n)}:${encodeURIComponent(n)}`).join("")}`;

  const ouvert = await ouvrir("File", process.argv[2]);
  fermer = ouvert.fermer;
  const { page } = ouvert;
  const ecran = (width, height) => page.envoyer("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: 1, mobile: false });
  await ecran(1280, 800);
  await page.envoyer("Runtime.enable");
  await page.envoyer("Network.enable");
  // Refusé par défaut sans fenêtre, accordé dans une vraie.
  await page.envoyer("Browser.setPermission", { permission: { name: "fullscreen", allowWithoutGesture: true }, setting: "granted", origin: base });
  const erreurs = [], demandes = [];
  let couper = ""; // adresses dont la réponse se perd
  page.ws.addEventListener("message", (ev) => {
    const { method, params } = JSON.parse(ev.data);
    if (method === "Runtime.exceptionThrown") erreurs.push(params.exceptionDetails.exception?.description || params.exceptionDetails.text);
    if (method === "Network.requestWillBeSent") demandes.push(`${params.request.method} ${new URL(params.request.url).pathname}`);
    if (method === "Fetch.requestPaused") {
      const perdu = couper && params.request.url.includes(couper);
      page.envoyer(perdu ? "Fetch.failRequest" : "Fetch.continueRequest", perdu ? { requestId: params.requestId, errorReason: "ConnectionReset" } : { requestId: params.requestId });
    }
  });
  const capture = async (nom) => {
    if (!process.env.CAPTURES) return;
    await attendre(400);
    writeFileSync(join(process.env.CAPTURES, `${nom}.png`), Buffer.from((await page.envoyer("Page.captureScreenshot")).data, "base64"));
  };

  const L = `document.querySelector("mosaune-lecteur")`, V = `${L}.video`;
  const o = (sel) => `${L}.shadowRoot.querySelector(${JSON.stringify(sel)})`;
  const presser = (el) => page.cliquer(el, { cache: true }); // dans l’arbre du lecteur
  const commande = (c) => presser(o(`[data-commande="${c}"]`));
  const SUR_CARTE = (nom) => `[...${o(".carte-file")}.querySelectorAll("button")].find((b) => b.textContent === "${nom}")`;
  const DECOMPTE = `!!${SUR_CARTE("Lire maintenant")}`;
  const CARTE = `${o(".carte-file:not([hidden])")}?.textContent || ""`;
  const LIRE = `document.querySelector("main:not([inert]) #lire")`;
  const etat = () => page.eval(`({ titre: ${o(".titre")}.textContent, src: ${V}.getAttribute("src"), t: ${V}.currentTime, pause: ${V}.paused, mode: ${L}.mode, carte: ${CARTE} })`);
  const enPlace = (nom, rang, quoi) => page.jusqua(`${V}.getAttribute("src").endsWith("${id(nom)}") && ${o(".titre")}.textContent.startsWith("${nom}${rang}")`, quoi, 10000, `${o(".titre")}.textContent`);
  const joue = (nom, rang, quoi) => enPlace(nom, rang, quoi).then(() => page.jusqua(`!${V}.paused && !${V}.ended && ${V}.currentTime > 0`, `${quoi} : en lecture`));
  const mode = (m) => page.jusqua(`${L}?.mode === "${m}"`, `mode ${m}`);
  // La durée n’est connue qu’une fois la vidéo ouverte.
  const finir = () => page.jusqua(`${V}.readyState > 0 && (${V}.currentTime = ${V}.duration - 0.4, true)`, "vidéo ouverte, près de la fin");
  const touche = async (key, modifiers = 0) => {
    for (const type of ["keyDown", "keyUp"]) await page.envoyer("Input.dispatchKeyEvent", { type, key, modifiers, windowsVirtualKeyCode: key.toUpperCase().charCodeAt(0) });
  };
  const notifications = `[...document.querySelectorAll(".mosaune-notification-contenu")].map((n) => n.textContent).join("|")`;
  // Un bouton comme en poserait une page, avec son texte.
  const poser = (nom, adresse) =>
    page.eval(`(() => { const b = document.createElement("button"); b.type = "button"; b.id = "${nom}"; b.className = "mosaune-bouton"; b.dataset.mosauneFile = ${JSON.stringify(adresse)}; b.textContent = "Tout lire"; document.querySelector(".mosaune-actions").append(b); return true; })()`);
  const B = (nom) => `document.getElementById("${nom}")`;
  const aller = async (nom) => {
    await page.eval(`(() => { const a = document.createElement("a"); a.href = "${fiche(nom)}"; document.querySelector("main").append(a); a.click(); return true; })()`);
    await page.jusqua(`location.pathname === "${fiche(nom)}" && !!${LIRE} && !document.querySelector("main[data-mosaune-preparation], main[data-mosaune-arrive]")`, `fiche ${nom}`);
  };
  const neuve = async (nom = "Echo") => {
    await page.aller(base + fiche(nom));
    await page.jusqua(`!!customElements.get("mosaune-lecteur")`, "lecteur prêt");
  };

  const partie = process.argv[3] || "";
  if (!partie || partie === "1") {
    // ——— Sans file : rien de plus n’est chargé. m04-b ———
    await neuve("Alpha");
    await page.cliquer(LIRE);
    await page.jusqua(`${V}.currentTime > 0.2`, "un film seul");
    page.verifier(!demandes.some((d) => /file\.js|enchainement/.test(d)), "un film seul : la file n’est pas chargée");
    await page.cliquer(`document.querySelector("mosaune-lecteur")`, { cache: true });
    await page.jusqua(`${V}.paused`, "pause");
    const LIBELLE = `${LIRE}.getAttribute("aria-label")`;
    await page.eval(`(${V}.currentTime = ${V}.duration - 3, true)`);
    await page.jusqua(`!${V}.seeking`, "près de la fin");
    await touche("ArrowRight");
    await page.jusqua(`${V}.ended && ${LIBELLE} === "Lire"`, "fin atteinte en pause : Lire", 5000, LIBELLE);
    await touche("ArrowLeft");
    await page.jusqua(`!${V}.ended && ${V}.paused && ${LIBELLE} === "Reprendre"`, "retour depuis la fin : Reprendre", 5000, LIBELLE);

    // ——— Demandes vides ou en échec : la lecture en place continue ———
    await touche("k");
    await commande("reduire");
    await page.eval(`(window.__v = ${V}, true)`);
    await poser("vide", adresseFile("Vide", []));
    await poser("absente", "/x/famille/rien");
    await poser("autre", "/x/films/"); // une page, pas une liste
    for (const [nom, texte] of [["vide", "Rien à lire ici"], ["absente", "plus disponible"], ["autre", "n’a pas pu être chargée"]]) {
      await page.cliquer(B(nom));
      await page.jusqua(`${notifications}.includes("${texte}") && !${B(nom)}.hasAttribute("aria-busy")`, `file ${nom} : dite`, 10000, notifications);
      page.verifier(await page.eval(`window.__v === ${V} && !${V}.paused && !${L}.hasAttribute("file") && ${L}.mode === "bandeau" && ${V}.src.endsWith("${id("Alpha")}")`), `file ${nom} : le film continue`);
  }
  await commande("fermer");

  // ——— Une file : lancement, libellés, enchaînement ———
  await neuve();
  await poser("tout", adresseFile("Soirée", ["Alpha", "Bravo", "Charlie"]));
  demandes.length = 0;
  await page.cliquer(B("tout"));
  await mode("grand");
  await joue("Alpha", "1 sur 3 · Soirée", "Tout lire : premier film");
  page.verifier(demandes.filter((d) => d.includes("/famille/file")).length === 1 && !demandes.some((d) => d.includes("affiche")), "une seule demande, aucune affiche", demandes);
  page.verifier(demandes.filter((d) => d.includes("/fichier/")).every((d) => d.endsWith(id("Alpha"))), "seul le film en cours est demandé", demandes);
  await capture("grand-1280");
  await commande("reduire");
  await page.jusqua(`${B("tout")}.textContent === "Pause"`, "Tout lire devient Pause");
  await page.cliquer(B("tout"));
  await page.jusqua(`${V}.paused && ${B("tout")}.textContent === "Reprendre"`, "puis Reprendre");
  await page.cliquer(B("tout"));
  await page.jusqua(`!${V}.paused`, "reprise");

  // Fin en bandeau : décompte, Annuler, puis rien ne passe tout seul.
  await page.eval(`(window.__v = ${V}, true)`);
  await finir();
  await page.jusqua(DECOMPTE, "fin : décompte");
  page.verifier(/Film suivant dans [45] s/.test((await etat()).carte) && (await etat()).carte.includes("Bravo"), "le décompte nomme le suivant", (await etat()).carte);
  await capture("decompte-bandeau-1280");
  await presser(SUR_CARTE("Annuler"));
  await attendre(5600);
  let vu = await etat();
  page.verifier(vu.src.endsWith(id("Alpha")) && !vu.carte && (await page.eval(`${L}.getAttribute("file") === "en-cours"`)), "Annuler : la file reste, rien ne passe", vu);
  // Retour dans le film : le décompte suivant s’annule.
  await finir();
  await page.eval(`(${V}.play(), true)`);
  await page.jusqua(DECOMPTE, "second décompte");
  await page.eval(`(${V}.currentTime = 10, true)`);
  await page.jusqua(`!${DECOMPTE}`, "retour dans le film : décompte annulé");
  await attendre(5600);
  page.verifier((await etat()).src.endsWith(id("Alpha")), "toujours le même film");
  // Fin sans rien toucher : 5 s, puis le suivant, même mode, même élément.
  await page.eval(`(${V}.play(), true)`);
  await finir();
  await page.jusqua(DECOMPTE, "troisième décompte");
  const debut = Date.now();
  await joue("Bravo", "2 sur 3", "passage automatique");
  const duree = Date.now() - debut;
  page.verifier(duree > 4000 && duree < 7500, "après environ 5 s", duree);
  page.verifier(await page.eval(`window.__v === ${V} && ${L}.mode === "bandeau"`), "même élément vidéo, toujours en bandeau");
  // Navigation pendant le décompte : il continue.
  await finir();
  await page.jusqua(DECOMPTE, "décompte pendant la navigation");
  await aller("Delta");
  await joue("Charlie", "3 sur 3", "la file survit à la navigation");
  page.verifier((await page.eval(LIBELLE)) === "Lire", "fiche d’un film hors de la file : Lire");

  // ——— Précédent, Suivant, raccourcis, gestes rapides ———
  page.verifier(await page.eval(`${o('[data-commande="suivant"]')}.disabled`), "dernier film : Suivant inactif");
  await page.eval(`(${V}.currentTime = 20, true)`);
  await commande("precedent");
  await page.jusqua(`${V}.src.endsWith("${id("Charlie")}") && ${V}.currentTime < 3`, "Précédent après 5 s : début du film");
  await commande("precedent");
  await joue("Bravo", "2 sur 3", "Précédent au début : film d’avant");
  await presser(o(".zone"));
  await mode("grand");
  await touche("P", 8);
  await joue("Alpha", "1 sur 3", "Maj+P");
  await touche("N", 8);
  await touche("N", 8);
  await joue("Charlie", "3 sur 3", "Maj+N deux fois de suite");
  // Le dernier film fini, la file s’arrête.
  await finir();
  await page.jusqua(`${V}.ended`, "fin du dernier film");
  await attendre(300);
  page.verifier(!(await page.eval(DECOMPTE)), "fin de la file : pas de décompte");

  // ——— Panneau ———
  await commande("file");
  await page.jusqua(`!${o(".panneau-file")}.hidden && ${L}.shadowRoot.activeElement?.getAttribute("aria-current") === "true"`, "panneau ouvert, film en cours sélectionné");
  page.verifier((await page.eval(`[...${o(".panneau-file")}.querySelectorAll("li")].map((l) => l.textContent).join()`)) === "1Alpha,2Bravo,3Charlie", "les films, dans l’ordre");
  page.verifier(await page.eval(`${o(".carte-file")}.getBoundingClientRect().width === 0 && [...${L}.shadowRoot.querySelectorAll(".element-file .vignette-file")].every((v) => v.getBoundingClientRect().width > 30)`), "vignettes montrées, rien par-dessus");
    await capture("panneau-grand-1280");
  await presser(`${L}.shadowRoot.querySelectorAll(".element-file")[1]`);
  await joue("Bravo", "2 sur 3", "un film du panneau");
  page.verifier(await page.eval(`${L}.shadowRoot.querySelectorAll(".element-file")[1].getAttribute("aria-current") === "true"`), "le panneau suit");
  await touche("Escape");
  page.verifier(await page.eval(`${o(".panneau-file")}.hidden && ${L}.mode === "grand"`), "Échap ferme le panneau, pas le mode grand");

  // ——— Plein écran gardé ———
  await commande("plein-ecran");
  await page.jusqua(`document.fullscreenElement === ${L}`, "plein écran");
  await finir();
  await page.jusqua(DECOMPTE, "décompte en plein écran");
  await presser(SUR_CARTE("Lire maintenant"));
  await joue("Charlie", "3 sur 3", "Lire maintenant");
  page.verifier(await page.eval(`document.fullscreenElement === ${L}`), "toujours en plein écran");
  await commande("plein-ecran");
  await page.jusqua(`!document.fullscreenElement`, "sortie du plein écran");

  // ——— Depuis les fiches ———
  await commande("reduire");
  await aller("Alpha");
  await page.cliquer(LIRE);
  await joue("Alpha", "1 sur 3", "fiche d’un film de la file : sa place");
  await page.eval(`(${V}.currentTime = 30, true)`);
  await page.jusqua(`${V}.currentTime >= 30 && !${V}.seeking`, "à 30 s");
  await commande("reduire");
  await aller("Delta");
  await page.cliquer(LIRE);
  await enPlace("Delta", "", "film hors de la file");
  page.verifier((await etat()).carte.includes("Rétablir la file") && (await page.eval(`${o('[data-commande="suivant"]')}.hidden`)), "la file est mise de côté", await etat());
  await capture("retablir-1280");
  await finir();
  await page.jusqua(`${V}.ended`, "fin du film seul");
  await attendre(400);
  page.verifier(!(await page.eval(DECOMPTE)), "film seul : pas de décompte");
  await presser(SUR_CARTE("Rétablir la file"));
  await enPlace("Alpha", "1 sur 3 · Soirée", "file rétablie");
  await page.jusqua(`${V}.currentTime > 29 && ${V}.currentTime < 33 && !${V}.seeking`, "à sa position", 10000, `${V}.currentTime`);
  await attendre(500);
  page.verifier((await etat()).pause, "et en pause");
  await touche("N", 8);
  await joue("Bravo", "2 sur 3", "la file rétablie s’enchaîne");

  }
  if (!partie || partie === "2") {
    // ——— Réponses tardives ———
    await neuve("Delta");
    await poser("lente", adresseFile("Lente", ["Echo", "Delta"], 1500));
    await poser("vive", adresseFile("Vive", ["Charlie", "Delta"]));
    await page.cliquer(B("lente"));
    page.verifier(await page.eval(`${B("lente")}.getAttribute("aria-busy") === "true"`), "file demandée : occupé");
    await page.cliquer(B("vive"));
    await joue("Charlie", "1 sur 2 · Vive", "la file la plus récente");
    await attendre(1900);
    page.verifier((await etat()).titre.endsWith("Vive") && !(await page.eval(`${B("lente")}.hasAttribute("aria-busy")`)), "la réponse tardive ne la remplace pas", await etat());
    await commande("reduire");
    // Une file en remplace une autre ; le panneau rend la précédente.
    await poser("autre", adresseFile("Autre", ["Bravo"]));
    await page.cliquer(B("autre"));
    await joue("Bravo", "1 sur 1 · Autre", "une autre file");
    await commande("file");
    page.verifier(await page.eval(`!${o(".carte-file")}.hidden && ${o(".panneau-file")}.getBoundingClientRect().bottom <= ${o(".carte-file")}.getBoundingClientRect().top`), "la carte ne cache pas le panneau");
    await capture("panneau-et-carte-1280");
    await presser(`[...${o(".panneau-file")}.querySelectorAll("button")].find((b) => b.textContent === "Rétablir la file")`);
    await enPlace("Charlie", "1 sur 2 · Vive", "la précédente, depuis le panneau");
    page.verifier((await etat()).pause && (await page.eval(`${L}.file.avant.file.titre === "Autre"`)), "en pause ; l’autre est mise de côté à son tour");
    await commande("reduire");
    await page.cliquer(B("lente"));
    await page.cliquer(LIRE);
    await attendre(1900);
    page.verifier((await etat()).titre === "Delta (2020)" || (await etat()).titre.startsWith("Delta2 sur 2"), "un film lancé entre-temps reste", await etat());
    await commande("reduire");
    await page.cliquer(B("lente"));
    await commande("fermer");
    await attendre(1900);
    page.verifier(await page.eval(`!${L}`), "lecteur fermé entre-temps : il ne revient pas");

    // ——— Erreurs ———
    await poser("perdu", adresseFile("Erreurs", ["Perdu", "Alpha", "Brut un", "Bravo"]));
    await page.cliquer(B("perdu"));
    await joue("Alpha", "2 sur 4", "fichier disparu : suivant aussitôt");
    page.verifier((await etat()).carte.includes("introuvable") && (await etat()).carte.includes("Perdu"), "et dit", await etat());
    await touche("N", 8);
    await page.jusqua(`${DECOMPTE} && (${CARTE}).includes("Format non lu")`, "format non lu : décompte", 10000, CARTE);
    await capture("format-1280");
    await presser(SUR_CARTE("Annuler"));
    await attendre(5600);
    page.verifier((await etat()).titre.startsWith("Brut un3 sur 4"), "annulé : la file garde sa place", await etat());
    await commande("suivant");
    await joue("Bravo", "4 sur 4", "Suivant après une erreur");
    await commande("fermer");

    await poser("bruts", adresseFile("Bruts", [...BRUTS, "Alpha"]));
    await page.cliquer(B("bruts"));
    for (const suite of [1, 2]) {
      await page.jusqua(`${DECOMPTE} && ${o(".titre")}.textContent.includes("${suite} sur 4")`, `échec ${suite}`);
    }
    await page.jusqua(`(${CARTE}).includes("trois vidéos de suite")`, "trois échecs : arrêt", 15000, CARTE);
    await attendre(5600);
    page.verifier((await etat()).titre.includes("3 sur 4"), "plus rien ne passe", await etat());
    await commande("suivant");
    await joue("Alpha", "4 sur 4", "Suivant à la main repart");
    await commande("fermer");

    // Panne : la file s’arrête à sa place, Réessayer la reprend.
    await page.envoyer("Fetch.enable", { patterns: [{ urlPattern: "*/x/films/fichier/*" }] });
    couper = id("Echo"); // jamais lu : rien en cache
    await page.eval(`(${B("tout")}?.remove(), true)`);
    await poser("tout", adresseFile("Soirée", ["Echo", "Bravo", "Charlie"]));
    await page.cliquer(B("tout"));
    await page.jusqua(`(${CARTE}).includes("ne répond pas")`, "panne : dite", 10000, CARTE);
    await attendre(1000);
    page.verifier((await etat()).titre.startsWith("Echo1 sur 3"), "panne : la file garde sa place");
    couper = "";
    await presser(SUR_CARTE("Réessayer"));
    // Deux clics : le second, pendant le chargement, ne met pas en pause.
    await page.eval(`(${SUR_CARTE("Réessayer") + "?.click()"}, true)`);
    await joue("Echo", "1 sur 3", "réessayé");
    await page.jusqua(`(${CARTE}) === ""`, "la carte de panne part à la reprise", 3000, CARTE);
    await page.envoyer("Fetch.disable");

    // ——— Lecture automatique refusée ———
    await finir();
    await page.jusqua(DECOMPTE, "avant un refus");
    await page.eval(`(window.__play = ${V}.play, ${V}.play = () => Promise.reject(new DOMException("non", "NotAllowedError")), true)`);
    await page.jusqua(`(${CARTE}).includes("refusée")`, "refus du navigateur : dit", 10000, CARTE);
    const vu = await etat();
    page.verifier(vu.titre.startsWith("Bravo2 sur 3") && vu.pause && (await page.eval(`${o('[data-commande="lecture"]')}.getAttribute("aria-label")`)) === "Lecture", "le suivant est prêt, montré en pause", vu);
    await page.eval(`(delete ${V}.play, true)`);
    await presser(SUR_CARTE("Lire"));
    await joue("Bravo", "2 sur 3", "un clic le lance");
    await page.jusqua(`(${CARTE}) === ""`, "l’avis disparaît", 3000, CARTE);

    // ——— Petit écran ———
    const dedans = (sel) => page.eval(`[...${L}.shadowRoot.querySelectorAll(${JSON.stringify(sel)})].filter((e) => e.getBoundingClientRect().width).every((e) => { const r = e.getBoundingClientRect(); return r.left >= 0 && r.right <= document.documentElement.clientWidth + 0.5 && r.top >= 0 && r.bottom <= innerHeight + 0.5; })`);
    for (const [l, h] of [[390, 844], [320, 568]]) {
      await ecran(l, h);
      if ((await etat()).mode !== "grand") await presser(o(".zone"));
      await attendre(200);
      page.verifier(await dedans("button:not(.zone), .temps, .barre"), `${l} px, grand : tout tient`);
      await capture(`grand-${l}`);
        await page.eval(`(${V}.play(), true)`);
        await page.jusqua(`!${V}.ended && !${V}.paused`, `${l} px : en lecture`);
      await finir();
      await page.jusqua(DECOMPTE, `${l} px : décompte`);
      page.verifier(await dedans(".carte-file, .carte-file button"), `${l} px, grand : le décompte tient`);
      await capture(`decompte-grand-${l}`);
      await commande("reduire");
      page.verifier(await dedans("button:not(.zone), .carte-file, .carte-file button"), `${l} px, bandeau : tout tient`);
      await capture(`decompte-bandeau-${l}`);
      await presser(SUR_CARTE("Annuler"));
      await commande("file");
      await attendre(200);
      page.verifier(await dedans(".panneau-file, .panneau-file button"), `${l} px, bandeau : le panneau tient`);
      await capture(`panneau-bandeau-${l}`);
      await presser(o(".fermer-file"));
    }

  }

  if (!partie || partie === "3") {
    // ——— La dernière commande de lecture prime sur une file demandée avant ———
    await ecran(1280, 800);
    await neuve("Delta");
    // Les touches du casque et du clavier : ce que le lecteur a enregistré.
    await page.eval(`(() => { const s = navigator.mediaSession, f = s.setActionHandler.bind(s); window.__touches = {}; s.setActionHandler = (n, a) => { window.__touches[n] = a; f(n, a); }; return true; })()`);
    await poser("courante", adresseFile("Courante", ["Alpha", "Bravo", "Charlie"]));
    await page.cliquer(B("courante"));
    await joue("Alpha", "1 sur 3", "file en cours");
    await commande("reduire");
    await poser("lente", adresseFile("Lente", ["Echo", "Delta"], 1200));
    const occupee = `${B("lente")}.hasAttribute("aria-busy")`;
    const pendant = async (quoi, geste, verif) => {
      await page.cliquer(B("lente"));
      page.verifier(await page.eval(occupee), `${quoi} : file demandée`);
      await geste();
      await page.jusqua(`!${occupee}`, `${quoi} : demande abandonnée aussitôt`, 800);
      await attendre(1500);
      const e = await etat();
      page.verifier(e.titre.endsWith("Courante") && e.mode === "bandeau" && verif(e), `${quoi} : prime sur la réponse tardive`, e);
    };
    await pendant("Suivant", () => commande("suivant"), (e) => e.titre.startsWith("Bravo") && !e.pause);
    await pendant("Pause", () => page.cliquer(B("courante")), (e) => e.pause);
    await pendant("Reprendre", () => page.cliquer(B("courante")), (e) => !e.pause);
    await pendant("Précédent", () => commande("precedent"), (e) => !e.pause);
    await pendant("flèche droite", () => page.eval(`(${o(".zone")}.focus(), true)`).then(() => touche("ArrowRight")), (e) => e.t > 4);
    await pendant("Pause du casque", () => page.eval(`(window.__touches.pause(), true)`), (e) => e.pause);
    await pendant("Lecture du casque", () => page.eval(`(window.__touches.play(), true)`), (e) => !e.pause);
    // Ce qui n’est pas une commande de lecture ne l’abandonne pas.
    await page.cliquer(B("lente"));
    await commande("file");
    await page.eval(`(${V}.muted = true, true)`);
    await joue("Echo", "1 sur 2 · Lente", "panneau et volume : la file demandée arrive");
    await commande("fermer");
    page.verifier(await page.eval(`window.__touches.play === null && window.__touches.pause === null`), "fermé : touches rendues");
    // Un passage automatique non plus.
    await poser("auto", adresseFile("Auto", ["Perdu", "Alpha"], 0));
    await poser("apres", adresseFile("Apres", ["Bravo"], 1200));
    await page.cliquer(B("auto"));
    await page.jusqua(`!!${L}`, "lecteur ouvert");
    await page.eval(`(${B("apres")}.click(), true)`);
    await joue("Bravo", "1 sur 1 · Apres", "fichier passé tout seul : la file demandée arrive");
    await commande("fermer");

    // ——— Rétablir garde la pause, même si le fichier ne se lit pas ———
    for (const [nom, film, avis] of [["illisible", "Brut un", "Format non lu"], ["disparu", "Charlie", "Fichier introuvable"]]) {
      await poser(nom, adresseFile(nom, [film, "Bravo"]));
      await page.cliquer(B(nom));
      if (nom === "illisible") {
        await page.jusqua(DECOMPTE, "format non lu : décompte");
        await presser(SUR_CARTE("Annuler"));
      } else await joue(film, "1 sur 2", "encore là");
      await commande("reduire");
      await page.cliquer(LIRE);
      await joue("Delta", "", "autre film");
      if (nom === "disparu") rmSync(chemin("Charlie"));
      await presser(SUR_CARTE("Rétablir la file"));
      await page.jusqua(`!!${V}.error && (${CARTE}).includes("${avis}")`, `${nom}, rétabli : dit`, 10000, CARTE);
      await attendre(5600);
      const e = await etat();
      page.verifier(e.pause && e.titre.startsWith(film + "1 sur 2") && !(await page.eval(DECOMPTE)), `${nom}, rétabli : rien ne part tout seul`, e);
      await commande("suivant");
      await joue("Bravo", "2 sur 2", "Suivant à la main");
      await commande("fermer");
    }

    // ——— Le délai couvre toute la préparation ———
    await neuve("Delta");
    await page.cliquer(LIRE);
    await joue("Delta", "", "film seul");
    await commande("reduire");
    await page.eval(`(() => { const f = window.fetch; window.fetch = async (...a) => { if (String(a[0]).endsWith("/enchainement.css")) await new Promise((r) => (window.__suite = r)); return f(...a); }; return true; })()`);
    await poser("styles", adresseFile("Styles", ["Alpha", "Bravo"]));
    const clic = Date.now();
    await page.cliquer(B("styles"));
    await page.jusqua(`!!window.__suite`, "feuille retenue");
    await page.jusqua(`!${B("styles")}.hasAttribute("aria-busy")`, "délai passé : bouton rendu", 17000);
    page.verifier(Date.now() - clic > 14000, "après 15 s", Date.now() - clic);
    await page.jusqua(`${notifications}.includes("n’a pas pu être chargée")`, "et dit");
    await page.eval(`(window.__suite(), true)`);
    await attendre(1000);
    page.verifier((await etat()).titre === "Delta (2020)" && !(await etat()).pause && (await etat()).mode === "bandeau", "la feuille tardive ne lance rien", await etat());
    await page.eval(`(window.__suite = null, true)`);
    await page.cliquer(B("styles"));
    await joue("Alpha", "1 sur 2 · Styles", "redemandée, elle part");
  }

  // ——— Rechargement complet : plus de lecteur ni de file ———
  await page.envoyer("Page.reload");
  await attendre(300);
  await page.jusqua(`document.readyState === "complete" && !!${LIRE}`, "page rechargée");
  page.verifier(await page.eval(`!${L}`), "rechargée : file effacée");
  page.verifier(erreurs.length === 0, "aucune erreur de script", erreurs);
  console.log("File : réussi.");
} finally {
  await fermer();
  await new Promise((r) => (serveur.exitCode !== null ? r() : (serveur.once("exit", r), serveur.stdin.end("\n"))));
  rmSync(dossier, { recursive: true, force: true });
}
